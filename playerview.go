package main

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// What shows over the video: a bar of controls floating at its bottom, its
// title at its top. They fade away while it plays and the pointer rests.

const (
	// playerRest is how long the controls stay once the pointer rests.
	playerRest = 2500 * time.Millisecond
	// spaceHold is how long Space is held before it plays faster: less
	// plays or pauses.
	spaceHold = 300 * time.Millisecond

	playerInset = 16 // from the window's edges
	barPad      = 10
	barRadius   = btnH/2 + barPad // around its round buttons

	endWidth  = 560
	endPad    = 12
	endRadius = 24
	endBelow  = 104 // the bar's room under what the end shows
	endAround = 104 // the title, the buttons and the note around its card
)

var (
	playerPane = s.Of(s.Background(paneFill), s.BorderWidth(0.5), s.BorderColor(paneRim), s.TextColor(ink),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.30)}))
	cover = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
	// What shows at the end lies over the video darkened, in both themes.
	onVideo    = s.Hex("#ffffff")
	endCapsule = s.Of(capsule, s.TextColor(onVideo), s.Background(s.RGBA(255, 255, 255, 0.16)), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.26))), s.Pressed(s.Background(s.RGBA(255, 255, 255, 0.34))))
	endShade   = ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: s.RGBA(0, 0, 0, 0), At: 0}, {Color: s.RGBA(0, 0, 0, 0.85), At: 1}}}

	clockS = s.Of(muted, s.FontSize(12), s.FontFeatures("tnum"), s.NoShrink(true), s.NoWrap(true))
)

// playerWindowView is the player in a window of its own.
func (a *app) playerWindowView() {
	dressWindow(ui.Current())
	ui.DynamicOn(func() *player { return a.playerIn(true) }, func(p *player) {
		if p != nil {
			a.playerView(p)
		}
	})
}

// playerView fills its window with the video and its controls.
func (a *app) playerView(p *player) {
	c := ui.Current()
	awake, inBar := ui.NewSignal(true), ui.NewSignal(false)
	rest := func() {}
	ui.OnCleanup(func() { rest() })
	wake := func() {
		awake.Set(true)
		rest()
		rest = c.After(playerRest, func() { awake.Set(false) })
	}
	wake()
	shown := func() bool { return awake.Get() || inBar.Get() || !p.playing.Get() }
	fades := s.Of(ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true}), s.When(func() bool { return !shown() }, s.Opacity(0)))
	hidden := func() bool { return !shown() }

	keyDown, keyUp := a.playerKeys(c, p, wake)

	var root ui.Element
	ui.Box().Ref(&root).Style(cover, s.Background(s.Hex("#000000"))).
		Label("Lecteur").Focusable().FocusRing(false).AutoFocus().
		OnPointerMove(func(_, _ float32) { wake() }).
		OnKey(keyDown).OnKeyUp(keyUp).
		Children(func() {
			// A press on the video plays or pauses it, two take the screen.
			ui.NativeView(p.eng.Stage()).Style(cover).Children(func() {
				ui.Box().Style(cover, s.When(hidden, s.Cursor(s.CursorNone))).OnPointer(func(e ui.PointerEvent) {
					if e.Kind != ui.PointerPress || e.Button != 0 {
						return
					}
					root.Focus()
					p.toggle()
					if e.Clicks == 2 {
						a.fullScreen()
					}
				})
			})
			ui.Show(p.ended, func() { a.playerEnd(c, p) })
			a.playerTop(c, p, fades, hidden)
			ui.Row().Style(s.Position(s.Absolute), s.Left(playerInset), s.Right(playerInset), s.Bottom(playerInset), s.Justify(s.Center), fades).
				PassThrough(true).IgnoreInput(hidden).Children(func() {
				ui.Column().Style(playerPane, s.Width(s.Fill), s.MaxWidth(720), s.Radius(barRadius), s.Padding(barPad), s.Gap(4)).
					KeepFocus().OnHover(inBar.Set).Children(func() { a.playerBar(p) })
			})
			ui.Show(p.fast, func() {
				ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(sideMargin+bandH+8), s.Justify(s.Center)).PassThrough(true).Children(func() {
					ui.Text(rateText(fastRate)).Style(chip, s.FontSize(14), s.Padding(6, 14)).Role(ui.RoleStatus)
				})
			})
		})
}

