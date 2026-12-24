package main

import (
	"slices"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Réglages window: what each setting does, and its control beside.

var (
	warnInk      = s.LightDark(s.Hex("#b3261e"), s.Hex("#ff8a80"))
	switchOff    = s.LightDark(s.RGBA(0, 0, 0, 0.22), s.RGBA(255, 255, 255, 0.24))
	switchKnobOn = s.LightDark(s.Hex("#ffffff"), s.Hex("#1d1d1f"))
)

// openSettings opens the Réglages window, or brings it to the front.
func (a *app) openSettings() {
	// From the menu bar's icon, another app is in front.
	mygo.App.Focus()
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		if a.settingsWin.IsMinimized() {
			a.settingsWin.Restore()
		}
		a.settingsWin.Show()
		a.settingsWin.Focus()
		return
	}
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:                "Réglages",
		Width:                620,
		Height:               settingsH,
		MinWidth:             540,
		MinHeight:            360,
		StateKey:             "settings-tabs",
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: trafficLights,
		Transparent:          true,
		Vibrancy:             mygo.VibrancyGlass,
		Content:              ui.View(a.settingsView),
	})
}

const settingsH = 460

// The tabs of the Réglages window, in order.
const (
	tabGeneral = iota
	tabShortcut
	tabPlayer
	tabAhead
)

var settingsTabs = []struct{ name, icon string }{
	{"Général", "sliders"}, {"Raccourci", "keyboard"}, {"Lecteur", "play"}, {"Téléchargements", "download"},
}

// openSettingsAt opens the Réglages window on one of its tabs.
func (a *app) openSettingsAt(tab int) {
	a.settingsTab.Set(tab)
	a.openSettings()
	a.wake()
}

func (a *app) settingsView() {
	c := ui.Current()
	dressWindow(c)
	bar := c.TitleBar()
	ui.Column().Style(fill).Children(func() {
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.Height(sideMargin+bandH), s.Padding(sideMargin, pageInset, 0, bar.Get().Left+16), s.Gap(12), s.Align(s.Center), s.NoShrink(true))
		})).Children(func() {
			ui.Text("Réglages").Style(s.FontSize(15), s.FontWeight(s.Semibold), oneLine)
			if isDev {
				ui.Text("Dev").Style(pill, s.NoShrink(true))
			}
		})
		settingsTabBar(a.settingsTab)
		// Each tab starts at its top.
		ui.DynamicOn(a.settingsTab.Get, func(tab int) {
			ui.ScrollView().Role(ui.RoleTabPanel).Label(settingsTabs[tab].name).Style(s.Grow(1), s.MinHeight(0), s.Padding(16, pageInset, 28, pageInset)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
					note(a.settingsErr.Get, true)
					switch tab {
					case tabGeneral:
						a.generalSettings(c)
					case tabShortcut:
						a.shortcutSettings()
					case tabPlayer:
						a.playerSettings()
					case tabAhead:
						a.aheadSettings()
					}
				})
			})
		})
	})
}

// settingsTabBar is the tabs, an icon over a name, as in the Mac's own
// settings windows.
func settingsTabBar(tab *ui.Signal[int]) {
	tabs := ui.TabsBase(tab)
	tabs.List.Label("Réglages").Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.Center), s.Gap(6), s.Padding(4, pageInset, 0, pageInset), s.NoShrink(true)).Children(func() {
		for _, t := range settingsTabs {
			tabs.Tab().Label(t.name).Style(s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.Height(54), s.MinWidth(88), s.Padding(0, 12),
				s.Radius(12), s.Cursor(s.CursorPointer), s.TextColor(textMuted), s.Hover(s.Background(hoverBg)),
				s.Checked(s.Background(chosenBg), s.TextColor(ink))).Children(func() {
				ui.Icon(icon(t.icon)).Style(iconMd)
				ui.Text(t.name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
			})
		}
	})
}

