package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

func (a *app) sidebarView() {
	bar := a.c.TitleBar()
	// The traffic lights' band, which drags the window.
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		// The button's right edge is the rows'.
		return s.Of(s.Height(bandH), s.Padding(0, sidePad, 0, bar.Get().Left+sideInset), s.Align(s.Center), s.Justify(s.End), s.NoShrink(true))
	})).Children(func() {
		a.sidebarToggle(false)
	})
	ui.ScrollView().Style(s.Grow(1), s.Padding(0, sidePad, sectionAbove, sidePad), s.Gap(sideRowGap)).Children(func() {
		a.spaceSwitcher()
		ui.Box().Style(s.Height(12 - 2*sideRowGap))
		a.navRow(navHome, "home", "Accueil", nil)
		a.navRow(navAll, "all", "Toutes les playlists", func() int { return len(a.space().Items) })
		a.navRow(navRecent, "clock", "Ajoutées récemment", nil)
		ui.Show(a.hasDownloads, a.downloadsRow)
		a.navRow(navPinned, "pin", "Épinglées", func() int { return len(a.pinned()) })
		a.navRow(navDone, "check", "Terminées", func() int {
			n := 0
			for _, it := range a.space().Items {
				if it.Done {
					n++
				}
			}
			return n
		})

		a.pinnedSection()

		sectionHeader("Dossiers", "Nouveau dossier", "Nouveau dossier  ⇧⌘N", func() { a.newFolder("") })
		a.navRow(navUnsorted, "inbox", "Non triées", func() int {
			n := 0
			for _, it := range a.space().Items {
				if it.Folder == "" {
					n++
				}
			}
			return n
		})
		a.folderRows("", 0)

		a.tagsSection()
		a.courseraSection()
		a.channelsSection()
	})
}

// sidebarToggle shows the sidebar, or hides it: the same round button in
// the title bar and in the sidebar's band, at the same height.
func (a *app) sidebarToggle(show bool) {
	label := "Masquer la barre latérale"
	if show {
		label = "Afficher la barre latérale"
	}
	ui.Button("").Label(label).Tooltip("Barre latérale  ⌘\\").Style(plainBtn).OnClick(func() { a.sidebar.Set(show) }).Children(func() {
		ui.Icon(icon("sidebar")).Style(iconMd)
	})
}

// sectionHeader is a section title with a + at its end, which shows on
// hover, centered on the title and in the arrows' column.
func sectionHeader(title, label, tip string, onClick func()) {
	ui.Row().Group().Style(s.Align(s.Center), s.Padding(0, sideInset-(miniH-sideArrow)/2, 0, 0)).Children(func() {
		ui.Text(title).Style(sectionTitle, s.Grow(1))
		// Its margins are the title's paddings' difference, so that their
		// middles meet, and keep it within the title's height.
		d := float32(sectionAbove-sectionBelow) / 2
		ui.Button("").Label(label).Tooltip(tip).
			Style(miniBtn, s.Margin(d, 0, -d, 0), s.Opacity(0), s.GroupHover(s.Opacity(1))).
			Style(s.Cursor(s.CursorPointer)).OnClick(onClick).Children(func() {
			ui.Icon(icon("plus")).Style(s.Width(12), s.Height(12), muted)
		})
	})
}

// spaceBadgeSize is the space's mark in the switcher and its dialogs.
const spaceBadgeSize = 24