// playerKeys are the player's keys: Space plays or pauses, faster while it
// is held, the arrows skip, Escape leaves.
func (a *app) playerKeys(c *ui.Context, p *player, wake func()) (down, up func(ui.KeyEvent) bool) {
	held := false
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	down = func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeySpace:
			if !held {
				held = true
				cancel = c.After(spaceHold, func() { a.hold(p, true) })
			}
		case ui.KeyLeft:
			p.skip(-skipBy)
		case ui.KeyRight:
			p.skip(skipBy)
		case ui.KeyEscape:
			a.escapePlayer()
			return true
		default:
			return false
		}
		wake()
		return true
	}
	up = func(k ui.KeyEvent) bool {
		if k.Key != ui.KeySpace || !held {
			return false
		}
		held = false
		cancel()
		if p.fast.Peek() {
			a.hold(p, false)
		} else {
			p.toggle()
		}
		return true
	}
	return down, up
}

// playerTop is the title bar over the video: the way back and the title.
func (a *app) playerTop(c *ui.Context, p *player, fades s.Attr, hidden func() bool) {
	bar := c.TitleBar()
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		return s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(sideMargin+bandH),
			s.Padding(sideMargin, playerInset, 0, bar.Get().Left+12), s.Gap(8), s.Align(s.Center))
	}), fades).IgnoreInput(hidden).Children(func() {
		if !p.own { // its own window has a close button
			ui.Button("").Label("Fermer le lecteur").Tooltip("Fermer le lecteur  esc").
				Style(plainBtn, playerPane).KeepFocus().OnClick(func() { a.closePlayer() }).Children(func() {
				ui.Icon(icon("back")).Style(iconMd)
			})
		}
		ui.Text(p.title).Style(playerPane, s.Height(btnH), s.Radius(btnH/2), s.Padding(7, 14), s.FontSize(bodySize), s.FontWeight(s.Semibold), oneLine)
	})
}

