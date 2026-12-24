package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// stubSystem stands for macOS's side of the settings.
func stubSystem(t *testing.T) (login, dockHidden *bool, keys map[string]func()) {
	login, dockHidden, keys = new(bool), new(bool), map[string]func(){}
	o1, o2, o3, o4, o5, o6 := openAtLogin, setOpenAtLogin, setDockHidden, registerShortcut, unregisterShortcut, shortcutFree
	t.Cleanup(func() {
		openAtLogin, setOpenAtLogin, setDockHidden, registerShortcut, unregisterShortcut, shortcutFree = o1, o2, o3, o4, o5, o6
	})
	openAtLogin = func() bool { return *login }
	setOpenAtLogin = func(on bool) { *login = on }
	setDockHidden = func(on bool) { *dockHidden = on }
	shortcutFree = func(accel string) error {
		if accel == "Super+Alt+t" {
			return errTaken
		}
		return nil
	}
	registerShortcut = func(accel string, fn func()) error {
		if strings.HasSuffix(accel, "F5") {
			return errors.New("refusé")
		}
		keys[accel] = fn
		return nil
	}
	unregisterShortcut = func(accel string) { delete(keys, accel) }
	return login, dockHidden, keys
}

// TestSettingsPersist keeps the settings across launches, and apart from
// the library, which the MCP server writes.
func TestSettingsPersist(t *testing.T) {
	stubSystem(t)
	a, _ := newTestApp(t)
	if st := a.settings.Peek(); st != (settings{AheadCount: aheadDefault}) {
		t.Fatalf("first settings: %+v", st)
	}
	a.hideDock(true)
	a.setShortcut(ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyA}, ui.KeyQ)

	// The MCP server adds a tag; what the app writes next keeps it, and
	// what the server writes keeps the settings.
	mcpCall(t, a.path, testYouTube(t), `{"name":"create_folder","arguments":{"name":"MCP"}}`)
	a.changeSettings(func(st *settings) { st.Ahead, st.AheadCount = true, 5 })
	mcpCall(t, a.path, testYouTube(t), `{"name":"create_folder","arguments":{"name":"MCP 2"}}`)

	want := settings{Shortcut: "Super+Alt+q", ShortcutLabel: "Super+Alt+a", HideDock: true, Ahead: true, AheadCount: 5}
	again := newApp(a.path)
	if st := again.settings.Peek(); st != want {
		t.Errorf("settings %+v, want %+v", st, want)
	}
	var names []string
	for _, f := range again.sp().Folders {
		names = append(names, f.Name)
	}
	if !slices.Contains(names, "MCP") || !slices.Contains(names, "MCP 2") {
		t.Errorf("folders %q", names)
	}

	// Another window's change on the disk is not undone.
	other := loadSettings(a.settingsPath())
	other.AheadCount = 2
	if err := other.save(a.settingsPath()); err != nil {
		t.Fatal(err)
	}
	a.changeSettings(func(st *settings) { st.HideDock = false })
	if st := loadSettings(a.settingsPath()); st.AheadCount != 2 || st.HideDock {
		t.Errorf("after both: %+v", st)
	}
}

func TestLoadSettingsWrong(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, data := range []string{`{`, `{"downloadAheadCount":99}`, `{"downloadAhead":"oui"}`} {
		os.WriteFile(path, []byte(data), 0o644)
		if st := loadSettings(path); st != (settings{AheadCount: aheadDefault}) {
			t.Errorf("%s: %+v", data, st)
		}
	}
}

