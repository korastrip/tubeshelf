package main

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Following a playlist: its videos, with a check for each one watched, so
// that its card shows how far along it is.

// Video is one of a playlist's videos.
type Video struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Length string `json:"length,omitempty"`
}

// Track is what the app knows of a playlist's videos, and which were
// watched.
type Track struct {
	Videos  []Video  `json:"videos"`
	Watched []string `json:"watched,omitempty"`
	// At is when each entry of Watched was checked; those checked before
	// it was kept have none.
	At      map[string]time.Time `json:"at,omitempty"`
	Fetched time.Time            `json:"fetched"`
	// Last is when an entry was checked last: the home page shows first
	// what comes next in the items followed last.
	Last time.Time `json:"last,omitzero"`
	// Originals says the titles are as written, not translated: tracks
	// fetched before are fetched again.
	Originals bool `json:"originals,omitempty"`
	// Modules are a Coursera course's, whose items Watched checks.
	Modules []Module `json:"modules,omitempty"`
	// Courses are a Coursera program's, whose slugs Watched checks.
	Courses []ProgramCourse `json:"courses,omitempty"`
}

func (t *Track) watched(id string) bool { return slices.Contains(t.Watched, id) }

// entries are what may be checked: a playlist's videos, a course's items
// or a program's courses.
func (t *Track) entries() []string {
	var out []string
	for _, v := range t.Videos {
		out = append(out, v.ID)
	}
	for _, m := range t.Modules {
		for _, l := range m.Items {
			out = append(out, l.ID)
		}
	}
	for _, c := range t.Courses {
		out = append(out, c.entries()...)
	}
	return out
}

// entries are what can be checked in a program's course: its items, once
// its modules are known, else the course itself.
func (c ProgramCourse) entries() []string {
	var out []string
	for _, m := range c.Modules {
		for _, l := range m.Items {
			out = append(out, c.itemKey(l.ID))
		}
	}
	if len(out) == 0 {
		out = append(out, c.Slug)
	}
	return out
}

// itemKey is how a program keeps the check of an item of one of its
// courses: items are only told apart within their course.
func (c ProgramCourse) itemKey(id string) string { return c.Slug + "/" + id }

// checked tells whether an entry of an item is checked: a program's course
// is also when the course, kept in the space, is done.
func (sp *Space) checked(itemID, entry string) bool {
	t := sp.Tracks[itemID]
	if t == nil {
		return false
	}
	if t.watched(entry) {
		return true
	}
	if len(t.Courses) > 0 {
		// A course kept in the space and done has all its items done.
		slug, _, _ := strings.Cut(entry, "/")
		if it := sp.has(KindCourse, slug); it != nil && it.Done {
			return true
		}
	}
	return false
}

// courseDone tells whether all of a program's course is checked.
func (sp *Space) courseDone(itemID string, c ProgramCourse) bool {
	for _, e := range c.entries() {
		if !sp.checked(itemID, e) {
			return false
		}
	}
	return true
}

// progress is how many of an item's videos were watched, of how many.
func (sp *Space) progress(id string) (done, total int) {
	t := sp.Tracks[id]
	if t == nil {
		return 0, 0
	}
	all := t.entries()
	for _, e := range all {
		if sp.checked(id, e) {
			done++
		}
	}
	return done, len(all)
}

// rollDigits has a count's digits roll to their new value, up as it
// grows and down as it falls, as an odometer's.
var rollDigits = ui.ContentTransition{Numeric: true, Animation: ui.Smooth}

// percent is how far along a followed playlist is, once a video of it
// is checked.
func (sp *Space) percent(id string) (int, bool) {
	done, total := sp.progress(id)
	if done == 0 || total == 0 {
		return 0, false
	}
	return done * 100 / total, true
}

// A playlist's page lists its first hundred videos, each a "lockup".
var (
	reLockupID     = regexp.MustCompile(`"contentId":"([A-Za-z0-9_-]{11})","contentType":"LOCKUP_CONTENT_TYPE_VIDEO"`)
	reLockupTitle  = regexp.MustCompile(`"lockupMetadataViewModel":\{"title":\{"content":"((?:[^"\\]|\\.)*)"`)
	reLockupLength = regexp.MustCompile(`"thumbnailBadgeViewModel":\{"text":"((?:[^"\\]|\\.)*)"`)
)

// PlaylistVideos lists the videos of a playlist, as its page shows them
// (the first hundred), each with its own title: the page gives the titles
// their creators translated into the reader's language, so it is read in
// two, and a title differing between them is asked of oEmbed, which
// gives it as it was written.
func (y *YouTube) PlaylistVideos(ctx context.Context, listID string) ([]Video, error) {
	u := y.pageURL(Ref{KindPlaylist, listID}.URL())
	page, code, err := y.getIn(ctx, u, "fr")
	if err != nil {
		return nil, err
	}
	if code != 200 {
		return nil, ErrUnavailable
	}
	out := lockups(page)
	other := map[string]string{}
	if page, code, err := y.getIn(ctx, u, "en"); err == nil && code == 200 {
		for _, v := range lockups(page) {
			other[v.ID] = v.Title
		}
	}
	var wg sync.WaitGroup
	for i := range out {
		if t, ok := other[out[i].ID]; ok && t == out[i].Title {
			continue
		}
		wg.Add(1)
		go func(v *Video) {
			defer wg.Done()
			if m, err := y.Fetch(ctx, Ref{KindVideo, v.ID}); err == nil && m.Title != "" {
				v.Title = m.Title
			}
		}(&out[i])
	}
	wg.Wait()
	return out, nil
}

