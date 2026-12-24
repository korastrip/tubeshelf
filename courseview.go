package main

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The preview of a Coursera course lists its modules, each opening on its
// items with their checks; a program's lists its courses, each opening on
// its modules, and added to the space as a course in a click.

// lessonKinds are the icon and the name of each type of item.
var lessonKinds = map[string]struct{ icon, label string }{
	lessonVideo:   {"play", "Vidéo"},
	lessonReading: {"book", "Lecture"},
	lessonQuiz:    {"quiz", "Quiz ou devoir"},
	lessonLab:     {"lab", "Exercice pratique"},
	lessonOther:   {"dot", "Activité"},
}

func lessonKind(t string) (string, string) {
	k, ok := lessonKinds[t]
	if !ok {
		k = lessonKinds[lessonOther]
	}
	return k.icon, k.label
}

// checkMark is the round check of a video, an item or a course.
func checkMark(label string, seen func() bool, onClick func()) {
	ui.Box().Style(s.Width(18), s.Height(18), s.Radius(9), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.BorderWidth(1.5), s.BorderColor(textMuted),
		s.When(seen, s.Background(accent), s.BorderColor(accent)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true})).
		Role(ui.RoleCheckBox).Label(label).Checked(seen).
		OnClick(onClick).Children(func() {
		ui.Icon(icon("check")).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.AccentText),
			s.Opacity(func() float32 {
				if seen() {
					return 1
				}
				return 0
			}))
	})
}

// chevron is the arrow of a row that opens, in the checks' column.
func (a *app) chevron(key string) {
	ui.Box().Style(s.Width(18), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Icon(icon("chev")).Style(s.Width(12), s.Height(12), muted, s.Dynamic(func() s.Attr {
			if a.expanded.Has(key) {
				return s.Rotate(90)
			}
			return s.Attr{}
		}), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
	})
}

// wellHeader is the title of a preview's list, how far along it is, and
// the button fetching it again.
func (a *app) wellHeader(itemID, title, reload string) {
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(0, 10, 4, 10), s.NoShrink(true)).Children(func() {
		ui.Text(title).Style(s.FontSize(bodySize), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0), oneLine)
		ui.Text(func() string {
			done, total := a.space().progress(itemID)
			if total == 0 {
				return ""
			}
			p, _ := a.space().percent(itemID)
			return itoa(done) + "/" + itoa(total) + " · " + itoa(p) + " %"
		}).Style(s.FontFeatures("tnum")).ContentTransition(rollDigits).Style(muted, s.FontSize(12.5), s.NoShrink(true))
		fetching := func() bool { return a.tracking.Has(itemID) }
		ui.Button("").Label(reload).Tooltip(reload).Style(miniBtn, muted).
			Disabled(fetching).OnClick(func() { a.loadTrack(itemID) }).Children(func() {
			ui.Show(fetching, func() { ui.Spinner().Style(iconSm) }, func() { ui.Icon(icon("refresh")).Style(iconSm) })
		})
	})
}

// loadingRow says a list is on its way.
func loadingRow(text string) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(6, 10)).Children(func() {
		ui.Spinner()
		ui.Text(text).Style(muted, s.FontSize(12.5))
	})
}

// wellRow is a row of a preview's list, as the playlists' videos.
var wellRow = s.Of(s.Gap(12), s.Padding(0, 10), s.Height(38), s.Radius(innerRadius-10), s.Align(s.Center), s.Hover(s.Background(hoverBg)))

// courseView lists a course's modules; each opens on its items, with
// their checks. A click on an item opens it on Coursera.
func (a *app) courseView(itemID, slug string) {
	track := func() *Track { return a.space().Tracks[itemID] }
	ui.Column().Style(s.Gap(10), s.Grow(1), s.MinHeight(0), s.Height(0)).Children(func() {
		a.wellHeader(itemID, "Modules", "Recharger le cours")
		ui.Show(func() bool { t := track(); return t == nil || len(t.Modules) == 0 }, func() {
			loadingRow("Chargement du cours…")
		}, func() {
			ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Grow(1), s.Height(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.For(func() []Module {
						if t := track(); t != nil {
							return t.Modules
						}
						return nil
					}, func(m Module) string { return m.ID + "\x00" + itoa(len(m.Items)) }, func(m Module) {
						key := itemID + "/" + m.ID
						ui.Row().Style(wellRow, s.Cursor(s.CursorPointer)).Label(m.Name).OnClick(func() { a.expanded.Toggle(key) }).Children(func() {
							a.chevron(key)
							ui.Text(m.Name).Style(s.FontSize(bodySize), s.FontWeight(s.Semibold), oneLine, s.Grow(1))
							ui.Text(func() string {
								sp, n := a.space(), 0
								for _, l := range m.Items {
									if sp.checked(itemID, l.ID) {
										n++
									}
								}
								return itoa(n) + "/" + itoa(len(m.Items))
							}).Style(muted, s.FontSize(12), s.FontFeatures("tnum"), s.NoShrink(true))
						})
						ui.Show(func() bool { return a.expanded.Has(key) }, func() {
							for _, l := range m.Items {
								a.lessonRow(itemID, slug, l.ID, l, 0)
							}
						})
					})
				})
			})
		})
	})
}

