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

// The player: one video of the Mac at a time, over the app's window or in
// one of its own, as the settings say; both show the same view. It starts where the user stopped, and the video is checked once most of it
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
	// roughEvery is how often the video follows the time bar while it is
	// dragged, and settleAfter how long after its last move it goes to the
	// exact time.
	roughEvery  = 100 * time.Millisecond
	settleAfter = 200 * time.Millisecond
	// soundLinger is how long after a pause the Mac's sound output stays
	// on: once it sleeps, the sound breaks up as the video goes on.
	soundLinger = time.Minute
	// playerWidth is how wide the player's own window opens.
	playerWidth = 960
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
	// SeekNear goes to a frame around a time, sooner than Seek does.
	SeekNear(pos float64)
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
	eng                 videoEngine
	id, path, title     string
	space, item         string // the playlist it plays from, "" for none
	own                 bool   // in a window of its own
	start               float64
	ready, left, shaped bool
	checked             bool
	kept                time.Time
	pos, dur, at        *ui.Signal[float64] // at is the time bar's
	playing, ended      *ui.Signal[bool]
	fast                *ui.Signal[bool] // Space is held
	subs                *ui.Signal[[]string]
	sub                 *ui.Signal[int]
	seekTo              float64 // where a seek under way goes, -1 for none
	seekUntil           time.Time
	settle              bool // the time bar is dragged: seekTo is yet to be reached exactly
	roughAt, settleAt   time.Time
	watch               endWatch
	finished            *ui.Signal[bool] // played into its end, and not taken back since
	stop                chan struct{}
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
		a.uncoverPlayer(p)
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
	p := &player{own: a.settings.Peek().PlayerWindow, eng: eng, id: videoID, path: path, title: title, space: a.lib.Active, item: itemID,
		start: a.positions()[videoID],
		pos:   ui.NewSignal(0.0), dur: ui.NewSignal(0.0), at: ui.NewSignal(0.0),
		playing: ui.NewSignal(true), ended: ui.NewSignal(false), fast: ui.NewSignal(false),
		subs: ui.NewSignalFunc[[]string](nil, slices.Equal), sub: ui.NewSignal(-1),
		finished: ui.NewSignal(false),
		seekTo:   -1, stop: make(chan struct{})}
	eng.SetRate(a.prefs.rate.Peek())
	a.applyVolume(p)
	if old := a.player.Peek(); old != nil && old.own == p.own {
		a.leavePlayer(old) // its window goes on with the next
	} else {
		a.closePlayer()
	}
	a.uncoverPlayer(p)
	a.player.Set(p)
	a.frontPlayer()
	go p.run(a)
}

// uncoverPlayer closes what would lie over a video played in the app's
// window, as the preview of the playlist it was chosen in.
func (a *app) uncoverPlayer(p *player) {
	if !p.own {
		a.preview.Set("")
		a.help.Set(false)
	}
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

// showPlayer brings the player's window to the front, opening it with the
// app in the menu bar alone.
func (a *app) showPlayer() {
	p := a.player.Peek()
	if !p.own {
		a.showWindow()
		return
	}
	mygo.App.Focus()
	if w := a.playerWindow(); w != nil {
		if w.IsMinimized() {
			w.Restore()
		}
		w.SetTitle(p.title)
		w.Show()
		w.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:                p.title,
		Width:                playerWidth,
		Height:               playerWidth * 9 / 16,
		MinWidth:             640,
		MinHeight:            360,
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: trafficLights,
		BackgroundColor:      "#000000",
		Content:              ui.View(a.playerWindowView),
	})
	a.playerWin = w
	a.watchFront(w)
	w.OnClosed(func() {
		if a.playerWin == w {
			a.playerWin = nil
			a.closePlayer()
		}
	})
}

// playerIn is the video played in a window of its own, or over the app's.
func (a *app) playerIn(own bool) *player {
	if p := a.player.Get(); p != nil && p.own == own {
		return p
	}
	return nil
}

// playerWindow is the window the video plays in, while it is open.
func (a *app) playerWindow() *mygo.Window {
	w := a.win
	if p := a.player.Peek(); p != nil && p.own {
		w = a.playerWin
	}
	if w == nil || w.IsDestroyed() {
		return nil
	}
	return w
}

