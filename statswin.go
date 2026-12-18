package main

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/egoist/mygo/ui/netimage"
)

// The Statistiques window: what was watched over a period, in every space,
// as figures, an activity chart and rankings. It follows the library as
// it changes.

// trafficLights are the window controls of the app's other windows: on the
// middle line of their title band, as the main window's.
var trafficLights = &mygo.Point{X: sideMargin + sidePad + sideInset - 4, Y: sideMargin + bandH/2 - 7}

// openStats opens the Statistiques window, or brings it to the front.
func (a *app) openStats() {
	if a.statsWin != nil && !a.statsWin.IsDestroyed() {
		a.statsWin.Show()
		a.statsWin.Focus()
		return
	}
	a.statsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:                "Statistiques",
		Width:                980,
		Height:               800,
		MinWidth:             640,
		MinHeight:            480,
		StateKey:             "stats",
		TitleBarStyle:        mygo.TitleBarHiddenInset,
		TrafficLightPosition: trafficLights,
		Transparent:          true,
		Vibrancy:             mygo.VibrancyGlass,
		Content:              ui.View(a.statsView),
	})
}

type statsKey struct {
	period string
	rev    int
}

func (a *app) statsView() {
	c := ui.Current()
	dressWindow(c)
	bar := c.TitleBar()
	ui.Column().Style(fill).Children(func() {
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			return s.Of(s.Height(sideMargin+bandH), s.Padding(sideMargin, pageInset, 0, bar.Get().Left+16), s.Gap(12), s.Align(s.Center), s.NoShrink(true))
		})).Children(func() {
			ui.Text("Statistiques").Style(s.FontSize(15), s.FontWeight(s.Semibold), oneLine)
			ui.Spacer()
			a.periodPicker()
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(12, pageInset, 28, pageInset)).Children(func() {
			ui.DynamicOn(func() statsKey { return statsKey{a.period.Get(), a.rev.Get()} }, func(k statsKey) {
				now := time.Now()
				ws := collectWatches(a.lib.Spaces)
				in := summarize(ws, finishedItems(a.lib.Spaces), periodStart(k.period, now), now, k.period == periodYear || k.period == periodAll)
				statsBody(in, k.period)
			})
		})
	})
}

// periodPicker chooses the period, as the main window's layouts.
func (a *app) periodPicker() {
	ui.Row().Style(pillGroup).Material(glassPanel).Children(func() {
		for _, p := range periodLabels {
			ui.Button(p.label).Label(p.label).
				Style(textPill, s.When(func() bool { return a.period.Get() == p.id }, pillOn)).
				OnClick(func() { a.period.Set(p.id) })
		}
	})
}

var (
	textPill = s.Of(bareBtn, s.Height(btnH), s.Padding(0, 14), s.Radius(btnH/2), s.FontSize(bodySize), s.FontWeight(s.Medium))

	statCard  = s.Of(s.Width(s.Fill), s.Radius(cardRadius-8), s.Background(chipBg), s.Padding(20), s.Gap(14))
	statTitle = s.Of(s.FontSize(15), s.FontWeight(s.Semibold))
	statValue = s.Of(s.FontSize(28), s.FontWeight(s.Bold), s.LetterSpacing(-0.5), s.FontFeatures("tnum"), oneLine)
	axisLabel = s.Of(s.NoWrap(true), s.FontSize(11), s.TextColor(textMuted), s.FontFeatures("tnum"))
	barFill   = s.Of(s.Background(accent), s.Radius(4), s.Opacity(0.85), s.Hover(s.Opacity(1)))
)

