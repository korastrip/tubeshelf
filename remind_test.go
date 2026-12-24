package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var testZone = time.FixedZone("CET", 3600)

// dec is a time of December 2026, in testZone.
func dec(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, testZone)
}

// remindLibrary has an item for each case of the reminders.
func remindLibrary() *Library {
	return &Library{Spaces: []*Space{{ID: "s", Items: []*Item{
		// Every two days from 18 h, checked on the 16th.
		{ID: "two", Kind: KindPlaylist, YTID: "PLtwo", Title: "Maths", Remind: Reminder{Every: 2, Hour: 18, Since: dec(1, 10, 0)}},
		// Every day from 18 h 30, checked on the 17th.
		{ID: "daily", Kind: KindPlaylist, YTID: "PLdaily", Title: "Go", Remind: Reminder{Every: 1, Hour: 18, Minute: 30, Since: dec(1, 10, 0)}},
		// Never started, its videos not known, set on the 17th.
		{ID: "new", Kind: KindCourse, YTID: "machine-learning", Title: "ML", Remind: Reminder{Every: 1, Hour: 9, Since: dec(17, 22, 0)}},
		{ID: "done", Kind: KindPlaylist, Done: true, Remind: Reminder{Every: 1}},
		{ID: "off", Kind: KindPlaylist},
		// All checked, not marked as done.
		{ID: "all", Kind: KindPlaylist, Remind: Reminder{Every: 1}},
	}, Tracks: map[string]*Track{
		"two":   {Videos: []Video{{ID: "a1", Title: "A1"}, {ID: "a2", Title: "A2", Length: "9:52"}}, Watched: []string{"a1"}, Last: dec(16, 21, 0)},
		"daily": {Videos: []Video{{ID: "b1", Title: "B1"}}, Last: dec(17, 23, 0)},
		"all":   {Videos: []Video{{ID: "c1"}}, Watched: []string{"c1"}, Last: dec(1, 10, 0)},
		"off":   {Videos: []Video{{ID: "d1"}}, Last: dec(1, 10, 0)},
	}}}}
}

func dueIDs(notes []remindNote) string {
	var out []string
	for _, n := range notes {
		out = append(out, n.Item.ID)
	}
	return strings.Join(out, ",")
}

// TestRemindersDue sends a reminder once its pace's days went by with
// nothing checked, from its time of the day, once a day.
func TestRemindersDue(t *testing.T) {
	lib := remindLibrary()
	none := map[string]string{}
	for _, c := range []struct {
		now  time.Time
		sent map[string]string
		want string
	}{
		{dec(17, 20, 0), none, ""}, // "two" was checked yesterday, "new" set two hours ago
		{dec(18, 8, 59), none, ""}, // before their times
		{dec(18, 9, 0), none, "new"},
		{dec(18, 18, 0), none, "two,new"},
		{dec(18, 18, 30), none, "two,daily,new"},
		{dec(18, 19, 0), map[string]string{"two": "2026-12-18"}, "daily,new"},
		{dec(18, 19, 0), map[string]string{"two": "2026-12-17"}, "two,daily,new"},
	} {
		if got := dueIDs(remindersDue(lib, c.sent, c.now)); got != c.want {
			t.Errorf("at %s, sent %v: %q, want %q", c.now.Format(time.DateTime), c.sent, got, c.want)
		}
	}

	notes := remindersDue(lib, none, dec(18, 19, 0))
	bodies := map[string]string{}
	for _, n := range notes {
		bodies[n.Item.ID] = n.notice().Body
	}
	for id, want := range map[string]string{
		"two":   "Rien de coché depuis 2 jours. La suite : A2 (9:52)",
		"daily": "Rien de coché depuis hier. La suite : B1",
		"new":   "Rien de coché pour l'instant.",
	} {
		if bodies[id] != want {
			t.Errorf("%s says %q, want %q", id, bodies[id], want)
		}
	}
	if o := notes[0].notice(); o.ID != "remind:two" || o.Title != "Maths" {
		t.Errorf("notification %+v", o)
	}

	// Something checked puts the next one off.
	lib.Spaces[0].Tracks["two"].Last = dec(18, 20, 0)
	if got := dueIDs(remindersDue(lib, none, dec(19, 19, 0))); strings.Contains(got, "two") {
		t.Errorf("checked yesterday, every two days: %q", got)
	}
	if got := dueIDs(remindersDue(lib, none, dec(20, 18, 0))); !strings.Contains(got, "two") {
		t.Errorf("checked two days ago: %q", got)
	}
}

