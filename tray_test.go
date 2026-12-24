package main

import (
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
	want := append([]string{"À suivre", strings.Repeat("é", menuTitleMax-1) + "…", "D", "C", "B"}, rest...)
	if got := trayLabels(items); !slices.Equal(got, want) {
		t.Fatalf("items: %q, want %q", got, want)
	}
	if got := items[2].Subtitle; got != "Playlist 3 · 1/2 · 9:52" {
		t.Errorf("subtitle %q", got)
	}
	if i := slices.IndexFunc(items, func(it *mygo.MenuItem) bool { return it.Type == mygo.MenuItemCheckbox }); !items[i].Checked {
		t.Error("starting at login is not checked")
	}

	a.local.Set(map[string]localVideo{"i2b": {ID: "i2b", Path: "/m/C.mp4"}})
	if got := a.trayItems(false)[3].Subtitle; got != "Playlist 2 · 1/2 · 9:52 · Sur le Mac" {
		t.Errorf("subtitle of a downloaded video %q", got)
	}

	items[2].Click(items[2], nil)
	if !slices.Equal(opened, []string{"https://www.youtube.com/watch?v=i3b&list=PLi3"}) {
		t.Errorf("opened %v", opened)
	}
}
