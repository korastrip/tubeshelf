package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestDownloadButton shows, by each video of a playlist, a button that plays
// it from the Mac when ytpl downloaded it, and downloads it otherwise.
func TestDownloadButton(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 820)
	a.sp().Tracks = map[string]*Track{"i1": {Videos: []Video{
		{ID: "fNk_zzaMoSs", Title: "Les vecteurs & co", Length: "9:52"},
		{ID: "k7RM-ot2NWY", Title: "Deux", Length: "3:00"},
	}}}
	a.local.Set(map[string]localVideo{"fNk_zzaMoSs": {ID: "fNk_zzaMoSs", Path: "/Users/x/Movies/Lo-fi/1 - Les vecteurs & co.mp4"}})
	a.preview.Set("i1")
	tt.Advance(0)
	if _, ok := tt.Find("Lire depuis le Mac"); !ok {
		t.Errorf("no play button for the downloaded video: %q", tt.Texts())
	}
	if _, ok := tt.Find("Télécharger"); !ok {
		t.Errorf("no download button for the other: %q", tt.Texts())
	}

	a.downloading.Add("k7RM-ot2NWY")
	tt.Advance(0)
	if _, ok := tt.Find("Téléchargement…"); !ok {
		t.Errorf("no progress while downloading: %q", tt.Texts())
	}
	a.downloading.Delete("k7RM-ot2NWY")
	a.local.Set(map[string]localVideo{})
	tt.Advance(0)
	if _, ok := tt.Find("Lire depuis le Mac"); ok {
		t.Error("the file is gone, the button still plays it")
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("signals read outside bindings: %v", tt.Untracked())
	}
}

func TestDownloadOnlyYouTube(t *testing.T) {
	if _, err := ytplCommand(Item{Kind: KindCourse, YTID: "machine-learning"}, nil); err == nil {
		t.Error("a Coursera course would be downloaded")
	}
}

// TestMCPDownload starts nothing for a video already on the Mac, and
// refuses Coursera.
func TestMCPDownload(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	video := filepath.Join(home, "Movies", "Lo-fi", "1 - Les vecteurs.mp4")
	os.MkdirAll(filepath.Dir(video), 0o755)
	os.WriteFile(video, []byte("x"), 0o644)
	os.MkdirAll(filepath.Dir(ytplIndexPath()), 0o755)
	idx, _ := json.Marshal(map[string]any{"fNk_zzaMoSs": map[string]string{"path": video}})
	os.WriteFile(ytplIndexPath(), idx, 0o644)

	path := filepath.Join(t.TempDir(), "library.json")
	lib := defaultLibrary()
	sp := lib.Spaces[0]
	sp.Items = []*Item{
		{ID: "i1", Kind: KindPlaylist, YTID: "PLoneoneoneoneone", Title: "Lo-fi beats"},
		{ID: "c1", Kind: KindCourse, YTID: "machine-learning", Title: "ML"},
	}
	sp.Tracks = map[string]*Track{"i1": {Videos: []Video{{ID: "fNk_zzaMoSs", Title: "Les vecteurs"}, {ID: "k7RM-ot2NWY", Title: "Deux"}}}}
	if err := lib.save(path); err != nil {
		t.Fatal(err)
	}

	got := mcpCall(t, path, testYouTube(t),
		`{"name":"download_video","arguments":{"id":"i1","entries":["1"]}}`,
		`{"name":"list_videos","arguments":{"id":"i1"}}`,
	)
	if !strings.Contains(got[0], "Déjà sur le Mac : Les vecteurs") || strings.Contains(got[0], "lancé") {
		t.Errorf("already downloaded: %s", got[0])
	}
	if !strings.Contains(got[1], "Les vecteurs (sur le Mac)") {
		t.Errorf("list_videos: %s", got[1])
	}
	srv := &mcpServer{path: path, yt: testYouTube(t)}
	if _, err := srv.call("download_video", json.RawMessage(`{"id":"c1","next":1}`)); err == nil || !strings.Contains(err.Error(), "pas Coursera") {
		t.Errorf("Coursera: %v", err)
	}
}

