package main

import (
	"slices"
	"strings"
	"unicode"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
	"github.com/egoist/mygo/ui/netimage"
)

// The glass dialogs' measures, the palette's and every other's. The rows,
// the thumbnail and the bar at the bottom sit at panelInset from the
// panel's edges, their corners panelRadius less it, so that the curves
// run parallel; inside a row, its content starts spotPad in, in a column
// which the field, the section titles and the icons share. A dialog of
// text and buttons keeps them at formInset, where a capsule's corners
// follow the panel's.
const (
	panelRadius = 30
	panelInset  = 12
	innerRadius = panelRadius - panelInset
	capsuleH    = 28
	formInset   = panelRadius - capsuleH/2
	spotPad     = 14
	spotRow     = 46
	spotIcon    = 28
)

// Glass dialogs: a pane of the system's Liquid Glass, without the
// theme's opaque surface.
var (
	glassDialog = s.Of(s.Background(s.Transparent), s.BorderWidth(0), s.Radius(panelRadius),
		s.Shadow(s.BoxShadow{Y: 24, Blur: 60, Color: s.RGBA(0, 0, 0, 0.35)}))
	// bareField is a text field drawn as text alone, for glass.
	// Its few DIPs above and below keep the tops of tall letters (the dot
	// of a j, accents on capitals) inside the field, which clips.
	bareField = s.Of(s.Background(s.Transparent), s.BorderWidth(0), s.Padding(4, 0), s.LineHeight(1.3),
		s.Focused(s.Background(s.Transparent), s.BorderWidth(0), s.Shadow(s.BoxShadow{})),
		s.Hover(s.Background(s.Transparent)), s.PlaceholderColor(textMuted))
	// keycap is a shortcut written whole, as the help lists them, in the
	// caps keys draws.
	keycap = s.Of(keyStyle, s.NoWrap(true))
)

// keyRadius rounds the keycaps: a 22 DIP cap at 12 in a result row,
// whose corners are innerRadius.
const keyRadius = innerRadius - panelInset

// keyStyle is a key of a shortcut, each in its own outlined cap.
var keyStyle = s.Of(s.MinWidth(22), s.Height(22), s.Padding(0, 6), s.Radius(keyRadius),
	s.BorderWidth(1), s.BorderColor(softLine), s.Align(s.Center), s.Justify(s.Center),
	s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(textSoft))

// spaceBadge is a space's mark, as the sidebar shows it: its initial in
// a square tinted with its color.
func spaceBadge(name string, color int, size float32) {
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.Background(folderColor(color).Alpha(0.22))).Children(func() {
		ui.Text(initial(name)).Style(s.FontSize(size*0.54), s.FontWeight(s.Semibold))
	})
}

// keys draws a shortcut's keys as caps, one by one: ⌥ ⌘ N.
func keys(text string) {
	ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
		for _, r := range text {
			// One width for every key, so that the same key lines up
			// from one row to the next.
			ui.Row().Style(keyStyle, s.Width(24), s.Padding(0)).Children(func() { ui.Text(string(r)) })
		}
	})
}

// spotSection is a titled group of results.
type spotSection struct {
	Title string
	Items []command.Item
}

// sectionOf names the group of a result, by its ID's kind.
func sectionOf(id string) string {
	kind, rest, _ := strings.Cut(id, ":")
	switch {
	case kind == "act":
		return "Actions"
	case kind == "nav" && strings.HasPrefix(rest, "f:"), kind == "move":
		return "Dossiers"
	case kind == "nav" && strings.HasPrefix(rest, "t:"):
		return "Tags"
	case kind == "nav" && strings.HasPrefix(rest, "c:"):
		return "Chaînes"
	case kind == "nav":
		return "Aller à"
	case kind == "space":
		return "Spaces"
	}
	return "Playlists"
}

// sections groups results in the order of their first one.
func sections(items []command.Item) []spotSection {
	var out []spotSection
	for _, it := range items {
		name := sectionOf(it.ID)
		i := slices.IndexFunc(out, func(x spotSection) bool { return x.Title == name })
		if i < 0 {
			out = append(out, spotSection{Title: name})
			i = len(out) - 1
		}
		out[i].Items = append(out[i].Items, it)
	}
	return out
}

