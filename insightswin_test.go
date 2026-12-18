package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// withHistory gives the test app's playlists videos checked over the last
// days, at various hours.
func withHistory(a *app) {
	sp := a.sp()
	now := time.Now()
	sp.Items[0].Tags, sp.Items[1].Tags = "musique", "code,go"
	sp.Tracks = map[string]*Track{}
	for i, it := range sp.Items {
		t := &Track{At: map[string]time.Time{}}
		for j := range 12 {
			id := it.ID + "-v" + itoa(j)
			t.Videos = append(t.Videos, Video{ID: id, Title: "Vidéo " + itoa(j), Length: itoa(4+j*3) + ":30"})
			if j < 9-i*3 {
				t.Watched = append(t.Watched, id)
				t.At[id] = now.Add(-time.Duration(j*20+i*7) * time.Hour)
			}
		}
		sp.Tracks[it.ID] = t
	}
}

// shot saves what the tester shows when TUBESHELF_SHOTS names a folder.
func shot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("TUBESHELF_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

func TestStatsView(t *testing.T) {
	a, _ := newTestApp(t)
	withHistory(a)
	tt := ui.NewTester(a.statsView, 980, 900)
	tt.Advance(time.Second)
	shot(t, tt, "stats")
	if !tt.HasText("Temps regardé") || !tt.HasText("Chill Channel") || !tt.HasText("#musique") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("Tout"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.period.Peek() != periodAll || !tt.HasText("Activité") {
		t.Fatalf("period %q, texts %q", a.period.Peek(), tt.Texts())
	}
	// A check made in the main window shows at once.
	a.change(false, func(sp *Space) { sp.setWatched("i2", []string{"i2-v11"}, true, time.Now()) })
	tt.Advance(time.Second)
	if !tt.HasText("16 vidéos cochées") {
		t.Errorf("after a check: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %q", e)
	}
}

func TestWrappedView(t *testing.T) {
	a, _ := newTestApp(t)
	withHistory(a)
	tt := ui.NewTester(a.wrappedView, 440, 780)
	tt.Advance(time.Second)
	shot(t, tt, "wrapped-0")
	if !tt.HasText("Wrapped") {
		t.Fatalf("texts %q", tt.Texts())
	}
	n := 0
	for ; n < 20 && !tt.HasText("À l'année prochaine !"); n++ {
		tt.Key(0, ui.KeyRight)
		tt.Advance(time.Second)
		shot(t, tt, "wrapped-"+itoa(n+1))
	}
	if n == 20 {
		t.Fatal("the arrows never reach the last slide")
	}
	// Revoir starts it over.
	if err := tt.Click("Revoir"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("Ton année en vidéos.\nClique ou appuie sur → pour continuer.") {
		t.Errorf("after Revoir: %q", tt.Texts())
	}
	// A click on the right goes on.
	tt.ClickAt(ui.Point{X: 380, Y: 400})
	tt.Advance(time.Second)
	if !tt.HasText("minutes") {
		t.Errorf("after a click: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
}

func TestHomeButtons(t *testing.T) {
	a, _ := newTestApp(t)
	a.nav.Set(navHome)
	tt := ui.NewTester(a.view, 1320, 860)
	tt.Advance(time.Second)
	shot(t, tt, "home")
	if !tt.HasText("Statistiques") || !tt.HasText("Wrapped "+itoa(time.Now().Year())) {
		t.Fatalf("texts %q", tt.Texts())
	}
	a.nav.Set(navAll)
	tt.Advance(time.Second)
	if tt.HasText("Statistiques") {
		t.Errorf("the buttons stay on the home page only")
	}
}
