package main

import (
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/netimage"
)

var (
	dialogTitle = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.LetterSpacing(-0.2))
	dialogPanel = s.Of(glassDialog, s.Width(480), s.Padding(formInset), s.Gap(12))
	// The buttons of glass dialogs: capsules, the main one in the accent.
	capsule     = s.Of(s.Cursor(s.CursorPointer), s.Height(capsuleH), s.Radius(capsuleH/2), s.Padding(0, 14), s.BorderWidth(0), s.FontWeight(s.Medium))
	softCapsule = s.Of(capsule, s.Background(chipBg), s.Hover(s.Background(hoverBg)), s.Pressed(s.Background(chosenBg)))
	kbd         = keycap
)

func (a *app) openAdd() {
	a.addText.Set("")
	a.adding.Set(true)
}

func (a *app) dialogs() {
	// Adding playlists: links, one per line, or a channel.
	ui.Dialog(a.adding, func(panel ui.Element) {
		panel.Label("Ajouter des playlists").Style(glassDialog, s.Width(560), s.MaxWidth(s.Percent(100)),
			s.Padding(panelInset), s.Gap(0)).Material(glass.Glass{Native: true})
		ok := func() bool { return len(ParseRefs(a.addText.Get())) > 0 }
		submit := func() {
			if len(ParseRefs(a.addText.Peek())) > 0 {
				a.addLinks(a.addText.Peek())
				a.adding.Set(false)
			}
		}
		// As Spotlight: the icon in the icons' column, the links as bare
		// text beside it, and under them what they are.
		ui.Row().Style(s.Gap(spotPad), s.Padding(12, spotPad, 8, spotPad), s.Align(s.Start)).Children(func() {
			ui.Box().Style(s.Width(spotIcon), s.Height(spotIcon), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icon("link")).Style(s.Width(20), s.Height(20), muted)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(10)).Children(func() {
				ui.TextArea(a.addText).Placeholder("Colle des liens YouTube (playlists, vidéos, @chaîne) ou Coursera (cours, certificats)").
					Label("Liens").FocusRing(false).AutoFocus().
					Style(bareField, s.MinHeight(88), s.FontSize(15), s.LineHeight(1.5), s.Padding(3, 0, 0, 0))
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Hidden(func() bool { return !ok() }).Children(func() {
					ui.For(func() []string {
						var p, v, c, co, pr int
						for _, r := range ParseRefs(a.addText.Get()) {
							switch {
							case r.Kind == KindPlaylist:
								p++
							case r.Kind == KindVideo:
								v++
							case r.Kind == KindCourse:
								co++
							case isProgram(r.Kind):
								pr++
							default:
								c++
							}
						}
						var out []string
						if p > 0 {
							out = append(out, "playlist:"+plural(p, "playlist", "playlists"))
						}
						if v > 0 {
							out = append(out, "play:"+plural(v, "vidéo", "vidéos"))
						}
						if c > 0 {
							out = append(out, "user:"+plural(c, "chaîne", "chaînes"))
						}
						if co > 0 {
							out = append(out, "school:"+plural(co, "cours", "cours"))
						}
						if pr > 0 {
							out = append(out, "award:"+plural(pr, "certificat", "certificats"))
						}
						return out
					}, func(x string) string { return x }, func(x string) {
						name, label, _ := strings.Cut(x, ":")
						ui.Row().Style(pill,
							ui.Animate(&ui.Transition{Animation: ui.Snappy}), s.Enter(s.Opacity(0), s.Scale(0.8)), s.Exit(s.Opacity(0))).Children(func() {
							ui.Icon(icon(name)).Style(s.Width(12), s.Height(12))
							ui.Text(label)
						})
					})
				})
			})
		})
		ui.Box().Style(s.Height(1), s.Background(softLine), s.Margin(0, spotPad))
		actionBar(bar{
			Left: func() {
				ui.Text(func() string {
					if tag, ok := strings.CutPrefix(a.nav.Get(), "t:"); ok {
						return "Avec le tag #" + tag
					}
					where := "Non triées"
					if f := a.space().folder(a.folderNav()); f != nil {
						where = f.Name
					}
					return "Dans « " + where + " »"
				}).Style(muted, s.FontSize(12.5), oneLine)
			},
			Primary: func() string { return "Ajouter" }, Key: "⌘↵", Enabled: ok, Run: submit,
			Cancel: "Annuler", Close: func() { a.adding.Set(false) },
		})
		ui.Shortcut(ui.Cmd, ui.KeyEnter, submit)
	})

	// Renaming an item, a folder, a space or a tag.
	ui.DialogFor(a.renaming, func(what string, panel ui.Element) {
		// One line: the icon, the name, Enter. Escape or a click
		// elsewhere cancels.
		panel.Label("Renommer").Style(glassDialog, s.Width(480), s.MaxWidth(s.Percent(100)),
			s.Padding(panelInset), s.Gap(0)).Material(glass.Glass{Native: true})
		kind, id, _ := strings.Cut(what, ":")
		placeholder := map[string]string{"item": "Nom de la playlist", "folder": "Nom du dossier", "space": "Nom du space", "tag": "Nom du tag",
			"newtag": "Nom du nouveau tag", "newfolder": "Nom du nouveau dossier", "newspace": "Nom du nouveau space"}[kind]
		commit := func() {
			if kind == "newtag" {
				a.renaming.Set("")
				a.newTag(a.renameText.Peek())
				return
			}
			if from, ok := strings.CutPrefix(what, "tag:"); ok {
				a.renaming.Set("")
				if to := strings.TrimSpace(strings.TrimPrefix(a.renameText.Peek(), "#")); to != "" {
					a.renameTag(from, to)
				}
				return
			}
			a.commitRename()
		}
		fieldRow(func() {
			switch kind {
			case "newfolder":
				ui.Icon(filledFolder()).Style(s.Width(22), s.Height(22), s.TextColor(folderInk))
			case "newspace":
				ui.Icon(icon("sparkles")).Style(s.Width(20), s.Height(20), muted)
			case "folder":
				color := s.Color(textSoft)
				if f := a.sp().folder(id); f != nil {
					color = folderInk
				}
				ui.Icon(filledFolder()).Style(s.Width(22), s.Height(22), s.TextColor(color))
			case "tag", "newtag":
				ui.Icon(icon("hash")).Style(s.Width(20), s.Height(20), muted)
			case "space":
				if sp := a.lib.space(id); sp != nil {
					spaceBadge(sp.Name, sp.Color, 24)
				}
			default:
				ui.Icon(icon("edit")).Style(s.Width(20), s.Height(20), muted)
			}
		}, a.renameText, placeholder, commit)
	})

	// Tags of an item.
	ui.DialogFor(a.tagging, func(id string, panel ui.Element) {
		panel.Label("Tags").Style(dialogPanel, s.Width(440)).Material(glass.Glass{Native: true})
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text("Tags").Style(dialogTitle)
			ui.Text(func() string {
				if it := a.sp().item(id); it != nil {
					return it.DisplayTitle()
				}
				return ""
			}()).Style(muted, small, oneLine)
		})
		suggestions := func() []string {
			var out []string
			for _, t := range a.space().tags() {
				out = append(out, t.Name)
			}
			return out
		}
		ui.TokenField(a.tagText, suggestions).Placeholder("Ajoute un tag et appuie sur ↵").Label("Tags").AutoFocus()
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Annuler").Style(softCapsule).OnClick(func() { a.tagging.Set("") })
			ui.PrimaryButton("Enregistrer").Style(capsule).OnClick(a.commitTags)
		})
		ui.Shortcut(ui.Cmd, ui.KeyEnter, a.commitTags)
	})

	a.reminderDialog()
	a.previewDialog()
	a.helpDialog()
	a.palettes()
}