// shapePlayer gives a window of the player's own the video's shape, as wide
// as it opened, within the screen.
func (a *app) shapePlayer(p *player, width, height float64) {
	w := a.playerWindow()
	if !p.own || p.shaped || width <= 0 || height <= 0 || w == nil {
		return
	}
	p.shaped = true
	if !w.IsFullScreen() {
		area := mygo.Screen.DisplayMatching(w.Bounds()).WorkArea
		k := min(playerWidth/width, float64(area.Width)*0.9/width, float64(area.Height)*0.9/height)
		w.SetContentSize(int(math.Round(width*k)), int(math.Round(height*k)))
		w.Center()
	}
	keepShape(w, width, height)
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
	a.shapePlayer(p, st.Width, st.Height)
	if !p.ready {
		p.ready = true
		a.readSubtitles(p)
		if p.start > 0 {
			p.seek(p.start)
		}
		p.eng.Play()
		return
	}
	if p.settle {
		if now.Before(p.settleAt) {
			return
		}
		p.settle = false
		p.seekUntil = now.Add(2 * time.Second)
		p.eng.Seek(p.seekTo)
		return
	}
	if p.seekTo >= 0 && (math.Abs(st.Pos-p.seekTo) < 1 || now.After(p.seekUntil)) {
		p.seekTo = -1
	}
	if p.seekTo >= 0 {
		return // the engine still tells of where it was
	}
	p.watch.tick(st.Pos, now)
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
		a.wake()
	}
	if ended != p.ended.Peek() {
		// Anything that takes it back from its end keeps the file.
		p.finished.Set(ended && p.watch.played(st.Dur))
		p.ended.Set(ended)
	}
}

func (p *player) show(pos float64) {
	p.pos.Set(pos)
	p.at.Set(pos)
}

// seek goes to a time of the video.
func (p *player) seek(to float64) {
	if to, ok := p.aim(to); ok {
		p.settle = false
		p.eng.Seek(to)
		p.goOn()
	}
}

// drag follows the time bar: near where it goes while it moves, then there
// exactly, at a tick once it rests.
func (p *player) drag(to float64, now time.Time) {
	to, ok := p.aim(to)
	if !ok {
		return
	}
	p.settle, p.settleAt = true, now.Add(settleAfter)
	if now.Sub(p.roughAt) >= roughEvery {
		p.roughAt = now
		p.eng.SeekNear(to)
	}
	p.goOn()
}

// goOn plays again a video that a seek takes back from its end.
func (p *player) goOn() {
	if p.ended.Peek() {
		p.ended.Set(false)
		p.finished.Set(false)
		p.play()
	}
}

// aim shows a time of the video as the one it is at, before a seek there.
// It tells false when there is no going there.
func (p *player) aim(to float64) (float64, bool) {
	to = max(to, 0)
	if dur := p.dur.Peek(); dur > 0 {
		to = min(to, dur)
		if p.ended.Peek() && to >= dur-endRoom {
			return 0, false
		}
	}
	p.seekTo, p.seekUntil = to, time.Now().Add(2*time.Second)
	p.watch.jump()
	p.show(to)
	return to, true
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

// playAfter opens what comes after the video, which leaves the player when
// it opens in the browser.
func (a *app) playAfter(p *player, x nextUp) {
	if !a.playsHere(x) {
		a.closePlayer()
		a.openURL(x.URL)
		return
	}
	path, _ := a.peekLocal(x.Key)
	a.playLocal(x.Item.ID, x.Key, path)
	if now := a.player.Peek(); now != nil {
		now.space = p.space // the space shown may have changed since
	}
}

// closePlayer stops the video, and tells whether there was one.
func (a *app) closePlayer() bool {
	p := a.player.Peek()
	if p == nil {
		return false
	}
	w := a.playerWindow()
	a.leavePlayer(p)
	a.player.Set(nil)
	if p.own {
		if a.playerWin = nil; w != nil {
			w.Destroy()
		}
	} else if a.playerFull && w != nil {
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
	if p.finished.Peek() && !st.Failed && a.settings.Peek().TrashFinished && !a.quitting {
		a.trashPlayed(p)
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
