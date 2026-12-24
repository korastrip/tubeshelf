package main

import (
	"github.com/egoist/mygo/plugins/glass"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// content shows the home page, or the items of the place shown.
func (a *app) content() {
	ui.Show(func() bool { return a.nav.Get() == navHome && a.query.Get() == "" }, a.homeView, func() {
		ui.Show(func() bool { return a.nav.Get() == navDownloads && a.query.Get() == "" }, a.downloadsView, a.items)
	})
}

// items shows the folders inside the folder shown, then its playlists.
func (a *app) items() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(4)).Children(func() {
		// In the list, the folders inside show as tiles above it; in the
		// grids, as cards among the playlists.
		ui.Show(func() bool { return a.layout.Get() == layoutList }, a.subfolders)
		ui.Show(func() bool { return len(a.shownMemo.Get()) == 0 && len(a.shownFolders()) == 0 }, a.empty, func() {
			ui.DynamicOn(a.layout.Get, func(l int) {
				if l == layoutList {
					a.listView()
				} else {
					a.gridView(l)
				}
			})
		})
	})
}

// subfolders are tiles of the folders inside the folder shown.
func (a *app) subfolders() {
	kids := func() []Folder {
		if a.query.Get() != "" {
			return nil
		}
		id := a.folderNav()
		if id == "" {
			return nil
		}
		return a.space().children(id)
	}
	ui.Row().Style(s.Wrap(true), s.GapX(12), s.GapY(12), s.Padding(0, pageInset, 14, pageInset), s.NoShrink(true)).
		Hidden(func() bool { return len(kids()) == 0 }).Children(func() {
		ui.For(kids, func(f Folder) string { return f.ID }, func(f Folder) {
			over := ui.NewSignal(false)
			ui.Row().Style(s.Gap(11), s.Padding(11, 16), s.Radius(18), s.MinWidth(180),
				s.Cursor(s.CursorPointer), s.When(over, navDrop)).
				Material(glass.Glass{Interactive: true, Native: true}).
				Label(f.Name).
				Style(s.Cursor(s.CursorPointer)).OnClick(func() { a.goTo("f:" + f.ID) }).
				Drag(&dragFolder{f.ID}).
				OnDragOver(func(_ *dragItems, in bool) { over.Set(in) }).
				OnDrop(func(d *dragItems, _ ui.Point) { a.moveItems(d.IDs, f.ID) }).
				OnDragOver(func(d *dragFolder, in bool) { over.Set(in && d.ID != f.ID) }).
				OnDrop(func(d *dragFolder, _ ui.Point) { a.moveFolder(d.ID, f.ID) }).
				ContextMenu(func(m *ui.Menu) { a.folderMenu(m, f.ID) }).
				Children(func() {
					ui.Icon(filledFolder()).Style(s.Width(22), s.Height(22), s.TextColor(folderInk))
					ui.Column().Style(s.Gap(1)).Children(func() {
						ui.Text(f.Name).Style(s.FontWeight(s.Semibold), s.FontSize(14), s.NoWrap(true))
						ui.Text(func() string { return plural(a.space().count(f.ID), "playlist", "playlists") }).Style(muted, small)
					})
				})
		})
	})
}

// empty is what shows where there are no playlists.
func (a *app) empty() {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24)).Children(func() {
		ui.Box().Style(s.Width(72), s.Height(72), s.Radius(22), s.Background(pillBg), s.Align(s.Center), s.Justify(s.Center),
			s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.08)})).Children(func() {
			ui.Icon(icon("playlist")).Style(s.Width(34), s.Height(34), muted)
		})
		ui.Text(func() string {
			switch {
			case a.query.Get() != "":
				return "Aucun résultat"
			case a.nav.Get() == navPinned:
				return "Aucune playlist épinglée"
			case a.nav.Get() == navDone:
				return "Aucune playlist terminée"
			}
			return "Rien ici pour l'instant"
		}).Style(s.FontSize(18), s.FontWeight(s.Semibold))
		ui.Text(func() string {
			switch {
			case a.query.Get() != "":
				return "Essaie d'autres mots, un nom de chaîne ou un #tag."
			case a.nav.Get() == navPinned:
				return "Sélectionne une playlist et appuie sur ⌘D, ou glisse-la sur « Épinglées »."
			case a.nav.Get() == navDone:
				return "Quand tu as fini une playlist, appuie sur ⌘E."
			case a.nav.Get() == navCourses || a.nav.Get() == navPrograms:
				return "Copie le lien d'un cours ou d'un certificat Coursera\net colle-le ici avec ⌘V."
			}
			return "Copie un lien de playlist YouTube et colle-le ici avec ⌘V,\nou clique sur + pour en ajouter plusieurs d'un coup."
		}).Style(muted, s.TextAlign(s.Center), s.LineHeight(1.5))
		ui.Show(func() bool { return a.query.Get() == "" && a.nav.Get() != navPinned && a.nav.Get() != navDone }, func() {
			ui.PrimaryButton("Ajouter des playlists").OnClick(a.openAdd).Style(capsule, s.Margin(6, 0, 0, 0))
		})
	})
}