// previewDialog is Space's quick look at a playlist, as Finder's.
func (a *app) previewDialog() {
	ui.DialogFor(a.preview, func(id string, panel ui.Element) {
		it0 := a.sp().item(id)
		if it0 == nil {
			return
		}
		it := *it0
		// A course's or a program's preview is in two as well.
		playlist := it.Kind == KindPlaylist || isCoursera(it.Kind)
		male := isCoursera(it.Kind)
		// Never wider nor taller than the window. A playlist's preview is
		// in two: what it is on the left, its videos on the right.
		size := a.c.Size()
		width := float32(580)
		if playlist {
			width = 940
		}
		// Side by side only with room for the videos' titles: else the
		// videos go under the rest.
		wide := func() bool { return playlist && size.Get().Width-64 >= 820 }
		panel.Label(it.DisplayTitle()).Style(glassDialog, s.Direction(s.Vertical), s.When(wide, s.Direction(s.Horizontal)), s.Align(s.Stretch), s.Gap(panelInset),
			s.Width(func() s.Length { return s.Px(min(width, size.Get().Width-64)) }), s.MaxWidth(s.Fill),
			s.MaxHeight(func() s.Length { return s.Px(max(360, size.Get().Height-64)) }),
			s.Padding(panelInset)).Material(glass.Glass{Native: true})
		ui.Column().Style(s.Width(s.Fill), s.When(wide, s.Width(380)), s.NoShrink(true), s.Gap(0)).Children(func() {
			// The thumbnail sits at the panel's inset, its corners
			// parallel to the panel's.
			ui.Box().Style(s.Width(s.Fill), s.AspectRatio(16.0/9), s.Background(thumbBg), s.Radius(innerRadius), s.Overflow(s.Clip), s.NoShrink(true)).Children(func() {
				if it.Thumb != "" {
					netimage.Image(strings.Replace(it.Thumb, "/mqdefault.jpg", "/maxresdefault.jpg", 1), netimage.Options{MaxSide: 1280}).Style(fill)
				}
			})
			// Under it, the text in the palette's column, with room to
			// breathe: one gap between its parts, the same at its sides.
			ui.Column().Style(s.Padding(20, spotPad, spotPad, spotPad), s.Gap(16)).Children(func() {
				added := "Ajoutée le "
				if male {
					added = "Ajouté le "
				}
				added += it.Added.Format("02/01/2006")
				// A certificate says first who gives it, then its name, then
				// what it holds.
				if isProgram(it.Kind) {
					ui.Column().Style(s.Gap(8)).Children(func() {
						ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
							avatar(it, 28)
							ui.Text(channelLine(it)).Style(s.FontSize(bodySize+0.5), s.FontWeight(s.Semibold), oneLine, s.Grow(1), s.MinWidth(0))
						})
						ui.Text(it.DisplayTitle()).Style(dialogTitle, s.FontSize(18), s.MaxLines(3), s.LineHeight(1.25))
						meta := added
						if it.Count > 0 {
							meta = countLabel(it, false) + " · " + added
						}
						ui.Text(meta).Style(muted, s.FontSize(12.5), oneLine)
					})
				} else {
					ui.Text(it.DisplayTitle()).Style(dialogTitle, s.FontSize(18), s.MaxLines(3), s.LineHeight(1.25))
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						avatar(it, 36)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Text(channelLine(it)).Style(s.FontSize(bodySize+0.5), s.FontWeight(s.Semibold), oneLine)
							if it.Count > 0 {
								ui.Text(countLabel(it, false)).Style(muted, s.FontSize(12.5), oneLine)
							}
							ui.Text(added).Style(muted, s.FontSize(12.5), oneLine)
						})
					})
				}
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.PrimaryButton("Ouvrir sur " + it.site()).FocusRing(false).Style(capsule).OnClick(func() { a.preview.Set(""); a.openItem(id) })
					ui.Button(func() string {
						if it.Pinned {
							return "Désépingler"
						}
						return "Épingler"
					}()).Style(softCapsule).OnClick(func() { a.preview.Set(""); a.togglePin([]string{id}) })
					ui.Button(func() string {
						switch {
						case it.Done && male:
							return "Pas terminé"
						case it.Done:
							return "Pas terminée"
						case male:
							return "Terminé"
						}
						return "Terminée"
					}()).Style(softCapsule).OnClick(func() { a.preview.Set(""); a.toggleDone([]string{id}) })
					ui.Button(reminderLabel(it.Remind)).Style(softCapsule).OnClick(func() { a.preview.Set(""); a.startReminder(id) })
				})
			})
		})
		// A playlist's videos, each with its check, in a well as tall as
		// the left side, its list scrolling.
		if playlist {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(220), s.Radius(innerRadius), s.Background(chipBg), s.Padding(16, 10, 10, 10),
				s.When(func() bool { return !wide() }, s.Height(300), s.Grow(0), s.Shrink(1))).Children(func() {
				switch {
				case it.Kind == KindCourse:
					a.courseView(id, it.YTID)
				case isProgram(it.Kind):
					a.programView(id)
				default:
					a.trackView(id)
				}
			})
			// Kept with the library: fetched the first time, and again
			// when asked.
			t := a.sp().Tracks[id]
			if isCoursera(it.Kind) && (t == nil || len(t.Modules) == 0 && len(t.Courses) == 0) ||
				!isCoursera(it.Kind) && (t == nil || !t.Originals) {
				a.c.Post(func() { a.loadTrack(id) })
			}
		}
		ui.Shortcut(0, ui.KeySpace, func() { a.preview.Set("") })
		ui.Shortcut(0, ui.KeyEnter, func() { a.preview.Set(""); a.openItem(id) })
	})
}