func (a *app) generalSettings(c *ui.Context) {
	settingsCard(func() {
		// The system keeps this one, and its own settings change it too:
		// it is read again as the window comes back to the front.
		login := ui.NewSignal(openAtLogin())
		ui.Watch(c.WindowActive().Get, func(active, _ bool) {
			if active {
				login.Set(openAtLogin())
			}
		})
		ui.Watch(login.Get, func(on, _ bool) {
			if on != openAtLogin() {
				setOpenAtLogin(on)
				login.Set(openAtLogin())
			}
		})
		settingRow("Lancer à la connexion", "En arrière-plan, sans ouvrir la fenêtre", func() {
			settingSwitch(login, "Lancer à la connexion")
		})

		hide := ui.NewSignal(a.settings.Peek().HideDock)
		ui.Watch(hide.Get, func(on, _ bool) {
			if on != a.settings.Peek().HideDock {
				a.hideDock(on)
			}
		})
		settingRow("Masquer l'icône du Dock", "TubeShelf reste dans la barre de menus. L'ouvrir à nouveau, depuis Spotlight ou le Finder, montre sa fenêtre.", func() {
			// Without its icon in the menu bar, the app would be nowhere.
			settingSwitch(hide, "Masquer l'icône du Dock").Disabled(func() bool { return a.noTray })
		})
	})
}

func (a *app) shortcutSettings() {
	settingsCard(func() {
		place := ui.KeyUnknown
		value := ui.NewSignal(a.settings.Peek().shortcutShown())
		ui.Watch(value.Get, func(k, _ ui.KeyShortcut) {
			if k != a.settings.Peek().shortcutShown() {
				a.setShortcut(k, place)
			}
		})
		settingRow("Lire la prochaine vidéo", "Depuis n'importe quelle app", func() {
			ui.Box().ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputKeyDown {
					place = ev.Physical
				}
			}).Children(func() {
				ui.ShortcutRecorder(value).Label("Raccourci pour lire la prochaine vidéo").
					Validate(func(k ui.KeyShortcut) error {
						if err := checkShortcut(k); err != nil {
							return err
						}
						return shortcutFree(atPlace(k, place).Accelerator())
					}).
					OnRecording(func(on bool) {
						if on {
							a.pauseShortcut()
						} else {
							a.listenShortcut()
						}
					}).Style(s.Width(290))
			})
		})
		note(a.shortcutErr.Get, true)
		note(func() string {
			if a.settings.Get().Shortcut == "" || a.shortcutErr.Get() != "" {
				return ""
			}
			return "S'il ne réagit pas, une autre app l'utilise sans doute déjà : macOS ne le dit pas toujours. Choisis-en un autre."
		}, false)
	})
}

func (a *app) playerSettings() {
	settingsCard(func() {
		where := 0
		if a.settings.Peek().PlayerWindow {
			where = 1
		}
		place := ui.NewSignal(where)
		ui.Watch(place.Get, func(v, _ int) {
			if own := v == 1; own != a.settings.Peek().PlayerWindow {
				a.changeSettings(func(st *settings) { st.PlayerWindow = own })
			}
		})
		settingRow("Lire les vidéos du Mac", "Dans la fenêtre de TubeShelf, ou dans une fenêtre à part", func() {
			ui.Box().Style(s.Width(280), s.NoShrink(true)).Children(func() {
				ui.Segmented(place, "Intégré", "Nouvelle fenêtre").FillEqually().Label("Lire les vidéos du Mac")
			})
		})

		trash := ui.NewSignal(a.settings.Peek().TrashFinished)
		ui.Watch(trash.Get, func(on, _ bool) {
			if on != a.settings.Peek().TrashFinished {
				a.changeSettings(func(st *settings) { st.TrashFinished = on })
			}
		})
		settingRow("Supprimer la vidéo une fois terminée", "Lue jusqu'au bout, elle va dans la Corbeille quand tu fermes le lecteur ou passes à une autre. Aller directement à la fin ne compte pas.", func() {
			settingSwitch(trash, "Supprimer la vidéo une fois terminée")
		})
	})
}

