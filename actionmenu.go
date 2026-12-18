package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// action is a row of an action menu.
type action struct {
	ID    string
	Label string
	Icon  string // a name of iconPaths; with no Icon nor Badge, no icon column
	// Badge is a letter in a small square of Tint, in place of the icon,
	// as a space's initial.
	Badge string
	Tint  s.Color
	Keys  string // its shortcut, as ui.ShortcutText writes it: ⌥⌘N
	// Checked marks the current choice, with a check before the keys.
	Checked  bool
	Danger   bool
	Disabled bool
	Run      func()
}

// The action menu's measures. The panel's corners are its rows' plus its
// inset, so that the curves run parallel; the separators span the rows'
// highlights. The title and the rows' icons start at amInset+amPad from
// the panel's edge, the field's icon too, and its text with the rows'.
// The title is a row's height, so that the panel has as much room above
// its first text as below its last.
const (
	amWidth       = 300
	amInset       = 6
	amPad         = 8
	amGap         = 8
	amSep         = 4
	amRowH        = 32
	amTitleH      = amRowH
	amIcon        = 16
	amCheck       = 14
	amRadius      = 16
	amRowRadius   = amRadius - amInset
	amMaxH        = 360
	amOffset      = 6
	amText        = bodySize
	amBadgeText   = 10
	amBadgeRadius = 4
)

var (
	amPanel = s.Of(s.Width(amWidth), s.Padding(amInset), s.Gap(0), s.Radius(amRadius),
		s.Background(s.Transparent), s.BorderWidth(0),
		s.Shadow(s.BoxShadow{Y: 10, Blur: 32, Color: s.RGBA(0, 0, 0, 0.22)}))
	amRow = s.Of(s.Direction(s.Horizontal), s.Height(amRowH), s.Padding(0, amPad), s.Gap(amGap),
		s.Align(s.Center), s.Radius(amRowRadius), s.FontSize(amText), s.TextColor(ink))
	amLine  = s.Of(s.Height(1), s.Margin(amSep, 0), s.Background(softLine), s.NoShrink(true))
	amTitle = s.Of(s.Height(amTitleH), s.Padding(0, amPad), s.Align(s.Center), s.NoShrink(true))
	amSlot  = s.Of(s.Width(amIcon), s.Height(amIcon), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
)

// menuOpts says how an action menu shows: its title, if any, whether it
// has a field filtering its rows, and where it opens (below the anchor,
// at its start, unless Place says otherwise).
type menuOpts struct {
	Title  func() string
	Search bool
	Place  ui.Placement
}

// actionMenu makes anchor a button that opens a panel of actions beside
// it, in the look of Raycast's action panel: a title, the groups of rows
// between separators, and with Search a field at the bottom that filters
// them. ↑ and ↓ move, ↵ runs, Esc or a press outside closes. groups is
// read as the panel opens and follows what it reads. A row without an
// icon or emoji has no icon column: give all of a menu's rows one, or
// none.
func actionMenu(anchor ui.Element, open *ui.Signal[bool], groups func() [][]action, o menuOpts) {
	p := o.Place
	if p.Side == 0 {
		p.Side = ui.SideBottom
	}
	if p.Offset == 0 {
		p.Offset = amOffset
	}
	title := o.Title
	if title == nil {
		title = func() string { return "" }
	}
	anchor.Role(ui.RoleButton).Focusable().Style(s.Cursor(s.CursorPointer)).OnClick(func() { open.Set(!open.Peek()) })

	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Label(func() string {
			if t := title(); t != "" {
				return t
			}
			return "Actions"
		}).Style(amPanel).Material(glass.Glass{Native: true}).KeepFocus()

		query := ui.NewSignal("")
		shown := ui.NewMemoFunc(func() [][]action { return filterActions(groups(), query.Get()) }, nil)
		// The rows the keys go through: those that run, as they show.
		order := ui.NewMemoFunc(func() []string {
			var ids []string
			for _, g := range shown.Get() {
				for _, act := range g {
					if !act.Disabled {
						ids = append(ids, act.ID)
					}
				}
			}
			return ids
		}, slices.Equal)
		chosen := ui.NewSignal("")
		ui.Watch(func() string { return query.Get() + "\x00" + strings.Join(order.Get(), "\x00") }, func(string, string) {
			id := ""
			if l := order.Peek(); len(l) > 0 {
				id = l[0]
			}
			chosen.Set(id)
		})
		rows := map[string]ui.Element{}
		run := func(id string) {
			for _, g := range shown.Peek() {
				for _, act := range g {
					if act.ID == id && !act.Disabled {
						open.Set(false)
						if act.Run != nil {
							act.Run()
						}
						return
					}
				}
			}
		}
		step := func(n int) {
			l := order.Peek()
			if len(l) == 0 {
				return
			}
			at := slices.Index(l, chosen.Peek())
			i := (at + n + len(l)) % len(l)
			if at < 0 && n < 0 {
				i = len(l) - 1
			}
			chosen.Set(l[i])
			if el, ok := rows[l[i]]; ok {
				el.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		}
		onKey := func(k ui.KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeyDown:
				step(1)
			case ui.KeyUp:
				step(-1)
			case ui.KeyEnter:
				run(chosen.Peek())
			default:
				return false
			}
			return true
		}

		ui.Show(func() bool { return title() != "" }, func() {
			ui.Row().Style(amTitle).Children(func() {
				ui.Text(title).Style(s.FontSize(titleSize), s.FontWeight(s.Semibold), muted, oneLine)
			})
		})

		// The scroll bar runs in the panel's inset, clear of the keys.
		ui.ScrollView().Style(s.MaxHeight(amMaxH), s.MinHeight(0), s.Margin(0, -amInset, 0, 0), s.Padding(0, amInset, 0, 0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					clear(rows)
					gs := shown.Get()
					if len(gs) == 0 {
						ui.Row().Style(amRow).Children(func() {
							ui.Text("Aucune action").Style(muted)
						})
						return
					}
					// A menu with a choice keeps the check's slot in each of
					// its rows, so that their keys line up.
					checks := false
					for _, g := range groups() {
						checks = checks || slices.ContainsFunc(g, func(act action) bool { return act.Checked })
					}
					for i, g := range gs {
						if i > 0 {
							ui.Box().Style(amLine).Role(ui.RoleSeparator)
						}
						for _, act := range g {
							rows[act.ID] = actionRow(act, checks, chosen, run)
						}
					}
				})
			})
		})

		if !o.Search {
			// The panel takes the keys.
			panel.Focusable().FocusRing(false).OnKey(onKey).Focus()
			return
		}
		ui.Box().Style(amLine)
		ui.Row().Style(amRow).Children(func() {
			ui.Icon(icon("search")).Style(amSlot, muted)
			in := ui.TextInput(query).Placeholder("Rechercher des actions…")
			in.OnKey(onKey)
			in.Label("Rechercher des actions").FocusRing(false).Style(bareField, s.Grow(1), s.FontSize(amText)).Focus()
		})
	}, p)
}

