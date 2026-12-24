package main

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The player: one video of the Mac at a time, over the app's window. It
// starts where the user stopped, and the video is checked once most of it
// was played, or at its end. When the player cannot play it, the Mac's does.

const (
	// watchedShare is how much of a video must be played for it to be
	// checked.
	watchedShare = 0.9
	// keepEvery is how often the position is written while a video plays.
	keepEvery = 5 * time.Second
	// playerTick is how often the player looks where the video is.
	playerTick = 250 * time.Millisecond
	// skipBy is how far the skip buttons and the arrows go, in seconds.
	skipBy = 10
	// fastRate is the speed while Space is held.
	fastRate = 2
	// endRoom is how close to its end a video that stopped is at its end,
	// in seconds: the last frame starts a little before it.
	endRoom = 0.5
)

var playerRates = []float64{0.5, 0.75, 1, 1.25, 1.5, 1.75, 2}

// videoState is what the engine tells of its video.
type videoState struct {
	Ready, Failed, Playing bool
	Pos, Dur               float64 // in seconds
	Width, Height          float64
}

// videoEngine plays a file: AVFoundation, or a test's.
type videoEngine interface {
	// Stage is the view showing the video.
	Stage() ui.PlatformView
	State() videoState
	Play()
	Pause()
	Seek(pos float64)
	SetRate(rate float64)
	SetVolume(v float64)
	// Subtitles names the subtitle tracks, and tells the one shown, -1
	// for none; ShowSubtitles shows another.
	Subtitles() (names []string, shown int)
	ShowSubtitles(i int)
	// Float puts the video in a window over the other apps', or back.
	CanFloat() bool
	Float()
	Close()
}

// player is the video being played. What its view shows is in signals,
// which follow the engine at each tick.
type player struct {
	eng             videoEngine
	id, path, title string
	space, item     string // the playlist it plays from, "" for none
	start           float64
	ready, left     bool
	checked         bool
	kept            time.Time
	pos, dur, at    *ui.Signal[float64] // at is the time bar's
	playing, ended  *ui.Signal[bool]
	fast            *ui.Signal[bool] // Space is held
	subs            *ui.Signal[[]string]
	sub             *ui.Signal[int]
	seekTo          float64 // where a seek under way goes, -1 for none
	seekUntil       time.Time
	stop            chan struct{}
}

// playerPrefs is what a video takes from the one before.
type playerPrefs struct {
	rate, volume *ui.Signal[float64]
	muted        *ui.Signal[bool]
	sub          *string // the subtitles chosen, "" for none; nil before
}

func newPlayerPrefs() playerPrefs {
	return playerPrefs{rate: ui.NewSignal(1.0), volume: ui.NewSignal(1.0), muted: ui.NewSignal(false)}
}

// playLocal plays a video of the Mac, from a playlist when itemID is one,
// in the app's player, or in the Mac's when it cannot.
func (a *app) playLocal(itemID, videoID, path string) {
	if p := a.player.Peek(); p != nil && p.path == path {
		if p.ended.Peek() {
			p.replay()
		}
		a.frontPlayer()
		return
	}
	eng, err := openEngine(path)
	if err != nil {
		openExternal(path)
		return
	}
	if itemID == "" {
		itemID = a.itemOf(videoID)
	}
	title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if v, ok := a.local.Peek()[videoID]; ok && v.Title != "" {
		title = v.Title
	}
	p := &player{eng: eng, id: videoID, path: path, title: title, space: a.lib.Active, item: itemID,
		start: a.positions()[videoID],
		pos:   ui.NewSignal(0.0), dur: ui.NewSignal(0.0), at: ui.NewSignal(0.0),
		playing: ui.NewSignal(true), ended: ui.NewSignal(false), fast: ui.NewSignal(false),
		subs: ui.NewSignalFunc[[]string](nil, slices.Equal), sub: ui.NewSignal(-1),
		seekTo: -1, stop: make(chan struct{})}
	eng.SetRate(a.prefs.rate.Peek())
	a.applyVolume(p)
	if old := a.player.Peek(); old != nil {
		a.leavePlayer(old)
	}
	a.player.Set(p)
	a.frontPlayer()
	go p.run(a)
}

// run looks where the video is until the player leaves it.
func (p *player) run(a *app) {
	t := time.NewTicker(playerTick)
	defer t.Stop()
	for {
		select {
		case <-p.stop:
			return
		case <-t.C:
			mygo.RunOnMain(func() {
				a.inPlayer(func() {
					if !p.left {
						a.tickPlayer(p, p.eng.State(), time.Now())
					}
				})
			})
		}
	}
}

func (a *app) playerWindow() *mygo.Window {
	if a.win == nil || a.win.IsDestroyed() {
		return nil
	}
	return a.win
}

// inPlayer runs fn as the player's window runs its handlers, for it to
// draw what fn changes.
func (a *app) inPlayer(fn func()) {
	if w := a.playerWindow(); w != nil {
		w.Update(fn)
		return
	}
	fn()
}