// lockups reads the videos a playlist's page lists.
func lockups(page []byte) []Video {
	var out []Video
	seen := map[string]bool{}
	for _, chunk := range strings.Split(string(page), `{"lockupViewModel":`)[1:] {
		id := reLockupID.FindStringSubmatch(chunk)
		if id == nil || seen[id[1]] {
			continue
		}
		seen[id[1]] = true
		v := Video{ID: id[1]}
		if m := reLockupTitle.FindStringSubmatch(chunk); m != nil {
			v.Title = unescapeJSON(m[1])
		}
		if m := reLockupLength.FindStringSubmatch(chunk); m != nil {
			v.Length = unescapeJSON(m[1])
		}
		out = append(out, v)
	}
	return out
}

// loadTrack fetches the videos of a playlist, keeping what was watched.
// They are kept with the library: the preview fetches them only the first
// time, and again when asked to.
func (a *app) loadTrack(itemID string) {
	it := a.sp().item(itemID)
	if it == nil || (it.Kind != KindPlaylist && !isCoursera(it.Kind)) || a.c == nil || a.tracking.PeekHas(itemID) {
		return
	}
	a.tracking.Add(itemID)
	listID, c := it.YTID, a.c
	if isCoursera(it.Kind) {
		ref := Ref{it.Kind, it.YTID}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			m, err := fetchRef(ctx, a.yt, a.cr, ref)
			c.Post(func() {
				a.tracking.Delete(itemID)
				if err != nil || m.Outline == nil || (len(m.Outline.Modules) == 0 && len(m.Outline.Courses) == 0) {
					a.notify("alert", "Impossible de charger le contenu sur Coursera", "", nil)
					return
				}
				a.change(false, func(sp *Space) {
					if sp.item(itemID) != nil {
						sp.keepOutline(itemID, m.Outline)
					}
				})
			})
		}()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		videos, err := a.yt.PlaylistVideos(ctx, listID)
		c.Post(func() {
			a.tracking.Delete(itemID)
			if err != nil || len(videos) == 0 {
				a.notify("alert", "Impossible de charger les vidéos", "", nil)
				return
			}
			a.change(false, func(sp *Space) {
				if sp.item(itemID) == nil {
					return
				}
				if sp.Tracks == nil {
					sp.Tracks = map[string]*Track{}
				}
				t := sp.Tracks[itemID]
				if t == nil {
					t = &Track{}
					sp.Tracks[itemID] = t
				}
				t.Videos, t.Fetched, t.Originals = videos, time.Now(), true
			})
		})
	}()
}

// setWatched checks entries of an item, or unchecks them. All checked,
// the item is done; one unchecked, it is not any more, and neither is a
// program's course kept in the space. It tells whether the item was just
// finished.
func (sp *Space) setWatched(itemID string, keys []string, on bool, now time.Time) bool {
	t, it := sp.Tracks[itemID], sp.item(itemID)
	if t == nil || it == nil || len(keys) == 0 {
		return false
	}
	if !on {
		t.Watched = slices.DeleteFunc(t.Watched, func(id string) bool { return slices.Contains(keys, id) })
		for _, k := range keys {
			delete(t.At, k)
			if len(t.Courses) > 0 {
				slug, _, _ := strings.Cut(k, "/")
				if co := sp.has(KindCourse, slug); co != nil {
					co.Done = false
				}
			}
		}
		it.Done = false
		return false
	}
	for _, k := range keys {
		if t.watched(k) {
			continue
		}
		t.Watched = append(t.Watched, k)
		if t.At == nil {
			t.At = map[string]time.Time{}
		}
		t.At[k] = now
	}
	t.Last = now
	if done, total := sp.progress(itemID); done == total && !it.Done {
		it.Done, it.DoneAt = true, now
		return true
	}
	return false
}

// finishedLabel is what the toast says of an item just finished.
func finishedLabel(kind string) string {
	switch kind {
	case KindPlaylist:
		return "Playlist terminée"
	case KindCourse:
		return "Cours terminé"
	}
	return "Certificat terminé"
}

// toggleWatched checks a video, or unchecks it.
func (a *app) toggleWatched(itemID, videoID string) { a.toggleIn(a.lib.Active, itemID, videoID) }

// toggleIn is toggleWatched in a space, shown or not.
func (a *app) toggleIn(spaceID, itemID, videoID string) {
	finished := ""
	a.change(true, func(*Space) {
		sp := a.lib.space(spaceID)
		if sp == nil {
			return
		}
		if it := sp.item(itemID); it != nil && sp.setWatched(itemID, []string{videoID}, !sp.checked(itemID, videoID), time.Now()) {
			finished = finishedLabel(it.Kind)
		}
	})
	if finished != "" && a.c != nil {
		a.notify("check", finished, "", nil)
	}
}

