package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The room and the corners, in DIPs, on one scale (2, 4, 8, 12, 16, 20,
// 24…). A rounded box inside another, at an inset, is rounded by the outer
// radius less the inset, so that the curves run parallel; a capsule is
// rounded by half its height.
const (
	bodySize  = 13
	titleSize = 11.5 // section titles, everywhere

	// The room above and below a section title, box to box.
	sectionAbove = 16
	sectionBelow = 8

	// The window and the sidebar floating in it.
	windowRadius  = 26 // macOS 26's, with a toolbar
	sideMargin    = 8
	bandH         = 52 // the title bar's band, the traffic lights' line
	sideRadius    = windowRadius - sideMargin
	sidePad       = 10 // the rows from the sidebar's sides
	sideRowRadius = sideRadius - sidePad
	sideRowH      = 28
	sideRowGap    = 2

	// The sidebar's rows share columns: the icon's at the left edge,
	// the text's, and at the right the count and the arrow's, the same
	// gaps between them; a level deeper starts under the text of the
	// level above. Section titles start with the icons.
	sideInset  = 8 // a row's content from its sides
	sideGap    = 8
	sideIcon   = 16
	sideArrow  = 14
	sideIndent = sideIcon + sideGap

	// The main side: the title bar, the header and the content start and
	// end at pageInset from its edges.
	pageInset = 30
	glassH    = 40 // a glass button, the tab, the search capsule
	btnH      = 32 // a button without a frame, a button in a pillGroup
	pillInset = (glassH - btnH) / 2
	miniH     = 20 // a small round button in a row or a field
	iconS     = 14
)

// The look, after Craft's: a light window washed with a soft gradient, a
// floating translucent sidebar, white pills, and pastel cards with a thick
// rim of their folder's color.
var (
	windowGradient = ui.LinearGradient{Angle: 115, Oklab: true, Stops: []ui.GradientStop{
		{Color: s.Hex("#f0f0f2"), At: 0},
		{Color: s.Hex("#f5f4f5"), At: 0.5},
		{Color: s.Hex("#ebebed"), At: 1},
	}}
	windowGradientDark = ui.LinearGradient{Angle: 115, Oklab: true, Stops: []ui.GradientStop{
		{Color: s.Hex("#1c1c1f"), At: 0},
		{Color: s.Hex("#232326"), At: 0.5},
		{Color: s.Hex("#18181a"), At: 1},
	}}

	ink       = s.LightDark(s.Hex("#1d1d1f"), s.Hex("#f5f5f7"))
	textMuted = s.LightDark(s.RGBA(0, 0, 0, 0.5), s.RGBA(255, 255, 255, 0.55))
	textSoft  = s.LightDark(s.RGBA(0, 0, 0, 0.62), s.RGBA(255, 255, 255, 0.72))
	pillBg    = s.LightDark(s.Hex("#ffffff"), s.Hex("#3a3a40"))
	hoverBg   = s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.08))
	chosenBg  = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.13))
	dropBg    = s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.16))
	thumbBg   = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.07))
	softLine  = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.10))
	chipBg    = s.LightDark(s.RGBA(255, 255, 255, 0.55), s.RGBA(255, 255, 255, 0.16))
	// No color of our own: the accent is the text's, as macOS 26's
	// glass apps do, black in light mode and white in dark.
	accentLight = s.Hex("#1d1d1f")
	accentDark  = s.Hex("#f5f5f7")
	accent      = s.LightDark(accentLight, accentDark)
	// Folders are all of the text's color, white in dark mode.
	folderInk = ink

	fill    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	muted   = s.Of(s.TextColor(textMuted))
	soft    = s.Of(s.TextColor(textSoft))
	small   = s.Of(s.FontSize(12))
	oneLine = s.Of(s.SingleLine(true), s.MinWidth(0))

	// The sidebar floats over the window, inset from its edges.
	sidebarStyle = s.Of(
		// Inset from the window's edges as little as keeps the traffic
		// lights inside it with room around them, its corners parallel
		// to the window's.
		s.Width(260), s.NoShrink(true), s.Margin(sideMargin, 0, sideMargin, sideMargin), s.Radius(sideRadius),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: s.RGBA(0, 0, 0, 0.10)}),
	)

	sectionTitle = s.Of(s.FontSize(titleSize), s.FontWeight(s.Semibold), s.TextColor(textMuted),
		s.Padding(sectionAbove-sideRowGap, sideInset, sectionBelow-sideRowGap, sideInset))

	navRowStyle = s.Of(s.Cursor(s.CursorPointer),
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(sideGap),
		s.Padding(4, sideInset), s.Radius(sideRowRadius), s.MinHeight(sideRowH),
		s.FontSize(bodySize), s.TextColor(ink),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBg)),
	)
	navChosen = s.Of(s.Background(chosenBg), s.Hover(s.Background(chosenBg)))
	navDrop   = s.Of(s.Background(dropBg), s.Hover(s.Background(dropBg)))

	// The buttons without a frame share one look: transparent, hoverBg
	// under the pointer, chosenBg pressed (not the theme's opaque gray).
	bareBtn = s.Of(s.Cursor(s.CursorPointer),
		s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(ink), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(hoverBg)), s.Pressed(s.Background(chosenBg)),
		s.Disabled(s.Opacity(0.3)),
	)
	// plainBtn is an icon without a frame, as the arrows of the title bar
	// and the sidebar's toggle: round, as the glass buttons beside it.
	plainBtn = s.Of(bareBtn, s.Width(btnH), s.Height(btnH), s.Radius(btnH/2))
	// miniBtn is a small round icon in a row or a field: a disclosure
	// arrow, a section's +, the search's cross.
	miniBtn = s.Of(bareBtn, s.Width(miniH), s.Height(miniH), s.Radius(miniH/2))
	// pillGroup holds pillBtns at its inset, their capsules parallel to
	// its own: as tall as a glass button.
	pillGroup = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Padding(pillInset),
		s.Radius(glassH/2),
	)
	pillBtn = s.Of(bareBtn, s.Width(glassH), s.Height(btnH), s.Radius(btnH/2))
	pillOn  = s.Of(s.Background(chosenBg), s.Hover(s.Background(chosenBg)))
	iconMd  = s.Of(s.Width(sideIcon), s.Height(sideIcon), s.NoShrink(true))
	iconSm  = s.Of(s.Width(iconS), s.Height(iconS), s.NoShrink(true))

	// pill is a label as a capsule: a link's kind in the add dialog, a
	// tag in the list.
	pill = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Padding(3, 9), s.Radius(999),
		s.Background(chipBg), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(textSoft), s.NoWrap(true))

	cardStyle = s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Radius(cardRadius), s.Overflow(s.Clip),
		// One small shadow: a wide blur under each of the cards costs the
		// GPU more than the rest of the card.
		s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(0, 0, 0, 0.10)}),
		s.Cursor(s.CursorPointer),
		// Hover changes nothing: no shadow coming and going, no lift.
		ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}),
		s.Pressed(s.Scale(0.985)),
	)
	avatarSm = s.Of(s.Width(20), s.Height(20), s.Radius(10), s.NoShrink(true))
)

// folderColor is a folder's color, as its dot and icon show it.
func folderColor(i int) s.Color {
	if i < 0 || i >= len(folderColors) {
		i = 0
	}
	return s.Hex(folderColors[i])
}
