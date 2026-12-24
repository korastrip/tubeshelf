package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Reminders: an item can be given a pace, every so many days, and a time
// of the day. When nothing of it was checked for that many days, the app
// sends a notification from that time on, one a day at most, until
// something of it is checked again. They come while the app runs, its
// window open or not; a click on one opens what comes next.

// Reminder is how often an item is to be taken up again.
type Reminder struct {
	// Every is how many days may go by with nothing checked; 0, no
	// reminder.
	Every int `json:"every"`
	// Hour and Minute are the time of the day from which it comes.
	Hour   int `json:"hour"`
	Minute int `json:"minute,omitempty"`
	// Since is when it was set: an item never started counts from there.
	Since time.Time `json:"since,omitzero"`
}

// remindPaces are the paces the reminder dialog offers, in days.
var remindPaces = []int{0, 1, 2, 3, 7}

// remindHour is when a first reminder comes, until the user says.
const remindHour = 18

// remindPrefix starts the IDs of the reminders' notifications, before the
// item's ID.
const remindPrefix = "remind:"

// at is the reminder's time on day's date.
func (r Reminder) at(day time.Time) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d, r.Hour, r.Minute, 0, 0, day.Location())
}

// String says how often and from when, as the app shows it.
func (r Reminder) String() string {
	if r.Every <= 0 {
		return "Pas de rappel"
	}
	return paceLabel(r.Every) + ", à partir de " + clockLabel(r.Hour, r.Minute)
}

func paceLabel(every int) string {
	switch every {
	case 0:
		return "Pas de rappel"
	case 1:
		return "Tous les jours"
	case 7:
		return "Toutes les semaines"
	}
	return "Tous les " + itoa(every) + " jours"
}

// paceChoice is a pace as the dialog's segments say it.
func paceChoice(every int) string {
	switch every {
	case 0:
		return "Aucun"
	case 1:
		return "1 jour"
	case 7:
		return "1 semaine"
	}
	return itoa(every) + " jours"
}

// clockLabel writes a time of the day as French does: 18 h, 18 h 30.
func clockLabel(h, m int) string {
	if m == 0 {
		return itoa(h) + " h"
	}
	return fmt.Sprintf("%d h %02d", h, m)
}

// parseClock reads a time of the day: 18:30, 18h30, 18 h, 9.
func parseClock(text string) (h, m int, err error) {
	t := strings.NewReplacer(" ", "", "h", ":", "H", ":").Replace(strings.TrimSpace(text))
	hs, ms, _ := strings.Cut(t, ":")
	if h, err = strconv.Atoi(hs); err != nil || h < 0 || h > 23 {
		return 0, 0, fmt.Errorf("heure invalide : %q", text)
	}
	if ms != "" {
		if m, err = strconv.Atoi(ms); err != nil || m < 0 || m > 59 {
			return 0, 0, fmt.Errorf("heure invalide : %q", text)
		}
	}
	return h, m, nil
}

// setReminder gives the item a reminder, or takes it away with every 0.
// A reminder set anew counts from now.
func (it *Item) setReminder(every, hour, minute int, now time.Time) {
	if every <= 0 {
		it.Remind = Reminder{}
		return
	}
	since := it.Remind.Since
	if it.Remind.Every <= 0 || since.IsZero() {
		since = now
	}
	it.Remind = Reminder{Every: every, Hour: hour, Minute: minute, Since: since}
}

// ── When they come ──────────────────────────────────────────────────────

// remindNote is a reminder due: the item, what comes next in it, and for
// how many days nothing of it was checked, -1 if nothing ever was.
type remindNote struct {
	Item Item
	Next nextUp // none while the item's videos are not known
	Idle int
}

// dayKey is a day's date, as the reminders' log keeps it.
func dayKey(t time.Time) string { return t.Format(time.DateOnly) }