func statsBody(in insight, period string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		// The figures.
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.GapX(16), s.GapY(16)).Children(func() {
			sub := plural(in.Count, "vidéo cochée", "vidéos cochées")
			figure("clock", "Temps regardé", orDash(minutes(in.Watched)), sub)
			days := "depuis le début"
			if !in.From.IsZero() {
				days = "sur " + itoa(int(dayOf(in.To).Sub(dayOf(in.From)).Hours()/24)+1) + " jours"
			}
			figure("home", "Jours actifs", itoa(in.Days), days)
			figure("sparkles", "Série en cours", plural(in.Streak, "jour", "jours"), "record : "+plural(in.BestStreak, "jour", "jours"))
			figure("check", "Terminées", itoa(in.Finished), "playlists et cours")
		})

		if in.Count == 0 {
			ui.Column().Style(statCard, s.Align(s.Center), s.Padding(40, 20)).Children(func() {
				ui.Text("Rien de coché sur cette période").Style(statTitle)
				ui.Text("Coche des vidéos dans tes playlists : elles apparaîtront ici,\navec le jour et l'heure où tu les as vues.").
					Style(muted, s.LineHeight(1.5), s.TextAlign(s.Center))
			})
			return
		}

		// Activity.
		if len(in.Buckets) > 0 {
			ui.Column().Style(statCard).Children(func() {
				ui.Row().Style(s.Align(s.Baseline), s.Gap(8)).Children(func() {
					ui.Text("Activité").Style(statTitle)
					unit := "par jour"
					if period == periodYear || period == periodAll {
						unit = "par mois"
					}
					if in.Watched > 0 {
						unit = "minutes " + unit
					} else {
						unit = "vidéos " + unit
					}
					ui.Text(unit).Style(muted, small)
				})
				activityChart("Activité", in.Buckets, in.Watched > 0, 200)
			})
		}

		// Who and what.
		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Stretch)).Children(func() {
			half(func() { rankCard("Youtubeurs", "user", in.Channels, true) })
			half(func() { rankCard("Playlists et cours", "playlist", in.Items, false) })
		})

		// When.
		if in.Days > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Stretch)).Children(func() {
				half(func() {
					ui.Column().Style(statCard, s.Height(s.Fill)).Children(func() {
						ui.Text("Heures de la journée").Style(statTitle)
						var bars []bucket
						for h, n := range in.Hours {
							b := bucket{Tip: itoa(h) + " h – " + itoa(h+1) + " h", Count: n}
							if h%6 == 0 {
								b.Label = itoa(h) + " h"
							}
							bars = append(bars, b)
						}
						activityChart("Heures de la journée", bars, false, 120)
					})
				})
				half(func() {
					ui.Column().Style(statCard, s.Height(s.Fill)).Children(func() {
						ui.Text("Jours de la semaine").Style(statTitle)
						var bars []bucket
						for d, n := range in.Weekdays {
							bars = append(bars, bucket{Label: weekdayShort[d], Tip: weekdayNames[d], Count: n})
						}
						activityChart("Jours de la semaine", bars, false, 120)
					})
				})
			})
		}

		if len(in.Tags) > 0 {
			ui.Column().Style(statCard).Children(func() {
				ui.Text("Tags").Style(statTitle)
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.GapX(8), s.GapY(8)).Children(func() {
					for _, t := range in.Tags[:min(len(in.Tags), 16)] {
						ui.Row().Style(pill, s.FontSize(bodySize), s.Padding(5, 12)).Children(func() {
							ui.Text("#" + t.Name)
							ui.Text(itoa(t.Count)).Style(muted, s.FontFeatures("tnum"))
						})
					}
				})
			})
		}

		if in.Undated > 0 {
			ui.Text(plural(in.Undated, "coche faite", "coches faites") + " avant que l'app garde les dates : comptée(s) dans « Tout » seulement.").
				Style(muted, small, s.Padding(0, 4))
		}
	})
}

// half is a column taking half of a row.
func half(fn func()) {
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(fn)
}

// figure is a tile: an icon, what it counts, the count and a line under.
func figure(iconName, label, value, sub string) {
	ui.Column().Style(statCard, s.Grow(1), s.Basis(0), s.MinWidth(180), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(icon(iconName)).Style(iconSm, muted)
			ui.Text(label).Style(muted, small, s.FontWeight(s.Medium), oneLine)
		})
		ui.Text(value).Style(statValue)
		ui.Text(sub).Style(muted, small, oneLine)
	})
}