// spotlight is a palette in the look of macOS's Spotlight: a glass pane,
// a big field, the results grouped under titles, and a bar of what Enter
// does. It searches as command.Palette does.
func (a *app) spotlight(st *command.State, items *ui.Memo[[]command.Item], choose func(id string)) {
	ui.Watch(st.Open.Get, func(open, _ bool) {
		if !open {
			st.Query.Set("")
		}
	})
	ui.Dialog(st.Open, func(panel ui.Element) {
		panel.Label(st.Label).Style(glassDialog, s.Width(640), s.MaxWidth(s.Percent(100)),
			s.Padding(panelInset), s.Gap(0)).Material(glass.Glass{Native: true})
		shown := ui.NewMemoFunc(func() []command.Item { return search(items.Get(), st.Query.Get()) }, nil)
		// The order the keys go through: the sections', as they show.
		order := ui.NewMemoFunc(func() []string {
			var ids []string
			for _, sec := range sections(shown.Get()) {
				for _, it := range sec.Items {
					ids = append(ids, it.ID)
				}
			}
			return ids
		}, slices.Equal)
		chosen := ui.NewSignal("")
		ui.Watch(func() string {
			if l := order.Get(); len(l) > 0 {
				return l[0]
			}
			return ""
		}, func(id, _ string) { chosen.Set(id) })
		rows := map[string]ui.Element{}
		pick := func(id string) {
			if id == "" {
				return
			}
			st.Open.Set(false)
			choose(id)
		}
		step := func(n int) {
			l := order.Peek()
			if len(l) == 0 {
				return
			}
			i := (slices.Index(l, chosen.Peek()) + n + len(l)) % len(l)
			chosen.Set(l[i])
			if el, ok := rows[l[i]]; ok {
				el.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		}

		// The field.
		ui.Row().Style(fieldRowStyle).
			OnKey(func(k ui.KeyEvent) bool {
				if k.Mods != 0 {
					return false
				}
				switch k.Key {
				case ui.KeyDown:
					step(1)
				case ui.KeyUp:
					step(-1)
				default:
					return false
				}
				return true
			}).Children(func() {
			ui.Box().Style(s.Width(spotIcon), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Icon(icon("search")).Style(s.Width(20), s.Height(20), muted)
			})
			in := ui.TextInput(st.Query).Placeholder(st.Placeholder).OnSubmit(func() { pick(chosen.Peek()) })
			in.Label(st.Label).FocusRing(false).Style(bareField, s.Grow(1), s.FontSize(20)).Focus()
		})

		// The results, by section.
		ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(400), s.MinHeight(0), s.Padding(0, 0, 4, 0)).
			Hidden(func() bool { return len(shown.Get()) == 0 }).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				ui.For(func() []spotSection { return sections(shown.Get()) }, func(sec spotSection) string { return sec.Title }, func(sec spotSection) {
					ui.Text(sec.Title).Style(s.FontSize(titleSize), s.FontWeight(s.Semibold), s.TextColor(textMuted),
						s.Padding(sectionAbove, spotPad, sectionBelow, spotPad))
					for _, it := range sec.Items {
						row := ui.Row().Style(s.Height(spotRow), s.Gap(spotPad), s.Padding(0, spotPad), s.Align(s.Center),
							s.Radius(innerRadius), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(hoverBg)),
							s.When(func() bool { return chosen.Get() == it.ID }, s.Background(chosenBg), s.Hover(s.Background(chosenBg)))).
							Label(it.Title).Style(s.Cursor(s.CursorPointer)).OnClick(func() { pick(it.ID) }).
							OnHover(func(in bool) {
								if in {
									chosen.Set(it.ID)
								}
							})
						rows[it.ID] = row
						row.Children(func() { a.spotRow(it) })
					}
				})
			})
		})
		ui.Show(func() bool { return len(shown.Get()) == 0 && st.Query.Get() != "" }, func() {
			ui.Text(st.EmptyText).Style(muted, s.Padding(8, spotPad, 16, spotPad+spotIcon+spotPad))
		})

		// What Enter does, at the bottom, as Spotlight's bar.
		actionBar(bar{Primary: func() string { return enterLabel(chosen.Get()) }, Run: func() { pick(chosen.Peek()) },
			Cancel: "Fermer", Close: func() { st.Open.Set(false) }})
	})
}