func (a *app) aheadSettings() {
	settingsCard(func() {
		on := func() bool { return a.settings.Get().Ahead }
		ahead := ui.NewSignal(a.settings.Peek().Ahead)
		ui.Watch(ahead.Get, func(v, _ bool) {
			if v != a.settings.Peek().Ahead {
				a.retryAhead()
				a.changeSettings(func(st *settings) { st.Ahead = v })
			}
		})
		settingRow("Télécharger d'avance", "Les prochaines vidéos YouTube à suivre, une à la fois. Ne supprime jamais rien.", func() {
			settingSwitch(ahead, "Télécharger d'avance")
		})

		count := ui.NewSignal(a.settings.Peek().AheadCount - 1)
		ui.Watch(count.Get, func(v, _ int) {
			if v+1 != a.settings.Peek().AheadCount {
				a.changeSettings(func(st *settings) { st.AheadCount = v + 1 })
			}
		})
		settingRow("Combien de vidéos", "", func() {
			labels := make([]string, aheadMax)
			for i := range labels {
				labels[i] = itoa(i + 1)
			}
			ui.Box().Style(s.Width(220), s.NoShrink(true), s.When(func() bool { return !on() }, s.Opacity(0.45))).Children(func() {
				ui.Segmented(count, labels...).FillEqually().Label("Combien de vidéos")
			})
		})

		dir := downloadsDir()
		settingRow("Dossier", shortPath(dir)+", un sous-dossier par playlist", func() {
			ui.Button("Afficher").Label("Afficher le dossier dans le Finder").Style(softCapsule).OnClick(func() { openExternal(dir) })
		})

		note(func() string {
			if !on() {
				return ""
			}
			return a.aheadStatus()
		}, false)
		ui.Show(func() bool { return on() && len(a.aheadFails.Get()) > 0 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					fails := a.aheadFails.Get()
					if len(fails) == 0 {
						return ""
					}
					last := fails[len(fails)-1]
					text := "Raté : " + last.Title + " (" + last.Why + ")"
					if n := len(fails) - 1; n > 0 {
						text += ", et " + plural(n, "autre", "autres")
					}
					return text
				}).Style(small, s.TextColor(warnInk), s.LineHeight(1.45), s.Grow(1), s.Basis(0), s.MinWidth(0))
				ui.Button("Réessayer").Style(softCapsule).OnClick(a.retryAhead)
			})
		})
	})
}

// aheadStatus says how far the downloads ahead are.
func (a *app) aheadStatus() string {
	next := a.space().comingVideos(a.settings.Get().AheadCount)
	if len(next) == 0 {
		return "Aucune vidéo YouTube à suivre dans ce space pour l'instant."
	}
	local, ready, doing := a.local.Get(), 0, ""
	for _, v := range next {
		if _, ok := local[v.ID]; ok {
			ready++
		} else if a.busy(v.ID) {
			doing = v.Title
		}
	}
	text := itoa(ready) + " sur " + itoa(len(next)) + " déjà sur le Mac"
	if doing != "" {
		text += ". Téléchargement : " + doing
	}
	return text
}

// ── Its parts ───────────────────────────────────────────────────────────

func settingsCard(body func()) {
	ui.Column().Style(statCard, s.Gap(16)).Children(body)
}

// settingRow is a setting: its name, what it does, and its control.
func settingRow(name, hint string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(20), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(name).Style(s.FontSize(bodySize), s.FontWeight(s.Medium))
			if hint != "" {
				ui.Text(hint).Style(muted, small, s.LineHeight(1.4))
			}
		})
		control()
	})
}

// settingSwitch is MyGo's switch with a knob that shows on the accent in
// the dark too, where it is white.
func settingSwitch(on *ui.Signal[bool], label string) ui.Element {
	return ui.SwitchBase(on).Label(label).Style(s.Width(36), s.Height(20), s.Radius(10), s.Padding(2), s.NoShrink(true),
		s.Background(switchOff), s.When(on.Get, s.Background(accent)), s.Disabled(s.Opacity(0.45))).Children(func() {
		ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.Background(s.Hex("#ffffff")),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.25)}),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
			s.When(on.Get, s.X(16), s.Background(switchKnobOn)))
	})
}

// note is a line under the settings of a card, while it says something.
func note(text func() string, warn bool) {
	color := s.TextColor(textMuted)
	if warn {
		color = s.TextColor(warnInk)
	}
	ui.Show(func() bool { return text() != "" }, func() {
		ui.Text(text).Style(small, color, s.LineHeight(1.45))
	})
}

// wake has the windows open draw what changed outside of their handlers.
func (a *app) wake() {
	wins := []*mygo.Window{a.win, a.statsWin, a.settingsWin, a.wrappedWin, a.playerWin}
	for _, w := range slices.DeleteFunc(wins, func(w *mygo.Window) bool { return w == nil || w.IsDestroyed() }) {
		w.Update(func() {})
	}
}

// post runs fn on the main thread from another goroutine, a window open or
// not, and has the windows show what it changed.
func (a *app) post(fn func()) {
	if a.c != nil && a.win == nil { // a test's view
		a.c.Post(fn)
		return
	}
	mygo.RunOnMain(func() {
		fn()
		a.wake()
	})
}
