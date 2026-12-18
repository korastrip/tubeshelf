package main

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// What the Statistiques window and the Wrapped show: every entry checked,
// with when, gathered from all the spaces, then summed up over a period.

// watch is an entry checked: a video, a lesson or a course.
type watch struct {
	At      time.Time // zero for the checks made before the app kept dates
	Length  time.Duration
	Title   string
	ItemID  string
	Item    string
	Kind    string
	Thumb   string
	Channel string
	Avatar  string
	Tags    []string
}

// collectWatches lists the entries checked in the spaces. The same item
// kept in two spaces counts once: where it is furthest along.
func collectWatches(spaces []*Space) []watch {
	type kept struct {
		sp   *Space
		it   *Item
		done int
	}
	best := map[string]kept{}
	var order []string
	for _, sp := range spaces {
		for _, it := range sp.Items {
			if sp.Tracks[it.ID] == nil {
				continue
			}
			key := it.Kind + ":" + it.YTID
			old, ok := best[key]
			if !ok {
				order = append(order, key)
			}
			if done, _ := sp.progress(it.ID); !ok || done > old.done {
				best[key] = kept{sp, it, done}
			}
		}
	}
	var out []watch
	for _, key := range order {
		sp, it := best[key].sp, best[key].it
		t := sp.Tracks[it.ID]
		for _, e := range sp.entryList(it) {
			if !sp.checked(it.ID, e.Key) {
				continue
			}
			out = append(out, watch{
				At: t.At[e.Key], Length: parseLength(e.Length), Title: e.Title,
				ItemID: it.ID, Item: it.DisplayTitle(), Kind: it.Kind, Thumb: it.Thumb,
				Channel: it.Channel, Avatar: it.Avatar, Tags: it.TagList(),
			})
		}
	}
	return out
}

// finishedItems are when the items marked done were, one per item.
func finishedItems(spaces []*Space) []time.Time {
	seen := map[string]bool{}
	var out []time.Time
	for _, sp := range spaces {
		for _, it := range sp.Items {
			key := it.Kind + ":" + it.YTID
			if !it.Done || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, it.DoneAt)
		}
	}
	return out
}

// Periods of the Statistiques window.
const (
	periodWeek  = "7j"
	periodMonth = "30j"
	periodYear  = "12m"
	periodAll   = "tout"
)

var periodLabels = []struct{ id, label string }{
	{periodWeek, "7 jours"}, {periodMonth, "30 jours"}, {periodYear, "12 mois"}, {periodAll, "Tout"},
}

// rank is a youtubeur, an item or a tag, and what of it was watched.
type rank struct {
	Name    string
	Image   string
	Count   int
	Watched time.Duration
}

// bucket is a bar of the activity chart: a day or a month.
type bucket struct {
	Label   string // under the bar, "" to leave it out
	Tip     string
	Count   int
	Watched time.Duration
}

// insight sums up the checks of a period.
type insight struct {
	From, To time.Time // From is zero over all time
	Count    int
	Watched  time.Duration
	Days     int // days with a check
	Finished int // items marked done
	Undated  int // checks without a date, counted over all time only

	Channels, Items, Tags []rank

	Hours    [24]int
	Weekdays [7]int // Monday first
	Buckets  []bucket

	BusiestDay     time.Time
	BusiestCount   int
	BusiestWatched time.Duration

	// Over all time, whatever the period: the days in a row with a check
	// up to today (or yesterday, today not over), and the most ever.
	Streak, BestStreak int
}

func dayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// periodStart is when a period starts, zero for all time.
func periodStart(period string, now time.Time) time.Time {
	today := dayOf(now)
	switch period {
	case periodWeek:
		return today.AddDate(0, 0, -6)
	case periodMonth:
		return today.AddDate(0, 0, -29)
	case periodYear:
		return time.Date(now.Year(), now.Month()-11, 1, 0, 0, 0, 0, now.Location())
	}
	return time.Time{}
}