// toggleCourse checks all the items of a program's course, or unchecks
// them all when they all were.
func (a *app) toggleCourse(itemID, slug string) {
	finished := false
	a.change(true, func(sp *Space) {
		t := sp.Tracks[itemID]
		if t == nil {
			return
		}
		i := slices.IndexFunc(t.Courses, func(c ProgramCourse) bool { return c.Slug == slug })
		if i < 0 {
			return
		}
		c := t.Courses[i]
		finished = sp.setWatched(itemID, c.entries(), !sp.courseDone(itemID, c), time.Now())
	})
	if finished && a.c != nil {
		a.notify("check", "Certificat terminé", "", nil)
	}
}

// openVideo plays a video from the Mac when ytpl downloaded it, else
// opens it on YouTube.
func (a *app) openVideo(itemID, videoID string) {
	if p, ok := a.peekLocal(videoID); ok {
		a.playLocal(itemID, videoID, p)
		return
	}
	a.openYouTube(itemID, videoID)
}

// openYouTube opens a video of a playlist on YouTube, in the playlist.
func (a *app) openYouTube(itemID, videoID string) {
	if it := a.sp().item(itemID); it != nil {
		a.openURL("https://www.youtube.com/watch?v=" + videoID + "&list=" + it.YTID)
	}
}

// trackView lists a playlist's videos, each with its check, under how far
// along it is. A click on a title plays the video from the Mac if it was
// downloaded, else opens it in the playlist on YouTube; the button by its
// length downloads it.
func (a *app) trackView(itemID string) {
	track := func() *Track { return a.space().Tracks[itemID] }
	ui.Column().Style(s.Gap(10), s.Grow(1), s.MinHeight(0), s.Height(0)).Children(func() {
		// Its title and count in the rows' columns: the check's and the
		// length's.
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(0, 10, 4, 10), s.NoShrink(true)).Children(func() {
			ui.Text("Vidéos").Style(s.FontSize(bodySize), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0), oneLine)
			ui.Text(func() string {
				done, total := a.space().progress(itemID)
				if total == 0 {
					return ""
				}
				p, _ := a.space().percent(itemID)
				return itoa(done) + "/" + itoa(total) + " · " + itoa(p) + " %"
			}).Style(s.FontFeatures("tnum")).ContentTransition(rollDigits).Style(muted, s.FontSize(12.5), s.NoShrink(true))
			// Fetching again, for a playlist that changed on YouTube.
			fetching := func() bool { return a.tracking.Has(itemID) }
			ui.Button("").Label("Recharger les vidéos").Tooltip("Recharger les vidéos").Style(miniBtn, muted).
				Disabled(fetching).OnClick(func() { a.loadTrack(itemID) }).Children(func() {
				ui.Show(fetching, func() { ui.Spinner().Style(iconSm) }, func() { ui.Icon(icon("refresh")).Style(iconSm) })
			})
		})
		ui.Show(func() bool { return track() == nil }, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 10)).Children(func() {
				ui.Spinner()
				ui.Text("Chargement des vidéos…").Style(muted, s.FontSize(12.5))
			})
		}, func() {
			ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Grow(1), s.Height(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.For(func() []Video {
						if t := track(); t != nil {
							return t.Videos
						}
						return nil
					}, func(v Video) string { return v.ID }, func(v Video) {
						seen := func() bool { t := track(); return t != nil && t.watched(v.ID) }
						ui.Row().Style(s.Cursor(s.CursorPointer), s.Gap(12), s.Padding(0, 10), s.Height(38), s.Radius(innerRadius-10), s.Align(s.Center),
							s.Hover(s.Background(hoverBg))).Children(func() {
							// The check.
							ui.Box().Style(s.Width(18), s.Height(18), s.Radius(9), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
								s.Cursor(s.CursorPointer), s.BorderWidth(1.5), s.BorderColor(textMuted),
								s.When(seen, s.Background(accent), s.BorderColor(accent)),
								ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true})).
								Role(ui.RoleCheckBox).Label(v.Title).Checked(seen).
								OnClick(func() { a.toggleWatched(itemID, v.ID) }).Children(func() {
								ui.Icon(icon("check")).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.AccentText),
									s.Opacity(func() float32 {
										if seen() {
											return 1
										}
										return 0
									}))
							})
							ui.Text(v.Title).Style(s.FontSize(bodySize), oneLine, s.Grow(1), s.MinWidth(0), s.Cursor(s.CursorPointer),
								s.When(seen, s.TextColor(textMuted))).
								OnClick(func() { a.openVideo(itemID, v.ID) })
							ui.Text(v.Length).Style(muted, s.FontSize(12), s.FontFeatures("tnum"), s.NoShrink(true))
							a.downloadButton(itemID, v)
						})
					})
				})
			})
		})
	})
}
