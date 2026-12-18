package main

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The cards' motion: when the place shown changes (a tag, a folder, a
// search), the cards that stay glide to their new places, and the others
// leave and come with a fade and a little zoom, on a spring.
var (
	cardMotion = &ui.Transition{
		Animation:    ui.Animation{Spring: ui.Smooth.Spring},
		Position:     true,
		Opacity:      true,
		Pose:         true,
		ExitDuration: 160_000_000,
	}
	cardEnter = s.Enter(s.Opacity(0), s.Scale(0.9), s.Y(18))
	cardExit  = s.Exit(s.Opacity(0), s.Scale(0.92))
)

// gridView lays the cards out in as many columns as fit, and animates
// them as the items change.
func (a *app) gridView(layout int) {
	minW, h := float32(280), float32(300)
	if layout == layoutGrid {
		minW, h = 200, 214
	}
	const gap = 18
	var wrap ui.Element
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(8, pageInset, 24, pageInset)).Children(func() {
		// Cards dropped between cards, in a gap, go where the drag showed.
		ui.Row().Ref(&wrap).Style(s.Width(s.Fill), s.Wrap(true), s.GapX(gap), s.GapY(gap), s.Align(s.Start)).
			OnDrop(func(_ *dragItems, _ ui.Point) { a.dropHere() }).Children(func() {
			cols := ui.NewMemo(func() int {
				w := wrap.Size().Get().Width
				return max(1, int((w+gap)/(minW+gap)))
			})
			a.gridCols = cols
			width := ui.NewMemo(func() float32 {
				w := wrap.Size().Get().Width
				n := float32(cols.Get())
				return max(minW, (w-gap*(n-1))/n) - 0.5
			})
			cell := func() s.Attr {
				return s.Of(s.Height(h), s.Width(func() s.Length { return s.Px(width.Get()) }), s.NoShrink(true),
					ui.Animate(cardMotion), cardEnter, cardExit)
			}
			// The folders inside the folder shown come first, as cards the
			// size of the playlists'.
			ui.For(a.shownFolders, func(f Folder) string { return f.ID }, func(f Folder) {
				ui.Box().Style(cell()).Children(func() { a.folderCard(f, layout == layoutGrid) })
			})
			// The playlists, in the order a drag going on would make.
			ui.For(a.displayed, func(it Item) string { return it.ID }, func(it Item) {
				box := ui.Box().Style(s.Height(h), s.Width(func() s.Length { return s.Px(width.Get()) }), s.NoShrink(true),
					ui.Animate(cardMotion), cardEnter, cardExit)
				a.cards[it.ID] = box
				ui.OnCleanup(func() {
					if a.cards[it.ID] == box {
						delete(a.cards, it.ID)
					}
				})
				box.Children(func() { a.card(it, layout == layoutGrid) })
			})
		})
	})
}

// pick chooses an item as a click does: alone, toggled with ⌘, or the
// range from the last one chosen with ⇧.
func (a *app) pick(id string, mods ui.Modifiers) {
	switch {
	case mods&ui.Cmd != 0:
		a.chosen.Toggle(id)
		a.selected.Set(id)
	case mods&ui.Shift != 0 && a.selected.Peek() != "":
		a.chooseRange(a.selected.Peek(), id)
	default:
		a.chosen.Replace(id)
		a.selected.Set(id)
	}
}

// chooseRange chooses the items shown from one to another.
func (a *app) chooseRange(from, to string) {
	shown := a.shownMemo.Peek()
	i := slices.IndexFunc(shown, func(it Item) bool { return it.ID == from })
	j := slices.IndexFunc(shown, func(it Item) bool { return it.ID == to })
	if i < 0 || j < 0 {
		a.chosen.Replace(to)
		return
	}
	if i > j {
		i, j = j, i
	}
	var ids []string
	for _, it := range shown[i : j+1] {
		ids = append(ids, it.ID)
	}
	a.chosen.Replace(ids...)
}

// step moves the keyboard's cursor among the cards: by one sideways, by a
// row up and down; with ⇧ it extends what is chosen.
func (a *app) step(dx, dy int, extend bool) {
	shown := a.shownMemo.Peek()
	if len(shown) == 0 {
		return
	}
	cols := 1
	if a.gridCols != nil && a.layout.Peek() != layoutList {
		cols = a.gridCols.Peek()
	}
	cur := a.selected.Peek()
	i := slices.IndexFunc(shown, func(it Item) bool { return it.ID == cur })
	if i < 0 {
		i = 0
	} else {
		i = min(max(i+dx+dy*cols, 0), len(shown)-1)
	}
	id := shown[i].ID
	if extend {
		anchor := cur
		if anchor == "" {
			anchor = id
		}
		a.chosen.Add(anchor)
		a.chosen.Add(id)
		a.selected.Set(id)
	} else {
		a.chosen.Replace(id)
		a.selected.Set(id)
	}
	if el, ok := a.cards[id]; ok {
		anim := ui.Snappy
		el.ScrollIntoView(ui.ScrollIntoViewOptions{Animation: &anim})
	}
}

func (a *app) chooseAll() {
	var ids []string
	for _, it := range a.shownMemo.Peek() {
		ids = append(ids, it.ID)
	}
	a.chosen.Replace(ids...)
}
