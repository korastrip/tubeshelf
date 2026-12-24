//go:build darwin && !ios

package main

import "github.com/ebitengine/purego/objc"

// labelTray gives the menu bar icon's button the name VoiceOver reads,
// which MyGo has no option for. Main thread only.
func labelTray(label string) {
	button := objc.ID(objc.GetClass("NSStatusBarButton"))
	var find func(view objc.ID)
	find = func(view objc.ID) {
		if view == 0 {
			return
		}
		if objc.Send[bool](view, objcSel("isKindOfClass:"), button) {
			view.Send(objcSel("setAccessibilityLabel:"), nsString(label))
			return
		}
		for _, v := range objcArray(view.Send(objcSel("subviews"))) {
			find(v)
		}
	}
	for _, win := range objcArray(objcClass("NSApplication").Send(objcSel("sharedApplication")).Send(objcSel("windows"))) {
		find(win.Send(objcSel("contentView")))
	}
}

func objcArray(array objc.ID) []objc.ID {
	out := make([]objc.ID, objc.Send[uint](array, objcSel("count")))
	for i := range out {
		out[i] = array.Send(objcSel("objectAtIndex:"), uint(i))
	}
	return out
}