// spaceSwitcher shows the space and opens the menu of spaces.
func (a *app) spaceSwitcher() {
	// The badge is centered on the icons' column and the name starts at
	// the text's; the row's corners follow the badge's.
	pad := float32(sideInset - (spaceBadgeSize-sideIcon)/2)
	row := ui.Row().Style(navRowStyle, s.Padding(pad, sideInset, pad, pad), s.Gap(pad), s.Radius(spaceBadgeSize/4+pad)).Label("Changer de space")
	actionMenu(row, ui.NewSignal(false), func() [][]action {
		a.rev.Get()
		var spaces []action
		for i, sp := range a.lib.Spaces {
			act := action{ID: "space:" + sp.ID, Label: sp.Name, Badge: initial(sp.Name), Tint: folderColor(sp.Color),
				Checked: sp.ID == a.lib.Active, Run: func() { a.switchSpace(sp.ID) }}
			if i < 9 {
				act.Keys = ui.ShortcutText(ui.Cmd, ui.Key1+ui.Key(i))
			}
			spaces = append(spaces, act)
		}
		return [][]action{spaces, {
			{ID: "new", Label: "Nouveau space…", Icon: "plus", Keys: ui.ShortcutText(ui.Cmd|ui.Alt, ui.KeyN), Run: a.newSpace},
			{ID: "rename", Label: "Renommer ce space…", Icon: "edit", Run: func() { a.startRename("space:" + a.lib.Active) }},
			{ID: "delete", Label: "Supprimer ce space", Icon: "trash", Danger: true, Disabled: len(a.lib.Spaces) < 2, Run: func() { a.deleteSpace(a.lib.Active) }},
		}}
	}, menuOpts{Title: func() string { return "Spaces" }})
	row.Children(func() {
		ui.Box().Style(s.Width(spaceBadgeSize), s.Height(spaceBadgeSize), s.Radius(spaceBadgeSize/4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			s.Background(func() s.Color { return folderColor(a.space().Color).Alpha(0.22) })).Children(func() {
			ui.Text(func() string { return initial(a.space().Name) }).Style(s.FontSize(bodySize), s.FontWeight(s.Semibold))
		})
		ui.Text(func() string { return a.space().Name }).Style(s.FontSize(14), s.FontWeight(s.Semibold), oneLine, s.Grow(1))
		// The chevron in the arrows' column.
		ui.Box().Style(s.Width(sideArrow), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Icon(icon("chevdown")).Style(s.Width(12), s.Height(12), muted)
		})
	})
}

// navRow is a place of the sidebar; count, if any, shows beside it.
func (a *app) navRow(nav, iconName, label string, count func() int) {
	over := ui.NewSignal(false)
	row := ui.Row().Style(navRowStyle,
		s.When(func() bool { return a.nav.Get() == nav && a.query.Get() == "" }, navChosen),
		s.When(over, navDrop),
	).Label(label).OnClick(func() { a.goTo(nav) })
	row.Children(func() {
		ui.Icon(icon(iconName)).Style(iconMd, soft)
		ui.Text(label).Style(oneLine, s.Grow(1))
		if count != nil {
			ui.Text(func() string {
				if n := count(); n > 0 {
					return itoa(n)
				}
				return ""
			}).Style(muted, small)
		}
		ui.Box().Style(s.Width(sideArrow), s.NoShrink(true))
	})
	// What may be dropped: items onto Unsorted and Pinned, folders onto
	// Unsorted (to the top).
	switch nav {
	case navUnsorted:
		row.OnDragOver(func(_ *dragItems, in bool) { over.Set(in) }).
			OnDrop(func(d *dragItems, _ ui.Point) { a.moveItems(d.IDs, "") }).
			OnDragOver(func(_ *dragFolder, in bool) { over.Set(in) }).
			OnDrop(func(d *dragFolder, _ ui.Point) { a.moveFolder(d.ID, "") })
	case navPinned:
		row.OnDragOver(func(_ *dragItems, in bool) { over.Set(in) }).
			OnDrop(func(d *dragItems, _ ui.Point) { a.pinAll(d.IDs) })
	case navDone:
		row.OnDragOver(func(_ *dragItems, in bool) { over.Set(in) }).
			OnDrop(func(d *dragItems, _ ui.Point) {
				var todo []string
				for _, id := range d.IDs {
					if it := a.sp().item(id); it != nil && !it.Done {
						todo = append(todo, id)
					}
				}
				a.toggleDone(todo)
			})
	}
}

// pinnedSection lists the pinned playlists, as Craft's Starred.
func (a *app) pinnedSection() {
	ui.Show(func() bool { return len(a.pinned()) > 0 }, func() {
		ui.Text("Épinglées").Style(sectionTitle)
	})
	ui.For(a.pinned, func(it Item) string { return it.ID }, func(it Item) { a.sideItem(it, 0) })
}