// playerEnd is what shows once the video ended, as YouTube's end screen
// does: the next one as a large thumbnail with its title on it, which plays
// when it is clicked only.
func (a *app) playerEnd(c *ui.Context, p *player) {
	type following struct {
		nextUp
		ok, here, other bool // there is one, on the Mac, of another item
	}
	next := ui.NewMemoFunc(func() following {
		a.rev.Get()
		sp := a.lib.space(p.space)
		if sp == nil {
			return following{}
		}
		x, ok := sp.nextAfter(p.item, p.id)
		x.Done, x.Total = sp.progress(x.Item.ID)
		_, here := a.localPath(x.Key)
		return following{x, ok, here && isYouTube(x.Item.Kind), p.item != "" && x.Item.ID != p.item}
	}, func(x, y following) bool {
		return x.Item.ID == y.Item.ID && x.Key == y.Key && x.Done == y.Done && x.ok == y.ok && x.here == y.here && x.other == y.other
	})
	// The card is as large as the room between the title and the bar lets it.
	size := c.Size()
	room := func() float32 {
		z := size.Get()
		return max(160, min(endWidth, z.Width-2*playerInset, (z.Height-sideMargin-bandH-endBelow-endAround)*16/9))
	}
	width := func() s.Length { return s.Px(room()) }
	tiny := func() bool { return room() < 360 } // its title alone fits
	ui.Column().Style(cover, s.Background(s.RGBA(0, 0, 0, 0.72)), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.TextColor(onVideo),
		s.Padding(sideMargin+bandH, playerInset, endBelow, playerInset),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true}), s.Enter(s.Opacity(0))).PassThrough(true).KeepFocus().
		Label("Fin de la vidéo").Children(func() {
		ui.DynamicOn(next.Get, func(x following) {
			switch {
			case !x.ok:
				ui.Text("Plus rien à suivre dans ce space").Style(s.FontSize(17), s.FontWeight(s.Semibold))
				return
			case x.other:
				ui.Text("Playlist terminée · Playlist suivante").Style(s.FontSize(14), s.FontWeight(s.Semibold))
			default:
				ui.Text("Vidéo suivante").Style(s.FontSize(14), s.FontWeight(s.Semibold))
			}
			open := func() { a.playAfter(p, x.nextUp) }
			label, where := "Lire la suivante", "Sur le Mac"
			if !x.here {
				label, where = "Ouvrir dans le navigateur", "Pas sur le Mac : s'ouvre dans le navigateur"
			}
			ui.Box().Style(s.Width(width), s.AspectRatio(16.0/9), s.NoShrink(true), s.Radius(endRadius), s.Overflow(s.Clip), s.Background(s.Hex("#2a2a2e")),
				s.Cursor(s.CursorPointer), s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: s.RGBA(0, 0, 0, 0.45)}),
				ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}), s.Hover(s.Scale(1.015)), s.Pressed(s.Scale(0.985))).
				Role(ui.RoleButton).Focusable().Label(label + " : " + x.Title).OnClick(open).Children(func() {
				if x.Thumb != "" {
					netimage.Image(x.Thumb, netimage.Options{MaxSide: 640}).Style(cover)
				}
				if isYouTube(x.Item.Kind) {
					// The sharp thumbnail over the small one, for the videos that have it.
					netimage.Image("https://i.ytimg.com/vi/"+x.Key+"/maxresdefault.jpg", netimage.Options{MaxSide: 1280}).Style(cover)
				}
				ui.Row().Style(chip, s.Position(s.Absolute), s.Top(endPad), s.Left(endPad)).Hidden(tiny).Children(func() {
					name := "download"
					if !x.here {
						name = "external"
					}
					ui.Icon(icon(name)).Style(iconSm)
					ui.Text(where)
				})
				ui.Box().Style(cover, s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Hidden(tiny).Children(func() {
					ui.Box().Style(s.Width(56), s.Height(56), s.Radius(28), s.Background(s.RGBA(0, 0, 0, 0.6)), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.3)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(icon("play")).Style(s.Width(24), s.Height(24), s.TextColor(onVideo))
					})
				})
				ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(48, endPad, endPad, endPad), s.Gap(12), s.Align(s.End), ui.GradientFill(&endShade)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Text(x.Title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.LetterSpacing(-0.2), s.MaxLines(2), s.LineHeight(1.2))
						ui.Text(x.Item.DisplayTitle()+" · "+itoa(x.Done)+"/"+itoa(x.Total)).Style(s.FontSize(12.5), s.TextColor(s.RGBA(255, 255, 255, 0.78)), oneLine)
					})
					if x.Length != "" {
						ui.Text(x.Length).Style(s.Padding(2, 6), s.Radius(6), s.Background(s.RGBA(0, 0, 0, 0.75)), s.FontSize(12), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.NoShrink(true))
					}
				})
			})
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(next.Get, func(x following) {
				if !x.ok {
					return
				}
				label := "Lire la suivante"
				if !x.here {
					label = "Ouvrir dans le navigateur"
				}
				ui.Button(label).Style(capsule, s.Background(onVideo), s.TextColor(s.Hex("#1d1d1f")), s.Hover(s.Background(s.RGBA(255, 255, 255, 0.85)))).OnClick(func() { a.playAfter(p, x.nextUp) })
			})
			ui.Button("Rejouer").Style(endCapsule).OnClick(p.replay)
			ui.Button("Fermer").Style(endCapsule).OnClick(func() { a.closePlayer() })
		})
		ui.Text(func() string {
			switch {
			case !a.settings.Get().TrashFinished:
				return ""
			case p.finished.Get():
				return "La vidéo terminée ira dans la Corbeille, sauf si tu la rejoues."
			}
			return "La vidéo terminée reste sur le Mac : sa fin n'a pas été lue."
		}).Style(small, s.TextColor(s.RGBA(255, 255, 255, 0.7)), oneLine).Hidden(func() bool { return !a.settings.Get().TrashFinished })
	})
}

