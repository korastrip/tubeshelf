package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fakeEngine is a video of the test's: it is where the test says.
type fakeEngine struct {
	st     videoState
	rate   float64
	volume float64
	subs   []string
	sub    int
	closed bool
	exact  int // seeks to a time exactly
	near   int // and around one
}

func (e *fakeEngine) Stage() ui.PlatformView     { return nil }
func (e *fakeEngine) State() videoState          { return e.st }
func (e *fakeEngine) Play()                      { e.st.Playing = true }
func (e *fakeEngine) Pause()                     { e.st.Playing = false }
func (e *fakeEngine) Seek(pos float64)           { e.st.Pos, e.exact = pos, e.exact+1 }
func (e *fakeEngine) SeekNear(pos float64)       { e.st.Pos, e.near = max(pos-3, 0), e.near+1 }
func (e *fakeEngine) SetRate(r float64)          { e.rate = r }
func (e *fakeEngine) SetVolume(v float64)        { e.volume = v }
func (e *fakeEngine) Subtitles() ([]string, int) { return e.subs, e.sub }
func (e *fakeEngine) ShowSubtitles(i int)        { e.sub = i }
func (e *fakeEngine) CanFloat() bool             { return true }
func (e *fakeEngine) Float()                     {}
func (e *fakeEngine) Close()                     { e.closed = true }

// theater is an app with two playlists, and videos of the first on the
// Mac, in a home of the test's.
type theater struct {
	*testing.T
	a      *app
	e      *fakeEngine // the last video's
	now    time.Time
	opened []string
	errs   []string
}

func newTheater(t *testing.T) *theater {
	th := &theater{T: t, now: time.Unix(1000, 0)}
	o1, o2, o3 := openEngine, openExternal, showError
	t.Cleanup(func() { openEngine, openExternal, showError = o1, o2, o3 })
	openEngine = func(string) (videoEngine, error) {
		th.e = &fakeEngine{st: videoState{Ready: true, Dur: 100}, subs: []string{"Français", "Anglais"}, sub: 1}
		return th.e, nil
	}
	openExternal = func(target string) { th.opened = append(th.opened, target) }
	showError = func(text string) { th.errs = append(th.errs, text) }
	a, _ := newTestApp(t)
	th.a = a
	a.frontPlayer = func() {}
	a.sp().Tracks = map[string]*Track{
		"i1": {Videos: []Video{{ID: "v1", Title: "Un"}, {ID: "v2", Title: "Deux"}, {ID: "v3", Title: "Trois"}}, Last: time.Unix(9, 0)},
		"i2": {Videos: []Video{{ID: "w1", Title: "Ailleurs"}}},
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "Movies", "Lo-fi")
	os.MkdirAll(dir, 0o755)
	os.MkdirAll(filepath.Join(home, ".Trash"), 0o755)
	os.MkdirAll(filepath.Dir(ytplIndexPath()), 0o755)
	idx := map[string]any{}
	for _, id := range []string{"v1", "v2"} {
		p := filepath.Join(dir, id+".mp4")
		os.WriteFile(p, []byte(id), 0o644)
		idx[id] = map[string]any{"path": p, "title": id, "playlist": "PLoneoneoneoneone"}
	}
	os.WriteFile(filepath.Join(dir, "autre.mp4"), nil, 0o644)
	data, _ := json.Marshal(idx)
	os.WriteFile(ytplIndexPath(), data, 0o644)
	a.refreshLocal(true)
	return th
}

func (th *theater) path(id string) string { return th.a.local.Peek()[id].Path }

func (th *theater) play(id string) *player {
	th.a.playLocal("i1", id, th.path(id))
	th.tick(0)
	return th.a.player.Peek()
}

// tick has the video play for some seconds, up to its end.
func (th *theater) tick(seconds float64) {
	const step = 0.25
	for left := seconds; ; left -= step {
		th.now = th.now.Add(playerTick)
		if d := min(step, left); d > 0 && th.e.st.Playing {
			th.e.st.Pos += d
			if th.e.st.Pos >= th.e.st.Dur {
				th.e.st.Pos, th.e.st.Playing = th.e.st.Dur, false
			}
		}
		th.a.tickPlayer(th.a.player.Peek(), th.e.State(), th.now)
		if left <= step {
			return
		}
	}
}