// tickPlayer follows the video: once the file is read, it goes to where it
// starts; near its end or at it, the video is checked.
func (a *app) tickPlayer(p *player, st videoState, now time.Time) {
	if p.left {
		return
	}
	if st.Failed {
		a.closePlayer()
		openExternal(p.path)
		return
	}
	if !st.Ready {
		return
	}
	p.dur.Set(st.Dur)
	if !p.ready {
		p.ready = true
		a.readSubtitles(p)
		if p.start > 0 {
			p.seek(p.start)
		}
		p.eng.Play()
		return
	}
	if p.seekTo >= 0 && (math.Abs(st.Pos-p.seekTo) < 1 || now.After(p.seekUntil)) {
		p.seekTo = -1
	}
	if p.seekTo >= 0 {
		return // the engine still tells of where it was
	}
	p.show(st.Pos)
	p.playing.Set(st.Playing)
	if now.Sub(p.kept) >= keepEvery {
		p.kept = now
		a.keepPosition(p.id, st.Pos, st.Dur)
	}
	ended := st.Dur > 0 && !st.Playing && st.Pos >= st.Dur-endRoom
	if !p.checked && (ended || st.Dur > 0 && st.Pos >= st.Dur*watchedShare) {
		p.checked = true
		a.markWatched(p.space, p.item, p.id)
	}
	p.ended.Set(ended)
}

func (p *player) show(pos float64) {
	p.pos.Set(pos)
	p.at.Set(pos)
}

// seek goes to a time of the video.
func (p *player) seek(to float64) {
	to = max(to, 0)
	if dur := p.dur.Peek(); dur > 0 {
		to = min(to, dur)
		if p.ended.Peek() {
			if to >= dur-endRoom {
				return
			}
			p.ended.Set(false)
			defer p.play()
		}
	}
	p.seekTo, p.seekUntil = to, time.Now().Add(2*time.Second)
	p.show(to)
	p.eng.Seek(to)
}

// skip goes forward, or back, by seconds.
func (p *player) skip(by float64) {
	if p.ready {
		p.seek(p.pos.Peek() + by)
	}
}

func (p *player) play() {
	p.playing.Set(true)
	p.eng.Play()
}

func (p *player) replay() { p.seek(0) }

// toggle plays or pauses, or starts over from the end.
func (p *player) toggle() {
	switch {
	case p.ended.Peek():
		p.replay()
	case p.playing.Peek():
		p.playing.Set(false)
		p.eng.Pause()
	default:
		p.play()
	}
}

// hold plays faster while Space is held.
func (a *app) hold(p *player, on bool) {
	if p.left || on == p.fast.Peek() || on && p.ended.Peek() {
		return
	}
	p.fast.Set(on)
	if !on {
		p.eng.SetRate(a.prefs.rate.Peek())
		return
	}
	p.eng.SetRate(fastRate)
	if !p.playing.Peek() {
		p.play()
	}
}

func (a *app) setRate(p *player, rate float64) {
	a.prefs.rate.Set(rate)
	p.eng.SetRate(rate)
}

func (a *app) applyVolume(p *player) {
	v := a.prefs.volume.Peek()
	if a.prefs.muted.Peek() {
		v = 0
	}
	p.eng.SetVolume(v)
}

// readSubtitles reads the subtitle tracks, and shows those of the language
// chosen in a video before; else the system chose.
func (a *app) readSubtitles(p *player) {
	names, shown := p.eng.Subtitles()
	if want := a.prefs.sub; want != nil && len(names) > 0 {
		if i := slices.Index(names, *want); i >= 0 || *want == "" {
			shown = i
			p.eng.ShowSubtitles(i)
		}
	}
	p.subs.Set(names)
	p.sub.Set(shown)
}

func (a *app) showSubtitles(p *player, i int) {
	name := ""
	if i >= 0 {
		name = p.subs.Peek()[i]
	}
	a.prefs.sub = &name
	p.sub.Set(i)
	p.eng.ShowSubtitles(i)
}

// closePlayer stops the video, and tells whether there was one.
func (a *app) closePlayer() bool {
	p := a.player.Peek()
	if p == nil {
		return false
	}
	a.leavePlayer(p)
	a.player.Set(nil)
	if w := a.playerWindow(); a.playerFull && w != nil {
		w.SetFullScreen(false)
	}
	a.playerFull = false
	return true
}

// leavePlayer stops a video, its place kept.
func (a *app) leavePlayer(p *player) {
	if p.left {
		return
	}
	p.left = true
	close(p.stop)
	st := p.eng.State()
	p.eng.Close()
	if p.ready && !st.Failed {
		a.keepPosition(p.id, st.Pos, st.Dur)
	}
}

// fullScreen has the player's window take the screen, or leave it.
func (a *app) fullScreen() {
	if w := a.playerWindow(); w != nil {
		a.playerFull = !w.IsFullScreen()
		w.SetFullScreen(a.playerFull)
	}
}

// escapePlayer leaves the full screen, else the video.
func (a *app) escapePlayer() {
	if w := a.playerWindow(); w != nil && w.IsFullScreen() {
		a.playerFull = false
		w.SetFullScreen(false)
		return
	}
	a.closePlayer()
}