// shortcutList is every shortcut, for the help dialog.
var shortcutList = []struct{ section, keys, what string }{
	{"Général", "⌘K", "Palette : chercher une playlist, un dossier, une action"},
	{"Général", "⌘N", "Ajouter des playlists"},
	{"Général", "⌘V", "Coller des liens YouTube directement"},
	{"Général", "⇧⌘N", "Nouveau dossier (dans le dossier ouvert)"},
	{"Général", "⌥⌘N", "Nouveau space"},
	{"Général", "⌘1 … ⌘9", "Changer de space"},
	{"Général", "⌘F", "Rechercher"},
	{"Général", "⌘Z  /  ⇧⌘Z", "Annuler / Rétablir"},
	{"Général", "⌘\\", "Afficher / masquer la barre latérale"},
	{"Général", "⌘[  /  ⌘]", "Précédent / Suivant"},
	{"Général", "⌥⌘1  ⌥⌘2  ⌥⌘3", "Cartes, grille, liste"},
	{"Général", "⌘,", "Réglages"},
	{"Général", "⌘/", "Cette aide"},
	{"Playlists", "← → ↑ ↓", "Se déplacer"},
	{"Playlists", "⇧ + flèches, ⌘clic, ⌘A", "Sélection multiple"},
	{"Playlists", "↵  ou  ⌘O", "Ouvrir sur YouTube"},
	{"Playlists", "Espace", "Aperçu"},
	{"Playlists", "⌘D", "Épingler / désépingler"},
	{"Playlists", "⌘E", "Marquer comme terminée"},
	{"Playlists", "T", "Modifier les tags"},
	{"Playlists", "⇧⌘M", "Déplacer vers un dossier"},
	{"Playlists", "F2", "Renommer"},
	{"Playlists", "⌘C", "Copier le lien"},
	{"Playlists", "⌘R", "Actualiser depuis YouTube"},
	{"Playlists", "⌫", "Supprimer"},
	{"Playlists", "Échap", "Tout désélectionner, vider la recherche"},
	{"Playlists", "Glisser", "Vers un dossier, un tag, Épinglées, Terminées, ou entre deux cartes"},
}

