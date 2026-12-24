package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dragItems are items dragged: to a folder, to Pinned, or between cards.
type dragItems struct{ IDs []string }

// dragFolder is a folder dragged into another.
type dragFolder struct{ ID string }

// view makes the window's interface. It runs once, as the window opens.
func (a *app) view() {
	a.c = ui.Current()
	a.saveState()
	dressWindow(a.c)
	// Items left loading when the app quit are fetched again, once the
	// view is made.
	a.c.Post(a.fetchMissing)
	a.watchFile()
	playing := func() bool { return a.playerIn(false) != nil }
	ui.Box().Style(fill).Hidden(playing).Children(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(sidebarStyle).Material(glassPanel).Hidden(func() bool { return !a.sidebar.Get() }).Children(a.sidebarView)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(a.mainView)
		})
	})
	ui.DynamicOn(func() *player { return a.playerIn(false) }, func(p *player) {
		if p != nil {
			a.playerView(p)
		}
	})
	a.toastLayer()
	a.dialogs()
	// Under the player, the keys are its own.
	ui.Show(playing, func() {}, a.shortcuts)
}

// dressWindow gives a window the app's themes, and its root the glass or
// the gradient behind everything.
func dressWindow(c *ui.Context) {
	// The system's light or dark look, in the neutral accent.
	light, dark := *ui.LightTheme(), *ui.DarkTheme()
	light.Radius, dark.Radius = 10, 10
	// Selected text in a soft gray: the accent's shade, white under
	// white text, would hide it.
	lt, dk := light.WithAccent(accentLight), dark.WithAccent(accentDark)
	lt.Selection, dk.Selection = s.RGBA(0, 0, 0, 0.16), s.RGBA(255, 255, 255, 0.22)
	c.SetThemes(lt, dk)
	// Over the window's glass, the root draws nothing.
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		if c.Theme().Dark {
			return ui.GradientFill(&windowGradientDark)
		}
		return ui.GradientFill(&windowGradient)
	}))
}