// actionRow is a row of an action menu: its icon, its label, its keys,
// and with checks, the check's slot at the end, marked if it is the
// current choice.
func actionRow(act action, checks bool, chosen *ui.Signal[string], run func(id string)) ui.Element {
	role := ui.RoleMenuItem
	if act.Checked {
		role = ui.RoleMenuItemRadio
	}
	color := s.Color(ink)
	if act.Danger {
		color = s.Palette.Danger
	}
	row := ui.Row().Style(amRow, s.TextColor(color),
		s.When(func() bool { return !act.Disabled && chosen.Get() == act.ID }, s.Background(chosenBg)),
		s.When(!act.Disabled, s.Cursor(s.CursorPointer)),
		s.When(act.Disabled, s.Opacity(0.4)),
	).Role(role).Label(act.Label).Checked(act.Checked).Disabled(act.Disabled)
	if !act.Disabled {
		row.Style(s.Cursor(s.CursorPointer)).OnClick(func() { run(act.ID) }).OnHover(func(in bool) {
			if in {
				chosen.Set(act.ID)
			}
		})
	}
	return row.Children(func() {
		switch {
		case act.Badge != "":
			ui.Box().Style(amSlot, s.Radius(amBadgeRadius), s.Background(act.Tint.Alpha(0.22))).Children(func() {
				ui.Text(act.Badge).Style(s.FontSize(amBadgeText), s.FontWeight(s.Semibold), s.NoWrap(true))
			})
		case act.Icon != "":
			iconColor := s.Color(textSoft)
			if act.Danger {
				iconColor = color
			}
			ui.Icon(icon(act.Icon)).Style(amSlot, s.TextColor(iconColor))
		}
		ui.Text(act.Label).Style(oneLine, s.Grow(1))
		if act.Keys != "" {
			keys(act.Keys)
		}
		if checks {
			ui.Box().Style(s.Width(amCheck), s.Height(amCheck), s.NoShrink(true)).Children(func() {
				if act.Checked {
					ui.Icon(icon("check")).Style(fill)
				}
			})
		}
	})
}

// filterActions keeps the actions whose label holds each word of query,
// accents aside, and the groups left with some.
func filterActions(groups [][]action, query string) [][]action {
	terms := strings.Fields(fold(query))
	if len(terms) == 0 {
		return groups
	}
	var out [][]action
	for _, g := range groups {
		var kept []action
		for _, act := range g {
			label := fold(act.Label)
			if !slices.ContainsFunc(terms, func(t string) bool { return !strings.Contains(label, t) }) {
				kept = append(kept, act)
			}
		}
		if len(kept) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

// initial is the first letter of name, uppercased, as a space's badge.
func initial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return ""
}