// dragFrom drags the items chosen when item is one of them, else item.
func (a *app) dragFrom(id string) func() any {
	return func() any {
		ids := a.chosen.PeekKeys()
		if !slices.Contains(ids, id) {
			ids = []string{id}
		}
		return &dragItems{ids}
	}
}

// card is a playlist in the grid: its first video's thumbnail fills it,
// and a frosted pane, light or dark with the theme, holds its title and
// the channel that posted it, with its picture.
func (a *app) card(it Item, compact bool) {
	var pressMods ui.Modifiers
	chosen := func() bool { return a.chosen.Has(it.ID) }
	ring := s.Shadow(s.BoxShadow{Spread: 3, Color: accent}, s.BoxShadow{Y: 8, Blur: 18, Color: s.RGBA(0, 0, 0, 0.22)})
	ui.Box().Style(cardStyle,
		s.When(chosen, ring),
		s.When(func() bool { return a.isDragged(it.ID) }, s.Opacity(0.4)),
	).Label(it.DisplayTitle()).Role(ui.RoleButton).
		// A press chooses the card (⌘ and ⇧ add to the choice); a click
		// without them, once let go and not dragged, opens its preview.
		OnPointer(func(e ui.PointerEvent) {
			if e.Kind != ui.PointerPress || e.Button != 0 {
				return
			}
			pressMods = e.Mods
			a.pick(it.ID, e.Mods)
		}).
		OnClick(func() {
			if pressMods&(ui.Cmd|ui.Shift) == 0 {
				a.preview.Set(it.ID)
			}
		}).
		DragFrom(a.dragFrom(it.ID)).
		// Dragged over, the cards make room: those dragged show, faded,
		// where they would go. The drag ending elsewhere puts them back,
		// once a drop here had its turn.
		OnDragging(func(on bool) {
			if !on && a.c != nil {
				a.c.Post(a.endDrag)
			}
		}).
		OnDragOver(func(d *dragItems, in bool) {
			if in {
				a.dragOver(d.IDs, it.ID)
			}
		}).
		OnDrop(func(_ *dragItems, _ ui.Point) { a.dropHere() }).
		ContextMenu(func(m *ui.Menu) {
			// The menu only reads: itemMenu acts on this card when it is
			// not chosen, and the card is chosen once the menu is built.
			if !a.chosen.PeekHas(it.ID) && a.c != nil {
				a.c.Post(func() { a.pick(it.ID, 0) })
			}
			a.itemMenu(m, it.ID)
		}).
		Children(func() {
			a.thumb(it, compact)
			// The pane is inset as much from the sides as from the bottom,
			// and rounded to follow the card's corners.
			inset := cardInset(compact)
			ui.Column().Style(paneStyle, s.Left(inset), s.Right(inset), s.Bottom(inset), s.Radius(cardRadius-inset),
				s.When(compact, s.Padding(9, 11), s.Gap(6))).
				Children(func() {
					ui.Text(it.DisplayTitle()).Style(s.FontWeight(s.Semibold), s.FontSize(func() float32 {
						if compact {
							return 13.5
						}
						return 16
					}()), s.LetterSpacing(-0.2), s.MaxLines(2), s.LineHeight(1.2), s.TextColor(ink),
						s.When(it.Done, s.Strikethrough(true)))
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						avatar(it, 22)
						ui.Text(channelLine(it)).Style(s.FontSize(12.5), s.FontWeight(s.Medium), oneLine, s.Grow(1), s.TextColor(textSoft))
					})
				})
		})
}