// sideItem is a playlist in the sidebar, under a folder or a tag opened,
// or pinned: its thumbnail and its title. A click shows it, as Space
// does; a double click opens it on YouTube.
func (a *app) sideItem(it Item, depth int) {
	ui.Row().Style(navRowStyle, s.Padding(4, sideInset, 4, sideInset+float32(depth)*sideIndent),
		s.When(func() bool { return a.chosen.Has(it.ID) }, navChosen),
		s.When(it.Done, s.Opacity(0.6))).
		Label(it.DisplayTitle()).Tooltip(it.DisplayTitle()).
		OnPointer(func(e ui.PointerEvent) {
			if e.Kind != ui.PointerPress || e.Button != 0 {
				return
			}
			if e.Clicks >= 2 {
				a.openItem(it.ID)
				return
			}
			a.chosen.Replace(it.ID)
			a.selected.Set(it.ID)
		}).
		// The preview opens once the click is let go, not dragged: a press
		// that moves drags the playlist instead.
		OnClick(func() { a.preview.Set(it.ID) }).
		Drag(&dragItems{[]string{it.ID}}).
		ContextMenu(func(m *ui.Menu) { a.itemMenu(m, it.ID) }).
		Children(func() {
			// The thumbnail starts at the icons' column and takes half the
			// gap, so that its title starts with theirs, 4 DIPs from it.
			const thumbW = sideIcon + sideGap/2
			ui.Box().Style(s.Width(thumbW), s.Height(12), s.Margin(0, sideIcon-thumbW, 0, 0), s.Radius(3), s.Overflow(s.Clip), s.Background(thumbBg), s.NoShrink(true)).Children(func() {
				if it.Thumb != "" {
					netimage.Image(it.Thumb, netimage.Options{MaxSide: 160}).Style(fill)
				}
			})
			ui.Text(it.DisplayTitle()).Style(oneLine, s.Grow(1))
		})
}

// itemsIn are the playlists right in a folder ("" for none), or with a
// tag ("t:name"), as the sidebar lists them under it.
func (a *app) itemsIn(where string) []Item {
	var out []Item
	tag, isTag := strings.CutPrefix(where, "t:")
	ch, isChannel := strings.CutPrefix(where, "c:")
	for _, it := range a.space().Items {
		switch {
		case where == navCourses || where == navPrograms:
			if (where == navCourses && it.Kind == KindCourse) || (where == navPrograms && isProgram(it.Kind)) {
				out = append(out, *it)
			}
		case isChannel:
			if it.Channel == ch {
				out = append(out, *it)
			}
		case (isTag && it.hasTag(tag)) || (!isTag && it.Folder == where):
			out = append(out, *it)
		}
	}
	return out
}

