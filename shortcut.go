package main

import (
	"errors"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The global shortcut playing the next video, from any app.

// Tests replace these, which need the app to run.
var (
	shortcutFree     = shortcutTaken
	registerShortcut = func(accel string, fn func()) error {
		if err := shortcutTaken(accel); err != nil {
			return err
		}
		if err := mygo.GlobalShortcut.Register(accel, fn); err != nil {
			return errors.New("macOS refuse ce raccourci")
		}
		return nil
	}
	unregisterShortcut = func(accel string) { mygo.GlobalShortcut.Unregister(accel) }
)

var errTaken = errors.New("déjà pris par le système ou une autre app")

// shortcutShown is the shortcut as the user typed it, zero for none.
func (st settings) shortcutShown() ui.KeyShortcut {
	k, err := ui.ParseKeyShortcut(st.ShortcutLabel)
	if err != nil || k.IsZero() {
		k, _ = ui.ParseKeyShortcut(st.Shortcut)
	}
	return k
}

// checkShortcut refuses the shortcuts that would take from every app a
// key they type or use themselves.
func checkShortcut(k ui.KeyShortcut) error {
	if k.Key >= ui.KeyF1 && k.Key <= ui.KeyF12 {
		return nil
	}
	switch k.Mods {
	case ui.Cmd:
		return errors.New("⌘ seul sert aux apps : ajoute ⌥ ou ⌃")
	case ui.Alt, ui.Alt | ui.Shift:
		return errors.New("⌥ sert à écrire : ajoute ⌘ ou ⌃")
	}
	return nil
}

// atPlace is a shortcut with its key by its place on the keyboard: the
// system takes no other, and A is where Q is on another layout.
func atPlace(k ui.KeyShortcut, place ui.Key) ui.KeyShortcut {
	if place != ui.KeyUnknown {
		k.Key = place
	}
	return k
}

// setShortcut keeps the shortcut and has the system listen to it; the
// zero one is none.
func (a *app) setShortcut(k ui.KeyShortcut, place ui.Key) {
	a.changeSettings(func(st *settings) {
		st.Shortcut, st.ShortcutLabel = "", ""
		if !k.IsZero() {
			st.Shortcut, st.ShortcutLabel = atPlace(k, place).Accelerator(), k.Accelerator()
		}
	})
	a.listenShortcut()
}

// listenShortcut has the system listen to the shortcut of the settings, in
// place of the one before.
func (a *app) listenShortcut() {
	a.pauseShortcut()
	a.shortcutErr.Set("")
	st := a.settings.Peek()
	if st.Shortcut == "" {
		return
	}
	if err := registerShortcut(st.Shortcut, a.playNext); err != nil {
		a.shortcutErr.Set(st.shortcutShown().String() + " ne marche pas : " + err.Error())
		return
	}
	a.listening = st.Shortcut
}

// pauseShortcut stops listening, as while the user records another.
func (a *app) pauseShortcut() {
	if a.listening != "" {
		unregisterShortcut(a.listening)
		a.listening = ""
	}
}