// mainView is the right side: the title bar, the header and the playlists.
func (a *app) mainView() {
	bar := a.c.TitleBar()
	// The title bar: back and forward, the place shown as a tab, search.
	// Its band is the sidebar's, so that their buttons share a middle, and
	// its ends are the page's.
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		left := float32(pageInset)
		if !a.sidebar.Get() {
			left = bar.Get().Left + 12
		}
		return s.Of(s.Height(sideMargin+bandH), s.Padding(sideMargin, pageInset, 0, left), s.Gap(8), s.Align(s.Center), s.NoShrink(true))
	})).Children(func() {
		ui.Show(func() bool { return !a.sidebar.Get() }, func() {
			a.sidebarToggle(true)
		})
		ui.Button("").Label("Précédent").Tooltip("Précédent  ⌘[").Style(plainBtn).Disabled(func() bool { a.nav.Get(); return len(a.back) == 0 }).OnClick(a.goBack).Children(func() {
			ui.Icon(icon("back")).Style(iconMd)
		})
		ui.Button("").Label("Suivant").Tooltip("Suivant  ⌘]").Style(plainBtn).Disabled(func() bool { a.nav.Get(); return len(a.forward) == 0 }).OnClick(a.goForward).Children(func() {
			ui.Icon(icon("chev")).Style(iconMd)
		})
		ui.Spacer()
		// The tab: where the content is.
		ui.Row().Style(s.Gap(8), s.Padding(0, 20), s.Height(glassH), s.MinWidth(240), s.MaxWidth(380), s.Radius(glassH/2),
			s.Justify(s.Center), s.Cursor(s.CursorPointer)).
			Role(ui.RoleButton).Material(glass.Glass{Interactive: true, Native: true}).
			Label("Chercher partout").Tooltip("Chercher partout  ⌘K").Style(s.Cursor(s.CursorPointer)).OnClick(func() { a.pal.Open.Set(true) }).
			Children(func() {
				ui.Icon(func() *ui.SVG { return icon(a.navIcon()) }).Style(iconSm, muted)
				ui.Text(a.navTitle).Style(s.FontSize(14), oneLine)
			})
		ui.Button("").Label("Ajouter des playlists").Tooltip("Ajouter  ⌘N").Style(plainBtn).OnClick(a.openAdd).Children(func() {
			ui.Icon(icon("plus")).Style(iconMd)
		})
		if isDev {
			ui.Text("Dev").Style(pill, s.NoShrink(true)).Tooltip("Version de développement : ses données sont à part")
		}
		ui.Spacer()
		ui.Show(func() bool { return a.searching.Get() || a.query.Get() != "" }, func() {
			// A capsule of glass, as the other buttons: the icon, the text,
			// and a cross clearing it, both centered in the capsule's ends.
			ui.Row().Style(s.Gap(8), s.Padding(0, (glassH-miniH)/2, 0, (glassH-iconS)/2), s.Height(glassH), s.Width(250), s.Radius(glassH/2), s.Align(s.Center)).
				Material(glass.Glass{Native: true}).Children(func() {
				ui.Icon(icon("search")).Style(iconSm, muted)
				in := ui.TextInput(a.query).Placeholder("Rechercher").OnSubmit(func() {})
				in.Label("Rechercher").FocusRing(false).Ref(&a.searchEl).AutoFocus().
					OnFocus(func(in bool) { a.typing.Set(in) }).
					OnFocusLeave(func() {
						if a.query.Peek() == "" {
							a.searching.Set(false)
						}
					}).Style(bareField, s.Grow(1), s.FontSize(14))
				ui.Button("").Label("Effacer").Style(miniBtn).
					Hidden(func() bool { return a.query.Get() == "" }).
					OnClick(func() {
						a.query.Set("")
						a.searching.Set(false)
					}).Children(func() {
					ui.Icon(icon("x")).Style(s.Width(12), s.Height(12), muted)
				})
			})
		}, func() {
			glassButton("search", "Rechercher", "Rechercher  ⌘F", func() { a.searching.Set(true) })
		})
		a.themeButton()
	})
	// The header: +, the title, the layouts and the order.
	ui.Row().Style(s.Padding(24, pageInset, 14, pageInset), s.Gap(12), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		glassButton("plus", "Ajouter", "Ajouter des playlists  ⌘N", a.openAdd)
		a.breadcrumb()
		// A channel's page opens its own on YouTube.
		ui.Show(func() bool { return a.channelURL() != "" }, func() {
			ui.Row().Style(softCapsule, s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center), s.NoShrink(true), s.Cursor(s.CursorPointer)).
				Role(ui.RoleButton).Label("Ouvrir la chaîne sur YouTube").
				OnClick(func() { a.c.OpenURL(a.channelURL()) }).Children(func() {
				ui.Icon(icon("external")).Style(iconSm)
				ui.Text("Ouvrir sur YouTube").Style(s.FontSize(bodySize), s.FontWeight(s.Medium))
			})
		})
		ui.Spacer()
		// The home page opens the Wrapped and the stats, each in its own
		// window.
		ui.Show(func() bool { return a.nav.Get() == navHome && a.query.Get() == "" }, func() {
			glassCapsule("sparkles", "Wrapped "+itoa(time.Now().Year()), "Ton année en vidéos", a.openWrapped)
			glassCapsule("chart", "Statistiques", "Ce que tu as regardé", a.openStats)
		})
		// The home page has neither layouts nor order.
		ui.Show(func() bool { return (a.nav.Get() != navHome && a.nav.Get() != navDownloads) || a.query.Get() != "" }, func() {
			a.layoutPicker()
			a.sortButton()
		})
	})
	a.content()
}

// navIcon is the icon of the place shown.
func (a *app) navIcon() string {
	if a.query.Get() != "" {
		return "search"
	}
	switch nav := a.nav.Get(); {
	case nav == navHome:
		return "home"
	case nav == navAll:
		return "docs"
	case nav == navPinned:
		return "pin"
	case nav == navDownloads:
		return "download"
	case nav == navDone:
		return "check"
	case nav == navRecent:
		return "clock"
	case nav == navUnsorted:
		return "inbox"
	case nav == navCourses:
		return "school"
	case nav == navPrograms:
		return "award"
	case strings.HasPrefix(nav, "t:"):
		return "hash"
	case strings.HasPrefix(nav, "c:"):
		return "user"
	}
	return "folder"
}