// daysBetween counts the days from from's date to to's, in to's time zone.
func daysBetween(from, to time.Time) int {
	y1, m1, d1 := from.In(to.Location()).Date()
	y2, m2, d2 := to.Date()
	// At noon in UTC, clear of the hours the clocks skip.
	a := time.Date(y1, m1, d1, 12, 0, 0, 0, time.UTC)
	b := time.Date(y2, m2, d2, 12, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

// remindersDue are the reminders to send at now, sent holding the day each
// item was last reminded: those of the items not done whose time of the
// day has come, nothing of which was checked for their pace's days, and
// which were not reminded today.
func remindersDue(lib *Library, sent map[string]string, now time.Time) []remindNote {
	today := dayKey(now)
	var out []remindNote
	for _, sp := range lib.Spaces {
		for _, it := range sp.Items {
			r := it.Remind
			if r.Every <= 0 || it.Done || sent[it.ID] == today || now.Before(r.at(now)) {
				continue
			}
			t := sp.Tracks[it.ID]
			last, idle := r.Since, -1
			if t != nil && !t.Last.IsZero() {
				last = t.Last
				idle = daysBetween(last, now)
			}
			if last.IsZero() {
				last = it.Added
			}
			if daysBetween(last, now) < r.Every {
				continue
			}
			n := remindNote{Item: *it, Idle: idle}
			if t != nil {
				next, ok := sp.nextIn(*it, t)
				if !ok {
					continue // all checked
				}
				n.Next = next
			}
			out = append(out, n)
		}
	}
	return out
}

// notice is the notification of a reminder.
func (n remindNote) notice() mygo.NotificationOptions {
	var b strings.Builder
	switch {
	case n.Idle < 0:
		b.WriteString("Rien de coché pour l'instant.")
	case n.Idle == 1:
		b.WriteString("Rien de coché depuis hier.")
	default:
		fmt.Fprintf(&b, "Rien de coché depuis %d jours.", n.Idle)
	}
	if n.Next.Title != "" {
		b.WriteString(" La suite : " + n.Next.Title)
		if n.Next.Length != "" {
			b.WriteString(" (" + n.Next.Length + ")")
		}
	}
	return mygo.NotificationOptions{ID: remindPrefix + n.Item.ID, Group: "remind", Title: n.Item.DisplayTitle(), Body: b.String()}
}

// ── Sending them ────────────────────────────────────────────────────────

// remindLog is what the reminders keep apart from the library: the day
// each item was last reminded, and whether the app asked yet to show
// notifications.
type remindLog struct {
	Asked bool              `json:"asked,omitempty"`
	Sent  map[string]string `json:"sent,omitempty"`
}

// reminders sends the reminders due, on a goroutine of its own, whether
// the window is open or not. It reads the library from its file, which
// the app and the MCP server keep up to date, and writes only its log.
type reminders struct {
	libPath string
	now     func() time.Time
	show    func(mygo.NotificationOptions) error
	mu      sync.Mutex
}

func newReminders(libPath string) *reminders {
	return &reminders{libPath: libPath, now: time.Now, show: func(o mygo.NotificationOptions) error {
		return mygo.NewNotification(o).Show()
	}}
}

func (r *reminders) logPath() string { return filepath.Join(filepath.Dir(r.libPath), "reminders.json") }

func (r *reminders) load() remindLog {
	var l remindLog
	if data, err := os.ReadFile(r.logPath()); err == nil {
		_ = json.Unmarshal(data, &l)
	}
	if l.Sent == nil {
		l.Sent = map[string]string{}
	}
	return l
}

func (r *reminders) save(l remindLog) {
	data, _ := json.MarshalIndent(l, "", "  ")
	_ = os.MkdirAll(filepath.Dir(r.logPath()), 0o755)
	_ = os.WriteFile(r.logPath(), data, 0o644)
}

// check sends the reminders due now. One the user refused notifications
// for counts as sent: it is not tried again before tomorrow.
func (r *reminders) check() {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	today := dayKey(now)
	l := r.load()
	before := maps.Clone(l.Sent)
	// Only today's matter.
	maps.DeleteFunc(l.Sent, func(_, day string) bool { return day != today })
	asked := l.Asked
	for _, n := range remindersDue(loadLibrary(r.libPath), l.Sent, now) {
		if err := r.show(n.notice()); err != nil && !errors.Is(err, mygo.ErrNotificationsDenied) {
			continue // tried again at the next check
		}
		l.Asked = true
		l.Sent[n.Item.ID] = today
	}
	if l.Asked != asked || !maps.Equal(l.Sent, before) {
		r.save(l)
	}
}

// run checks every minute, as long as the app runs.
func (r *reminders) run() {
	for {
		r.check()
		time.Sleep(time.Minute)
	}
}

// enabled follows the first reminder set: its notification asks the user
// to allow them now rather than when the first reminder comes. It tells
// whether they are refused.
func (r *reminders) enabled(title string, rem Reminder) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.load()
	if l.Asked {
		return nil
	}
	err := r.show(mygo.NotificationOptions{ID: "remind-on", Silent: true, Title: "Rappels activés",
		Body: "« " + title + " » : " + strings.ToLower(rem.String()) + ", si rien n'y est coché."})
	l.Asked = true
	r.save(l)
	return err
}

// remindTarget is what a click on an item's reminder opens: what comes
// next in it, from the Mac when ytpl downloaded it, else the item.
func remindTarget(lib *Library, local map[string]localVideo, itemID string) string {
	for _, sp := range lib.Spaces {
		it := sp.item(itemID)
		if it == nil {
			continue
		}
		t := sp.Tracks[itemID]
		if t == nil {
			return it.OpenURL()
		}
		next, ok := sp.nextIn(*it, t)
		if !ok {
			return it.OpenURL()
		}
		if v, ok := local[next.Key]; ok && isYouTube(it.Kind) {
			return v.Path
		}
		return next.URL
	}
	return ""
}

// openReminded opens what a reminder's notification was about, when it is
// clicked.
func openReminded(libPath, id string) {
	itemID, ok := strings.CutPrefix(id, remindPrefix)
	if !ok {
		return
	}
	if target := remindTarget(loadLibrary(libPath), localVideos(), itemID); target != "" {
		openExternal(target)
	}
}

// ── Setting them ────────────────────────────────────────────────────────

// startReminder opens the dialog of an item's reminder.
func (a *app) startReminder(id string) {
	sp := a.sp()
	it := sp.item(id)
	if it == nil {
		return
	}
	r := it.Remind
	a.paces = slices.Clone(remindPaces)
	if !slices.Contains(a.paces, r.Every) {
		a.paces = append(a.paces, r.Every)
		slices.Sort(a.paces)
	}
	a.remindPace.Set(slices.Index(a.paces, r.Every))
	h, m := r.Hour, r.Minute
	if r.Every <= 0 {
		// A new reminder comes when the others do.
		h, m = remindHour, 0
		for _, o := range sp.Items {
			if o.Remind.Every > 0 {
				h, m = o.Remind.Hour, o.Remind.Minute
				break
			}
		}
	}
	a.remindAt.Set(time.Date(2000, 1, 1, h, m, 0, 0, time.Local))
	a.reminding.Set(id)
}

// commitReminder sets the reminder the dialog shows.
func (a *app) commitReminder() {
	id, i := a.reminding.Peek(), a.remindPace.Peek()
	a.reminding.Set("")
	if i < 0 || i >= len(a.paces) {
		return
	}
	tm := a.remindAt.Peek()
	a.setReminder(id, a.paces[i], tm.Hour(), tm.Minute())
}

// setReminder gives an item a reminder, or takes it away with every 0.
func (a *app) setReminder(id string, every, hour, minute int) {
	var title string
	var had bool
	var r Reminder
	a.change(true, func(sp *Space) {
		it := sp.item(id)
		if it == nil {
			return
		}
		title, had = it.DisplayTitle(), it.Remind.Every > 0
		it.setReminder(every, hour, minute, time.Now())
		r = it.Remind
	})
	if r.Every <= 0 {
		if had {
			a.notify("bell", "Rappel retiré", "Annuler", a.undoLast)
		}
		return
	}
	a.notify("bell", r.String(), "", nil)
	if a.remind == nil || a.c == nil {
		return
	}
	rem, c := a.remind, a.c
	go func() {
		if errors.Is(rem.enabled(title, r), mygo.ErrNotificationsDenied) {
			c.Post(func() {
				a.notify("alert", "Notifications refusées à TubeShelf", "Réglages", func() {
					openExternal("x-apple.systempreferences:com.apple.Notifications-Settings.extension")
				})
			})
		}
		// One due already comes at once.
		rem.check()
	}()
}

// reminderDialog sets an item's reminder: how often, from what time.
func (a *app) reminderDialog() {
	ui.DialogFor(a.reminding, func(id string, panel ui.Element) {
		panel.Label("Rappel").Style(dialogPanel, s.Width(500)).Material(glass.Glass{Native: true})
		title := ""
		if it := a.sp().item(id); it != nil {
			title = it.DisplayTitle()
		}
		paces := a.paces
		pace := func() int {
			if i := a.remindPace.Get(); i >= 0 && i < len(paces) {
				return paces[i]
			}
			return 0
		}
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text("Rappel").Style(dialogTitle)
			ui.Text(title).Style(muted, small, oneLine)
		})
		labels := make([]string, len(paces))
		for i, p := range paces {
			labels[i] = paceChoice(p)
		}
		ui.Segmented(a.remindPace, labels...).FillEqually().Label("Fréquence")
		off := func() bool { return pace() <= 0 }
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.When(off, s.Opacity(0.4))).Children(func() {
			ui.Text("À partir de").Style(s.FontSize(bodySize))
			ui.TimeInput(a.remindAt).Label("Heure du rappel").Disabled(off)
		})
		ui.Text(func() string {
			at := clockLabel(a.remindAt.Get().Hour(), a.remindAt.Get().Minute())
			switch n := pace(); n {
			case 0:
				return "Choisis un rythme : si tu n'as rien coché ici depuis ce nombre de jours, TubeShelf t'envoie une notification."
			case 1:
				return "Chaque jour à partir de " + at + ", si tu n'as encore rien coché ici dans la journée. Une notification par jour au plus."
			case 7:
				return "À partir de " + at + ", si tu n'as rien coché ici depuis une semaine. Une notification par jour au plus, jusqu'à ce que tu t'y remettes."
			default:
				return "À partir de " + at + ", si tu n'as rien coché ici depuis " + itoa(n) + " jours. Une notification par jour au plus, jusqu'à ce que tu t'y remettes."
			}
		}).Style(muted, small, s.LineHeight(1.45))
		ui.Text("Les rappels arrivent tant que TubeShelf est ouvert, même fenêtre fermée.").Style(muted, small, s.LineHeight(1.45))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Annuler").Style(softCapsule).OnClick(func() { a.reminding.Set("") })
			ui.PrimaryButton("Enregistrer").Style(capsule).OnClick(a.commitReminder)
		})
		ui.Shortcut(ui.Cmd, ui.KeyEnter, a.commitReminder)
	})
}

// reminderLabel is what the menus and the preview say of an item's
// reminder.
func reminderLabel(r Reminder) string {
	if r.Every <= 0 {
		return "Rappel…"
	}
	return "Rappel : " + strings.ToLower(paceLabel(r.Every)) + "…"
}
