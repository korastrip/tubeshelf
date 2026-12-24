package main

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The home page shows what comes next in the playlists, courses and
// certificates followed: in each, the first video or item not checked,
// the one checked last first.

const homeCount = 4

// nextUp is what comes next in an item: the entry to check, and what
// shows of it.
type nextUp struct {
	Item    Item
	Key     string // its check's key in the item's track
	Title   string
	Type    string // a lesson… constant; lessonVideo for YouTube's videos
	Context string // its module, or its course in a certificate
	Length  string
	Thumb   string
	URL     string
	Done    int
	Total   int
	Last    time.Time
}

// upNext is what comes next in the space's items not done, those checked
// last first, then the pinned and the last added, n at most.
func (sp *Space) upNext(n int) []nextUp {
	var out []nextUp
	for _, it := range sp.Items {
		t := sp.Tracks[it.ID]
		if it.Done || t == nil {
			continue
		}
		next, ok := sp.nextIn(*it, t)
		if !ok {
			continue
		}
		next.Done, next.Total = sp.progress(it.ID)
		next.Last = t.Last
		out = append(out, next)
	}
	slices.SortStableFunc(out, cmpNext)
	return out[:min(n, len(out))]
}

// cmpNext orders what comes next: the items checked last first, then the
// pinned and the last added.
func cmpNext(x, y nextUp) int {
	started := func(x nextUp) bool { return x.Done > 0 || !x.Last.IsZero() }
	switch {
	case started(x) != started(y):
		if started(x) {
			return -1
		}
		return 1
	case started(x):
		return y.Last.Compare(x.Last)
	case x.Item.Pinned != y.Item.Pinned:
		if x.Item.Pinned {
			return -1
		}
		return 1
	}
	return y.Item.Added.Compare(x.Item.Added)
}

// nextIn is the first entry of an item not checked, if one is.
func (sp *Space) nextIn(it Item, t *Track) (nextUp, bool) {
	next := nextUp{Item: it}
	for _, v := range t.Videos {
		if !sp.checked(it.ID, v.ID) {
			next.Key, next.Title, next.Type, next.Length = v.ID, v.Title, lessonVideo, v.Length
			next.Thumb = "https://i.ytimg.com/vi/" + v.ID + "/mqdefault.jpg"
			next.URL = "https://www.youtube.com/watch?v=" + v.ID + "&list=" + it.YTID
			return next, true
		}
	}
	lesson := func(slug, key, context string, l Lesson) (nextUp, bool) {
		next.Key, next.Title, next.Type, next.Length, next.Context = key, l.Name, l.Type, l.Length, context
		next.Thumb, next.URL = it.Thumb, lessonURL(slug, l)
		return next, true
	}
	for _, m := range t.Modules {
		for _, l := range m.Items {
			if !sp.checked(it.ID, l.ID) {
				return lesson(it.YTID, l.ID, m.Name, l)
			}
		}
	}
	for _, c := range t.Courses {
		for _, m := range c.Modules {
			for _, l := range m.Items {
				if key := c.itemKey(l.ID); !sp.checked(it.ID, key) {
					return lesson(c.Slug, key, c.Name+" · "+m.Name, l)
				}
			}
		}
		// A course whose modules are not known yet is one entry.
		if len(c.Modules) == 0 && !sp.checked(it.ID, c.Slug) {
			next.Key, next.Title, next.Type, next.Context = c.Slug, c.Name, lessonOther, "Cours du certificat"
			next.Thumb, next.URL = c.Photo, Ref{KindCourse, c.Slug}.URL()
			if next.Thumb == "" {
				next.Thumb = it.Thumb
			}
			return next, true
		}
	}
	return nextUp{}, false
}

// nextAfter is what follows a video played from an item: the next one not
// checked after it, else the first left in the item, else what comes next
// in the other items, in the home page's order.
func (sp *Space) nextAfter(itemID, videoID string) (nextUp, bool) {
	if it, t := sp.item(itemID), sp.Tracks[itemID]; it != nil && t != nil {
		i := slices.IndexFunc(t.Videos, func(v Video) bool { return v.ID == videoID })
		if next, ok := sp.nextIn(*it, &Track{Videos: t.Videos[i+1:]}); ok {
			return next, true
		}
		if next, ok := sp.nextIn(*it, t); ok && next.Key != videoID {
			return next, true
		}
	}
	for _, next := range sp.upNext(len(sp.Items)) {
		if next.Item.ID != itemID && next.Key != videoID {
			return next, true
		}
	}
	return nextUp{}, false
}

// homeView is the home page: what comes next, as cards.
func (a *app) homeView() {
	next := ui.NewMemoFunc(func() []nextUp { return a.space().upNext(homeCount) }, func(x, y []nextUp) bool {
		return slices.EqualFunc(x, y, func(p, q nextUp) bool { return p.Item.ID == q.Item.ID && p.Key == q.Key && p.Done == q.Done })
	})
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(8, pageInset, 24, pageInset)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
			ui.Text("À suivre").Style(s.FontSize(18), s.FontWeight(s.Semibold))
			ui.Show(func() bool { return len(next.Get()) == 0 }, func() {
				ui.Text("Coche une vidéo dans l'aperçu d'une playlist ou d'un cours :\nla suivante t'attendra ici.").
					Style(muted, s.LineHeight(1.5))
			}, func() {
				const gap, minW = 18, 220
				var wrap ui.Element
				ui.Row().Ref(&wrap).Style(s.Width(s.Fill), s.Wrap(true), s.GapX(gap), s.GapY(gap), s.Align(s.Start)).Children(func() {
					width := ui.NewMemo(func() float32 {
						w := wrap.Size().Get().Width
						n := float32(max(1, min(homeCount, int((w+gap)/(minW+gap)))))
						return (w-gap*(n-1))/n - 0.5
					})
					ui.For(next.Get, func(x nextUp) string { return x.Item.ID + "\x00" + x.Key }, func(x nextUp) {
						ui.Box().Style(s.Width(func() s.Length { return s.Px(width.Get()) }), s.NoShrink(true)).Children(func() {
							a.nextCard(x)
						})
					})
				})
			})
		})
	})
}