func (th *theater) on(id string) bool {
	home, _ := os.UserHomeDir()
	_, err := os.Stat(filepath.Join(home, "Movies", "Lo-fi", id+".mp4"))
	return err == nil
}

func (th *theater) trashed() []string {
	home, _ := os.UserHomeDir()
	files, _ := os.ReadDir(filepath.Join(home, ".Trash"))
	var out []string
	for _, f := range files {
		out = append(out, f.Name())
	}
	return out
}

func TestEndWatch(t *testing.T) {
	at := time.Unix(0, 0)
	for _, c := range []struct {
		name string
		pos  []float64 // each 250 ms, a negative one after a jump to it
		dur  float64
		want bool
	}{
		{"played", []float64{96, 96.5, 97, 97.5, 98, 98.5, 99, 99.5, 100}, 100, true},
		{"taken to the end", []float64{50, 50.25, -100, 100}, 100, false},
		{"taken near the end", []float64{50, 50.25, -99, 99.5, 100}, 100, false},
		{"taken there by another", []float64{50, 50.25, 99, 99.5, 100}, 100, false},
		{"taken back, then played", []float64{100, -96, 96.5, 97, 97.5, 98, 98.5, 99, 99.5, 100}, 100, true},
		{"a short one", []float64{0, 0.5, 1, 1.5, 2}, 2, true},
	} {
		var w endWatch
		for _, p := range c.pos {
			if p < 0 {
				w.jump()
				p = -p
			}
			at = at.Add(playerTick)
			w.tick(p, at)
		}
		if got := w.played(c.dur); got != c.want {
			t.Errorf("%s: %t", c.name, got)
		}
	}
}

func TestNextAfter(t *testing.T) {
	sp := &Space{Items: []*Item{
		{ID: "a", Kind: KindPlaylist, YTID: "PLa"}, {ID: "b", Kind: KindPlaylist, YTID: "PLb", Added: time.Unix(1, 0)},
		{ID: "c", Kind: KindPlaylist, YTID: "PLc", Added: time.Unix(2, 0), Done: true}, {ID: "d", Kind: KindPlaylist, YTID: "PLd"},
	}, Tracks: map[string]*Track{
		"a": {Videos: []Video{{ID: "a1"}, {ID: "a2"}, {ID: "a3"}, {ID: "a4"}}, Watched: []string{"a2", "a3"}},
		"b": {Videos: []Video{{ID: "a4"}, {ID: "b1"}}},
		"c": {Videos: []Video{{ID: "c1"}}},
		"d": {Videos: []Video{{ID: "d1"}}},
	}}
	check := func(item, video, want string) {
		t.Helper()
		next, ok := sp.nextAfter(item, video)
		if got := next.Item.ID + "/" + next.Key; ok != (want != "") || ok && got != want {
			t.Errorf("after %s in %q: %q, want %q", video, item, got, want)
		}
	}
	check("a", "a2", "a/a4") // the next one left, not the first
	check("a", "a4", "a/a1") // the last: back to the one skipped
	sp.Tracks["a"].Watched = []string{"a1", "a2", "a3", "a4"}
	check("a", "a4", "d/d1") // not the same video in another playlist
	check("a", "a3", "b/a4")
	check("", "zz", "b/a4") // in no playlist
	check("gone", "zz", "b/a4")
	sp.Tracks["b"].Watched, sp.Tracks["d"].Watched = []string{"a4", "b1"}, []string{"d1"}
	check("a", "a4", "")
}

