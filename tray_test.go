package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func trayLabels(items []*mygo.MenuItem) []string {
	var out []string
	for _, it := range items {
		if it.Type != mygo.MenuItemSeparator {
			out = append(out, it.Label)
		}
	}
	return out
}

// TestTrayItems lists the home page's next videos, read from the file as
// the menu opens, and opens them without a window.
func TestTrayItems(t *testing.T) {
	var opened []string
	old := openExternal
	openExternal = func(target string) { opened = append(opened, target) }
	t.Cleanup(func() { openExternal = old })
	t.Setenv("HOME", t.TempDir())

	path := filepath.Join(t.TempDir(), "library.json")
	a := newApp(path)
	rest := []string{"Ouvrir TubeShelf Dev", "Lancer à la connexion", "Quitter TubeShelf Dev"}
	if got, want := trayLabels(a.trayItems(false)), append([]string{"À suivre", "Rien à suivre pour l'instant"}, rest...); !slices.Equal(got, want) {
		t.Errorf("empty: %q, want %q", got, want)
	}

	// Another program, as the MCP server, writes the library.
	long := strings.Repeat("é", menuTitleMax+1)
	lib := defaultLibrary()
	sp := lib.Spaces[0]
	sp.Tracks = map[string]*Track{}
	for i, title := range []string{"A", "B", "C", "D", long} {
		id := "i" + itoa(i)
		sp.Items = append(sp.Items, &Item{ID: id, Kind: KindPlaylist, YTID: "PL" + id, Title: "Playlist " + itoa(i)})
		sp.Tracks[id] = &Track{Videos: []Video{{ID: id + "a", Title: "seen"}, {ID: id + "b", Title: title, Length: "9:52"}},
			Watched: []string{id + "a"}, Last: time.Unix(int64(i+1)*1000, 0)}
	}
	if err := lib.save(path); err != nil {
		t.Fatal(err)
	}
	items := a.trayItems(true)
	want := append([]string{"Lire la prochaine vidéo", "À suivre", strings.Repeat("é", menuTitleMax-1) + "…", "D", "C", "B"}, rest...)
	if got := trayLabels(items); !slices.Equal(got, want) {
		t.Fatalf("items: %q, want %q", got, want)
	}
	if got := items[4].Subtitle; got != "Playlist 3 · 1/2 · 9:52" {
		t.Errorf("subtitle %q", got)
	}
	if i := slices.IndexFunc(items, func(it *mygo.MenuItem) bool { return it.Type == mygo.MenuItemCheckbox }); !items[i].Checked {
		t.Error("starting at login is not checked")
	}

	a.local.Set(map[string]localVideo{"i2b": {ID: "i2b", Path: "/m/C.mp4"}})
	if got := a.trayItems(false)[5].Subtitle; got != "Playlist 2 · 1/2 · 9:52 · Sur le Mac" {
		t.Errorf("subtitle of a downloaded video %q", got)
	}

	click := func(items []*mygo.MenuItem, video, action string) {
		t.Helper()
		for _, it := range items {
			for _, sub := range it.Submenu {
				if it.Label == video && sub.Label == action {
					sub.Click(sub, nil)
					return
				}
			}
		}
		t.Fatalf("no %q on %q", action, video)
	}
	click(items, "D", "Lire")
	if !slices.Equal(opened, []string{"https://www.youtube.com/watch?v=i3b&list=PLi3"}) {
		t.Errorf("opened %v", opened)
	}

	// Checked, its place goes to the next one, and the file has it.
	click(items, "D", "Marquer comme vue")
	want = append([]string{"Lire la prochaine vidéo", "À suivre", strings.Repeat("é", menuTitleMax-1) + "…", "C", "B", "A"}, rest...)
	if got := trayLabels(a.trayItems(false)); !slices.Equal(got, want) {
		t.Errorf("after a check: %q, want %q", got, want)
	}
	if !loadLibrary(path).Spaces[0].checked("i3", "i3b") {
		t.Error("the check was not saved")
	}
	// The same menu, still open, does not take the check back.
	click(items, "D", "Marquer comme vue")
	if !a.sp().checked("i3", "i3b") {
		t.Error("a second click took the check back")
	}

	a.goTo(navHome)
	a.showItem("i1")
	if a.preview.Peek() != "i1" || a.nav.Peek() != navUnsorted {
		t.Errorf("playlist shown: %q in %q", a.preview.Peek(), a.nav.Peek())
	}
}

// TestMarkNextKeepsOthers checks a video without losing what the MCP
// server wrote since the menu was made.
func TestMarkNextKeepsOthers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "library.json")
	lib := defaultLibrary()
	sp := lib.Spaces[0]
	sp.Items = []*Item{{ID: "i1", Kind: KindPlaylist, YTID: "PL1", Title: "Un"}}
	sp.Tracks = map[string]*Track{"i1": {Videos: []Video{{ID: "v1", Title: "V1"}, {ID: "v2", Title: "V2"}}}}
	if err := lib.save(path); err != nil {
		t.Fatal(err)
	}
	a := newApp(path)
	a.freshen()
	next := a.sp().upNext(1)[0]

	other := loadLibrary(path)
	other.Spaces[0].Items[0].Title = "Renommée"
	if err := other.save(path); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Second)
	os.Chtimes(path, later, later)

	a.markNext(next)
	got := loadLibrary(path).Spaces[0]
	if got.Items[0].Title != "Renommée" || !got.checked("i1", "v1") || got.checked("i1", "v2") {
		t.Errorf("title %q, watched %v", got.Items[0].Title, got.Tracks["i1"].Watched)
	}
}