// breadcrumb shows where the content is: the folders down to it.
func (a *app) breadcrumb() {
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.MinWidth(0), s.Shrink(1)).Children(func() {
		ui.For(func() []Folder {
			if a.query.Get() != "" {
				return nil
			}
			p := a.space().path(a.folderNav())
			if len(p) > 0 {
				p = p[:len(p)-1]
			}
			return p
		}, func(f Folder) string { return f.ID }, func(f Folder) {
			ui.Text(f.Name).Style(s.FontSize(20), s.FontWeight(s.Semibold), muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(ink)), s.NoWrap(true)).
				OnClick(func() { a.goTo("f:" + f.ID) })
			ui.Icon(icon("chev")).Style(iconMd, muted)
		})
		ui.Text(a.navTitle).Style(s.FontSize(22), s.FontWeight(s.Bold), s.LetterSpacing(-0.3), oneLine)
		ui.Text(func() string {
			n := len(a.shownMemo.Get())
			if n == 0 {
				return ""
			}
			return itoa(n)
		}).Style(muted, s.FontSize(14), s.NoWrap(true), s.Margin(4, 0, 0, 2))
	})
}

func (a *app) layoutPicker() {
	ui.Row().Style(pillGroup).Material(glass.Glass{Native: true}).Children(func() {
		for i, l := range []struct{ icon, label string }{{"cards", "Cartes"}, {"grid", "Grille"}, {"list", "Liste"}} {
			ui.Button("").Label(l.label).Tooltip(l.label+"  ⌥⌘"+string(rune('1'+i))).
				Style(pillBtn, s.When(func() bool { return a.layout.Get() == i }, pillOn)).
				OnClick(func() { a.layout.Set(i) }).Children(func() {
				ui.Icon(icon(l.icon)).Style(iconMd)
			})
		}
	})
}

// themeButton switches between the light and the dark look, over the
// system's, and the choice is kept.
func (a *app) themeButton() {
	dark := func() bool { return a.c.Theme().Dark }
	label := func() string {
		if dark() {
			return "Mode clair"
		}
		return "Mode sombre"
	}
	ui.Row().Style(glassRound).Role(ui.RoleButton).Focusable().Label(label).Tooltip(label).
		Material(glass.Glass{Interactive: true, Native: true}).
		OnClick(func() {
			t := "dark"
			if dark() {
				t = "light"
			}
			a.theme.Set(t)
			mygo.Theme.SetSource(mygo.ThemeSource(t))
		}).
		Children(func() {
			ui.Icon(func() *ui.SVG {
				if dark() {
					return icon("sun")
				}
				return icon("moon")
			}).Style(iconMd)
		})
}

var sortLabels = []struct{ id, label string }{
	{"added", "Date d'ajout"}, {"title", "Titre"}, {"channel", "Chaîne"}, {"count", "Nombre de vidéos"}, {"manual", "Manuel (glisser-déposer)"},
}

func (a *app) sortButton() {
	btn := ui.Row().Style(glassRound).Role(ui.RoleButton).Focusable().Label("Trier").Tooltip("Trier").
		Material(glass.Glass{Interactive: true, Native: true}).Children(func() {
		ui.Icon(icon("sort")).Style(iconMd)
	})
	actionMenu(btn, ui.NewSignal(false), func() [][]action {
		var opts []action
		for _, o := range sortLabels {
			opts = append(opts, action{ID: o.id, Label: o.label, Checked: a.sortBy.Get() == o.id, Run: func() { a.sortBy.Set(o.id) }})
		}
		return [][]action{opts}
	}, menuOpts{Title: func() string { return "Trier par" }, Place: ui.Placement{Align: s.End}})
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