// TestDownloadsPage shows Téléchargées in the sidebar only when something
// is downloaded or downloads, with how far along it is.
func TestDownloadsPage(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 820)
	a.local.Set(map[string]localVideo{})
	a.active.Set(nil)
	tt.Advance(0)
	if _, ok := tt.Find("Téléchargées"); ok {
		t.Fatal("Téléchargées shows with nothing downloaded")
	}

	a.local.Set(map[string]localVideo{"fNk_zzaMoSs": {ID: "fNk_zzaMoSs", Title: "Les vecteurs & co",
		Path: "/Users/x/Movies/Maths/1 - Les vecteurs & co.mp4", At: time.Date(2026, 12, 17, 10, 0, 0, 0, time.Local)}})
	a.active.Set([]dlProgress{{ID: "k7RM-ot2NWY", Title: "Deux", PlaylistTitle: "Maths", Stage: "vidéo", Percent: 42, Speed: 3 << 20, ETA: 75, PID: 1}})
	tt.Advance(0)
	if err := tt.Click("Téléchargées"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(0)
	for _, want := range []string{"En cours", "Deux", "Maths · Téléchargement de la vidéo · 3.0 Mo/s · reste 1:15", "42 %",
		"Sur le Mac", "Maths", "1 vidéo", "Les vecteurs & co", "Vidéo 1 · téléchargée le 17/12/2026"} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	// A playlist TubeShelf has: its title, its channel, its order.
	a.local.Set(map[string]localVideo{
		"fNk_zzaMoSs": {ID: "fNk_zzaMoSs", Title: "Les vecteurs & co", Playlist: "PLoneoneoneoneone", Path: "/m/Lo-fi/2 - a.mp4"},
		"k7RM-ot2NWY": {ID: "k7RM-ot2NWY", Title: "Deux", Playlist: "PLoneoneoneoneone", Path: "/m/Lo-fi/1 - b.mp4", Index: 9},
	})
	a.sp().Tracks = map[string]*Track{"i1": {Videos: []Video{{ID: "k7RM-ot2NWY"}, {ID: "fNk_zzaMoSs"}}}}
	a.rev.Update(func(n int) int { return n + 1 })
	tt.Advance(0)
	if !tt.HasText("Lo-fi beats") || !tt.HasText("Chill Channel") || !tt.HasText("2 vidéos") {
		t.Errorf("group of a playlist TubeShelf has: %q", tt.Texts())
	}
	deux, _ := tt.Find("Deux")
	vecteurs, _ := tt.Find("Les vecteurs & co")
	if deux.Y >= vecteurs.Y {
		t.Error("not in the playlist's order")
	}
	if err := tt.Click("Lo-fi beats"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(0)
	if tt.HasText("Les vecteurs & co") || !a.dlClosed.PeekHas("PLoneoneoneoneone") {
		t.Error("the playlist does not fold")
	}

	a.active.Set(nil)
	tt.Advance(0)
	if tt.HasText("En cours") {
		t.Error("the download ended, it still shows under way")
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("signals read outside bindings: %v", tt.Untracked())
	}
}

func TestSizeText(t *testing.T) {
	for b, want := range map[int64]string{
		0: "0 o", 512: "512 o", 12_400: "12 ko", 4_560_000: "4,6 Mo", 193_400_000: "193 Mo",
		1_234_000_000: "1,23 Go", 250_000_000_000: "250 Go",
	} {
		if got := sizeText(b); got != want {
			t.Errorf("sizeText(%d) = %q, want %q", b, got, want)
		}
	}
}

// writeIndex makes a video of ytpl's index, with a subtitle beside it, and
// a field TubeShelf does not know.
func writeIndex(t *testing.T, home string, videos map[string]string) {
	t.Helper()
	idx := map[string]any{}
	for id, path := range videos {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, make([]byte, 1000), 0o644)
		os.WriteFile(strings.TrimSuffix(path, ".mp4")+".fr.srt", make([]byte, 50), 0o644)
		idx[id] = map[string]any{"path": path, "playlist": "PLx", "extra": "kept"}
	}
	os.MkdirAll(filepath.Dir(ytplIndexPath()), 0o755)
	data, _ := json.Marshal(idx)
	os.WriteFile(ytplIndexPath(), data, 0o644)
}

