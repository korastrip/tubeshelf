package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestParseRefs(t *testing.T) {
	text := `https://www.youtube.com/playlist?list=PLOU2XLYxmsIIAOskSyap13n9W-xOt_GP5
	https://youtu.be/dQw4w9WgXcQ  https://www.youtube.com/watch?v=abcdefghijk&list=PLabcdefghijklmnop
	https://www.youtube.com/@3blue1brown/videos @kurzgesagt PLzzzzzzzzzzzzzzzz
	https://www.youtube.com/shorts/ABCDEFGHIJK nothing here`
	got := ParseRefs(text)
	want := []Ref{
		{KindPlaylist, "PLOU2XLYxmsIIAOskSyap13n9W-xOt_GP5"},
		{KindVideo, "dQw4w9WgXcQ"},
		{KindPlaylist, "PLabcdefghijklmnop"},
		{KindChannel, "@3blue1brown"},
		{KindChannel, "@kurzgesagt"},
		{KindPlaylist, "PLzzzzzzzzzzzzzzzz"},
		{KindVideo, "ABCDEFGHIJK"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("ParseRefs:\n got %v\nwant %v", got, want)
	}
}

// fakeYouTube answers as YouTube does for the playlists PLone… and
// PLtwo…, a channel @chan, and nothing else.
func fakeYouTube(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/oembed":
			u := r.URL.Query().Get("url")
			switch {
			case strings.Contains(u, "PLoneoneoneoneone"):
				fmt.Fprint(w, `{"title":"Lo-fi beats","author_name":"Chill Channel","author_url":"/@chill","thumbnail_url":"https://i.ytimg.com/vi/AAAAAAAAAAA/hqdefault.jpg"}`)
			case strings.Contains(u, "PLtwotwotwotwotwo"):
				fmt.Fprint(w, `{"title":"Go tutorials","author_name":"Gopher","author_url":"https://www.youtube.com/@gopher","thumbnail_url":"https://example.com/t.jpg"}`)
			default:
				w.WriteHeader(404)
			}
		case r.URL.Path == "/playlist":
			fmt.Fprint(w, `<html>"stats":[{"runs":[{"text":"1 234"},{"text":" videos"}]}]`+
				`{"lockupViewModel":{"overlays":[{"thumbnailBadgeViewModel":{"text":"9:52"}}],"metadata":{"lockupMetadataViewModel":{"title":{"content":"Les vecteurs \u0026 co"}}},"contentId":"fNk_zzaMoSs","contentType":"LOCKUP_CONTENT_TYPE_VIDEO"}}`+
				`{"lockupViewModel":{"metadata":{"lockupMetadataViewModel":{"title":{"content":"Deux"}}},"contentId":"k7RM-ot2NWY","contentType":"LOCKUP_CONTENT_TYPE_VIDEO"}}</html>`)
		case r.URL.Path == "/watch" && r.URL.Query().Get("v") == "fNk_zzaMoSs":
			fmt.Fprint(w, `<script>var ytInitialPlayerResponse = {"videoDetails":{"title":"Les vecteurs & co","author":"Chill Channel","lengthSeconds":"592",`+
				`"shortDescription":"Les bases.\n\n0:00 Intro\n1:30 - Addition\n(1:02:03) La fin"},`+
				`"microformat":{"playerMicroformatRenderer":{"publishDate":"2024-03-01T02:00:00-08:00"}}};var meta = 1;</script>`)
		case r.URL.Path == "/@chill" || r.URL.Path == "/@gopher":
			fmt.Fprint(w, `<meta property="og:image" content="https://yt3.googleusercontent.com/abc=s900-c-k-c0x00ffffff-no-rj">`)
		case r.URL.Path == "/@chan/playlists":
			fmt.Fprint(w, `"playlistId":"PLoneoneoneoneone" "playlistId":"PLtwotwotwotwotwo" "playlistId":"PLoneoneoneoneone" "playlistId":"short"`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testYouTube(t *testing.T) *YouTube {
	y := NewYouTube()
	y.Base = fakeYouTube(t).URL
	y.NoProbe = true
	return y
}

func TestFetch(t *testing.T) {
	y := testYouTube(t)
	m, err := y.Fetch(t.Context(), Ref{KindPlaylist, "PLoneoneoneoneone"})
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "Lo-fi beats" || m.Channel != "Chill Channel" || m.Count != 1234 {
		t.Errorf("meta %+v", m)
	}
	if m.Avatar != "https://yt3.googleusercontent.com/abc=s176-c-k-c0x00ffffff-no-rj" {
		t.Errorf("avatar %q", m.Avatar)
	}
	if _, err := y.Fetch(t.Context(), Ref{KindPlaylist, "PLprivateprivate"}); err != ErrUnavailable {
		t.Errorf("a private playlist: %v", err)
	}
	ids, err := y.ChannelPlaylists(t.Context(), "@chan")
	if err != nil || fmt.Sprint(ids) != "[PLoneoneoneoneone PLtwotwotwotwotwo]" {
		t.Errorf("channel playlists %v, %v", ids, err)
	}
}

func TestFolders(t *testing.T) {
	sp := &Space{}
	a := &Folder{ID: "a", Name: "A"}
	b := &Folder{ID: "b", Parent: "a", Name: "B"}
	c := &Folder{ID: "c", Parent: "b", Name: "C"}
	sp.Folders = []*Folder{a, b, c}
	sp.Items = []*Item{{ID: "1", Folder: "c"}, {ID: "2", Folder: "a"}, {ID: "3"}}
	if n := sp.count("a"); n != 2 {
		t.Errorf("count(a) = %d", n)
	}
	if p := folderPath(sp, "c"); p != "A/B/C" {
		t.Errorf("path %q", p)
	}
	if f, err := findFolder(sp, "A/B"); err != nil || f.ID != "b" {
		t.Errorf("findFolder A/B: %v %v", f, err)
	}
	sp.deleteFolder("b")
	if len(sp.Folders) != 1 || sp.item("1").Folder != "a" {
		t.Errorf("after deleting b: %d folders, item 1 in %q", len(sp.Folders), sp.item("1").Folder)
	}
}

func TestTags(t *testing.T) {
	if got := joinTags([]string{" #lofi", "Music", "lofi", "", "music"}); got != "lofi,Music,music" {
		t.Errorf("joinTags %q", got)
	}
	it := Item{Tags: "lofi,Music"}
	if !it.hasTag("music") || it.hasTag("rock") {
		t.Error("hasTag")
	}
}

// mcpCall sends requests to the MCP server and returns its replies' texts.
func mcpCall(t *testing.T, path string, y *YouTube, calls ...string) []string {
	t.Helper()
	var in strings.Builder
	for i, c := range calls {
		fmt.Fprintf(&in, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":%s}`+"\n", i+1, c)
	}
	var out strings.Builder
	srv := &mcpServer{path: path, yt: y}
	// serveMCP with the test's YouTube.
	sc := bufio.NewScanner(strings.NewReader(in.String()))
	for sc.Scan() {
		var req rpcReq
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			t.Fatal(err)
		}
		res, err := srv.handle(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(res)
		out.Write(b)
		out.WriteByte('\n')
	}
	var texts []string
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var r struct {
			Content []struct{ Text string } `json:"content"`
			IsError bool                    `json:"isError"`
		}
		json.Unmarshal([]byte(line), &r)
		if r.IsError {
			t.Errorf("tool error: %s", r.Content[0].Text)
		}
		texts = append(texts, r.Content[0].Text)
	}
	return texts
}

func TestMCP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	y := testYouTube(t)

	// The protocol's handshake and the list of tools.
	var out strings.Builder
	in := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"nope"}
`
	if err := serveMCP(path, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || !strings.Contains(lines[0], `"protocolVersion":"2025-06-18"`) ||
		!strings.Contains(lines[1], `"add_playlists"`) || !strings.Contains(lines[2], `-32601`) {
		t.Fatalf("replies:\n%s", out.String())
	}

	got := mcpCall(t, path, y,
		`{"name":"create_folder","arguments":{"name":"Musique","color":"Rose"}}`,
		`{"name":"create_folder","arguments":{"name":"Chill","parent":"Musique"}}`,
		`{"name":"add_playlists","arguments":{"urls":["https://www.youtube.com/playlist?list=PLoneoneoneoneone","@chan"],"folder":"Musique/Chill","tags":["lofi"]}}`,
		`{"name":"list_playlists","arguments":{"tag":"lofi"}}`,
	)
	if !strings.Contains(got[2], "2 ajoutée(s) dans Musique/Chill") || !strings.Contains(got[2], "déjà là") {
		t.Errorf("add_playlists: %s", got[2])
	}
	if !strings.Contains(got[3], "2 playlists") || !strings.Contains(got[3], "Lo-fi beats — Chill Channel · 1234 vidéos · dossier : Musique/Chill · #lofi") {
		t.Errorf("list_playlists: %s", got[3])
	}

	lib := loadLibrary(path)
	sp := lib.space(lib.Active)
	var ids []string
	for _, it := range sp.Items {
		ids = append(ids, it.ID)
	}
	idsJSON, _ := json.Marshal(ids[:1])
	got = mcpCall(t, path, y,
		`{"name":"set_done","arguments":{"ids":`+string(idsJSON)+`,"done":true}}`,
		`{"name":"set_pinned","arguments":{"ids":`+string(idsJSON)+`,"pinned":true}}`,
		`{"name":"tag_playlists","arguments":{"ids":`+string(idsJSON)+`,"add":["chill"],"remove":["lofi"]}}`,
		`{"name":"move_playlists","arguments":{"ids":`+string(idsJSON)+`,"folder":""}}`,
		`{"name":"list_playlists","arguments":{"done":true,"folder":"unsorted"}}`,
	)
	if !strings.Contains(got[4], "1 playlists") || !strings.Contains(got[4], "#chill · épinglée · terminée") {
		t.Errorf("after editing: %s", got[4])
	}

	// The videos fetched the first time, then the first one checked.
	var listID string
	for _, it := range sp.Items {
		if it.YTID == "PLoneoneoneoneone" {
			listID = it.ID
		}
	}
	got = mcpCall(t, path, y, `{"name":"list_videos","arguments":{"id":"`+listID+`"}}`)
	if !strings.Contains(got[0], "0/2 faits") || !strings.Contains(got[0], "Prochaine : 1. Les vecteurs & co") ||
		!strings.Contains(got[0], "1. [ ] Les vecteurs & co (9:52) · https://www.youtube.com/watch?v=fNk_zzaMoSs&list=PLoneoneoneoneone") {
		t.Errorf("list_videos: %s", got[0])
	}
	mcpCall(t, path, y, `{"name":"set_done","arguments":{"ids":["`+listID+`"],"done":false}}`)
	got = mcpCall(t, path, y,
		`{"name":"set_watched","arguments":{"id":"`+listID+`","upto":1}}`,
		`{"name":"list_videos","arguments":{"id":"`+listID+`"}}`,
		`{"name":"up_next","arguments":{"space":"*"}}`,
		`{"name":"stats","arguments":{"days":7}}`,
		`{"name":"stats","arguments":{"by":"playlist"}}`,
	)
	if !strings.Contains(got[0], "1 cochée(s) dans Lo-fi beats · 1/2 faits") || !strings.Contains(got[0], "Prochaine : 2. Deux") {
		t.Errorf("set_watched: %s", got[0])
	}
	today := time.Now().Format("02/01/2006")
	if !strings.Contains(got[1], "1. [x] Les vecteurs & co (9:52, vue le "+today+")") || !strings.Contains(got[1], "2. [ ] Deux ·") {
		t.Errorf("list_videos after a check: %s", got[1])
	}
	if !strings.Contains(got[2], "1 à suivre") || !strings.Contains(got[2], "→ 2. Deux · https://www.youtube.com/watch?v=k7RM-ot2NWY") {
		t.Errorf("up_next: %s", got[2])
	}
	if !strings.Contains(got[3], "- Chill Channel : 1 vidéo(s) · 10 min · 1 playlist(s)") || !strings.Contains(got[3], "- "+today+" : 1 vidéo(s) · 10 min") {
		t.Errorf("stats by days: %s", got[3])
	}
	if !strings.Contains(got[4], "- Lo-fi beats : 1 vidéo(s) · 10 min\n") {
		t.Errorf("stats by playlist: %s", got[4])
	}
	got = mcpCall(t, path, y,
		`{"name":"set_watched","arguments":{"id":"`+listID+`","entries":["k7RM-ot2NWY"]}}`,
		`{"name":"set_watched","arguments":{"id":"`+listID+`","entries":["1"],"watched":false}}`,
		`{"name":"get_video","arguments":{"video":"https://youtu.be/fNk_zzaMoSs"}}`,
	)
	if !strings.Contains(got[0], "2/2 faits · Playlist terminée !") || !strings.Contains(got[1], "1 décochée(s)") {
		t.Errorf("set_watched to the end and back: %v", got)
	}
	if !strings.Contains(got[2], "Les vecteurs & co — Chill Channel · 9:52 · publiée le 2024-03-01") ||
		!strings.Contains(got[2], "- 0:00 Intro\n- 1:30 Addition\n- 1:02:03 La fin") {
		t.Errorf("get_video: %s", got[2])
	}
	lib = loadLibrary(path)
	if it := lib.space(lib.Active).item(listID); it.Done {
		t.Error("a video unchecked, the playlist is still done")
	}

	// A tag renamed, then merged with one there already.
	idsJSON, _ = json.Marshal(ids)
	got = mcpCall(t, path, y,
		`{"name":"tag_playlists","arguments":{"ids":`+string(idsJSON)+`,"add":["java"]}}`,
		`{"name":"rename_tag","arguments":{"from":"java","to":"Java"}}`,
		`{"name":"rename_tag","arguments":{"from":"#chill","to":"Java"}}`,
	)
	if !strings.Contains(got[1], "sur 2 playlist(s)") || !strings.Contains(got[2], "sur 1 playlist(s)") {
		t.Errorf("rename_tag: %v", got)
	}
	lib = loadLibrary(path)
	for _, it := range lib.space(lib.Active).Items {
		if tags := it.TagList(); slices.Contains(tags, "java") || slices.Contains(tags, "chill") || !slices.Contains(tags, "Java") ||
			len(slices.DeleteFunc(slices.Clone(tags), func(t string) bool { return t != "Java" })) != 1 {
			t.Errorf("tags of %s: %v", it.Title, tags)
		}
	}

	// The second first, then the first back before it.
	order := func() string {
		lib := loadLibrary(path)
		items := slices.Clone(lib.space(lib.Active).Items)
		slices.SortStableFunc(items, func(x, y *Item) int { return cmpFloat(x.Order, y.Order) })
		var out []string
		for _, it := range items {
			out = append(out, it.ID)
		}
		return strings.Join(out, ",")
	}
	mcpCall(t, path, y, `{"name":"reorder_playlists","arguments":{"ids":["`+ids[1]+`"]}}`)
	if o := order(); o != ids[1]+","+ids[0] {
		t.Errorf("reorder first: %s", o)
	}
	mcpCall(t, path, y, `{"name":"reorder_playlists","arguments":{"ids":["`+ids[0]+`"],"before":"`+ids[1]+`"}}`)
	if o := order(); o != ids[0]+","+ids[1] {
		t.Errorf("reorder before: %s", o)
	}
}

// newTestApp is an app whose library starts with two playlists and saves
// nowhere.
func newTestApp(t *testing.T) (*app, *int) {
	// Away from the user's downloads: ytpl's index and progress are in HOME.
	t.Setenv("HOME", t.TempDir())
	a := newApp(filepath.Join(t.TempDir(), "library.json"))
	// The tests start on all the playlists, not the home page.
	a.nav.Set(navAll)
	a.yt = testYouTube(t)
	saves := 0
	a.saved = func(*Library) { saves++ }
	sp := a.sp()
	sp.Items = []*Item{
		{ID: "i1", Kind: KindPlaylist, YTID: "PLoneoneoneoneone", Title: "Lo-fi beats", Channel: "Chill Channel", Added: time.Unix(10, 0)},
		{ID: "i2", Kind: KindPlaylist, YTID: "PLtwotwotwotwotwo", Title: "Go tutorials", Channel: "Gopher", Added: time.Unix(20, 0), Folder: sp.Folders[1].ID},
	}
	return a, &saves
}

func TestView(t *testing.T) {
	a, saves := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 820)
	if !tt.HasText("Lo-fi beats") || !tt.HasText("Go tutorials") || !tt.HasText("Toutes les playlists") {
		t.Fatalf("texts %q", tt.Texts())
	}

	// A folder shows its playlists alone.
	if err := tt.Click("Apprendre"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Go tutorials") || tt.HasText("Lo-fi beats") {
		t.Errorf("in Apprendre: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyBracketLeft)
	if !tt.HasText("Lo-fi beats") {
		t.Errorf("⌘[ went back to all: %q", tt.Texts())
	}

	// ⌘D pins the playlist chosen, ⌘E marks it done, ⌘Z takes it back.
	a.selected.Set("i1")
	tt.Advance(0)
	tt.Key(ui.Cmd, ui.KeyD)
	tt.Key(ui.Cmd, ui.KeyE)
	if it := a.sp().item("i1"); !it.Pinned || !it.Done {
		t.Errorf("after ⌘D ⌘E: %+v", *it)
	}
	if err := tt.Click("Terminées"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Lo-fi beats") || tt.HasText("Go tutorials") {
		t.Errorf("in Terminées: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if a.sp().item("i1").Done {
		t.Error("⌘Z kept the playlist done")
	}

	// Tags: given, then listed in the sidebar, which filters by them.
	a.addTag([]string{"i1"}, "lofi")
	tt.Advance(0)
	if err := tt.Click("Tag lofi"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("#lofi") || tt.HasText("Go tutorials") {
		t.Errorf("tag view: %q", tt.Texts())
	}

	// Dropping a playlist on a folder moves it.
	a.moveItems([]string{"i1"}, a.sp().Folders[0].ID)
	if a.sp().item("i1").Folder != a.sp().Folders[0].ID {
		t.Error("moveItems")
	}

	// ⇧⌘N makes a folder and asks for its name.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	if !strings.HasPrefix(a.renaming.Peek(), "newfolder:") || len(a.sp().Folders) != 4 {
		t.Errorf("⇧⌘N: renaming %q, %d folders before a name", a.renaming.Peek(), len(a.sp().Folders))
	}
	tt.Type("Jeux")
	tt.Key(0, ui.KeyEnter)
	if f := a.sp().Folders[len(a.sp().Folders)-1]; f.Name != "Jeux" {
		t.Errorf("new folder %+v", *f)
	}

	// ⌥⌘N makes a space, ⌘1 comes back.
	// ⌥⌘N asks for a name: Escape makes nothing, a name makes it.
	tt.Key(ui.Cmd|ui.Alt, ui.KeyN)
	tt.Key(0, ui.KeyEscape)
	if len(a.lib.Spaces) != 1 {
		t.Fatalf("⌥⌘N then Escape made a space")
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyN)
	tt.Type("Boulot")
	tt.Key(0, ui.KeyEnter)
	if len(a.lib.Spaces) != 2 || a.lib.Active != a.lib.Spaces[1].ID {
		t.Fatalf("⌥⌘N: %d spaces", len(a.lib.Spaces))
	}
	if tt.HasText("Lo-fi beats") {
		t.Error("the new space shows the other's playlists")
	}
	tt.Key(ui.Cmd, ui.Key1)
	if a.lib.Active != a.lib.Spaces[0].ID {
		t.Error("⌘1")
	}

	if *saves == 0 {
		t.Error("nothing saved")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestAddLinks adds a playlist as ⌘V would, and fetches what YouTube
// says of it.
func TestAddLinks(t *testing.T) {
	a, _ := newTestApp(t)
	a.sp().Items = nil
	tt := ui.NewTester(a.view, 1280, 820)
	if n := a.addLinks("https://www.youtube.com/playlist?list=PLtwotwotwotwotwo"); n != 1 {
		t.Fatalf("added %d", n)
	}
	// The fetch runs in a goroutine and posts its result.
	deadline := time.Now().Add(10 * time.Second)
	for a.sp().Items[0].Loading && time.Now().Before(deadline) {
		tt.Advance(16 * time.Millisecond)
	}
	it := a.sp().Items[0]
	if it.Title != "Go tutorials" || it.Channel != "Gopher" || it.Count != 1234 || it.Avatar == "" {
		t.Errorf("fetched %+v", *it)
	}
	tt.Advance(0)
	if !tt.HasText("Go tutorials") {
		t.Errorf("texts %q", tt.Texts())
	}
}

// TestReorder drags a card over others: the order shown follows, the
// drop keeps it, a drag ending elsewhere puts it back.
func TestReorder(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.sp()
	sp.Items = append(sp.Items, &Item{ID: "i3", Kind: KindPlaylist, YTID: "PLthree", Title: "Three", Added: time.Unix(5, 0)})
	tt := ui.NewTester(a.view, 1280, 820)
	ids := func(items []Item) string {
		var out []string
		for _, it := range items {
			out = append(out, it.ID)
		}
		return strings.Join(out, " ")
	}
	tt.Advance(0)
	if got := ids(a.displayed.Peek()); got != "i2 i1 i3" {
		t.Fatalf("by date added: %s", got)
	}
	// Dragged forward, i2 goes after the card it is over.
	a.dragOver([]string{"i2"}, "i1")
	tt.Advance(0)
	if got := ids(a.displayed.Peek()); got != "i1 i2 i3" {
		t.Errorf("over i1: %s", got)
	}
	// Over its own card, nothing moves.
	a.dragOver([]string{"i2"}, "i2")
	if got := ids(a.displayed.Peek()); got != "i1 i2 i3" {
		t.Errorf("over itself: %s", got)
	}
	a.dragOver([]string{"i2"}, "i3")
	a.dropHere()
	tt.Advance(0)
	if got := ids(a.displayed.Peek()); got != "i1 i3 i2" || a.sortBy.Peek() != "manual" {
		t.Errorf("dropped: %s, sorted by %s", got, a.sortBy.Peek())
	}
	// Dragged backward, before; ended elsewhere, back as it was.
	a.dragOver([]string{"i2"}, "i1")
	if got := ids(a.displayed.Peek()); got != "i2 i1 i3" {
		t.Errorf("backward: %s", got)
	}
	a.endDrag()
	if got := ids(a.displayed.Peek()); got != "i1 i3 i2" {
		t.Errorf("cancelled: %s", got)
	}
}

// TestTrack lists a playlist's videos and checks them off.
func TestTrack(t *testing.T) {
	y := testYouTube(t)
	videos, err := y.PlaylistVideos(t.Context(), "PLoneoneoneoneone")
	if err != nil || len(videos) != 2 || videos[0] != (Video{"fNk_zzaMoSs", "Les vecteurs & co", "9:52"}) || videos[1].Title != "Deux" {
		t.Fatalf("videos %+v, %v", videos, err)
	}
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 820)
	a.sp().Tracks = map[string]*Track{"i1": {Videos: videos}}
	a.toggleWatched("i1", "fNk_zzaMoSs")
	tt.Advance(0)
	if done, total := a.sp().progress("i1"); done != 1 || total != 2 || a.sp().item("i1").Done {
		t.Errorf("one checked: %d/%d, done %v", done, total, a.sp().item("i1").Done)
	}
	a.toggleWatched("i1", "k7RM-ot2NWY")
	if !a.sp().item("i1").Done {
		t.Error("all checked, the playlist is not done")
	}
	a.toggleWatched("i1", "k7RM-ot2NWY")
	if a.sp().item("i1").Done {
		t.Error("one unchecked, the playlist is still done")
	}
	a.preview.Set("i1")
	tt.Advance(0)
	if !tt.HasText("Les vecteurs & co") || !tt.HasText("1/2 · 50 %") {
		t.Errorf("preview: %q", tt.Texts())
	}
}

// TestChannels lists the channels in the sidebar and shows a channel's
// playlists, with its YouTube page a click away.
func TestChannels(t *testing.T) {
	a, _ := newTestApp(t)
	a.sp().item("i1").ChannelURL = "https://www.youtube.com/@chill"
	tt := ui.NewTester(a.view, 1280, 820)
	if !tt.HasText("Chaînes") || !tt.HasText("Gopher") {
		t.Fatalf("no channels section: %q", tt.Texts())
	}
	if got := a.sp().channels(); len(got) != 2 || got[0].Name != "Chill Channel" || got[0].Count != 1 {
		t.Errorf("channels %+v", got)
	}
	tt.Click("Chaîne Chill Channel")
	tt.Advance(1e9)
	if a.nav.Peek() != "c:Chill Channel" || len(a.shownMemo.Peek()) != 1 || a.shownMemo.Peek()[0].ID != "i1" {
		t.Errorf("nav %q shown %v", a.nav.Peek(), a.shownMemo.Peek())
	}
	if a.channelURL() != "https://www.youtube.com/@chill" || !tt.HasText("Ouvrir sur YouTube") {
		t.Errorf("no way to the channel's page: %q", a.channelURL())
	}
}

// TestCardsSettle goes from one folder to another: the cards coming in
// zoom in and come to rest at the size the layout gives them, which a
// hover then does not change.
func TestCardsSettle(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1320, 860)
	tt.SetScale(2)
	tt.Advance(time.Second)
	rest := func() {
		t.Helper()
		for n := 0; tt.FrameRequested(); n++ {
			if n > 600 {
				t.Fatal("still moving after 10 s")
			}
			tt.Frame()
		}
	}
	if err := tt.Click("Non triées"); err != nil {
		t.Fatal(err)
	}
	rest()
	if err := tt.Click("Apprendre"); err != nil {
		t.Fatal(err)
	}
	cell := a.cards["i2"]
	if r := cell.Bounds(); r == cell.LayoutBounds() {
		t.Errorf("the card did not zoom in: %v", r)
	}
	rest()
	laid := cell.LayoutBounds()
	card, _ := tt.Find("Go tutorials")
	if cell.Bounds() != laid || card != laid {
		t.Fatalf("at rest the card shows at %v (its cell at %v), laid out at %v", card, cell.Bounds(), laid)
	}
	box := image.Rect(int(laid.X*2), int(laid.Y*2), int((laid.X+laid.W)*2), int((laid.Y+laid.H)*2))
	before := tt.Image().SubImage(box).(*image.RGBA)
	tt.MoveTo(laid.Center())
	rest()
	if r, _ := tt.Find("Go tutorials"); r != laid || cell.Bounds() != laid {
		t.Errorf("hovered, the card shows at %v (its cell at %v), laid out at %v", r, cell.Bounds(), laid)
	}
	after := tt.Image().SubImage(box).(*image.RGBA)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				t.Fatalf("hover changed the card at (%d, %d): %v to %v", x, y, before.RGBAAt(x, y), after.RGBAAt(x, y))
			}
		}
	}
}

// TestAddInPlace adds what is pasted where it is pasted: in the folder
// shown, with the tag shown.
func TestAddInPlace(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 820)
	f := a.sp().Folders[1].ID
	a.goTo("f:" + f)
	tt.Advance(0)
	a.addLinks("https://www.youtube.com/playlist?list=PLfolderfolderfold")
	if it := a.sp().has(KindPlaylist, "PLfolderfolderfold"); it == nil || it.Folder != f {
		t.Errorf("not in the folder shown: %+v", it)
	}
	a.goTo("t:Chill")
	tt.Advance(0)
	a.addLinks("https://www.youtube.com/playlist?list=PLtagtagtagtagtag\nhttps://www.youtube.com/playlist?list=PLoneoneoneoneone")
	if it := a.sp().has(KindPlaylist, "PLtagtagtagtagtag"); it == nil || !it.hasTag("Chill") || it.Folder != "" {
		t.Errorf("new one without the tag shown: %+v", it)
	}
	if !a.sp().item("i1").hasTag("Chill") {
		t.Error("the one already there did not take the tag shown")
	}
}

// TestListPreview opens a playlist's preview with a click in the list.
func TestListPreview(t *testing.T) {
	a, _ := newTestApp(t)
	a.layout.Set(layoutList)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Advance(1e9)
	tt.Click("Lo-fi beats")
	tt.Advance(1e9)
	if a.preview.Peek() != "i1" {
		t.Errorf("preview %q, chosen %v", a.preview.Peek(), a.chosen.PeekKeys())
	}
}

// TestState comes back on the page, order and layout left.
func TestState(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 820)
	f := a.sp().Folders[1].ID
	a.goTo("f:" + f)
	a.sortBy.Set("title")
	a.layout.Set(layoutGrid)
	a.sidebar.Set(false)
	a.theme.Set("dark")
	tt.Advance(0)
	// The library is not written in tests: the new app reads the same.
	b := newApp(a.path)
	b.lib = a.lib
	b.loadState()
	if b.nav.Peek() != "f:"+f || b.sortBy.Peek() != "title" || b.layout.Peek() != layoutGrid || b.sidebar.Peek() || b.theme.Peek() != "dark" {
		t.Errorf("came back on %q, %q, %d, sidebar %v, theme %q", b.nav.Peek(), b.sortBy.Peek(), b.layout.Peek(), b.sidebar.Peek(), b.theme.Peek())
	}
}

func TestUpNext(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.sp()
	sp.Tracks = map[string]*Track{
		"i1": {Videos: []Video{{ID: "a1", Title: "A1"}, {ID: "a2", Title: "A2"}}},
		"i2": {Videos: []Video{{ID: "b1", Title: "B1"}, {ID: "b2", Title: "B2"}}},
	}
	keys := func() string {
		var out []string
		for _, x := range a.sp().upNext(homeCount) {
			out = append(out, x.Item.ID+":"+x.Key)
		}
		return strings.Join(out, ",")
	}
	// Nothing checked: the last added first.
	if k := keys(); k != "i2:b1,i1:a1" {
		t.Errorf("none checked: %s", k)
	}
	a.toggleWatched("i1", "a1")
	if k := keys(); k != "i1:a2,i2:b1" {
		t.Errorf("i1 checked: %s", k)
	}
	time.Sleep(time.Millisecond)
	a.toggleWatched("i2", "b1")
	if k := keys(); k != "i2:b2,i1:a2" {
		t.Errorf("i2 checked last: %s", k)
	}
	// Done, an item leaves the home page.
	a.toggleWatched("i2", "b2")
	if k := keys(); k != "i1:a2" {
		t.Errorf("i2 done: %s", k)
	}
}

func TestParseLength(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"9:52": 9*time.Minute + 52*time.Second, "1:02:03": time.Hour + 2*time.Minute + 3*time.Second,
		"12 min": 12 * time.Minute, "1 h": time.Hour, "1 h 05": time.Hour + 5*time.Minute, "": 0, "abc": 0,
	} {
		if got := parseLength(in); got != want {
			t.Errorf("parseLength(%q) = %v, want %v", in, got, want)
		}
	}
	if c := chapters("1:00 Pas au début\n2:00 Deux\n3:00 Trois"); c != nil {
		t.Errorf("chapters not from 0:00: %v", c)
	}
}
