package main

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"log"
	"os"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The menu bar's icon: its menu has what the home page shows, what comes
// next in the space shown, and opens it with the window closed too. The
// app can start with the icon alone, at login or with backgroundArg.

// backgroundArg starts the app without its window.
const backgroundArg = "--background"

// menuTitleMax is how many characters of a title the menu shows: a menu is
// as wide as its longest item.
const menuTitleMax = 48

// inBackground tells whether the app starts without its window.
func inBackground() bool {
	return slices.Contains(os.Args[1:], backgroundArg) || mygo.App.WasOpenedAtLogin()
}

// trayIcon is a player: a screen with a play sign cut out of it, on the
// 18 points of a menu bar icon.
var trayIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18"><path fill="currentColor" fill-rule="evenodd" d="M4 3h10a3 3 0 0 1 3 3v6a3 3 0 0 1-3 3H4a3 3 0 0 1-3-3V6a3 3 0 0 1 3-3zM7 6.5v5a.6.6 0 0 0 .92.5l3.9-2.5a.6.6 0 0 0 0-1L7.92 6a.6.6 0 0 0-.92.5z"/></svg>`))

// trayTick is how often the menu follows the library.
const trayTick = time.Second

// addTray puts the app's icon in the menu bar, and keeps its menu up to
// date. The menu stays installed rather than made at each click: AppKit
// tells what was chosen once it closed.
func (a *app) addTray() {
	var img bytes.Buffer
	if err := png.Encode(&img, trayIcon.Image(36, 36, color.Black)); err != nil {
		log.Println("tray:", err)
		return
	}
	opts := mygo.TrayOptions{ID: "main", Icon: img.Bytes(), IconIsTemplate: true, ToolTip: dataName(isDev)}
	if isDev {
		opts.Title = "Dev"
	}
	tray, err := mygo.NewTray(opts)
	if err != nil {
		log.Println("tray:", err)
		return
	}
	labelTray(opts.ToolTip)
	// The menu before is kept: it may still be open as it is replaced.
	var menu, before *mygo.Menu
	shown := ""
	update := func() {
		items := a.trayItems(mygo.App.OpenAtLogin())
		key := ""
		for _, it := range items {
			key += fmt.Sprintf("%s\x00%s\x00%s\x00%t\n", it.ID, it.Label, it.Subtitle, it.Checked)
		}
		if key == shown {
			return
		}
		shown = key
		menu, before = mygo.NewMenu(items), menu
		tray.SetMenu(menu)
	}
	update()
	go func() {
		for {
			time.Sleep(trayTick)
			mygo.RunOnMain(update)
			runtime.KeepAlive(before)
		}
	}()
}

// trayItems are the items of the menu bar icon's menu.
func (a *app) trayItems(atLogin bool) []*mygo.MenuItem {
	a.freshen()
	items := []*mygo.MenuItem{{Label: "À suivre", Disabled: true}}
	next := a.sp().upNext(homeCount)
	if len(next) == 0 {
		items = append(items, &mygo.MenuItem{Label: "Rien à suivre pour l'instant", Disabled: true})
	}
	for _, x := range next {
		sub := cutTitle(x.Item.DisplayTitle()) + " · " + itoa(x.Done) + "/" + itoa(x.Total)
		if x.Length != "" {
			sub += " · " + x.Length
		}
		_, local := a.peekLocal(x.Key)
		local = local && isYouTube(x.Item.Kind)
		if local {
			sub += " · Sur le Mac"
		}
		items = append(items, &mygo.MenuItem{ID: x.Item.ID + "/" + x.Key, Label: cutTitle(x.Title), Subtitle: sub, ToolTip: x.Title, Click: func(*mygo.MenuItem, *mygo.Window) {
			if local {
				// It plays in the app's player, which comes to the front.
				mygo.App.Focus()
			}
			a.openNext(x)
		}})
	}
	return append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: "Ouvrir " + dataName(isDev), Click: func(*mygo.MenuItem, *mygo.Window) { a.showWindow() }},
		&mygo.MenuItem{Label: "Lancer à la connexion", ToolTip: "En arrière-plan, sans ouvrir la fenêtre", Type: mygo.MenuItemCheckbox, Checked: atLogin,
			Click: func(*mygo.MenuItem, *mygo.Window) { setOpenAtLogin(!mygo.App.OpenAtLogin()) }},
		mygo.Separator(),
		&mygo.MenuItem{Label: "Quitter " + dataName(isDev), Accelerator: "Cmd+Q", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	)
}

func setOpenAtLogin(open bool) {
	if err := mygo.App.SetOpenAtLogin(open); err != nil {
		go mygo.Dialog.Error("Impossible de changer le lancement à la connexion", err.Error())
	}
}

// cutTitle shortens a title to what the menu shows.
func cutTitle(title string) string {
	if r := []rune(title); len(r) > menuTitleMax {
		return string(r[:menuTitleMax-1]) + "…"
	}
	return title
}

// freshen reads again what changed on disk while the window was closed:
// only the open window watches it.
func (a *app) freshen() {
	a.sync()
	a.refreshLocal(false)
}

// showWindow brings the app's window to the front, opening it if needed.
func (a *app) showWindow() {
	mygo.App.Focus()
	a.openWindow()
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
}