// playerBar is the time bar over the buttons.
func (a *app) playerBar(p *player) {
	ui.Watch(p.at.Get, func(v, _ float64) {
		if v != p.pos.Peek() {
			p.seek(v)
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(0, 6)).Children(func() {
		ui.Text(func() string { return clockText(p.pos.Get()) }).Style(clockS)
		ui.DynamicOn(p.dur.Get, func(dur float64) {
			ui.Slider(p.at, 0, max(dur, 1)).Label("Position").Style(s.Grow(1), s.MinWidth(0)).OnKey(func(k ui.KeyEvent) bool {
				switch k.Key {
				case ui.KeyLeft:
					p.skip(-skipBy)
				case ui.KeyRight:
					p.skip(skipBy)
				default:
					return false
				}
				return true
			})
		})
		ui.Text(func() string { return clockText(p.dur.Get()) }).Style(clockS)
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Basis(0), s.Gap(2), s.Align(s.Center)).Children(func() {
			muted := a.prefs.muted
			playerButton(func() string {
				if muted.Get() {
					return "mute"
				}
				return "volume"
			}, func() string {
				if muted.Get() {
					return "Remettre le son"
				}
				return "Couper le son"
			}).OnClick(func() { muted.Set(!muted.Peek()) })
			ui.Slider(a.prefs.volume, 0, 1).Label("Volume").Style(s.Width(90))
			was := a.prefs.volume.Peek()
			ui.Watch(a.prefs.volume.Get, func(v, _ float64) {
				if v != was {
					was = v
					muted.Set(false)
					a.applyVolume(p)
				}
			})
			ui.Watch(muted.Get, func(_, _ bool) { a.applyVolume(p) })
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			playerButton(fixed("back10"), fixed("Reculer de 10 s")).OnClick(func() { p.skip(-skipBy) })
			playerButton(func() string {
				switch {
				case p.ended.Get():
					return "refresh"
				case p.playing.Get():
					return "pause"
				}
				return "play"
			}, func() string {
				switch {
				case p.ended.Get():
					return "Rejouer"
				case p.playing.Get():
					return "Pause"
				}
				return "Lecture"
			}).OnClick(p.toggle)
			playerButton(fixed("ahead10"), fixed("Avancer de 10 s")).OnClick(func() { p.skip(skipBy) })
		})
		ui.Row().Style(s.Grow(1), s.Basis(0), s.Gap(2), s.Align(s.Center), s.Justify(s.End)).Children(func() {
			ui.Show(func() bool { return len(p.subs.Get()) > 0 }, func() {
				playerButton(fixed("subtitles"), fixed("Sous-titres")).
					Style(s.When(func() bool { return p.sub.Get() >= 0 }, pillOn)).Menu(func(m *ui.Menu) {
					shown := p.sub.Peek()
					m.Item("Désactivés").Radio(shown < 0).OnClick(func() { a.showSubtitles(p, -1) })
					m.Separator()
					for i, name := range p.subs.Peek() {
						m.Item(name).Radio(shown == i).OnClick(func() { a.showSubtitles(p, i) })
					}
				})
			})
			ui.Button("").Label("Vitesse").Tooltip("Vitesse  espace maintenu : ×2").Style(bareBtn, s.Height(btnH), s.MinWidth(btnH+8), s.Padding(0, 8), s.Radius(btnH/2)).
				Menu(func(m *ui.Menu) {
					for _, r := range playerRates {
						m.Item(rateText(r)).Radio(r == a.prefs.rate.Peek()).OnClick(func() { a.setRate(p, r) })
					}
				}).Children(func() {
				ui.Text(func() string {
					if p.fast.Get() {
						return rateText(fastRate)
					}
					return rateText(a.prefs.rate.Get())
				}).Style(s.FontSize(bodySize), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.NoWrap(true))
			})
			if p.eng.CanFloat() {
				playerButton(fixed("float"), fixed("Image dans l'image")).OnClick(p.eng.Float)
			}
			playerButton(fixed("expand"), fixed("Plein écran")).OnClick(a.fullScreen)
		})
	})
}

func fixed(text string) func() string { return func() string { return text } }

func playerButton(iconName, label func() string) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).Style(plainBtn).Children(func() {
		ui.Icon(func() *ui.SVG { return icon(iconName()) }).Style(s.Width(18), s.Height(18), s.NoShrink(true))
	})
}

func clockText(seconds float64) string { return clock(time.Duration(seconds * float64(time.Second))) }

// rateText is a speed as the player writes it: ×1,25.
func rateText(r float64) string {
	return "×" + strings.Replace(strconv.FormatFloat(r, 'f', -1, 64), ".", ",", 1)
}