// bar is what the bar at the bottom of a panel holds: what comes at its
// start, what Enter (or Key) does, and what Escape does.
type bar struct {
	Left    func()
	Primary func() string
	Key     string      // "↵" when empty
	Enabled func() bool // nil: always
	Run     func()
	Cancel  string
	Close   func()
}

// actionBar is the bar at the bottom of the app's panels, as
// Spotlight's: at its end, what Enter does and what Escape does, with
// their keys, each a button.
func actionBar(b bar) {
	segment := s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Padding(4, 6, 4, 10), s.Radius(999),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(hoverBg)), s.Pressed(s.Background(chosenBg)))
	if b.Key == "" {
		b.Key = "↵"
	}
	enabled := b.Enabled
	if enabled == nil {
		enabled = func() bool { return true }
	}
	ui.Row().Style(s.Padding(panelInset-4, 0, 0, 0), s.Align(s.Center), s.Gap(spotPad)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(0, 0, 0, spotPad), s.Align(s.Center)).Children(func() {
			if b.Left != nil {
				b.Left()
			}
		})
		// The capsule's corners are the rows': its segments, 30 DIPs tall,
		// at 3 from its edges.
		ui.Row().Style(s.Gap(2), s.Padding(innerRadius-15), s.Radius(innerRadius), s.Background(chipBg), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Row().Style(segment, s.When(func() bool { return !enabled() }, s.Opacity(0.4), s.Cursor(s.CursorDefault))).
				Role(ui.RoleButton).Label(b.Primary()).OnClick(func() {
				if enabled() {
					b.Run()
				}
			}).Children(func() {
				ui.Text(b.Primary).Style(s.FontSize(13), s.FontWeight(s.Semibold))
				keys(b.Key)
			})
			ui.Box().Style(s.Width(1), s.Height(14), s.Background(softLine))
			ui.Row().Style(segment).Role(ui.RoleButton).Label(b.Cancel).OnClick(b.Close).Children(func() {
				ui.Text(b.Cancel).Style(s.FontSize(13), s.FontWeight(s.Medium), muted)
				ui.Row().Style(keyStyle).Children(func() { ui.Text("esc") })
			})
		})
	})
}

// fieldRowStyle places a panel's big field: its icon and its text in the
// rows' columns, its keys ending with theirs.
var fieldRowStyle = s.Of(s.Gap(spotPad), s.Padding(8, spotPad), s.Align(s.Center))

// fieldRow is a panel's big field, as Spotlight's: an icon in the
// icons' column, the text, and the Enter key that gives it, shown once
// there is something to give.
func fieldRow(iconFn func(), value *ui.Signal[string], placeholder string, submit func()) {
	ui.Row().Style(fieldRowStyle).Children(func() {
		ui.Box().Style(s.Width(spotIcon), s.Height(spotIcon), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(iconFn)
		in := ui.TextInput(value).Placeholder(placeholder).OnSubmit(submit)
		in.Label(placeholder).FocusRing(false).AutoFocus().Style(bareField, s.Grow(1), s.FontSize(20))
		ui.Row().Style(s.Opacity(func() float32 {
			if strings.TrimSpace(value.Get()) == "" {
				return 0
			}
			return 1
		}), ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true})).Children(func() { keys("↵") })
	})
}

// enterLabel says what Enter does to a result.
func enterLabel(id string) string {
	switch kind, _, _ := strings.Cut(id, ":"); kind {
	case "act":
		return "Lancer"
	case "item":
		return "Aperçu"
	case "move":
		return "Déplacer ici"
	case "space":
		return "Changer de space"
	case "":
		return "Ouvrir"
	}
	return "Aller"
}

