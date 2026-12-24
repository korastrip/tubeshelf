package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func aheadSpace() *Space {
	return &Space{ID: "s", Items: []*Item{
		{ID: "a", Kind: KindPlaylist, YTID: "PLa", Added: time.Unix(1, 0)},
		{ID: "b", Kind: KindPlaylist, YTID: "PLb", Added: time.Unix(2, 0)},
		{ID: "c", Kind: KindCourse, YTID: "ml", Added: time.Unix(3, 0)},
		{ID: "d", Kind: KindPlaylist, YTID: "PLd", Added: time.Unix(4, 0), Done: true},
	}, Tracks: map[string]*Track{
		"a": {Videos: []Video{{ID: "a1"}, {ID: "a2"}, {ID: "a3"}, {ID: "a4"}}, Watched: []string{"a1"}, Last: time.Unix(100, 0)},
		"b": {Videos: []Video{{ID: "b1"}, {ID: "a3"}, {ID: "b2"}}},
		"c": {Modules: []Module{{Name: "M", Items: []Lesson{{ID: "l1"}}}}},
		"d": {Videos: []Video{{ID: "d1"}}},
	}}
}

// TestNextAhead picks what comes next, without Coursera, what is done or
// watched, what is on the Mac, or what was tried.
func TestNextAhead(t *testing.T) {
	sp := aheadSpace()
	ids := func(n int) (out []string) {
		for _, v := range sp.comingVideos(n) {
			out = append(out, v.ID)
		}
		return
	}
	if got := ids(1); !slices.Equal(got, []string{"a2"}) {
		t.Errorf("1: %q", got)
	}
	if got := ids(5); !slices.Equal(got, []string{"a2", "b1", "a3", "a4", "b2"}) {
		t.Errorf("5: %q", got)
	}
	pick := func(n int, local, tried string) string {
		l, tr := map[string]localVideo{}, map[string]bool{}
		for _, id := range strings.Fields(local) {
			l[id] = localVideo{ID: id}
		}
		for _, id := range strings.Fields(tried) {
			tr[id] = true
		}
		v, _ := sp.nextAhead(n, l, tr)
		return v.ID
	}
	for _, c := range []struct {
		n                  int
		local, tried, want string
	}{
		{3, "", "", "a2"},
		{3, "a2", "", "b1"},
		{3, "a2", "b1", "a3"},
		{3, "a2 a3", "b1", ""}, // a failure does not go on to the fourth
		{2, "a2 b1", "", ""},
	} {
		if got := pick(c.n, c.local, c.tried); got != c.want {
			t.Errorf("%d, local %q, tried %q: %q, want %q", c.n, c.local, c.tried, got, c.want)
		}
	}
}

// TestDownloadAhead runs a ytpl of the test's own: one download at a time,
// each video once, and none again after a failure.
func TestDownloadAhead(t *testing.T) {
	a, _ := newTestApp(t)
	home, _ := os.UserHomeDir()
	bin := filepath.Join(home, ".local", "bin")
	os.MkdirAll(bin, 0o755)
	runs := filepath.Join(home, "runs")
	os.WriteFile(filepath.Join(bin, "ytpl"), []byte("#!/bin/sh\necho \"$2\" >> '"+runs+"'\necho '✗ pas de réseau'\nexit 1\n"), 0o755)
	tt := ui.NewTester(a.view, 1280, 820)
	sp := aheadSpace()
	a.sp().Items, a.sp().Tracks = sp.Items, sp.Tracks

	settle := func() {
		t.Helper()
		for range 200 {
			a.downloadAhead()
			if a.downloading.PeekLen() > 1 {
				t.Fatal("two downloads at once")
			}
			time.Sleep(5 * time.Millisecond)
			tt.Advance(0)
		}
	}
	started := func() string { data, _ := os.ReadFile(runs); return strings.Join(strings.Fields(string(data)), " ") }

	a.downloadAhead()
	if a.downloading.PeekLen() > 0 {
		t.Fatal("it downloads while it is off")
	}
	a.changeSettings(func(st *settings) { st.Ahead, st.AheadCount = true, 2 })
	settle()
	if got := started(); got != "a2 b1" || len(a.aheadFails.Peek()) != 2 || a.aheadFails.Peek()[0].Why != "pas de réseau" {
		t.Errorf("runs %q, failures %+v", got, a.aheadFails.Peek())
	}
	a.retryAhead()
	settle()
	if got := started(); got != "a2 b1 a2 b1" {
		t.Errorf("after Réessayer: %q", got)
	}
}

func TestDownloadsDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := shortPath(downloadsDir()); got != "~/Movies" {
		t.Errorf("by default: %q", got)
	}
	os.MkdirAll(filepath.Dir(ytplIndexPath()), 0o755)
	for out, want := range map[string]string{"~/Films": "~/Films", "/Volumes/X": "/Volumes/X"} {
		os.WriteFile(filepath.Join(filepath.Dir(ytplIndexPath()), "config.json"), []byte(`{"out":"`+out+`"}`), 0o644)
		if got := shortPath(downloadsDir()); got != want {
			t.Errorf("%s: %q", out, got)
		}
	}
}