func (a *app) helpDialog() {
	ui.Dialog(a.help, func(panel ui.Element) {
		panel.Label("Raccourcis clavier").Style(dialogPanel, s.Width(560), s.MaxHeight(s.Percent(90))).Material(glass.Glass{Native: true})
		ui.Text("Raccourcis clavier").Style(dialogTitle)
		// The scroll bar runs in the panel's padding, clear of the keys.
		ui.ScrollView().Style(s.Gap(4), s.MinHeight(0), s.Shrink(1), s.Margin(0, -formInset, 0, 0), s.Padding(0, formInset, 0, 0)).Children(func() {
			section := ""
			for _, sc := range shortcutList {
				if sc.section != section {
					// The first title follows the dialog's; the others keep
					// the room above sections, box to box.
					above := float32(sectionAbove - 4)
					if section == "" {
						above = 0
					}
					section = sc.section
					ui.Text(section).Style(sectionTitle, s.Padding(above, 0, sectionBelow-4, 0))
				}
				ui.Row().Style(s.Gap(12), s.Padding(3, 0), s.Align(s.Center)).Children(func() {
					ui.Text(sc.what).Style(s.Grow(1), s.FontSize(bodySize))
					ui.Row().Style(kbd).Children(func() { ui.Text(sc.keys) })
				})
			}
		})
	})
}