// TestTrashFinished goes through what keeps a finished video, and what
// sends it to the Trash, once the player leaves it.
func TestTrashFinished(t *testing.T) {
	for _, c := range []struct {
		name string
		off  bool
		do   func(th *theater, p *player)
		want bool
	}{
		{"played, closed", false, func(th *theater, p *player) { th.tick(200) }, true},
		{"off", true, func(th *theater, p *player) { th.tick(200) }, false},
		{"left near the end", false, func(th *theater, p *player) { th.tick(98) }, false},
		{"taken to the end", false, func(th *theater, p *player) { th.tick(5); p.seek(100); th.e.st.Playing = false; th.tick(1) }, false},
		{"skipped into the end", false, func(th *theater, p *player) { th.tick(95); p.skip(skipBy); th.e.st.Playing = false; th.tick(1) }, false},
		{"taken near it, then played", false, func(th *theater, p *player) { p.seek(90); th.tick(20) }, true},
		{"replayed", false, func(th *theater, p *player) { th.tick(200); p.replay(); th.tick(10) }, false},
		{"replayed to its end", false, func(th *theater, p *player) { th.tick(200); p.replay(); th.tick(200) }, true},
		{"taken back", false, func(th *theater, p *player) { th.tick(200); p.skip(-skipBy); th.tick(1) }, false},
		{"skipped at its end", false, func(th *theater, p *player) { th.tick(200); p.skip(skipBy); th.tick(1) }, true},
		{"turned off meanwhile", false, func(th *theater, p *player) {
			th.tick(200)
			th.a.changeSettings(func(st *settings) { st.TrashFinished = false })
		}, false},
		{"quitting", false, func(th *theater, p *player) { th.tick(200); th.a.quitting = true }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			th := newTheater(t)
			th.a.changeSettings(func(st *settings) { st.TrashFinished = !c.off })
			p := th.play("v1")
			c.do(th, p)
			if !th.on("v1") {
				t.Fatal("gone before the player left it")
			}
			th.a.closePlayer()
			if !th.e.closed || th.a.player.Peek() != nil {
				t.Error("the player still plays")
			}
			if got := !th.on("v1"); got != c.want {
				t.Fatalf("trashed %t", got)
			}
			var want []string
			if c.want {
				want = []string{"v1.mp4"}
			}
			_, indexed := localVideos()["v1"]
			if !slices.Equal(th.trashed(), want) || indexed == c.want {
				t.Errorf("trash %q, indexed %t", th.trashed(), indexed)
			}
			if !th.on("v2") || !th.on("autre") {
				t.Error("another file went")
			}
			if c.want && !th.a.aheadTried["v1"] {
				t.Error("downloading ahead may bring it back")
			}
		})
	}
}

// TestPlayNext goes from a finished video to the next, which sends the
// first to the Trash, then to one that is not on the Mac.
func TestPlayNext(t *testing.T) {
	th := newTheater(t)
	a := th.a
	a.changeSettings(func(st *settings) { st.TrashFinished = true })
	p := th.play("v1")
	th.tick(89)
	if a.sp().checked("i1", "v1") {
		t.Error("checked too early")
	}
	th.tick(20)
	if !a.sp().checked("i1", "v1") || !p.ended.Peek() {
		t.Fatal("not checked at its end")
	}
	next, _ := a.sp().nextAfter(p.item, p.id)
	a.playAfter(p, next)
	th.tick(0)
	if q := a.player.Peek(); q == nil || q.id != "v2" || q.item != "i1" || q.ended.Peek() || q.finished.Peek() {
		t.Fatalf("playing %+v", q)
	}
	if th.on("v1") || !th.on("v2") {
		t.Error("the first stays, or the second went")
	}
	th.tick(200)
	next, _ = a.sp().nextAfter("i1", "v2")
	a.playAfter(a.player.Peek(), next)
	if a.player.Peek() != nil || !slices.Equal(th.opened, []string{"https://www.youtube.com/watch?v=v3&list=PLoneoneoneoneone"}) {
		t.Errorf("opened %q", th.opened)
	}
	// The folder stays, with what else it has.
	if th.on("v2") || !th.on("autre") || len(th.errs) > 0 {
		t.Errorf("after both: trash %q, errors %q", th.trashed(), th.errs)
	}
}