// disclosure is the arrow opening what is in a row of the sidebar, and
// keeping its room where there is nothing to open: a miniBtn, as the
// sections' +, centered in the arrows' column, which it overflows.
func (a *app) disclosure(key string, has func() bool, orElse func()) {
	ui.Box().Style(miniBtn, s.Margin(0, -(miniH-sideArrow)/2), s.Opacity(func() float32 {
		if has() {
			return 1
		}
		return 0
	})).Label("Ouvrir").OnClick(func() {
		if has() {
			a.open.Toggle(key)
		} else if orElse != nil {
			orElse()
		}
	}).Children(func() {
		ui.Icon(icon("chev")).Style(s.Width(12), s.Height(12), muted, s.Dynamic(func() s.Attr {
			if a.open.Has(key) {
				return s.Rotate(90)
			}
			return s.Attr{}
		}), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
	})
}

// folderRows makes the rows of the folders in parent, and of those open
// inside them.
func (a *app) folderRows(parent string, depth int) {
	ui.For(func() []Folder { return a.space().children(parent) }, func(f Folder) string { return f.ID }, func(f Folder) {
		a.folderRow(f, depth)
		ui.Show(func() bool { return a.open.Has(f.ID) }, func() {
			a.folderRows(f.ID, depth+1)
			ui.For(func() []Item { return a.itemsIn(f.ID) }, func(it Item) string { return it.ID }, func(it Item) { a.sideItem(it, depth+1) })
		})
	})
}

func (a *app) folderRow(f Folder, depth int) {
	over := ui.NewSignal(false)
	nav := "f:" + f.ID
	ui.Row().Style(navRowStyle, s.Padding(4, sideInset, 4, sideInset+float32(depth)*sideIndent),
		s.When(func() bool { return a.nav.Get() == nav && a.query.Get() == "" }, navChosen),
		s.When(over, navDrop),
	).Label(f.Name).
		OnClick(func() { a.goTo(nav) }).
		Drag(&dragFolder{f.ID}).
		OnDragOver(func(_ *dragItems, in bool) { over.Set(in) }).
		OnDrop(func(d *dragItems, _ ui.Point) { a.moveItems(d.IDs, f.ID) }).
		OnDragOver(func(d *dragFolder, in bool) { over.Set(in && d.ID != f.ID) }).
		OnDrop(func(d *dragFolder, _ ui.Point) { a.moveFolder(d.ID, f.ID) }).
		ContextMenu(func(m *ui.Menu) { a.folderMenu(m, f.ID) }).
		Children(func() {
			// Open, the folder is hollow.
			ui.Icon(func() *ui.SVG {
				if a.open.Has(f.ID) {
					return icon("folderopen")
				}
				return filledFolder()
			}).Style(iconMd, s.TextColor(folderInk), s.NoShrink(true))
			ui.Text(f.Name).Style(oneLine, s.Grow(1))
			ui.Text(func() string {
				if n := a.space().count(f.ID); n > 0 {
					return itoa(n)
				}
				return ""
			}).Style(muted, small)
			// The arrow opens the folder on its folders and playlists.
			a.disclosure(f.ID, func() bool { return len(a.space().children(f.ID)) > 0 || len(a.itemsIn(f.ID)) > 0 },
				func() { a.goTo(nav) })
		})
}

// folderMenu is the menu of a folder, in the sidebar and on its tiles.
func (a *app) folderMenu(m *ui.Menu, id string) {
	m.Item("Ouvrir").OnClick(func() { a.goTo("f:" + id) })
	m.Item("Nouveau sous-dossier").OnClick(func() { a.newFolder(id) })
	m.Item("Renommer…").Shortcut(0, ui.KeyF2).OnClick(func() { a.startRename("folder:" + id) })
	m.Submenu("Déplacer dans", func(m *ui.Menu) {
		m.Item("Racine").OnClick(func() { a.moveFolder(id, "") })
		gone := a.sp().descendants(id)
		for _, f := range a.flatFolders() {
			if !gone[f.ID] {
				m.Item(f.label).OnClick(func() { a.moveFolder(id, f.ID) })
			}
		}
	})
	m.Separator()
	m.Item("Supprimer le dossier").Danger().OnClick(func() { a.deleteFolder(id) })
}

// flatFolder is a folder with its place in the tree, for menus.
type flatFolder struct {
	ID, label string
}

// flatFolders lists every folder of the space, indented as in the tree.
func (a *app) flatFolders() []flatFolder {
	sp := a.sp()
	var out []flatFolder
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, f := range sp.children(parent) {
			name := f.Name
			out = append(out, flatFolder{f.ID, strings.Repeat("    ", depth) + name})
			walk(f.ID, depth+1)
		}
	}
	walk("", 0)
	return out
}

// tagsSection lists the space's tags.
func (a *app) tagsSection() {
	sectionHeader("Tags", "Nouveau tag", "Nouveau tag", a.startNewTag)
	// No tag yet: a line where the rows go, its text in theirs.
	ui.Show(func() bool { return len(a.space().tags()) == 0 }, func() {
		ui.Row().Style(s.MinHeight(sideRowH), s.Padding(4, sideInset, 4, sideInset+sideIndent), s.Align(s.Center)).Children(func() {
			ui.Text("Aucun tag").Style(muted, s.FontSize(bodySize))
		})
	})
	ui.For(func() []TagCount { return a.space().tags() }, func(t TagCount) string { return t.Name }, func(t TagCount) {
		nav := "t:" + t.Name
		defer ui.Show(func() bool { return a.open.Has(nav) }, func() {
			ui.For(func() []Item { return a.itemsIn(nav) }, func(it Item) string { return it.ID }, func(it Item) { a.sideItem(it, 1) })
		})
		over := ui.NewSignal(false)
		ui.Row().Style(navRowStyle,
			s.When(func() bool { return a.nav.Get() == nav && a.query.Get() == "" }, navChosen),
			s.When(over, navDrop),
		).Label("Tag " + t.Name).OnClick(func() { a.goTo(nav) }).
			OnDragOver(func(_ *dragItems, in bool) { over.Set(in) }).
			OnDrop(func(d *dragItems, _ ui.Point) { a.addTag(d.IDs, t.Name) }).
			ContextMenu(func(m *ui.Menu) {
				m.Item("Afficher").OnClick(func() { a.goTo(nav) })
				m.Item("Renommer le tag…").OnClick(func() {
					a.renameText.Set(t.Name)
					a.renaming.Set("tag:" + t.Name)
				})
				m.Separator()
				m.Item("Supprimer le tag").Danger().OnClick(func() { a.deleteTag(t.Name) })
			}).
			Children(func() {
				ui.Icon(icon("hash")).Style(iconMd, soft)
				ui.Text(t.Name).Style(oneLine, s.Grow(1))
				ui.Text(func() string {
					if t.Count > 0 {
						return fmt.Sprint(t.Count)
					}
					return ""
				}()).Style(muted, small)
				a.disclosure(nav, func() bool { return t.Count > 0 }, nil)
			})
	})
}