// TestTrashVideos puts a video and its subtitles in the Trash, out of the
// index, and puts them back.
func TestTrashVideos(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	os.MkdirAll(filepath.Join(home, ".Trash"), 0o755)
	one := filepath.Join(home, "Movies", "Maths", "1 - Un.mp4")
	two := filepath.Join(home, "Movies", "Maths", "2 - Deux.mp4")
	writeIndex(t, home, map[string]string{"aaaaaaaaaaa": one, "bbbbbbbbbbb": two})
	// A file of the same name already in the Trash.
	os.WriteFile(filepath.Join(home, ".Trash", "1 - Un.mp4"), []byte("old"), 0o644)

	if got := localVideos()["aaaaaaaaaaa"].Size; got != 1050 {
		t.Errorf("size with subtitles = %d", got)
	}
	done, err := trashVideos([]string{"aaaaaaaaaaa"})
	if err != nil || len(done) != 1 || done[0].Size != 1050 {
		t.Fatalf("trash: %v %+v", err, done)
	}
	for _, f := range []string{one, strings.TrimSuffix(one, ".mp4") + ".fr.srt"} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s still there", f)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".Trash", "1 - Un 2.mp4")); err != nil {
		t.Error("not in the Trash under a free name")
	}
	if old, _ := os.ReadFile(filepath.Join(home, ".Trash", "1 - Un.mp4")); string(old) != "old" {
		t.Error("the file already in the Trash was overwritten")
	}
	local := localVideos()
	if _, ok := local["aaaaaaaaaaa"]; ok || len(local) != 1 {
		t.Errorf("index after trash: %v", local)
	}
	data, _ := os.ReadFile(ytplIndexPath())
	if !strings.Contains(string(data), `"extra": "kept"`) {
		t.Errorf("fields of ytpl lost: %s", data)
	}

	if err := restoreVideos(done); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(one); err != nil {
		t.Error("not put back")
	}
	if _, ok := localVideos()["aaaaaaaaaaa"]; !ok {
		t.Error("not back in the index")
	}

	// The last video of a playlist takes its folder away.
	if _, err := trashVideos([]string{"aaaaaaaaaaa", "bbbbbbbbbbb"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(one)); err == nil {
		t.Error("empty playlist folder left in Movies")
	}
}

// TestDownloadsSizeAndTrash shows what each playlist takes, and its trash
// button empties it.
func TestDownloadsSizeAndTrash(t *testing.T) {
	a, _ := newTestApp(t)
	home, _ := os.UserHomeDir()
	os.MkdirAll(filepath.Join(home, ".Trash"), 0o755)
	writeIndex(t, home, map[string]string{
		"aaaaaaaaaaa": filepath.Join(home, "Movies", "Maths", "1 - Un.mp4"),
		"bbbbbbbbbbb": filepath.Join(home, "Movies", "Maths", "2 - Deux.mp4"),
	})
	a.refreshLocal(true)
	tt := ui.NewTester(a.view, 1280, 820)
	a.nav.Set(navDownloads)
	tt.Advance(0)
	for _, want := range []string{"2 vidéos · 2 ko", "2 ko"} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Placer les 2 vidéos dans la Corbeille"); err != nil {
		t.Fatal(err)
	}
	// The Trash is moved to off the main thread, which then hears of it.
	for i := 0; i < 200 && len(a.local.Peek()) > 0; i++ {
		time.Sleep(5 * time.Millisecond)
		tt.Advance(0)
	}
	if len(a.local.Peek()) != 0 {
		t.Errorf("still on the Mac: %v", a.local.Peek())
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("signals read outside bindings: %v", tt.Untracked())
	}
}
