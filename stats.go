package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// What was watched: the entries checked and their lengths, by channel,
// tag or item, over all time or the last days.

type statGroup struct {
	Name    string
	Count   int
	Watched time.Duration
	Left    time.Duration
	Items   map[string]bool
}

type statDay struct {
	Count   int
	Watched time.Duration
}

// statsText writes what was watched in the spaces, by channel, tag or
// playlist; with days, only the checks of the last days, day by day.
func statsText(spaces []*Space, by string, days int, now time.Time) (string, error) {
	if by == "" {
		by = "channel"
	}
	if !slices.Contains([]string{"channel", "tag", "playlist"}, by) {
		return "", fmt.Errorf("by vaut channel, tag ou playlist, pas %q", by)
	}
	var since time.Time
	if days > 0 {
		y, m, d := now.Date()
		since = time.Date(y, m, d-days+1, 0, 0, 0, 0, now.Location())
	}

	// The same playlist kept in two spaces counts once: where it is
	// furthest along.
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

	groups := map[string]*statGroup{}
	perDay := map[string]*statDay{}
	var total statGroup
	undated := 0
	for _, key := range order {
		sp, it := best[key].sp, best[key].it
		t := sp.Tracks[it.ID]
		var names []string
		switch by {
		case "channel":
			names = []string{orDash(it.Channel)}
		case "tag":
			names = it.TagList()
			if len(names) == 0 {
				names = []string{"sans tag"}
			}
		case "playlist":
			names = []string{it.DisplayTitle()}
		}
		for _, e := range sp.entryList(it) {
			length := parseLength(e.Length)
			checked := sp.checked(it.ID, e.Key)
			at := t.At[e.Key]
			counts := checked
			if days > 0 && checked {
				if at.IsZero() {
					undated++
				}
				counts = !at.IsZero() && !at.Before(since)
			}
			for _, name := range names {
				g := groups[name]
				if g == nil {
					g = &statGroup{Name: name, Items: map[string]bool{}}
					groups[name] = g
				}
				switch {
				case counts:
					g.Count++
					g.Watched += length
					g.Items[it.ID] = true
				case !checked && best[key].done > 0:
					g.Left += length
				}
			}
			if counts {
				total.Count++
				total.Watched += length
				if days > 0 {
					day := at.In(now.Location()).Format("2006-01-02")
					if perDay[day] == nil {
						perDay[day] = &statDay{}
					}
					perDay[day].Count++
					perDay[day].Watched += length
				}
			}
		}
	}

	var list []*statGroup
	for _, g := range groups {
		if g.Count > 0 {
			list = append(list, g)
		}
	}
	slices.SortFunc(list, func(x, y *statGroup) int {
		return cmp.Or(cmp.Compare(y.Watched, x.Watched), cmp.Compare(y.Count, x.Count), strings.Compare(x.Name, y.Name))
	})

	label := map[string]string{"channel": "youtubeur", "tag": "tag", "playlist": "playlist"}[by]
	var b strings.Builder
	period := "depuis le début"
	if days > 0 {
		period = fmt.Sprintf("sur les %d derniers jours (depuis le %s)", days, since.Format("02/01/2006"))
	}
	fmt.Fprintf(&b, "Regardé %s, par %s\n", period, label)
	if len(list) == 0 {
		b.WriteString("Rien de coché.\n")
	}
	for _, g := range list {
		fmt.Fprintf(&b, "- %s : %d vidéo(s) · %s", g.Name, g.Count, orDash(minutes(g.Watched)))
		if g.Left > 0 {
			fmt.Fprintf(&b, " · reste %s", minutes(g.Left))
		}
		if by != "playlist" {
			fmt.Fprintf(&b, " · %d playlist(s)", len(g.Items))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "Total : %d vidéo(s) · %s\n", total.Count, orDash(minutes(total.Watched)))
	if days > 0 && len(perDay) > 0 {
		b.WriteString("\nPar jour :\n")
		var keys []string
		for k := range perDay {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			d, _ := time.Parse("2006-01-02", k)
			fmt.Fprintf(&b, "- %s : %d vidéo(s) · %s\n", d.Format("02/01/2006"), perDay[k].Count, orDash(minutes(perDay[k].Watched)))
		}
	}
	if undated > 0 {
		fmt.Fprintf(&b, "\n%d coche(s) sans date, faites avant que l'app garde la date de chaque vidéo, ne comptent pas sur une période.\n", undated)
	}
	return b.String(), nil
}