func TestSettingsView(t *testing.T) {
	login, dockHidden, keys := stubSystem(t)
	a, _ := newTestApp(t)
	a.sp().Tracks = map[string]*Track{"i1": {Videos: []Video{{ID: "v1", Title: "Un"}, {ID: "v2", Title: "Deux"}}}}
	a.local.Set(map[string]localVideo{"v1": {ID: "v1"}})
	tt := ui.NewTester(a.settingsView, 620, settingsH)
	tt.SetLocale("fr")
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Advance(0)
	}
	saved := func() settings { return loadSettings(a.settingsPath()) }
	if *login || *dockHidden || len(keys) > 0 || saved() != (settings{AheadCount: aheadDefault}) {
		t.Fatal("opening the window changed something")
	}

	click("Lancer à la connexion")
	click("Masquer l'icône du Dock")
	if !*login || !*dockHidden || !saved().HideDock {
		t.Errorf("login %t, dock hidden %t, saved %+v", *login, *dockHidden, saved())
	}

	click("Raccourci")
	if tt.HasText("Lancer à la connexion") {
		t.Error("the general settings stay in another tab")
	}
	// The shortcut: refused, taken, recorded, refused by macOS, cleared.
	const field = "Raccourci pour lire la prochaine vidéo"
	if !tt.HasText("Choisir un raccourci") {
		t.Errorf("the empty field: %q", tt.Texts())
	}
	click(field)
	if !tt.HasText("Tape le raccourci") {
		t.Errorf("the field recording: %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if saved().Shortcut != "" || !tt.HasText("⌘ seul sert aux apps : ajoute ⌥ ou ⌃") {
		t.Errorf("⌘K: %+v, %q", saved(), tt.Texts())
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyT)
	if saved().Shortcut != "" || !tt.HasText(errTaken.Error()) {
		t.Errorf("a shortcut taken: %+v, %q", saved(), tt.Texts())
	}
	tt.Key(ui.Cmd|ui.Alt, ui.KeyP)
	tt.Advance(0)
	if saved().Shortcut != "Super+Alt+p" || len(keys) != 1 || keys["Super+Alt+p"] == nil {
		t.Errorf("recorded: %+v, keys %v", saved(), keys)
	}
	if a.shortcutBadge() == "" {
		t.Error("the menu does not show the shortcut")
	}
	shot(t, tt, "settings-light")
	tt.SetDark(true)
	tt.Advance(0)
	shot(t, tt, "settings-dark")

	click(field)
	if len(keys) != 0 {
		t.Error("still listening while recording")
	}
	tt.Key(0, ui.KeyEscape)
	if len(keys) != 1 {
		t.Error("not listening again after Escape")
	}
	click(field)
	click("Lecteur")
	if len(keys) != 1 {
		t.Error("not listening again after leaving the tab while recording")
	}
	click("Raccourci")
	click(field)
	tt.Key(0, ui.KeyF5)
	tt.Advance(0)
	if len(keys) != 0 || a.shortcutBadge() != "" || !strings.Contains(a.shortcutErr.Peek(), "refusé") || !tt.HasText(a.shortcutErr.Peek()) {
		t.Errorf("refused by macOS: keys %v, %q", keys, a.shortcutErr.Peek())
	}
	click(field)
	tt.Key(0, ui.KeyBackspace)
	tt.Advance(0)
	if saved().Shortcut != "" || saved().ShortcutLabel != "" || a.shortcutErr.Peek() != "" {
		t.Errorf("cleared: %+v, %q", saved(), a.shortcutErr.Peek())
	}

	click("Lecteur")
	shot(t, tt, "settings-player")
	click("Nouvelle fenêtre")
	if st := saved(); !st.PlayerWindow || st.TrashFinished {
		t.Errorf("player: %+v", st)
	}
	click("Supprimer la vidéo une fois terminée")
	click("Intégré")
	if st := saved(); st.PlayerWindow || !st.TrashFinished {
		t.Errorf("player: %+v", st)
	}

	click("Téléchargements")
	click("Télécharger d'avance")
	click("2")
	if st := saved(); !st.Ahead || st.AheadCount != 2 || !tt.HasText("1 sur 2 déjà sur le Mac") {
		t.Errorf("ahead: %+v, %q", st, tt.Texts())
	}
	a.aheadFails.Set([]aheadFail{{"v2", "Deux", "réseau"}})
	tt.Advance(0)
	if !tt.HasText("Raté : Deux (réseau)") {
		t.Errorf("no failure: %q", tt.Texts())
	}
	shot(t, tt, "settings-ahead")
	click("Général")
	shot(t, tt, "settings-general")
	click("Téléchargements")
	click("Réessayer")
	if len(a.aheadFails.Peek()) > 0 {
		t.Error("the failure stays")
	}
	if len(tt.Untracked()) > 0 {
		t.Errorf("signals read outside bindings: %v", tt.Untracked())
	}
}