// summarize sums up the checks from from (zero: all of them, those
// without a date too) up to now, by day for a span of days and by month
// otherwise.
func summarize(ws []watch, finished []time.Time, from, now time.Time, byMonth bool) insight {
	loc := now.Location()
	in := insight{From: from, To: now}
	in.Streak, in.BestStreak = streaks(ws, now)
	channels, items, tags := map[string]*rank{}, map[string]*rank{}, map[string]*rank{}
	add := func(m map[string]*rank, key, name, image string, w watch) {
		r := m[key]
		if r == nil {
			r = &rank{Name: name, Image: image}
			m[key] = r
		}
		if r.Image == "" {
			r.Image = image
		}
		r.Count++
		r.Watched += w.Length
	}
	days := map[time.Time]*bucket{}
	first := time.Time{}
	for _, w := range ws {
		if w.At.IsZero() {
			if !from.IsZero() {
				continue
			}
			in.Undated++
		} else if w.At.Before(from) || w.At.After(now) {
			continue
		}
		in.Count++
		in.Watched += w.Length
		if w.Channel != "" && !isCoursera(w.Kind) {
			add(channels, w.Channel, w.Channel, w.Avatar, w)
		}
		add(items, w.ItemID, w.Item, w.Thumb, w)
		for _, t := range w.Tags {
			add(tags, strings.ToLower(t), t, "", w)
		}
		if w.At.IsZero() {
			continue
		}
		at := w.At.In(loc)
		if first.IsZero() || at.Before(first) {
			first = at
		}
		in.Hours[at.Hour()]++
		in.Weekdays[(int(at.Weekday())+6)%7]++
		d := dayOf(at)
		if days[d] == nil {
			days[d] = &bucket{}
		}
		days[d].Count++
		days[d].Watched += w.Length
	}
	in.Days = len(days)
	for d, b := range days {
		if b.Count > in.BusiestCount || b.Count == in.BusiestCount && (b.Watched > in.BusiestWatched || b.Watched == in.BusiestWatched && d.Before(in.BusiestDay)) {
			in.BusiestDay, in.BusiestCount, in.BusiestWatched = d, b.Count, b.Watched
		}
	}
	for _, at := range finished {
		if !at.IsZero() && !at.Before(from) && !at.After(now) || from.IsZero() {
			in.Finished++
		}
	}
	in.Channels, in.Items, in.Tags = ranked(channels), ranked(items), ranked(tags)

	// The bars: from the period's start, or the first dated check over all
	// time, to now.
	start := from
	if start.IsZero() {
		start = first
	}
	if start.IsZero() {
		return in
	}
	start = start.In(loc)
	if byMonth {
		m := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, loc)
		// Over all time, a few months at least, so that a bar is not the
		// whole width.
		if early := time.Date(now.Year(), now.Month()-5, 1, 0, 0, 0, 0, loc); m.After(early) {
			m = early
		}
		for ; !m.After(now); m = m.AddDate(0, 1, 0) {
			b := bucket{Label: monthShort[m.Month()-1], Tip: monthNames[m.Month()-1] + " " + itoa(m.Year())}
			if m.Month() == time.January {
				b.Label += " " + itoa(m.Year()%100)
			}
			for d, x := range days {
				if d.Year() == m.Year() && d.Month() == m.Month() {
					b.Count += x.Count
					b.Watched += x.Watched
				}
			}
			in.Buckets = append(in.Buckets, b)
		}
		return in
	}
	n := 0
	for d := dayOf(start); !d.After(now); d = d.AddDate(0, 0, 1) {
		b := bucket{Tip: frenchDate(d)}
		if x := days[d]; x != nil {
			b.Count, b.Watched = x.Count, x.Watched
		}
		in.Buckets = append(in.Buckets, b)
		n++
	}
	// Under seven bars, each its weekday; under thirty, a day in five.
	for i := range in.Buckets {
		d := dayOf(start).AddDate(0, 0, i)
		switch {
		case n <= 7:
			in.Buckets[i].Label = weekdayShort[(int(d.Weekday())+6)%7]
		case (n-1-i)%5 == 0:
			in.Buckets[i].Label = itoa(d.Day())
		}
	}
	return in
}

// ranked orders by time watched, then by count, then by name.
func ranked(m map[string]*rank) []rank {
	var out []rank
	for _, r := range m {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(x, y rank) int {
		return cmp.Or(cmp.Compare(y.Watched, x.Watched), cmp.Compare(y.Count, x.Count), strings.Compare(fold(x.Name), fold(y.Name)))
	})
	return out
}

// streaks are the days in a row with a check up to today, or up to
// yesterday when today has none yet, and the most ever.
func streaks(ws []watch, now time.Time) (current, best int) {
	days := map[time.Time]bool{}
	for _, w := range ws {
		if !w.At.IsZero() {
			days[dayOf(w.At.In(now.Location()))] = true
		}
	}
	var list []time.Time
	for d := range days {
		list = append(list, d)
	}
	slices.SortFunc(list, func(x, y time.Time) int { return x.Compare(y) })
	run := 0
	for i, d := range list {
		if i > 0 && sameDay(list[i-1].AddDate(0, 0, 1), d) {
			run++
		} else {
			run = 1
		}
		best = max(best, run)
	}
	d := dayOf(now)
	if !days[d] {
		d = d.AddDate(0, 0, -1)
	}
	for days[d] {
		current++
		d = d.AddDate(0, 0, -1)
	}
	return current, best
}

func sameDay(x, y time.Time) bool {
	return x.Year() == y.Year() && x.YearDay() == y.YearDay()
}

var (
	monthNames   = []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
	monthShort   = []string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}
	weekdayNames = []string{"lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi", "dimanche"}
	weekdayShort = []string{"lun.", "mar.", "mer.", "jeu.", "ven.", "sam.", "dim."}
)

// frenchDate writes a day as "mercredi 17 décembre".
func frenchDate(d time.Time) string {
	return weekdayNames[(int(d.Weekday())+6)%7] + " " + itoa(d.Day()) + " " + monthNames[d.Month()-1]
}

// bigNumber writes a count with a thin space between thousands: 12 345.
func bigNumber(n int) string {
	s := itoa(n)
	if n < 10000 && n > -10000 {
		return s
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteString("\u202f")
		}
		b.WriteRune(r)
	}
	return b.String()
}

// favoriteHour is the hour with the most checks, -1 without any.
func (in insight) favoriteHour() int {
	h, n := -1, 0
	for i, c := range in.Hours {
		if c > n {
			h, n = i, c
		}
	}
	return h
}

// favoriteWeekday is the day of the week with the most checks, Monday
// first, -1 without any.
func (in insight) favoriteWeekday() int {
	d, n := -1, 0
	for i, c := range in.Weekdays {
		if c > n {
			d, n = i, c
		}
	}
	return d
}

// persona is what the hour most watched says of the one watching.
func persona(hour int) (name, line string) {
	switch {
	case hour >= 5 && hour < 11:
		return "Lève-tôt", "Les vidéos avec le café du matin."
	case hour >= 11 && hour < 14:
		return "Pause déj", "Une vidéo entre deux bouchées."
	case hour >= 14 && hour < 18:
		return "Aprèm studieuse", "L'après-midi, c'est le moment d'apprendre."
	case hour >= 18 && hour < 23:
		return "Soirée tranquille", "Le soir, le canapé et une playlist."
	}
	return "Oiseau de nuit", "Quand tout le monde dort, toi tu regardes."
}
