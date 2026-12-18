package main

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// glassButton is a round button of interactive glass, showing an icon.
func glassButton(iconName, label, tip string, onClick func()) ui.Element {
	return ui.Row().Style(glassRound).
		Role(ui.RoleButton).Focusable().Label(label).Tooltip(tip).
		Material(glass.Glass{Interactive: true, Native: true}).
		OnClick(onClick).
		Children(func() { ui.Icon(icon(iconName)).Style(iconMd) })
}

// glassCapsule is a capsule of interactive glass, an icon and a label.
func glassCapsule(iconName, label, tip string, onClick func()) ui.Element {
	return ui.Row().Style(glassPill).
		Role(ui.RoleButton).Focusable().Label(label).Tooltip(tip).
		Material(glass.Glass{Interactive: true, Native: true}).
		OnClick(onClick).
		Children(func() {
			ui.Icon(icon(iconName)).Style(iconMd)
			ui.Text(label).Style(s.FontSize(bodySize), s.FontWeight(s.Medium), s.NoWrap(true))
		})
}

var (
	// glassPill's icon sits as far from its end as a glassRound's from
	// its edge.
	glassPill = s.Of(s.Cursor(s.CursorPointer), s.Height(glassH), s.Radius(glassH/2), s.Padding(0, 16, 0, (glassH-sideIcon)/2),
		s.Gap(8), s.Align(s.Center), s.TextColor(ink), s.NoShrink(true))
	glassRound = s.Of(s.Cursor(s.CursorPointer), s.Width(glassH), s.Height(glassH), s.Radius(glassH/2), s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(ink), s.Cursor(s.CursorPointer), s.NoShrink(true))
	// glassPanel is the sidebar: the system's glass over the window's.
	glassPanel = glass.Glass{Native: true, Clarity: 0.35}
)