// palettes are ⌘K's, which finds anything, and ⇧⌘M's, which moves the
// playlists chosen.
func (a *app) palettes() {
	items := ui.NewMemoFunc(func() []command.Item {
		sp := a.space()
		var out []command.Item
		act := func(id, title, kw string, mods ui.Modifiers, key ui.Key) {
			out = append(out, command.Item{ID: "act:" + id, Title: title, Keywords: kw, Shortcut: command.Shortcut{Mods: mods, Key: key}})
		}
		act("add", "Ajouter des playlists", "nouveau lien coller", ui.Cmd, ui.KeyN)
		act("folder", "Nouveau dossier", "créer", ui.Cmd|ui.Shift, ui.KeyN)
		act("space", "Nouveau space", "créer espace", ui.Cmd|ui.Alt, ui.KeyN)
		act("tag", "Nouveau tag", "créer étiquette", 0, ui.KeyUnknown)
		act("settings", "Réglages", "préférences options raccourci dock télécharger", ui.Cmd, ui.KeyComma)
		act("help", "Raccourcis clavier", "aide clavier", ui.Cmd, ui.KeySlash)
		act("cards", "Afficher en cartes", "vue", ui.Cmd|ui.Alt, ui.Key1)
		act("grid", "Afficher en grille", "vue", ui.Cmd|ui.Alt, ui.Key2)
		act("list", "Afficher en liste", "vue", ui.Cmd|ui.Alt, ui.Key3)
		for _, n := range []struct{ id, title string }{{navHome, "Accueil"}, {navAll, "Toutes les playlists"}, {navRecent, "Ajoutées récemment"}, {navDownloads, "Téléchargées"}, {navPinned, "Épinglées"}, {navDone, "Terminées"}, {navUnsorted, "Non triées"},
			{navCourses, "Cours Coursera"}, {navPrograms, "Certificats Coursera"}} {
			out = append(out, command.Item{ID: "nav:" + n.id, Title: n.title})
		}
		for _, f := range a.flatFoldersOf(sp) {
			out = append(out, command.Item{ID: "nav:f:" + f.ID, Title: strings.TrimSpace(f.label)})
		}
		for _, t := range sp.tags() {
			out = append(out, command.Item{ID: "nav:t:" + t.Name, Title: "#" + t.Name})
		}
		for _, c := range sp.channels() {
			out = append(out, command.Item{ID: "nav:c:" + c.Name, Title: c.Name, Detail: plural(c.Count, "playlist", "playlists")})
		}
		for _, other := range a.lib.Spaces {
			if other.ID != sp.ID {
				out = append(out, command.Item{ID: "space:" + other.ID, Title: other.Name})
			}
		}
		for _, it := range sp.Items {
			out = append(out, command.Item{ID: "item:" + it.ID, Title: it.DisplayTitle(), Detail: it.Channel, Keywords: it.Channel + " " + strings.ReplaceAll(it.Tags, ",", " ")})
		}
		return out
	}, nil)
	a.spotlight(a.pal, items, func(id string) {
		kind, rest, _ := strings.Cut(id, ":")
		switch kind {
		case "nav":
			a.goTo(rest)
		case "space":
			a.switchSpace(rest)
		case "item":
			a.preview.Set(rest)
		case "act":
			switch rest {
			case "add":
				a.openAdd()
			case "folder":
				a.newFolder(ui.Untrack(a.folderNav))
			case "space":
				a.newSpace()
			case "tag":
				a.startNewTag()
			case "settings":
				a.openSettings()
			case "help":
				a.help.Set(true)
			case "cards":
				a.layout.Set(layoutCards)
			case "grid":
				a.layout.Set(layoutGrid)
			case "list":
				a.layout.Set(layoutList)
			}
		}
	})

	moveTo := ui.NewMemoFunc(func() []command.Item {
		out := []command.Item{{ID: "move:-", Title: "Non triées"}}
		for _, f := range a.flatFoldersOf(a.space()) {
			out = append(out, command.Item{ID: "move:" + f.ID, Title: strings.TrimSpace(f.label)})
		}
		return out
	}, nil)
	a.spotlight(a.movePal, moveTo, func(id string) {
		id = strings.TrimPrefix(id, "move:")
		if id == "-" {
			id = ""
		}
		a.moveItems(a.targets(), id)
	})
}

// flatFoldersOf is flatFolders for a space a binding read.
func (a *app) flatFoldersOf(sp *Space) []flatFolder {
	_ = sp
	return a.flatFolders()
}