// kindIcon is the icon of what an item is.
func kindIcon(kind string) string {
	switch {
	case kind == KindVideo:
		return "play"
	case kind == KindCourse:
		return "school"
	case isProgram(kind):
		return "award"
	}
	return "playlist"
}

// countLabel says what an item is and how much it holds: its videos, a
// course's modules, a program's courses; compact, the number alone.
func countLabel(it Item, compact bool) string {
	one, many, none := "vidéo", "vidéos", "Playlist"
	switch {
	case it.Kind == KindVideo:
		return "Vidéo"
	case it.Kind == KindCourse:
		one, many, none = "module", "modules", "Cours"
	case it.Kind == KindCertificate:
		one, many, none = "cours", "cours", "Certificat"
	case it.Kind == KindSpecialization:
		one, many, none = "cours", "cours", "Spécialisation"
	}
	switch {
	case it.Count == 0:
		return none
	case compact:
		return itoa(it.Count)
	}
	return plural(it.Count, one, many)
}

// site is where an item opens.
func (it Item) site() string {
	if isCoursera(it.Kind) {
		return "Coursera"
	}
	return "YouTube"
}

func channelLine(it Item) string {
	switch {
	case it.Err != "":
		return it.Err
	case it.Channel != "":
		return it.Channel
	case it.Loading:
		return "Chargement…"
	case isCoursera(it.Kind):
		return "Coursera"
	}
	return "Chaîne inconnue"
}

// avatar is the picture of the channel that posted the item.
func avatar(it Item, size float32) {
	box := s.Of(avatarSm, s.Width(size), s.Height(size), s.Radius(size/2), s.Overflow(s.Clip), s.Background(thumbBg), s.Align(s.Center), s.Justify(s.Center))
	if it.Avatar != "" {
		netimage.Image(it.Avatar, netimage.Options{MaxSide: 96}).Style(box).Tooltip(it.Channel)
		return
	}
	ui.Box().Style(box).Children(func() {
		if it.Err != "" {
			ui.Icon(icon("alert")).Style(s.Width(size*0.6), s.Height(size*0.6), s.TextColor(s.Palette.Warning))
		} else if it.Channel != "" {
			ui.Text(strings.ToUpper(string([]rune(it.Channel)[:1]))).Style(s.FontSize(size*0.5), s.FontWeight(s.Bold), muted)
		}
	})
}

// thumb fills the card with the item's thumbnail, with what lies over it:
// the number of videos, the pin, the check of a playlist done, a spinner
// while it loads.
func (a *app) thumb(it Item, compact bool) {
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Background(thumbBg),
		s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 0, 60, 0)).Children(func() {
		if it.Thumb != "" {
			// About twice the card's width, for Retina screens.
			side := 720
			if compact {
				side = 480
			}
			netimage.Image(it.Thumb, netimage.Options{MaxSide: side}).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
		} else if !it.Loading {
			ui.Icon(icon(kindIcon(it.Kind))).Style(s.Width(36), s.Height(36), muted)
		}
		if it.Loading {
			ui.Spinner()
		}
	})
	inset := cardInset(compact)
	ui.Row().Style(s.Position(s.Absolute), s.Top(inset), s.Left(inset), s.Right(inset), s.Gap(6)).Children(func() {
		if it.Pinned {
			ui.Row().Style(chip).Tooltip("Épinglée").Children(func() {
				ui.Icon(icon("pin")).Style(iconSm)
			})
		}
		if it.Remind.Every > 0 {
			ui.Row().Style(chip).Label("Rappel").Tooltip(it.Remind.String()).Children(func() {
				ui.Icon(icon("bell")).Style(iconSm)
			})
		}
		if it.Done {
			ui.Row().Style(chip).Children(func() {
				ui.Icon(icon("check")).Style(iconSm, s.TextColor(s.Palette.Success))
				if !compact {
					ui.Text("Terminée")
				}
			})
		}
		ui.Spacer()
		ui.Row().Style(chip).Children(func() {
			ui.Icon(icon(kindIcon(it.Kind))).Style(iconSm)
			label := countLabel(it, compact)
			// Followed, the chip says how far along it is.
			ui.Text(func() string {
				if p, ok := a.space().percent(it.ID); ok {
					return itoa(p) + " %"
				}
				return label
			}).Style(s.FontFeatures("tnum")).ContentTransition(rollDigits)
		})
	})
}

