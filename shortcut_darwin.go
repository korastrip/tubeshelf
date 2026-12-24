//go:build darwin && !ios

package main

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/ui"
)

// Carbon registers a shortcut the system or another app already has
// without a word. shortcutTaken looks for it among the system's, then asks
// for it alone, which fails when an app has it so, and gives it back at
// once. An app that did not ask for its own alone stays unseen.

const (
	carbonPath      = "/System/Library/Frameworks/Carbon.framework/Carbon"
	hotKeyExclusive = 1

	carbonCmd, carbonShift, carbonOption, carbonControl = 1 << 8, 1 << 9, 1 << 11, 1 << 12
	// carbonFn comes with the function keys and the arrows, pressed with
	// fn or not.
	carbonFn = 1 << 17
)

var (
	carbonOnce sync.Once
	carbonErr  error

	eventTarget      func() uintptr
	registerHotKey   func(code, mods uint32, id uint64, target uintptr, options uint32, ref *uintptr) int32
	unregisterHotKey func(ref uintptr) int32
	systemHotKeys    func(array *objc.ID) int32
)

// keyPlaces are the keys' codes by their place on the keyboard, Carbon's
// kVK constants.
var keyPlaces = map[ui.Key]uint32{
	ui.KeyA: 0x00, ui.KeyS: 0x01, ui.KeyD: 0x02, ui.KeyF: 0x03, ui.KeyH: 0x04, ui.KeyG: 0x05,
	ui.KeyZ: 0x06, ui.KeyX: 0x07, ui.KeyC: 0x08, ui.KeyV: 0x09, ui.KeyB: 0x0B, ui.KeyQ: 0x0C,
	ui.KeyW: 0x0D, ui.KeyE: 0x0E, ui.KeyR: 0x0F, ui.KeyY: 0x10, ui.KeyT: 0x11, ui.KeyO: 0x1F,
	ui.KeyU: 0x20, ui.KeyI: 0x22, ui.KeyP: 0x23, ui.KeyL: 0x25, ui.KeyJ: 0x26, ui.KeyK: 0x28,
	ui.KeyN: 0x2D, ui.KeyM: 0x2E,
	ui.Key1: 0x12, ui.Key2: 0x13, ui.Key3: 0x14, ui.Key4: 0x15, ui.Key5: 0x17, ui.Key6: 0x16,
	ui.Key7: 0x1A, ui.Key8: 0x1C, ui.Key9: 0x19, ui.Key0: 0x1D,
	ui.KeyEqual: 0x18, ui.KeyMinus: 0x1B, ui.KeyBracketRight: 0x1E, ui.KeyBracketLeft: 0x21,
	ui.KeyQuote: 0x27, ui.KeySemicolon: 0x29, ui.KeyBackslash: 0x2A, ui.KeyComma: 0x2B,
	ui.KeySlash: 0x2C, ui.KeyPeriod: 0x2F, ui.KeyBackquote: 0x32,
	ui.KeyEnter: 0x24, ui.KeyTab: 0x30, ui.KeySpace: 0x31, ui.KeyBackspace: 0x33, ui.KeyEscape: 0x35,
	ui.KeyDelete: 0x75, ui.KeyHome: 0x73, ui.KeyEnd: 0x77, ui.KeyPageUp: 0x74, ui.KeyPageDown: 0x79,
	ui.KeyLeft: 0x7B, ui.KeyRight: 0x7C, ui.KeyDown: 0x7D, ui.KeyUp: 0x7E,
	ui.KeyF1: 0x7A, ui.KeyF2: 0x78, ui.KeyF3: 0x63, ui.KeyF4: 0x76, ui.KeyF5: 0x60, ui.KeyF6: 0x61,
	ui.KeyF7: 0x62, ui.KeyF8: 0x64, ui.KeyF9: 0x65, ui.KeyF10: 0x6D, ui.KeyF11: 0x67, ui.KeyF12: 0x6F,
}

func loadCarbon() error {
	carbonOnce.Do(func() {
		lib, err := purego.Dlopen(carbonPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			carbonErr = err
			return
		}
		purego.RegisterLibFunc(&eventTarget, lib, "GetApplicationEventTarget")
		purego.RegisterLibFunc(&registerHotKey, lib, "RegisterEventHotKey")
		purego.RegisterLibFunc(&unregisterHotKey, lib, "UnregisterEventHotKey")
		purego.RegisterLibFunc(&systemHotKeys, lib, "CopySymbolicHotKeys")
	})
	return carbonErr
}

// shortcutTaken tells whether the system, or an app that asked for it
// alone, has a shortcut, its key by its place. Main thread only.
func shortcutTaken(accel string) error {
	k, err := ui.ParseKeyShortcut(accel)
	if err != nil {
		return err
	}
	code, ok := keyPlaces[k.Key]
	if !ok || loadCarbon() != nil {
		return nil // registering it tells
	}
	var mods uint32
	for _, m := range [...]struct {
		mod  ui.Modifiers
		mask uint32
	}{{ui.Super, carbonCmd}, {ui.Shift, carbonShift}, {ui.Alt, carbonOption}, {ui.Ctrl, carbonControl}} {
		if k.Mods&m.mod != 0 {
			mods |= m.mask
		}
	}
	if systemHas(code, mods) {
		return errTaken
	}
	var ref uintptr
	if registerHotKey(code, mods, 0, eventTarget(), hotKeyExclusive, &ref) != 0 {
		return errTaken
	}
	unregisterHotKey(ref)
	return nil
}

// systemHas tells whether a shortcut is one of the system's in use, those
// of the Keyboard settings.
func systemHas(code, mods uint32) bool {
	if loadPlayer() != nil { // which loads Foundation
		return false
	}
	found := false
	withPool(func() {
		var array objc.ID
		if systemHotKeys(&array) != 0 || array == 0 {
			return
		}
		defer array.Send(objcSel("release"))
		number := func(d objc.ID, key string) uint32 {
			return objc.Send[uint32](d.Send(objcSel("objectForKey:"), nsString(key)), objcSel("unsignedIntValue"))
		}
		for _, d := range objcArray(array) {
			has := number(d, "kHISymbolicHotKeyModifiers")
			if code >= 0x60 { // the function keys, the arrows and those above them
				has &^= carbonFn
			}
			if number(d, "kHISymbolicHotKeyEnabled") != 0 && number(d, "kHISymbolicHotKeyCode") == code && has == mods {
				found = true
			}
		}
	})
	return found
}
