package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// shownFolders are the folders inside the folder shown, which the grid
// shows before its playlists, as cards of their own.
func (a *app) shownFolders() []Folder {
	if a.query.Get() != "" {
		return nil
	}
	id := a.folderNav()
	if id == "" {
		return nil
	}
	return a.space().children(id)
}

// folderThumbs are the thumbnails of the first playlists in a folder and
// the folders inside it, at most four.
func (a *app) folderThumbs(id string) []string {
	sp := a.space()
	in := sp.descendants(id)
	var out []string
	for _, it := range sp.Items {
		if in[it.Folder] && it.Thumb != "" {
			out = append(out, it.Thumb)
			if len(out) == 4 {
				break
			}
		}
	}
	return out
}

// folderCard is a folder in the grid, the size of a playlist's card: a
// mosaic of what it holds, and a pane of glass with its name and count,
// as the playlists have.
func (a *app) folderCard(f Folder, compact bool) {
	over := ui.NewSignal(false)
	ring := s.Shadow(s.BoxShadow{Spread: 3, Color: accent}, s.BoxShadow{Y: 14, Blur: 30, Color: s.RGBA(0, 0, 0, 0.28)})
	ui.Box().Style(cardStyle, s.Background(thumbBg), s.When(over, ring, s.Scale(1.03))).
		Label(f.Name).Role(ui.RoleButton).
		OnClick(func() { a.goTo("f:" + f.ID) }).
		Drag(&dragFolder{f.ID}).
		OnDragOver(func(_ *dragItems, in bool) { over.Set(in) }).
		OnDrop(func(d *dragItems, _ ui.Point) { a.moveItems(d.IDs, f.ID) }).
		OnDragOver(func(d *dragFolder, in bool) { over.Set(in && d.ID != f.ID) }).
		OnDrop(func(d *dragFolder, _ ui.Point) { a.moveFolder(d.ID, f.ID) }).
		ContextMenu(func(m *ui.Menu) { a.folderMenu(m, f.ID) }).
		Children(func() {
			// The mosaic: one thumbnail fills the card, two share it, more
			// make a square of four.
			ui.DynamicOn(func() string { return strings.Join(a.folderThumbs(f.ID), "\n") }, func(joined string) {
				var th []string
				if joined != "" {
					th = strings.Split(joined, "\n")
				}
				full := s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
				switch len(th) {
				case 0:
					ui.Box().Style(full, s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 0, 60, 0)).Children(func() {
						ui.Icon(filledFolder()).Style(s.Width(64), s.Height(64), s.TextColor(folderInk))
					})
				case 1:
					netimage.Image(th[0], netimage.Options{MaxSide: 720}).Style(full)
				default:
					ui.Column().Style(full, s.Gap(2)).Children(func() {
						for r := 0; r < 2; r++ {
							ui.Row().Style(s.Grow(1), s.Gap(2), s.MinHeight(0)).Children(func() {
								for c := 0; c < 2; c++ {
									i := r*2 + c
									if len(th) == 2 {
										i = c
										if r == 1 {
											return
										}
									}
									ui.Box().Style(s.Grow(1), s.Basis(0), s.Overflow(s.Clip), s.Background(thumbBg)).Children(func() {
										if i < len(th) {
											netimage.Image(th[i], netimage.Options{MaxSide: 360}).Style(fill)
										}
									})
								}
							})
						}
					})
				}
			})
			// The playlists' pane: drawn in the card, so that it clips and
			// moves with it (native glass is a view of its own over the
			// window, which neither clips nor follows the card's motion).
			pad := cardInset(compact)
			ui.Row().Style(paneStyle, s.Direction(s.Horizontal), s.Left(pad), s.Right(pad), s.Bottom(pad),
				s.Gap(8), s.Radius(cardRadius-pad), s.Align(s.Center),
				s.When(compact, s.Padding(9, 11))).
				Children(func() {
					ui.Icon(filledFolder()).Style(s.Width(20), s.Height(20), s.TextColor(folderInk), s.NoShrink(true))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(f.Name).Style(s.FontWeight(s.Semibold), s.FontSize(func() float32 {
							if compact {
								return 13.5
							}
							return 16
						}()), s.LetterSpacing(-0.2), oneLine, s.TextColor(ink))
						ui.Text(func() string {
							n := plural(a.space().count(f.ID), "playlist", "playlists")
							if k := len(a.space().children(f.ID)); k > 0 {
								n += " · " + plural(k, "dossier", "dossiers")
							}
							return n
						}).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(textSoft), oneLine)
					})
				})
		})
}
