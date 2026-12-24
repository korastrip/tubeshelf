package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// The settings of the Réglages window. They have a file of their own,
// which the app alone writes: the MCP server writes the library, and
// neither can undo what the other changed. Whether the app opens at login
// is not here: the system keeps it.

const (
	aheadMax     = 5
	aheadDefault = 3
)

type settings struct {
	// Shortcut plays the next video from any app: its key by its place on
	// the keyboard, as the system takes it, and ShortcutLabel by what the
	// user's layout types with it, as it shows.
	Shortcut      string `json:"shortcut,omitempty"`
	ShortcutLabel string `json:"shortcutLabel,omitempty"`
	HideDock      bool   `json:"hideDock,omitempty"`
	// Ahead downloads the next AheadCount videos before they are asked for.
	Ahead      bool `json:"downloadAhead,omitempty"`
	AheadCount int  `json:"downloadAheadCount"`
	// PlayerWindow plays the videos of the Mac in a window of their own
	// rather than over the app's.
	PlayerWindow bool `json:"playerWindow,omitempty"`
	// TrashFinished puts a video played to its end in the Trash.
	TrashFinished bool `json:"trashFinished,omitempty"`
}

func (a *app) settingsPath() string { return filepath.Join(filepath.Dir(a.path), "settings.json") }

// loadSettings reads the settings; what is missing or wrong is as at first.
func loadSettings(path string) settings {
	st := settings{AheadCount: aheadDefault}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &st); err != nil {
			log.Println("settings:", err)
			st = settings{}
		}
	}
	if st.AheadCount < 1 || st.AheadCount > aheadMax {
		st.AheadCount = aheadDefault
	}
	return st
}

func (st settings) save(path string) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// changeSettings changes the settings as they are on the disk, so that
// what else changed there stays.
func (a *app) changeSettings(change func(*settings)) {
	st := loadSettings(a.settingsPath())
	change(&st)
	if err := st.save(a.settingsPath()); err != nil {
		log.Println("settings:", err)
		a.settingsErr.Set("Impossible d'enregistrer : " + err.Error())
	} else {
		a.settingsErr.Set("")
	}
	a.settings.Set(st)
}

// ── The system's side ───────────────────────────────────────────────────

// Tests replace these, which need the app to run.
var (
	openAtLogin    = func() bool { return mygo.App.OpenAtLogin() }
	setOpenAtLogin = func(open bool) {
		if err := mygo.App.SetOpenAtLogin(open); err != nil {
			go mygo.Dialog.Error("Impossible de changer le lancement à la connexion", err.Error())
		}
	}
	setDockHidden = func(hidden bool) {
		if hidden {
			mygo.App.Dock.Hide()
		} else {
			mygo.App.Dock.Show()
		}
	}
)

// hideDock takes the app's icon out of the Dock, or puts it back. macOS
// sends the app behind the others as it does: Réglages comes back.
func (a *app) hideDock(hidden bool) {
	a.changeSettings(func(st *settings) { st.HideDock = hidden })
	setDockHidden(hidden)
	if w := a.settingsWin; w != nil && !w.IsDestroyed() {
		mygo.App.Focus()
		w.Focus()
	}
}

// appMenu is MyGo's menu bar, with Réglages in the app's menu.
func (a *app) appMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			mygo.Separator(),
			a.settingsItem(),
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleFileMenu},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

func (a *app) settingsItem() *mygo.MenuItem {
	return &mygo.MenuItem{Label: "Réglages…", Accelerator: "Cmd+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings() }}
}