// shortcuts are the window's keys, as the help lists them.
func (a *app) shortcuts() {
	c := a.c
	// Keys without a modifier act on the playlists, not while typing.
	// The keys a text field takes too (letters, Space, the arrows, ⌘A,
	// ⌘C…) are the window's only while the search field has not the
	// focus, else they would never reach it.
	type key struct {
		mods ui.Modifiers
		key  ui.Key
		fn   func()
	}
	var quiet []key
	soft := func(mods ui.Modifiers, k ui.Key, fn func()) { quiet = append(quiet, key{mods, k, fn}) }
	plain := func(fn func()) func() {
		return func() {
			if !c.FocusTakesText() {
				fn()
			}
		}
	}
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.pal.Open.Set(true) })
	ui.Shortcut(ui.Cmd, ui.KeyN, a.openAdd)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyN, func() { a.newFolder(ui.Untrack(a.folderNav)) })
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyN, a.newSpace)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if a.searching.Peek() {
			a.searchEl.Focus()
		}
		a.searching.Set(true)
	})
	ui.Shortcut(ui.Cmd, ui.KeySlash, func() { a.help.Set(true) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeySlash, func() { a.help.Set(true) })
	ui.Shortcut(ui.Cmd, ui.KeyBackslash, func() { a.sidebar.Update(func(v bool) bool { return !v }) })
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, a.goBack)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	soft(ui.Cmd, ui.KeyZ, plain(a.undoLast))
	soft(ui.Cmd|ui.Shift, ui.KeyZ, plain(a.redoLast))
	soft(ui.Cmd, ui.KeyV, plain(func() {
		if text := c.Clipboard().Text(); len(ParseRefs(text)) > 0 {
			a.addLinks(text)
		} else {
			a.openAdd()
		}
	}))
	for i := range 9 {
		ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() {
			if i < len(a.lib.Spaces) {
				a.switchSpace(a.lib.Spaces[i].ID)
			}
		})
	}
	for i := range 3 {
		ui.Shortcut(ui.Cmd|ui.Alt, ui.Key1+ui.Key(i), func() { a.layout.Set(i) })
	}

	// On the playlists chosen.
	// The arrows move among the cards (the list moves on its own).
	grid := func(fn func()) func() {
		return plain(func() {
			if a.layout.Peek() != layoutList && !a.pal.Open.Peek() {
				fn()
			}
		})
	}
	for _, k := range []struct {
		key    ui.Key
		dx, dy int
	}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
		soft(0, k.key, grid(func() { a.step(k.dx, k.dy, false) }))
		soft(ui.Shift, k.key, grid(func() { a.step(k.dx, k.dy, true) }))
	}
	soft(0, ui.KeyEnter, grid(func() {
		if id := a.selected.Peek(); id != "" {
			a.openItem(id)
		}
	}))
	soft(ui.Cmd, ui.KeyA, plain(a.chooseAll))
	ui.Shortcut(ui.Cmd, ui.KeyD, func() { a.togglePin(a.targets()) })
	ui.Shortcut(ui.Cmd, ui.KeyE, func() { a.toggleDone(a.targets()) })
	ui.Shortcut(ui.Cmd, ui.KeyO, func() {
		for _, id := range a.targets() {
			a.openItem(id)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, func() { a.refreshItems(a.targets()) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyM, func() {
		if len(a.targets()) > 0 {
			a.movePal.Open.Set(true)
		}
	})
	soft(ui.Cmd, ui.KeyC, plain(func() { a.copyLinks(a.targets()) }))
	soft(0, ui.KeyF2, plain(func() {
		if ids := a.targets(); len(ids) == 1 {
			a.startRename("item:" + ids[0])
		} else if id := ui.Untrack(a.folderNav); id != "" {
			a.startRename("folder:" + id)
		}
	}))
	soft(0, ui.KeyT, plain(func() {
		if ids := a.targets(); len(ids) >= 1 {
			a.startTagging(ids[0])
		}
	}))
	soft(0, ui.KeySpace, plain(func() {
		if ids := a.targets(); len(ids) >= 1 {
			a.preview.Set(ids[len(ids)-1])
		}
	}))
	del := plain(func() { a.deleteItems(a.targets()) })
	soft(0, ui.KeyBackspace, del)
	soft(0, ui.KeyDelete, del)
	soft(ui.Cmd, ui.KeyBackspace, del)
	ui.Shortcut(0, ui.KeyEscape, func() {
		switch {
		case a.query.Peek() != "" || a.searching.Peek():
			a.query.Set("")
			a.searching.Set(false)
		default:
			a.chosen.Clear()
			a.selected.Set("")
		}
	})
	ui.Show(func() bool { return !a.typing.Get() }, func() {
		for _, k := range quiet {
			ui.Shortcut(k.mods, k.key, k.fn)
		}
	})
}