// spotRow is a result: an icon, or the thumbnail of a playlist, its
// title, and at the end its keys or what it is.
func (a *app) spotRow(it command.Item) {
	kind, rest, _ := strings.Cut(it.ID, ":")
	well := s.Of(s.Width(spotIcon), s.Height(spotIcon), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Overflow(s.Clip))
	switch {
	case kind == "nav" && strings.HasPrefix(rest, "c:"):
		c, _ := a.sp().channel(rest[2:])
		ui.Box().Style(well).Children(func() { channelAvatar(c, 22) })
	case kind == "item":
		thumb := ""
		if p := a.sp().item(rest); p != nil {
			thumb = p.Thumb
		}
		ui.Box().Style(well, s.Background(thumbBg)).Children(func() {
			if thumb != "" {
				netimage.Image(thumb, netimage.Options{MaxSide: 160}).Style(fill)
			}
		})
	default:
		name, color := "sparkles", s.Color(textSoft)
		switch {
		case strings.HasPrefix(rest, "f:") || kind == "move":
			name = "folder"
			if f := a.sp().folder(strings.TrimPrefix(strings.TrimPrefix(rest, "f:"), "-")); f != nil {
				color = folderInk
			}
			if kind == "move" {
				if f := a.sp().folder(rest); f != nil {
					color = folderInk
				}
			}
		case strings.HasPrefix(rest, "t:"):
			name = "hash"
		case kind == "space":
			name = "docs"
		case kind == "nav":
			name = map[string]string{navHome: "home", navAll: "all", navRecent: "clock", navDownloads: "download", navPinned: "pin", navDone: "check", navUnsorted: "inbox"}[rest]
		case kind == "act":
			name = map[string]string{"add": "plus", "folder": "folderadd", "space": "sparkles", "help": "keyboard",
				"cards": "cards", "grid": "grid", "list": "list", "tag": "hash"}[rest]
		}
		ui.Box().Style(well, s.Background(chipBg)).Children(func() {
			if name == "folder" {
				ui.Icon(filledFolder()).Style(s.Width(17), s.Height(17), s.TextColor(color))
				return
			}
			ui.Icon(icon(name)).Style(s.Width(16), s.Height(16), s.TextColor(color))
		})
	}
	ui.Text(it.Title).Style(s.FontSize(14.5), s.FontWeight(s.Medium), oneLine, s.Grow(1), s.MinWidth(0))
	switch {
	case it.Shortcut.Key != ui.KeyUnknown:
		keys(ui.ShortcutText(it.Shortcut.Mods, it.Shortcut.Key))
	case it.Detail != "":
		ui.Text(it.Detail).Style(muted, s.FontSize(13), s.NoWrap(true), s.MaxWidth(220), oneLine)
	}
}

// search keeps the items each word of the query is found in, as letters
// in order, best first: a title starting with it, then holding it, then
// the rest.
func search(items []command.Item, query string) []command.Item {
	terms := strings.Fields(fold(query))
	if len(terms) == 0 {
		return items
	}
	type scored struct {
		it    command.Item
		score int
	}
	var out []scored
	for _, it := range items {
		title := fold(it.Title)
		all := title + " " + fold(it.Keywords) + " " + fold(it.Detail)
		score, ok := 0, true
		for _, t := range terms {
			switch {
			case strings.HasPrefix(title, t):
				score += 30
			case strings.Contains(title, " "+t):
				score += 20
			case strings.Contains(all, t):
				score += 10
			case subsequence(all, t):
				score++
			default:
				ok = false
			}
		}
		if ok {
			out = append(out, scored{it, score})
		}
	}
	slices.SortStableFunc(out, func(x, y scored) int { return y.score - x.score })
	res := make([]command.Item, len(out))
	for i, o := range out {
		res[i] = o.it
	}
	return res
}

func subsequence(text, q string) bool {
	r := []rune(q)
	i := 0
	for _, c := range text {
		if i < len(r) && c == r[i] {
			i++
		}
	}
	return i == len(r)
}

// fold lowers text and takes its accents off, so that "e" finds "é".
func fold(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch r {
		case 'é', 'è', 'ê', 'ë':
			r = 'e'
		case 'à', 'â', 'ä':
			r = 'a'
		case 'î', 'ï':
			r = 'i'
		case 'ô', 'ö':
			r = 'o'
		case 'ù', 'û', 'ü':
			r = 'u'
		case 'ç':
			r = 'c'
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