// TestTrashFinishedRefuses touches nothing ytpl does not have at the path
// that was played, and says why.
func TestTrashFinishedRefuses(t *testing.T) {
	th := newTheater(t)
	v1, v2 := th.path("v1"), th.path("v2")
	autre := filepath.Join(filepath.Dir(v1), "autre.mp4")
	for _, c := range []struct{ id, path string }{{"v1", autre}, {"v1", v2}, {"unknown", autre}, {"v1", filepath.Dir(v1)}} {
		if done, err := trashFinished(c.id, c.path); err == nil || len(done) > 0 {
			t.Errorf("%s at %s: %v, %v", c.id, c.path, done, err)
		}
	}
	if done, err := trashFinished("v1", v1+".gone"); err != nil || len(done) > 0 {
		t.Errorf("deleted meanwhile: %v, %v", done, err)
	}
	if !th.on("v1") || !th.on("v2") || !th.on("autre") || len(th.trashed()) > 0 {
		t.Fatal("something went")
	}

	// A folder left empty stays; a Trash that is not there is an error,
	// which shows without a window, and the file stays.
	os.Remove(autre)
	os.Remove(v2)
	if _, err := trashFinished("v1", v1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(v1)); err != nil {
		t.Error("the folder went")
	}

	th = newTheater(t)
	home, _ := os.UserHomeDir()
	os.Remove(filepath.Join(home, ".Trash"))
	th.a.changeSettings(func(st *settings) { st.TrashFinished = true })
	th.play("v1")
	th.tick(200)
	th.a.closePlayer()
	if !th.on("v1") || len(th.errs) != 1 || !strings.Contains(th.errs[0], "Impossible de supprimer") {
		t.Errorf("errors %q", th.errs)
	}
	if _, ok := localVideos()["v1"]; !ok {
		t.Error("it left the index")
	}
}

// TestPlayerView plays a video over the app's window: the keys, the
// buttons and what shows at the end.
func TestPlayerView(t *testing.T) {
	th := newTheater(t)
	a := th.a
	a.goTo(navHome)
	tt := ui.NewTester(a.view, 1280, 820)
	p := th.play("v1")
	tt.Advance(time.Second)
	if tt.HasText("À suivre") || !tt.HasText("v1") || !tt.HasText("1:40") {
		t.Fatalf("the player does not fill the window: %q", tt.Texts())
	}
	shot(t, tt, "player-light")

	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyLeft)
	if th.e.st.Pos != 10 {
		t.Errorf("after the arrows: %v", th.e.st.Pos)
	}
	press := func(d time.Duration) {
		tt.KeyPress(0, ui.KeySpace)
		tt.Advance(d)
	}
	press(100 * time.Millisecond)
	tt.KeyRelease(0, ui.KeySpace)
	if th.e.st.Playing || th.e.rate != 1 {
		t.Errorf("Space: %+v at %v", th.e.st, th.e.rate)
	}
	press(100 * time.Millisecond)
	tt.KeyRelease(0, ui.KeySpace)
	a.setRate(p, 1.25)
	press(time.Second)
	if th.e.rate != fastRate || !th.e.st.Playing || !tt.HasText("×2") {
		t.Errorf("Space held: %v, %q", th.e.rate, tt.Texts())
	}
	tt.KeyRelease(0, ui.KeySpace)
	tt.Advance(0)
	if th.e.rate != 1.25 || !th.e.st.Playing || !tt.HasText("×1,25") {
		t.Errorf("Space let go: %v, playing %t", th.e.rate, th.e.st.Playing)
	}
	for _, b := range []struct{ label, want string }{{"Avancer de 10 s", "20"}, {"Reculer de 10 s", "10"}} {
		if err := tt.Click(b.label); err != nil {
			t.Fatal(err)
		}
		if got := itoa(int(th.e.st.Pos)); got != b.want {
			t.Errorf("%s: at %s", b.label, got)
		}
	}
	// A click on a button leaves the keys to the player.
	tt.Key(0, ui.KeyRight)
	if th.e.st.Pos != 20 {
		t.Errorf("an arrow after a click: %v", th.e.st.Pos)
	}
	// A press on the time bar goes there.
	if err := tt.Click("Position"); err != nil || th.e.st.Pos < 45 || th.e.st.Pos > 55 {
		t.Errorf("the middle of the time bar: %v, %v", th.e.st.Pos, err)
	}
	tt.Key(0, ui.KeyLeft)
	if th.e.st.Pos > 45 {
		t.Errorf("← on the time bar: %v", th.e.st.Pos)
	}
	if err := tt.Click("Couper le son"); err != nil || th.e.volume != 0 {
		t.Errorf("muted: %v, %v", th.e.volume, err)
	}
	a.showSubtitles(p, 0)

	// The app's own keys rest.
	a.selected.Set("i1")
	tt.Key(ui.Cmd, ui.KeyE)
	if a.sp().item("i1").Done {
		t.Error("⌘E marked a playlist under the player")
	}

	th.tick(200)
	tt.Advance(time.Second)
	if !tt.HasText("Vidéo suivante") || !tt.HasText("Deux") || !tt.HasText("Sur le Mac") || tt.HasText("Corbeille") {
		t.Errorf("the end: %q", tt.Texts())
	}
	a.changeSettings(func(st *settings) { st.TrashFinished = true })
	tt.Advance(time.Second)
	if !tt.HasText("ira dans la Corbeille") {
		t.Errorf("the end does not tell of the Trash: %q", tt.Texts())
	}
	a.changeSettings(func(st *settings) { st.TrashFinished = false })
	if err := tt.Click("Rejouer"); err != nil || th.e.st.Pos != 0 || !th.e.st.Playing || p.ended.Peek() {
		t.Errorf("replayed: %+v, %v", th.e.st, err)
	}
	th.tick(200)
	tt.Advance(time.Second)
	if err := tt.Click("Lire la suivante : Deux"); err != nil {
		t.Fatal(err)
	}
	th.tick(0)
	if q := a.player.Peek(); q.id != "v2" || th.e.rate != 1.25 || th.e.volume != 0 || th.e.sub != 0 {
		t.Errorf("the next: %s, at %v, volume %v, subtitles %d", q.id, th.e.rate, th.e.volume, th.e.sub)
	}
	th.tick(200)
	tt.Advance(time.Second)
	if !tt.HasText("Pas sur le Mac : s'ouvre dans le navigateur") || !tt.HasText("Ouvrir dans le navigateur") {
		t.Errorf("a next one not on the Mac: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if a.player.Peek() != nil || !tt.HasText("À suivre") || !th.on("v1") || !th.on("v2") {
		t.Errorf("after Escape: %q", tt.Texts())
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("signals read outside bindings: %v", tt.Untracked())
	}
}