// The pane and the chips over a card are tinted as the app's glass is,
// light or dark with the theme. They are plain fills, not glass nor a
// blur: each pane of those reads and blurs what is under it at every
// frame, and with three or four on each card the grid could not keep up
// as its cards move.
var (
	paneFill = s.LightDark(s.RGBA(250, 250, 252, 0.86), s.RGBA(28, 28, 32, 0.84))
	paneRim  = s.LightDark(s.RGBA(255, 255, 255, 0.60), s.RGBA(255, 255, 255, 0.12))

	paneStyle = s.Of(s.Position(s.Absolute), s.Padding(12, 14), s.Gap(8),
		s.Background(paneFill), s.BorderWidth(0.5), s.BorderColor(paneRim))
	chip = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Padding(5, 9), s.Radius(999),
		s.Background(paneFill), s.BorderWidth(0.5), s.BorderColor(paneRim),
		s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(ink))
)

// cardRadius rounds a card's corners.
const cardRadius = 28

// cardInset is how far the pane and the chips stay from a card's edges.
func cardInset(compact bool) float32 {
	if compact {
		return 7
	}
	return 10
}

// listView shows the playlists as rows.
// A row of the list: its thumbnail at listPad from its edges, its
// corners following the thumbnail's, its content starting with the
// header's, at pageInset.
const (
	listPad         = 8
	listGap         = 8 // between two rows
	listThumbRadius = 8
	listRowRadius   = listThumbRadius + listPad
)

func (a *app) listView() {
	ui.List(a.shownMemo, func(it Item) string { return it.ID }, func(it Item, r ui.ListRow) {
		over := ui.NewSignal(false)
		var pressMods ui.Modifiers
		// The row draws its own highlight, so that the list's row, a
		// little taller, leaves a gap between two.
		ui.Row().Style(s.Gap(12), s.Padding(listPad), s.Radius(listRowRadius), s.Width(s.Fill), s.Align(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(hoverBg)), s.When(r.Selected, s.Background(chosenBg)),
			s.When(over, s.Background(dropBg)), s.When(it.Done, s.Opacity(0.7))).
			DragFrom(a.dragFrom(it.ID)).
			// A click, let go without dragging and without ⌘ or ⇧ (which
			// add to the choice), opens the preview, as on the cards.
			OnPointer(func(e ui.PointerEvent) {
				if e.Kind == ui.PointerPress && e.Button == 0 {
					pressMods = e.Mods
				}
			}).
			OnClick(func() {
				if pressMods&(ui.Cmd|ui.Shift) == 0 {
					a.preview.Set(it.ID)
				}
			}).
			OnDragOver(func(d *dragItems, in bool) { over.Set(in && !slices.Contains(d.IDs, it.ID)) }).
			OnDrop(func(d *dragItems, _ ui.Point) { a.placeBefore(d.IDs, it.ID) }).
			ContextMenu(func(m *ui.Menu) { a.itemMenu(m, it.ID) }).
			Children(func() {
				ui.Box().Style(s.Width(112), s.Height(63), s.Radius(listThumbRadius), s.Overflow(s.Clip), s.Background(thumbBg), s.NoShrink(true)).Children(func() {
					if it.Thumb != "" {
						netimage.Image(it.Thumb, netimage.Options{MaxSide: 320}).Style(fill)
					}
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						if it.Pinned {
							ui.Icon(icon("pin")).Style(iconSm)
						}
						if it.Done {
							ui.Icon(icon("check")).Style(iconSm, s.TextColor(s.Palette.Success))
						}
						if it.Remind.Every > 0 {
							ui.Icon(icon("bell")).Style(iconSm).Tooltip(it.Remind.String())
						}
						ui.Text(it.DisplayTitle()).Style(s.FontWeight(s.Semibold), oneLine)
					})
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						avatar(it, 18)
						ui.Text(channelLine(it)).Style(muted, s.FontSize(12.5), oneLine)
					})
				})
				ui.Text(func() string {
					if it.Count > 0 {
						return countLabel(it, false)
					}
					return ""
				}()).Style(muted, small, s.NoWrap(true), s.Width(70), s.TextAlign(s.End))
			})
	}).Select(a.selected).SelectMany(a.chosen).
		OnActivate(func(it Item) { a.openItem(it.ID) }).
		RowLabel(func(it Item) string { return it.DisplayTitle() }).
		// The row chosen shows as the sidebar's do, in a soft highlight,
		// not filled with the accent, which is the text's own color.
		RowStyle(s.Of(s.Padding(listGap/2, 0), s.Background(s.Transparent), s.Hover(s.Background(s.Transparent)),
			s.Checked(s.Background(s.Transparent), s.TextColor(ink)))).
		Label("Playlists").
		Style(s.Grow(1), s.MinHeight(0), s.Padding(4, pageInset-listPad, 24, pageInset-listPad))
}

