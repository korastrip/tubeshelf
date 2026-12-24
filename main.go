package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	// Coursera's pictures are often WebP.
	_ "golang.org/x/image/webp"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := serveMCP(libraryPath(), os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if isDev {
		// The windows' places and the logs go by the app's name.
		mygo.App.SetName(devAppName)
	}
	path := libraryPath()
	a := newApp(path)
	a.remind = newReminders(path)
	if t := a.theme.Peek(); t != "" {
		mygo.Theme.SetSource(mygo.ThemeSource(t))
	}
	// A click on a reminder opens what comes next in its item, the click
	// that launched the app too.
	mygo.App.OnNotificationClick(func(id string) { openReminded(path, id) })
	// The app stays open without its window, so that reminders still
	// come: the Dock icon and the menu bar's open the window again, ⌘Q
	// quits.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) {
		if a.settings.Peek().HideDock {
			a.showWindow() // no Dock icon brought it to the front
			return
		}
		a.openWindow()
	})
	// Quitting closes the windows: a video finished then stays on the Mac.
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
	mygo.App.SetMenu(a.appMenu())
	if a.settings.Peek().HideDock {
		mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	}
	mygo.App.WhenReady(func() {
		if a.noTray = !a.addTray(); a.noTray && a.settings.Peek().HideDock {
			setDockHidden(false)
		}
		a.listenShortcut()
		go a.runAhead()
		if inBackground() {
			// macOS brings an app it starts to the front: it goes back.
			mygo.App.Hide()
		} else if a.openWindow(); a.settings.Peek().HideDock {
			mygo.App.Focus() // macOS leaves an app without a Dock icon behind
		}
		if mygo.NotificationsSupported() {
			go a.remind.run()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// openWindow opens the app's window, unless it is open.
func (a *app) openWindow() {
	if a.win != nil && !a.win.IsDestroyed() {
		return
	}
	a.freshen()
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         dataName(isDev),
		Width:         1320,
		Height:        860,
		MinWidth:      760,
		MinHeight:     520,
		StateKey:      "main",
		TitleBarStyle: mygo.TitleBarHiddenInset,
		// The traffic lights sit in the sidebar, as far in from its
		// side as its rows' icons, and on the line of the buttons of
		// its band and the window's title bar.
		TrafficLightPosition: &mygo.Point{X: sideMargin + sidePad + sideInset - 4, Y: sideMargin + bandH/2 - 7},
		// The whole window is Liquid Glass: the desktop shows through,
		// frosted (macOS 26; Acrylic on Windows 11).
		Transparent: true,
		Vibrancy:    mygo.VibrancyGlass,
		Content:     ui.View(a.view),
	})
	a.watchFront(a.win)
	a.win.OnClosed(func() {
		if p := a.player.Peek(); p != nil && !p.own {
			a.closePlayer()
		}
	})
}