// fixTagNav leaves a tag no item has any more.
func (a *app) fixTagNav() {
	if tag, ok := strings.CutPrefix(a.nav.Peek(), "t:"); ok {
		for _, t := range a.sp().tags() {
			if strings.EqualFold(t.Name, tag) {
				return
			}
		}
		a.nav.Set(navAll)
	}
}

// channelsSection lists the channels of the space's playlists, each with
// its avatar, opening to its playlists.
func (a *app) channelsSection() {
	ui.Show(func() bool { return len(a.space().channels()) > 0 }, func() {
		ui.Text("Chaînes").Style(sectionTitle)
		ui.For(func() []ChannelCount { return a.space().channels() }, func(c ChannelCount) string { return c.Name + "\x00" + c.Avatar + "\x00" + itoa(c.Count) }, func(c ChannelCount) {
			nav := "c:" + c.Name
			defer ui.Show(func() bool { return a.open.Has(nav) }, func() {
				ui.For(func() []Item { return a.itemsIn(nav) }, func(it Item) string { return it.ID }, func(it Item) { a.sideItem(it, 1) })
			})
			ui.Row().Style(navRowStyle,
				s.When(func() bool { return a.nav.Get() == nav && a.query.Get() == "" }, navChosen),
			).Label("Chaîne " + c.Name).OnClick(func() { a.goTo(nav) }).
				ContextMenu(func(m *ui.Menu) {
					m.Item("Afficher").OnClick(func() { a.goTo(nav) })
					if c.URL != "" {
						m.Item("Ouvrir sur YouTube").OnClick(func() { a.c.OpenURL(c.URL) })
					}
				}).
				Children(func() {
					channelAvatar(c, sideIcon)
					ui.Text(c.Name).Style(oneLine, s.Grow(1))
					ui.Text(itoa(c.Count)).Style(muted, small)
					a.disclosure(nav, func() bool { return c.Count > 0 }, nil)
				})
		})
	})
}