// openNext opens what comes next in an item, from the Mac when ytpl
// downloaded it.
func (a *app) openNext(x nextUp) {
	if isYouTube(x.Item.Kind) {
		a.openVideo(x.Item.ID, x.Key)
		return
	}
	a.openURL(x.URL)
}

// nextCard is what comes next in an item: its thumbnail, what it is in,
// its title and how far along the item is. A click on the thumbnail or
// the title opens it, from the Mac when ytpl downloaded it; its check
// checks it, and the next one takes its place.
func (a *app) nextCard(x nextUp) {
	local := func() bool {
		if !isYouTube(x.Item.Kind) {
			return false
		}
		_, ok := a.localPath(x.Key)
		return ok
	}
	open := func() { a.openNext(x) }
	openLabel := func() string {
		if local() {
			return "Lire depuis le Mac"
		}
		return "Ouvrir"
	}
	// The card stays as its item's reminder changes: what shows it reads
	// the item.
	remind := func() Reminder {
		if it := a.space().item(x.Item.ID); it != nil {
			return it.Remind
		}
		return Reminder{}
	}
	ui.Column().Style(s.Width(s.Fill), s.Radius(cardRadius), s.Overflow(s.Clip), s.Background(chipBg),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(0, 0, 0, 0.10)})).
		Label(x.Title).
		ContextMenu(func(m *ui.Menu) {
			if p, ok := a.peekLocal(x.Key); ok && isYouTube(x.Item.Kind) {
				m.Item("Lire depuis le Mac").OnClick(func() { a.playLocal(x.Item.ID, x.Key, p) })
				m.Item("Ouvrir sur YouTube").OnClick(func() { a.openURL(x.URL) })
			} else {
				m.Item("Ouvrir").OnClick(open)
			}
			m.Item("Aperçu de « " + x.Item.DisplayTitle() + " »").OnClick(func() { a.preview.Set(x.Item.ID) })
			r := ui.Untrack(remind)
			m.Item(reminderLabel(r)).Checked(r.Every > 0).OnClick(func() { a.startReminder(x.Item.ID) })
		}).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.AspectRatio(16.0/9), s.Background(thumbBg), s.Overflow(s.Clip), s.Cursor(s.CursorPointer)).
			Role(ui.RoleButton).Label(openLabel).Tooltip(openLabel).OnClick(open).Children(func() {
			if x.Thumb != "" {
				netimage.Image(x.Thumb, netimage.Options{MaxSide: 640}).Style(fill)
			}
			ui.Show(local, func() {
				ui.Row().Style(chip, s.Position(s.Absolute), s.Top(10), s.Left(10)).Children(func() {
					ui.Icon(icon("download")).Style(iconSm)
					ui.Text("Sur le Mac")
				})
			})
		})
		ui.Column().Style(s.Padding(12, 14, 14, 14), s.Gap(6)).Children(func() {
			// What it is in: a click shows its preview.
			ui.Text(x.Item.DisplayTitle()).Style(muted, s.FontSize(12), oneLine, s.Cursor(s.CursorPointer)).
				Tooltip("Aperçu").OnClick(func() { a.preview.Set(x.Item.ID) })
			ui.Row().Style(s.Gap(10), s.Align(s.Start)).Children(func() {
				ui.Text(x.Title).Style(s.FontSize(bodySize), s.FontWeight(s.Semibold), s.MaxLines(2), s.LineHeight(1.3), s.Grow(1), s.MinWidth(0),
					s.Cursor(s.CursorPointer)).OnClick(open)
				checkMark("Marquer comme fait", func() bool { return a.space().checked(x.Item.ID, x.Key) }, func() {
					a.toggleWatched(x.Item.ID, x.Key)
				})
			})
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				name, label := lessonKind(x.Type)
				if x.Item.Kind == KindPlaylist {
					name, label = "play", "Vidéo"
				}
				ui.Icon(icon(name)).Style(iconSm, muted).Tooltip(label)
				meta := x.Context
				if x.Length != "" {
					if meta != "" {
						meta += " · "
					}
					meta += x.Length
				}
				ui.Text(meta).Style(muted, s.FontSize(12), oneLine, s.Grow(1), s.MinWidth(0))
				ui.Show(func() bool { return remind().Every > 0 }, func() {
					ui.Icon(icon("bell")).Style(iconSm, muted).Label("Rappel").Tooltip(func() string { return remind().String() })
				})
				ui.Text(itoa(x.Done)+"/"+itoa(x.Total)).Style(muted, s.FontSize(12), s.FontFeatures("tnum"), s.NoShrink(true))
			})
			// How far along the item is.
			ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(2), s.Background(thumbBg), s.Overflow(s.Clip), s.Margin(2, 0, 0, 0)).Children(func() {
				p := float32(0)
				if x.Total > 0 {
					p = float32(x.Done) / float32(x.Total)
				}
				ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(p*100)), s.Background(accent))
			})
		})
	})
}