// TestReminderCheck shows each reminder due once a day, and keeps what it
// sent apart from the library.
func TestReminderCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	if err := remindLibrary().save(path); err != nil {
		t.Fatal(err)
	}
	now := dec(18, 19, 0)
	var shown []string
	var fail error
	r := &reminders{libPath: path, now: func() time.Time { return now }, show: func(o mygo.NotificationOptions) error {
		if fail != nil {
			return fail
		}
		shown = append(shown, strings.TrimPrefix(o.ID, remindPrefix))
		return nil
	}}
	r.check()
	r.check()
	if got := strings.Join(shown, ","); got != "two,daily,new" {
		t.Errorf("first day: %q", got)
	}
	now = dec(19, 18, 45)
	r.check()
	if got := strings.Join(shown, ","); got != "two,daily,new,two,daily,new" {
		t.Errorf("second day: %q", got)
	}
	if l := r.load(); !l.Asked || len(l.Sent) != 3 || l.Sent["two"] != "2026-12-19" {
		t.Errorf("log %+v", l)
	}

	// Refused, a reminder is not tried again that day; failed, it is.
	now = dec(20, 19, 0)
	fail = mygo.ErrNotificationsDenied
	r.check()
	if l := r.load(); len(l.Sent) != 3 || l.Sent["two"] != "2026-12-20" {
		t.Errorf("refused: %+v", l)
	}
	now = dec(21, 19, 0)
	fail = errors.New("busy")
	r.check()
	if l := r.load(); len(l.Sent) != 0 {
		t.Errorf("failed: %+v", l)
	}
	fail = nil
	r.check()
	if got := strings.Join(shown[6:], ","); got != "two,daily,new" {
		t.Errorf("after a failure: %q", got)
	}

	// The first reminder set asks for notifications, once.
	r2 := &reminders{libPath: filepath.Join(t.TempDir(), "library.json"), now: time.Now, show: func(o mygo.NotificationOptions) error {
		shown = append(shown, o.ID)
		return nil
	}}
	n := len(shown)
	r2.enabled("Maths", Reminder{Every: 2, Hour: 18})
	r2.enabled("Maths", Reminder{Every: 2, Hour: 18})
	if got := shown[n:]; !slices.Equal(got, []string{"remind-on"}) {
		t.Errorf("asked %v", got)
	}
}

// TestRemindTarget opens what comes next: from the Mac when downloaded.
func TestRemindTarget(t *testing.T) {
	lib := remindLibrary()
	local := map[string]localVideo{"a2": {ID: "a2", Path: "/m/Maths/2 - A2.mp4"}}
	for id, want := range map[string]string{
		"two":     "/m/Maths/2 - A2.mp4",
		"daily":   "https://www.youtube.com/watch?v=b1&list=PLdaily",
		"new":     "https://www.coursera.org/learn/machine-learning/home/welcome",
		"all":     Item{Kind: KindPlaylist}.OpenURL(),
		"unknown": "",
	} {
		if got := remindTarget(lib, local, id); got != want {
			t.Errorf("%s opens %q, want %q", id, got, want)
		}
	}
}

func TestParseClock(t *testing.T) {
	for in, want := range map[string][2]int{"18:30": {18, 30}, "18h30": {18, 30}, "18 h": {18, 0}, "9": {9, 0}, " 07:05 ": {7, 5}} {
		h, m, err := parseClock(in)
		if err != nil || h != want[0] || m != want[1] {
			t.Errorf("parseClock(%q) = %d, %d, %v", in, h, m, err)
		}
	}
	for _, in := range []string{"24:00", "18:60", "abc", ""} {
		if _, _, err := parseClock(in); err == nil {
			t.Errorf("parseClock(%q) took it", in)
		}
	}
	if got := clockLabel(18, 0) + " / " + clockLabel(7, 5); got != "18 h / 7 h 05" {
		t.Errorf("clockLabel: %q", got)
	}
}