// lessonRow is an item of a course: its check, its type, its name and how
// long it takes. key is its check's in the item's track; depth how far in
// a program's tree it is.
func (a *app) lessonRow(itemID, slug, key string, l Lesson, depth int) {
	seen := func() bool { return a.space().checked(itemID, key) }
	name, label := lessonKind(l.Type)
	ui.Row().Style(wellRow, indent(depth)).Children(func() {
		checkMark(l.Name, seen, func() { a.toggleWatched(itemID, key) })
		ui.Icon(icon(name)).Style(iconSm, muted).Tooltip(label)
		ui.Text(l.Name).Style(s.FontSize(bodySize), oneLine, s.Grow(1), s.MinWidth(0), s.Cursor(s.CursorPointer),
			s.When(seen, s.TextColor(textMuted))).
			Tooltip(label).
			OnClick(func() { a.openURL(lessonURL(slug, l)) })
		ui.Text(l.Length).Style(muted, s.FontSize(12), s.FontFeatures("tnum"), s.NoShrink(true))
	})
}

// indent moves a row of a tree in by its depth: one step is a check's
// width and the gap after it, so that a row starts under its parent's
// name.
func indent(depth int) s.Attr {
	return s.Padding(0, 10, 0, float32(10+depth*(18+12)))
}

// openURL opens a link in the browser, with the window closed too.
func (a *app) openURL(u string) {
	if !a.windowOpen() {
		openExternal(u)
		return
	}
	a.c.OpenURL(u)
}

// programView lists a program's courses, in their order, each with its
// check: one opens on its modules, or is added to the space as a course.
func (a *app) programView(itemID string) {
	track := func() *Track { return a.space().Tracks[itemID] }
	ui.Column().Style(s.Gap(10), s.Grow(1), s.MinHeight(0), s.Height(0)).Children(func() {
		a.wellHeader(itemID, "Cours", "Recharger le certificat")
		ui.Show(func() bool { t := track(); return t == nil || len(t.Courses) == 0 }, func() {
			loadingRow("Chargement des cours…")
		}, func() {
			ui.ScrollView().Scrollbars(false).Style(s.MinHeight(0), s.Grow(1), s.Height(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.For(func() []ProgramCourse {
						if t := track(); t != nil {
							return t.Courses
						}
						return nil
					}, func(c ProgramCourse) string { return c.Slug }, func(c ProgramCourse) {
						a.programCourse(itemID, c)
					})
				})
			})
		})
	})
}