// channelAvatar is a channel's avatar in a circle, or its initial.
func channelAvatar(c ChannelCount, size float32) {
	box := s.Of(s.Width(size), s.Height(size), s.Radius(size/2), s.Overflow(s.Clip), s.Background(thumbBg),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	if c.Avatar != "" {
		netimage.Image(c.Avatar, netimage.Options{MaxSide: 64}).Style(box)
		return
	}
	ui.Box().Style(box).Children(func() {
		ui.Text(initial(c.Name)).Style(s.FontSize(size*0.55), s.FontWeight(s.Bold), muted)
	})
}

// channelURL is the YouTube page of the channel shown, if one is.
func (a *app) channelURL() string {
	if a.query.Get() != "" {
		return ""
	}
	name, ok := strings.CutPrefix(a.nav.Get(), "c:")
	if !ok {
		return ""
	}
	c, _ := a.space().channel(name)
	return c.URL
}

// courseraFolded is the key in open of the Coursera section folded.
const courseraFolded = "fold:coursera"

// courseraSection lists the space's Coursera courses and programs, each
// row opening on them, under a title whose arrow folds the section.
func (a *app) courseraSection() {
	count := func(nav string) int { return len(a.itemsIn(nav)) }
	ui.Show(func() bool { return count(navCourses)+count(navPrograms) > 0 }, func() {
		folded := func() bool { return a.open.Has(courseraFolded) }
		// As sectionHeader: the arrow shows on hover, or while folded, in
		// the arrows' column.
		ui.Row().Group().Style(s.Align(s.Center), s.Cursor(s.CursorPointer), s.Padding(0, sideInset-(miniH-sideArrow)/2, 0, 0)).
			Label("Coursera").OnClick(func() { a.open.Toggle(courseraFolded) }).Children(func() {
			ui.Text("Coursera").Style(sectionTitle, s.Grow(1))
			d := float32(sectionAbove-sectionBelow) / 2
			ui.Box().Style(miniBtn, s.Margin(d, 0, -d, 0), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.When(folded, s.Opacity(1))).
				Label("Replier").Tooltip("Replier ou déplier").Children(func() {
				ui.Icon(icon("chev")).Style(s.Width(12), s.Height(12), muted, s.Dynamic(func() s.Attr {
					if folded() {
						return s.Attr{}
					}
					return s.Rotate(90)
				}), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
			})
		})
		ui.Show(func() bool { return !folded() }, func() {
			for _, k := range []struct{ nav, icon, label string }{{navCourses, "school", "Cours"}, {navPrograms, "award", "Certificats"}} {
				ui.Show(func() bool { return count(k.nav) > 0 }, func() {
					ui.Row().Style(navRowStyle,
						s.When(func() bool { return a.nav.Get() == k.nav && a.query.Get() == "" }, navChosen),
					).Label(k.label).OnClick(func() { a.goTo(k.nav) }).Children(func() {
						ui.Icon(icon(k.icon)).Style(iconMd, soft)
						ui.Text(k.label).Style(oneLine, s.Grow(1))
						ui.Text(func() string { return itoa(count(k.nav)) }).Style(muted, small)
						a.disclosure(k.nav, func() bool { return count(k.nav) > 0 }, nil)
					})
					ui.Show(func() bool { return a.open.Has(k.nav) }, func() {
						ui.For(func() []ChannelCount { return partners(a.itemsIn(k.nav)) }, func(c ChannelCount) string { return c.Name + "\x00" + c.Avatar + "\x00" + itoa(c.Count) }, func(c ChannelCount) {
							a.partnerRow(k.nav, c)
						})
					})
				})
			}
		})
	})
}

// partners are who gives the items, as channels are for playlists, in
// alphabetical order.
func partners(items []Item) []ChannelCount {
	by := map[string]*ChannelCount{}
	var out []*ChannelCount
	for _, it := range items {
		c := by[it.Channel]
		if c == nil {
			c = &ChannelCount{Name: it.Channel, URL: it.ChannelURL, Avatar: it.Avatar}
			by[it.Channel] = c
			out = append(out, c)
		}
		c.Count++
	}
	slices.SortFunc(out, func(x, y *ChannelCount) int { return strings.Compare(fold(x.Name), fold(y.Name)) })
	res := make([]ChannelCount, len(out))
	for i, c := range out {
		res[i] = *c
	}
	return res
}

// partnerRow is who gives some of the courses or the certificates, with
// its logo, opening on them.
func (a *app) partnerRow(nav string, c ChannelCount) {
	key := nav + "/" + c.Name
	name := c.Name
	if name == "" {
		name = "Autres"
	}
	ui.Row().Style(navRowStyle, s.Padding(4, sideInset, 4, sideInset+sideIndent)).
		Label(name).OnClick(func() { a.open.Toggle(key) }).Children(func() {
		channelAvatar(ChannelCount{Name: name, Avatar: c.Avatar}, sideIcon)
		ui.Text(name).Style(oneLine, s.Grow(1))
		ui.Text(itoa(c.Count)).Style(muted, small)
		a.disclosure(key, func() bool { return c.Count > 0 }, nil)
	})
	ui.Show(func() bool { return a.open.Has(key) }, func() {
		ui.For(func() []Item {
			var out []Item
			for _, it := range a.itemsIn(nav) {
				if it.Channel == c.Name {
					out = append(out, it)
				}
			}
			return out
		}, func(it Item) string { return it.ID }, func(it Item) { a.sideItem(it, 2) })
	})
}
