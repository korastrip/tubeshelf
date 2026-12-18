package main

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The Wrapped: the year in videos, as stories, one figure per slide on a
// color of its own. A click on the right goes on, on the left back, as do
// the arrows and the space bar.

// openWrapped opens the Wrapped's window, or brings it to the front.
func (a *app) openWrapped() {
	if a.wrappedWin != nil && !a.wrappedWin.IsDestroyed() {
		a.wrappedWin.Show()
		a.wrappedWin.Focus()
		return
	}
	a.wrappedWin = mygo.NewWindow(mygo.WindowOptions{
		Title:         "Wrapped " + itoa(time.Now().Year()),
		Width:         440,
		Height:        780,
		MinWidth:      360,
		MinHeight:     600,
		StateKey:      "wrapped",
		TitleBarStyle: mygo.TitleBarHiddenInset,
		Content:       ui.View(a.wrappedView),
	})
}

// slide is a page of the Wrapped: its colors and what it shows.
type slide struct {
	bg   ui.LinearGradient
	ink  s.Color
	body func()
}

func gradient(angle float32, colors ...string) ui.LinearGradient {
	g := ui.LinearGradient{Angle: angle, Oklab: true}
	for i, c := range colors {
		g.Stops = append(g.Stops, ui.GradientStop{Color: s.Hex(c), At: float32(i) / float32(len(colors)-1)})
	}
	return g
}

var (
	white = s.Hex("#ffffff")
	night = s.Hex("#16121f")

	wrapKicker = s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.Opacity(0.8))
	wrapHuge   = s.Of(s.FontSize(84), s.FontWeight(s.Black), s.LetterSpacing(-3), s.LineHeight(1), s.FontFeatures("tnum"))
	wrapBig    = s.Of(s.FontSize(34), s.FontWeight(s.Bold), s.LetterSpacing(-0.8), s.LineHeight(1.1), s.MaxLines(3))
	wrapLine   = s.Of(s.FontSize(17), s.FontWeight(s.Medium), s.LineHeight(1.4), s.Opacity(0.85))
	wrapIn     = s.Of(
		ui.Animate(&ui.Transition{Animation: ui.Smooth, Pose: true, Opacity: true}),
		s.Enter(s.Opacity(0), s.Y(18)),
	)
)

func (a *app) wrappedView() {
	c := ui.Current()
	dressWindow(c)
	bar := c.TitleBar()
	idx := ui.NewSignal(0)
	year := time.Now().Year()
	slides := ui.NewMemoFunc(func() []slide {
		a.rev.Get()
		now := time.Now()
		from := time.Date(year, time.January, 1, 0, 0, 0, 0, now.Location())
		in := summarize(collectWatches(a.lib.Spaces), finishedItems(a.lib.Spaces), from, now, true)
		return wrappedSlides(in, year)
	}, nil)
	cur := func() slide {
		list := slides.Get()
		return list[min(idx.Get(), len(list)-1)]
	}
	next := func() { idx.Set(min(idx.Peek()+1, len(slides.Peek())-1)) }
	prev := func() { idx.Set(max(idx.Peek()-1, 0)) }
	ui.Shortcut(0, ui.KeyRight, next)
	ui.Shortcut(0, ui.KeySpace, next)
	ui.Shortcut(0, ui.KeyLeft, prev)

	ui.Box().Style(fill, s.Dynamic(func() s.Attr {
		sl := cur()
		return s.Of(ui.GradientFill(&sl.bg), s.TextColor(sl.ink))
	})).Children(func() {
		// The slide.
		ui.Column().Style(fill, s.Padding(96, 32, 56, 32), s.Justify(s.Center), s.Gap(16)).Children(func() {
			ui.DynamicOn(func() int { return min(idx.Get(), len(slides.Get())-1) }, func(i int) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(16), wrapIn).Children(slides.Peek()[i].body)
			})
		})
		// A click on the left third goes back, elsewhere on.
		ui.Row().Style(s.Position(s.Absolute), s.Top(56), s.Left(0), s.Right(0), s.Bottom(0)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Height(s.Fill)).Label("Précédente").OnClick(prev)
			ui.Box().Style(s.Grow(2), s.Height(s.Fill)).Label("Suivante").OnClick(next)
		})
		// The last slide starts it over.
		ui.Show(func() bool { return idx.Get() >= len(slides.Get())-1 && len(slides.Get()) > 1 }, func() {
			ui.Row().Style(s.Position(s.Absolute), s.Left(32), s.Bottom(48), s.Gap(8), s.Align(s.Center), s.Padding(10, 18, 10, 14),
				s.Radius(999), s.Background(white), s.TextColor(night), s.Cursor(s.CursorPointer), s.Pressed(s.Scale(0.97)), wrapIn).
				Role(ui.RoleButton).Focusable().Label("Revoir").OnClick(func() { idx.Set(0) }).Children(func() {
				ui.Icon(icon("refresh")).Style(iconSm)
				ui.Text("Revoir").Style(s.FontSize(14), s.FontWeight(s.Semibold))
			})
		})
		// The stories' bars, under the window's controls, which drag it.
		ui.Row().DragWindow().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Dynamic(func() s.Attr {
			return s.Padding(bar.Get().Bottom+14, 16, 12, 16)
		}), s.Gap(4)).Children(func() {
			ui.For(func() []int {
				out := make([]int, len(slides.Get()))
				for i := range out {
					out[i] = i
				}
				return out
			}, func(i int) int { return i }, func(i int) {
				ui.Box().Style(s.Grow(1), s.Height(3), s.Radius(1.5), s.Dynamic(func() s.Attr {
					sl := cur()
					o := float32(0.3)
					if i <= idx.Get() {
						o = 1
					}
					return s.Of(s.Background(sl.ink), s.Opacity(o))
				}), ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true, Colors: true}))
			})
		})
	})
}