// programCourse is a course of a program, with its check for all its
// items: opened, its modules, each opening on its items with theirs.
func (a *app) programCourse(itemID string, c ProgramCourse) {
	key := itemID + "/" + c.Slug
	course := func() ProgramCourse {
		if t := a.space().Tracks[itemID]; t != nil {
			for _, pc := range t.Courses {
				if pc.Slug == c.Slug {
					return pc
				}
			}
		}
		return c
	}
	modules := func() []Module { return course().Modules }
	seen := func() bool { return a.space().courseDone(itemID, course()) }
	toggle := func() {
		a.expanded.Toggle(key)
		if a.expanded.PeekHas(key) && len(ui.Untrack(modules)) == 0 {
			a.loadProgramCourse(itemID, c.Slug)
		}
	}
	kept := func() *Item { return a.space().has(KindCourse, c.Slug) }
	// The check apart, the row opens: a click on the check is the check's.
	ui.Row().Style(wellRow).Children(func() {
		ui.Box().Style(s.Cursor(s.CursorPointer), s.NoShrink(true)).Label("Ouvrir").OnClick(toggle).Children(func() { a.chevron(key) })
		checkMark(c.Name, seen, func() { a.toggleCourse(itemID, c.Slug) })
		ui.Text(c.Name).Style(s.FontSize(bodySize), s.FontWeight(s.Semibold), oneLine, s.Grow(1), s.MinWidth(0), s.Cursor(s.CursorPointer),
			s.When(seen, s.TextColor(textMuted))).OnClick(toggle)
		ui.Text(func() string {
			pc, sp, n := course(), a.space(), 0
			if len(pc.Modules) == 0 {
				return ""
			}
			entries := pc.entries()
			for _, e := range entries {
				if sp.checked(itemID, e) {
					n++
				}
			}
			return itoa(n) + "/" + itoa(len(entries))
		}).Style(muted, s.FontSize(12), s.FontFeatures("tnum"), s.NoShrink(true))
		// Kept in the space, the course's own preview; else, added.
		ui.Show(func() bool { return kept() != nil }, func() {
			ui.Button("").Label("Aperçu du cours").Tooltip("Aperçu du cours").Style(miniBtn, muted).
				OnClick(func() {
					if it := a.sp().has(KindCourse, c.Slug); it != nil {
						a.preview.Set(it.ID)
					}
				}).Children(func() { ui.Icon(icon("school")).Style(iconSm) })
		}, func() {
			ui.Button("").Label("Ajouter comme cours").Tooltip("Ajouter comme cours").Style(miniBtn, muted).
				OnClick(func() { a.addProgramCourse(itemID, c) }).Children(func() { ui.Icon(icon("plus")).Style(iconSm) })
		})
		ui.Button("").Label("Ouvrir sur Coursera").Tooltip("Ouvrir sur Coursera").Style(miniBtn, muted).
			OnClick(func() { a.openURL(Ref{KindCourse, c.Slug}.URL()) }).Children(func() { ui.Icon(icon("external")).Style(iconSm) })
	})
	ui.Show(func() bool { return a.expanded.Has(key) }, func() {
		ui.Show(func() bool { return len(modules()) == 0 }, func() {
			ui.Show(func() bool { return a.tracking.Has(key) }, func() { loadingRow("Chargement des modules…") })
		}, func() {
			ui.For(modules, func(m Module) string { return m.ID + "\x00" + itoa(len(m.Items)) }, func(m Module) {
				mkey := key + "/" + m.ID
				ui.Row().Style(wellRow, indent(1), s.Cursor(s.CursorPointer)).Label(m.Name).OnClick(func() { a.expanded.Toggle(mkey) }).Children(func() {
					a.chevron(mkey)
					ui.Text(m.Name).Style(s.FontSize(bodySize), oneLine, s.Grow(1), s.MinWidth(0))
					ui.Text(func() string {
						sp, n := a.space(), 0
						for _, l := range m.Items {
							if sp.checked(itemID, c.itemKey(l.ID)) {
								n++
							}
						}
						return itoa(n) + "/" + itoa(len(m.Items))
					}).Style(muted, s.FontSize(12), s.FontFeatures("tnum"), s.NoShrink(true))
				})
				ui.Show(func() bool { return a.expanded.Has(mkey) }, func() {
					for _, l := range m.Items {
						a.lessonRow(itemID, c.Slug, c.itemKey(l.ID), l, 2)
					}
				})
			})
		})
	})
}

// loadProgramCourse fetches the modules of a program's course.
func (a *app) loadProgramCourse(itemID, slug string) {
	key := itemID + "/" + slug
	if a.c == nil || a.tracking.PeekHas(key) {
		return
	}
	a.tracking.Add(key)
	c := a.c
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		co, err := a.cr.Course(ctx, slug)
		c.Post(func() {
			a.tracking.Delete(key)
			if err != nil || len(co.Modules) == 0 {
				a.notify("alert", "Impossible de charger les modules", "", nil)
				return
			}
			a.change(false, func(sp *Space) {
				if t := sp.Tracks[itemID]; t != nil {
					for i := range t.Courses {
						if t.Courses[i].Slug == slug {
							t.Courses[i].Modules = co.Modules
						}
					}
				}
			})
		})
	}()
}

// addProgramCourse adds a program's course to the space, beside the
// program, and shows its preview.
func (a *app) addProgramCourse(programID string, c ProgramCourse) {
	if it := a.sp().has(KindCourse, c.Slug); it != nil {
		a.preview.Set(it.ID)
		return
	}
	var id string
	a.change(true, func(sp *Space) {
		p := sp.item(programID)
		if p == nil {
			return
		}
		it := &Item{ID: newID(), Kind: KindCourse, YTID: c.Slug, Title: c.Name, Thumb: c.Photo, Channel: p.Channel, ChannelURL: p.ChannelURL,
			Avatar: p.Avatar, Folder: p.Folder, Tags: p.Tags, Added: time.Now(), Order: sp.maxOrder() + 1, Loading: true}
		// What the program knows of its modules saves a request.
		var courses []ProgramCourse
		if t := sp.Tracks[programID]; t != nil {
			courses = t.Courses
		}
		for _, pc := range courses {
			if pc.Slug == c.Slug && len(pc.Modules) > 0 {
				sp.keepOutline(it.ID, &Track{Modules: pc.Modules, Fetched: time.Now()})
				it.Count = len(pc.Modules)
			}
		}
		sp.Items = append(sp.Items, it)
		id = it.ID
	})
	if id == "" {
		return
	}
	a.fetch(a.lib.Active, id)
	a.toast("Cours ajouté")
	a.preview.Set(id)
}