func (a *app) folderName(id string) string {
	if f := a.sp().folder(id); f != nil {
		return f.Name
	}
	return "Non triée"
}

// itemMenu is the menu of a playlist: a right click on its card.
func (a *app) itemMenu(m *ui.Menu, id string) {
	ids := a.targets()
	if !slices.Contains(ids, id) {
		ids = []string{id}
	}
	it := a.sp().item(id)
	if it == nil {
		return
	}
	many := len(ids) > 1
	m.Item("Ouvrir sur "+it.site()).Shortcut(0, ui.KeyEnter).Disabled(many).OnClick(func() { a.openItem(id) })
	m.Item("Aperçu").Shortcut(0, ui.KeySpace).Disabled(many).OnClick(func() { a.preview.Set(id) })
	m.Separator()
	m.Item("Épinglée").Checked(it.Pinned).Shortcut(ui.Cmd, ui.KeyD).OnClick(func() { a.togglePin(ids) })
	m.Item("Terminée").Checked(it.Done).Shortcut(ui.Cmd, ui.KeyE).OnClick(func() { a.toggleDone(ids) })
	m.Item("Tags…").Shortcut(0, ui.KeyT).Disabled(many).OnClick(func() { a.startTagging(id) })
	m.Item(reminderLabel(it.Remind)).Checked(it.Remind.Every > 0).Disabled(many).OnClick(func() { a.startReminder(id) })
	if tags := a.sp().tags(); len(tags) > 0 {
		m.Submenu("Ajouter un tag", func(m *ui.Menu) {
			for _, t := range tags {
				m.Item("#" + t.Name).Checked(it.hasTag(t.Name)).OnClick(func() {
					if it.hasTag(t.Name) {
						a.removeTag(ids, t.Name)
					} else {
						a.addTag(ids, t.Name)
					}
				})
			}
		})
	}
	m.Submenu("Déplacer vers", func(m *ui.Menu) {
		m.Item("Non triées").Checked(it.Folder == "").OnClick(func() { a.moveItems(ids, "") })
		m.Separator()
		for _, f := range a.flatFolders() {
			m.Item(f.label).Checked(it.Folder == f.ID).OnClick(func() { a.moveItems(ids, f.ID) })
		}
		m.Separator()
		m.Item("Nouveau dossier…").OnClick(func() {
			a.newFolderWith(ids)
		})
	})
	m.Item("Renommer…").Shortcut(0, ui.KeyF2).Disabled(many).OnClick(func() { a.startRename("item:" + id) })
	m.Separator()
	m.Item("Copier le lien").Shortcut(ui.Cmd, ui.KeyC).OnClick(func() { a.copyLinks(ids) })
	m.Item("Actualiser").Shortcut(ui.Cmd, ui.KeyR).OnClick(func() { a.refreshItems(ids) })
	m.Separator()
	m.Item("Supprimer").Danger().Shortcut(0, ui.KeyBackspace).OnClick(func() { a.deleteItems(ids) })
}

// newFolderWith makes a folder in the one shown and moves items into it.
func (a *app) newFolderWith(ids []string) {
	a.newFolderFor(ui.Untrack(a.folderNav), ids)
}

func (a *app) copyLinks(ids []string) {
	var urls []string
	for _, id := range ids {
		if it := a.sp().item(id); it != nil {
			urls = append(urls, it.URL())
		}
	}
	if len(urls) > 0 && a.c != nil {
		a.c.WriteClipboard(strings.Join(urls, "\n"))
		a.notify("link", "Lien copié", "", nil)
	}
}