// TestReminderDialog sets an item's reminder, and takes it away.
func TestReminderDialog(t *testing.T) {
	a, _ := newTestApp(t)
	tt := ui.NewTester(a.view, 1280, 820)
	a.startReminder("i1")
	tt.Advance(0)
	if !tt.HasText("Lo-fi beats") || !tt.HasText("Aucun") {
		t.Fatalf("dialog: %q", tt.Texts())
	}
	if err := tt.Click("2 jours"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(0)
	if !tt.HasText("À partir de 18 h, si tu n'as rien coché ici depuis 2 jours. Une notification par jour au plus, jusqu'à ce que tu t'y remettes.") {
		t.Errorf("explanation: %q", tt.Texts())
	}
	if err := tt.Click("Enregistrer"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(0)
	r := a.sp().item("i1").Remind
	if r.Every != 2 || r.Hour != 18 || r.Minute != 0 || r.Since.IsZero() || a.reminding.Peek() != "" {
		t.Errorf("reminder %+v, dialog %q", r, a.reminding.Peek())
	}
	if !tt.HasText("Tous les 2 jours, à partir de 18 h") {
		t.Errorf("no toast: %q", tt.Texts())
	}
	if _, ok := tt.Find("Rappel"); !ok {
		t.Error("the card shows no reminder")
	}

	// The preview says it and opens the dialog again.
	a.preview.Set("i1")
	tt.Advance(0)
	if err := tt.Click("Rappel : tous les 2 jours…"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(0)
	if a.reminding.Peek() != "i1" || a.remindPace.Peek() != slices.Index(a.paces, 2) {
		t.Fatalf("dialog again: %q, pace %d", a.reminding.Peek(), a.remindPace.Peek())
	}
	since := r.Since
	tt.Click("Aucun")
	tt.Click("Enregistrer")
	tt.Advance(0)
	if r := a.sp().item("i1").Remind; r != (Reminder{}) {
		t.Errorf("taken away: %+v", r)
	}
	if !tt.HasText("Rappel retiré") {
		t.Errorf("no toast: %q", tt.Texts())
	}
	a.undoLast()
	if r := a.sp().item("i1").Remind; r.Every != 2 || !r.Since.Equal(since) {
		t.Errorf("undone: %+v", r)
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("signals read outside bindings: %v", tt.Untracked())
	}
}

// TestHomeOpensDownloaded plays the next video from the Mac when ytpl
// downloaded it, and opens the others on YouTube.
func TestHomeOpensDownloaded(t *testing.T) {
	var opened []string
	old := openExternal
	openExternal = func(target string) { opened = append(opened, target) }
	t.Cleanup(func() { openExternal = old })

	a, _ := newTestApp(t)
	a.sp().Tracks = map[string]*Track{
		"i1": {Videos: []Video{{ID: "fNk_zzaMoSs", Title: "Les vecteurs & co"}}},
		"i2": {Videos: []Video{{ID: "k7RM-ot2NWY", Title: "Deux"}}},
	}
	a.local.Set(map[string]localVideo{"fNk_zzaMoSs": {ID: "fNk_zzaMoSs", Path: "/m/Lo-fi/1 - Les vecteurs & co.mp4"}})
	a.nav.Set(navHome)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Advance(0)
	if !tt.HasText("Sur le Mac") {
		t.Errorf("the downloaded video does not say so: %q", tt.Texts())
	}
	if err := tt.Click("Lire depuis le Mac"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(opened, []string{"/m/Lo-fi/1 - Les vecteurs & co.mp4"}) {
		t.Errorf("opened %v", opened)
	}
	// The title opens too: the other video on YouTube.
	if err := tt.Click("Deux"); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{"https://www.youtube.com/watch?v=k7RM-ot2NWY&list=PLtwotwotwotwotwo"}) {
		t.Errorf("opened on YouTube %v", got)
	}

	// Gone from the Mac, it opens on YouTube.
	a.local.Set(map[string]localVideo{})
	tt.Advance(0)
	if tt.HasText("Sur le Mac") {
		t.Error("the file is gone, the card still says it is on the Mac")
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("signals read outside bindings: %v", tt.Untracked())
	}
}

// TestMCPReminder sets, shows and takes away a reminder.
func TestMCPReminder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	lib := defaultLibrary()
	lib.Spaces[0].Items = []*Item{{ID: "i1", Kind: KindPlaylist, YTID: "PLoneoneoneoneone", Title: "Lo-fi beats"}}
	if err := lib.save(path); err != nil {
		t.Fatal(err)
	}
	got := mcpCall(t, path, testYouTube(t),
		`{"name":"set_reminder","arguments":{"ids":["i1"],"every":2,"time":"19h30"}}`,
		`{"name":"list_playlists","arguments":{}}`,
		`{"name":"set_reminder","arguments":{"ids":["i1"],"every":3}}`,
		`{"name":"set_reminder","arguments":{"ids":["i1"],"every":0}}`,
	)
	for i, want := range []string{
		"Rappel posé sur 1 playlist(s) : tous les 2 jours, à partir de 19 h 30.",
		"· rappel : tous les 2 jours, à partir de 19 h 30 ·",
		"tous les 3 jours, à partir de 19 h 30",
		"Rappel retiré de 1 playlist(s)",
	} {
		if !strings.Contains(got[i], want) {
			t.Errorf("call %d: %s\nwant %q", i, got[i], want)
		}
	}
	if r := loadLibrary(path).Spaces[0].item("i1").Remind; r != (Reminder{}) {
		t.Errorf("left %+v", r)
	}
	srv := &mcpServer{path: path, yt: testYouTube(t)}
	if _, err := srv.call("set_reminder", []byte(`{"ids":["i1"],"every":1,"time":"25:00"}`)); err == nil {
		t.Error("25:00 taken")
	}
}