// TestPlayerKeysLeaveText types in the search field while a video plays in
// a window of its own.
func TestPlayerKeysLeaveText(t *testing.T) {
	th := newTheater(t)
	a := th.a
	a.changeSettings(func(st *settings) { st.PlayerWindow = true })
	tt := ui.NewTester(a.view, 1280, 820)
	win := ui.NewTester(a.playerWindowView, 960, 540)
	p := th.play("v1")
	tt.Advance(0)
	win.Advance(time.Second)
	if !p.own || !tt.HasText("Toutes les playlists") || !win.HasText("v1") {
		t.Fatalf("in the app's window: %q, in its own: %q", tt.Texts(), win.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Advance(0)
	tt.Type("a b")
	if a.query.Peek() != "a b" || !th.e.st.Playing || th.e.st.Pos != 0 {
		t.Errorf("typed %q, %+v", a.query.Peek(), th.e.st)
	}
	win.Key(0, ui.KeyRight)
	if th.e.st.Pos != 10 {
		t.Errorf("→ in its own window: %v", th.e.st.Pos)
	}
}

// TestPlayerFails opens what the player cannot play in the Mac's.
func TestPlayerFails(t *testing.T) {
	th := newTheater(t)
	path := th.path("v1")
	th.a.changeSettings(func(st *settings) { st.TrashFinished = true })
	th.a.playLocal("i1", "v1", path)
	th.e.st = videoState{Failed: true}
	th.tick(0)
	openEngine = func(string) (videoEngine, error) { return nil, errors.New("non") }
	th.a.playLocal("i1", "v1", path)
	if th.a.player.Peek() != nil || !slices.Equal(th.opened, []string{path, path}) || !th.on("v1") {
		t.Errorf("opened %q", th.opened)
	}
}

func TestDragSettles(t *testing.T) {
	th := newTheater(t)
	p := th.play("v1")
	th.tick(2)
	th.e.exact = 0
	for i := range 20 { // 400 ms of moves
		th.now = th.now.Add(20 * time.Millisecond)
		p.drag(30+float64(i), th.now)
	}
	if th.e.exact != 0 || th.e.near < 2 || th.e.near > 5 {
		t.Fatalf("while dragged: %d exact, %d near", th.e.exact, th.e.near)
	}
	if p.pos.Peek() != 49 {
		t.Fatalf("shows %v", p.pos.Peek())
	}
	th.tick(0)
	th.tick(0)
	if th.e.exact != 1 || th.e.st.Pos != 49 || p.pos.Peek() != 49 || p.settle {
		t.Fatalf("at rest: %d exact, at %v, shows %v", th.e.exact, th.e.st.Pos, p.pos.Peek())
	}
}

func TestSeekEndsDrag(t *testing.T) {
	th := newTheater(t)
	p := th.play("v1")
	th.tick(1)
	p.drag(50, th.now)
	p.skip(10)
	th.e.exact = 0
	th.tick(1)
	if th.e.exact != 0 || p.pos.Peek() < 60 {
		t.Fatalf("%d exact, shows %v", th.e.exact, p.pos.Peek())
	}
}

func TestDragFromEnd(t *testing.T) {
	th := newTheater(t)
	p := th.play("v1")
	th.tick(101)
	if !p.ended.Peek() {
		t.Fatal("not ended")
	}
	p.drag(40, th.now)
	if p.ended.Peek() || p.finished.Peek() || !th.e.st.Playing {
		t.Fatal("dragging back from the end does not play")
	}
}

func TestSoundLingers(t *testing.T) {
	var l lingering
	at := time.Unix(1000, 0)
	if l.on(false, at) {
		t.Fatal("on before anything played")
	}
	if !l.on(true, at) || !l.on(false, at.Add(soundLinger-time.Second)) {
		t.Fatal("off too soon")
	}
	if l.on(false, at.Add(soundLinger)) {
		t.Fatal("stays on")
	}
	if !l.on(true, at.Add(2*soundLinger)) {
		t.Fatal("off while it plays")
	}
}

func TestSilence(t *testing.T) {
	w := silence()
	if len(w) != 44+48000*4 || string(w[:4]) != "RIFF" || string(w[36:40]) != "data" {
		t.Fatalf("%d bytes, %q", len(w), w[:44])
	}
}

// TestPlayFromPreview plays a video chosen in a playlist's preview, which
// goes away, and the keys are the player's.
func TestPlayFromPreview(t *testing.T) {
	th := newTheater(t)
	th.a.sp().Tracks["i1"].Originals = true // nothing to fetch
	tt := ui.NewTester(th.a.view, 1280, 820)
	defer tt.Close()
	open := func() {
		th.a.preview.Set("i1")
		for range 40 {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	// The title is beside its checkbox, of the same name.
	choose := func() {
		t.Helper()
		box, ok := tt.AccessByRole(ui.RoleCheckBox, "Un")
		if !ok {
			t.Fatal("no video to choose")
		}
		tt.ClickAt(ui.Point{X: box.Bounds.X + box.Bounds.W + 18, Y: box.Bounds.Y + box.Bounds.H/2})
	}
	open()
	if !tt.HasText("Un") {
		t.Fatalf("no preview: %q", tt.Texts())
	}
	choose()
	for range 40 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	p := th.a.player.Peek()
	if p == nil || p.id != "v1" {
		t.Fatal("the video does not play")
	}
	if th.a.preview.Peek() != "" || tt.HasText("Deux") {
		t.Error("the preview stays over the video")
	}
	th.tick(1)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	if p.pos.Peek() < skipBy {
		t.Errorf("the arrows are not the player's: at %v", p.pos.Peek())
	}
	// In a window of its own, it covers nothing.
	th.a.closePlayer()
	th.a.changeSettings(func(st *settings) { st.PlayerWindow = true })
	open()
	choose()
	if th.a.preview.Peek() != "i1" {
		t.Error("the preview closed for a video in another window")
	}
}