// wrappedSlides are the slides of a year, those without anything to show
// left out.
func wrappedSlides(in insight, year int) []slide {
	y := itoa(year)
	var out []slide
	add := func(bg ui.LinearGradient, ink s.Color, body func()) {
		out = append(out, slide{bg, ink, body})
	}
	text := func(st s.Attr, t string) { ui.Text(t).Style(st) }

	add(gradient(150, "#5b21b6", "#c026d3", "#f472b6"), white, func() {
		text(wrapKicker, "TubeShelf")
		text(wrapHuge, "Wrapped")
		text(s.Of(wrapBig, s.Opacity(0.9)), y)
		text(wrapLine, "Ton année en vidéos.\nClique ou appuie sur → pour continuer.")
	})

	if in.Count == 0 {
		add(gradient(160, "#1e1b4b", "#312e81"), white, func() {
			text(wrapBig, "Pas encore de Wrapped")
			text(wrapLine, "Coche des vidéos dans tes playlists : TubeShelf garde le jour et l'heure où tu les vois, et ton Wrapped se remplit au fil de l'année.")
		})
		return out
	}

	mins := int(in.Watched.Minutes() + 0.5)
	add(gradient(160, "#ea580c", "#dc2626", "#9f1239"), white, func() {
		text(wrapKicker, "En "+y+", tu as regardé")
		if mins > 0 {
			text(wrapHuge, bigNumber(mins))
			text(wrapBig, "minutes")
			text(wrapLine, "soit "+plural(in.Count, "vidéo", "vidéos")+" sur "+plural(in.Days, "jour", "jours")+".")
			if films := mins / 100; films >= 2 {
				text(wrapLine, "De quoi enchaîner "+itoa(films)+" films.")
			}
		} else {
			text(wrapHuge, bigNumber(in.Count))
			text(wrapBig, "vidéos")
			text(wrapLine, "sur "+plural(in.Days, "jour", "jours")+".")
		}
	})

	if len(in.Channels) > 0 {
		top := in.Channels[0]
		add(gradient(170, "#0f766e", "#0369a1", "#1e3a8a"), white, func() {
			text(wrapKicker, "Ton youtubeur de l'année")
			wrapPicture(top.Image, "user", true, 168)
			text(wrapBig, top.Name)
			text(wrapLine, rankFigures(top))
		})
	}

	if len(in.Channels) >= 2 {
		add(gradient(165, "#312e81", "#6d28d9", "#a21caf"), white, func() {
			text(wrapKicker, "Ton top "+itoa(min(5, len(in.Channels))))
			for i, r := range in.Channels[:min(5, len(in.Channels))] {
				ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center)).Children(func() {
					ui.Text(itoa(i+1)).Style(s.FontSize(28), s.FontWeight(s.Black), s.Width(26), s.FontFeatures("tnum"), s.NoShrink(true))
					wrapPicture(r.Image, "user", true, 48)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(r.Name).Style(s.FontSize(18), s.FontWeight(s.Bold), oneLine)
						ui.Text(rankFigures(r)).Style(s.FontSize(13), s.Opacity(0.75), oneLine)
					})
				})
			}
		})
	}

	if len(in.Items) > 0 {
		top := in.Items[0]
		add(gradient(160, "#15803d", "#0d9488", "#155e75"), white, func() {
			text(wrapKicker, "Ce que tu as le plus suivi")
			wrapPicture(top.Image, "playlist", false, 0)
			text(wrapBig, top.Name)
			text(wrapLine, rankFigures(top))
		})
	}

	if h := in.favoriteHour(); h >= 0 {
		name, line := persona(h)
		add(gradient(170, "#0f172a", "#3730a3", "#7c3aed"), white, func() {
			text(wrapKicker, "Ton heure préférée")
			text(wrapHuge, itoa(h)+" h")
			text(wrapBig, name)
			l := line
			if d := in.favoriteWeekday(); d >= 0 {
				l += "\nEt ton jour préféré : le " + weekdayNames[d] + "."
			}
			text(wrapLine, l)
		})
	}

	if in.BusiestCount > 0 {
		add(gradient(160, "#fde047", "#fb923c", "#f97316"), night, func() {
			text(wrapKicker, "Ton plus gros jour")
			text(wrapBig, frenchDate(in.BusiestDay))
			text(wrapHuge, itoa(in.BusiestCount))
			l := "vidéos ce jour-là"
			if in.BusiestCount == 1 {
				l = "vidéo ce jour-là"
			}
			if in.BusiestWatched > 0 {
				l += ", " + minutes(in.BusiestWatched) + " en tout"
			}
			text(wrapLine, l+".")
		})
	}

	if in.BestStreak >= 2 || in.Finished > 0 {
		add(gradient(155, "#db2777", "#f43f5e", "#fb923c"), white, func() {
			text(wrapKicker, "Régularité")
			if in.BestStreak >= 2 {
				text(wrapHuge, itoa(in.BestStreak))
				text(wrapBig, "jours d'affilée")
				text(wrapLine, "C'est ta plus longue série.")
			}
			if in.Finished > 0 {
				text(wrapLine, plural(in.Finished, "playlist ou cours terminé", "playlists et cours terminés")+" cette année.")
			}
		})
	}

	if len(in.Tags) > 0 {
		add(gradient(165, "#1d4ed8", "#4f46e5", "#7e22ce"), white, func() {
			text(wrapKicker, "Tes sujets")
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.GapX(10), s.GapY(10)).Children(func() {
				for i, t := range in.Tags[:min(6, len(in.Tags))] {
					size := float32(26)
					if i > 0 {
						size = 18
					}
					ui.Text("#"+t.Name).Style(s.FontSize(size), s.FontWeight(s.Bold), s.Padding(8, 16), s.Radius(999),
						s.Background(s.RGBA(255, 255, 255, 0.18)), s.NoWrap(true))
				}
			})
			text(wrapLine, "#"+in.Tags[0].Name+" : "+plural(in.Tags[0].Count, "vidéo", "vidéos")+".")
		})
	}

	add(gradient(160, "#18181b", "#3f3f46", "#18181b"), white, func() {
		text(wrapKicker, "Ton "+y+" en résumé")
		ui.Column().Style(s.Width(s.Fill), s.Gap(18), s.Padding(22), s.Radius(24), s.Background(s.RGBA(255, 255, 255, 0.08))).Children(func() {
			cell := func(label, value string) {
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.Opacity(0.6))
					ui.Text(value).Style(s.FontSize(22), s.FontWeight(s.Bold), oneLine)
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
				if mins > 0 {
					cell("Minutes", bigNumber(mins))
				} else {
					cell("Jours actifs", itoa(in.Days))
				}
				cell("Vidéos", bigNumber(in.Count))
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
				if len(in.Channels) > 0 {
					cell("Youtubeur", in.Channels[0].Name)
				}
				if len(in.Tags) > 0 {
					cell("Sujet", "#"+in.Tags[0].Name)
				} else if in.BestStreak > 0 {
					cell("Série record", plural(in.BestStreak, "jour", "jours"))
				}
			})
		})
		text(wrapLine, "À l'année prochaine !")
	})
	return out
}

// rankFigures writes what of a youtubeur or an item was watched.
func rankFigures(r rank) string {
	f := plural(r.Count, "vidéo", "vidéos")
	if r.Watched > 0 {
		f += " · " + minutes(r.Watched)
	}
	return f
}

// wrapPicture is a big picture from the web: round at size, or as wide as
// the slide at 16:9 when size is 0.
func wrapPicture(src, iconName string, round bool, size float32) {
	st := s.Of(s.Width(s.Fill), s.AspectRatio(16.0/9), s.Radius(18))
	if round {
		st = s.Of(s.Width(size), s.Height(size), s.Radius(size/2))
	}
	ui.Box().Style(st, s.Overflow(s.Clip), s.Background(s.RGBA(255, 255, 255, 0.16)), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Color: s.RGBA(0, 0, 0, 0.3)})).Children(func() {
		if src != "" {
			netimage.Image(src, netimage.Options{MaxSide: 720}).Style(fill)
			return
		}
		ui.Icon(icon(iconName)).Style(s.Width(40), s.Height(40), s.Opacity(0.7))
	})
}