// activityChart is bars of minutes (or of counts), a tooltip on each.
func activityChart(name string, bars []bucket, inMinutes bool, height float32) {
	value := func(b bucket) float64 {
		if inMinutes {
			return b.Watched.Minutes()
		}
		return float64(b.Count)
	}
	hi := 1.0
	labels := make([]string, len(bars))
	for i, b := range bars {
		hi = max(hi, value(b))
		labels[i] = itoa(i)
	}
	y := chart.NewLinear(0, hi).Nice(3)
	x := chart.NewBand(labels...).Padding(0.3, 0.1)
	ticks := y.Ticks(3)
	if !inMinutes {
		// Counts are whole: no ticks between them.
		var whole []chart.Tick
		for _, t := range ticks {
			if t.Value == float64(int(t.Value)) {
				t.Label = itoa(int(t.Value))
				whole = append(whole, t)
			}
		}
		ticks = whole
	}
	var bottom []chart.Tick
	for i, b := range bars {
		if b.Label != "" {
			bottom = append(bottom, chart.Tick{At: x.At(i), Label: b.Label})
		}
	}
	label := func(_ chart.Side, t chart.Tick) { ui.Text(t.Label).Style(axisLabel) }
	chart.Plot(chart.Axes{Left: ticks, Bottom: bottom, Label: label, Gap: 8}, func(area ui.Element) {
		for _, t := range ticks {
			chart.RuleY(t.At, 1).Style(s.Background(softLine))
		}
		for i, b := range bars {
			v := value(b)
			if v == 0 {
				continue
			}
			tip := b.Tip + " · " + plural(b.Count, "vidéo", "vidéos")
			if b.Watched > 0 {
				tip += " · " + minutes(b.Watched)
			}
			chart.Rect(x.Band(i), y.Span(0, v)).Style(barFill).Tooltip(tip).Label(tip)
		}
	}).Label(name).Style(s.Width(s.Fill), s.Height(height))
}

// rankCard ranks youtubeurs or items: a picture, the name, a bar as long
// as the time watched against the first's, and the figures.
func rankCard(title, iconName string, ranks []rank, round bool) {
	ui.Column().Style(statCard, s.Height(s.Fill)).Children(func() {
		ui.Text(title).Style(statTitle)
		if len(ranks) == 0 {
			ui.Text("Rien sur cette période").Style(muted)
			return
		}
		top := ranks[0]
		for i, r := range ranks[:min(len(ranks), 8)] {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(itoa(i+1)).Style(muted, small, s.FontFeatures("tnum"), s.Width(14), s.NoShrink(true))
				thumb(r.Image, iconName, round, 32)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(r.Name).Style(s.FontSize(bodySize), s.FontWeight(s.Medium), oneLine, s.Grow(1))
						fig := plural(r.Count, "vidéo", "vidéos")
						if r.Watched > 0 {
							fig = minutes(r.Watched) + " · " + fig
						}
						ui.Text(fig).Style(muted, small, s.FontFeatures("tnum"), s.NoShrink(true))
					})
					share := float32(r.Count) / float32(max(top.Count, 1))
					if top.Watched > 0 {
						share = float32(r.Watched) / float32(top.Watched)
					}
					ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(2), s.Background(thumbBg), s.Overflow(s.Clip)).Children(func() {
						ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(max(share, 0.02)*100)), s.Background(accent))
					})
				})
			})
		}
	})
}

// thumb is a picture from the web, or an icon in its place.
func thumb(src, iconName string, round bool, size float32) {
	r := float32(8)
	w := size
	if round {
		r = size / 2
	} else {
		w = size * 16 / 9
	}
	ui.Box().Style(s.Width(w), s.Height(size), s.Radius(r), s.Overflow(s.Clip), s.Background(thumbBg), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		if src != "" {
			netimage.Image(src, netimage.Options{MaxSide: int(w * 3)}).Style(fill)
			return
		}
		ui.Icon(icon(iconName)).Style(iconSm, muted)
	})
}
