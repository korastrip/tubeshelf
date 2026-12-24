package main

import (
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The app's toasts: capsules of glass at the bottom of the window, an
// icon, what happened, and the action undoing it. They come up with a
// spring, stack, and go after a while.

type toast struct {
	ID          int
	Icon, Text  string
	ActionLabel string
	action      func()
}

// toastMotion has toasts rise in, and the others glide as one comes or
// goes.
var toastMotion = s.Of(
	ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true, Pose: true, Position: true, ExitDuration: 180 * time.Millisecond}),
	s.Enter(s.Opacity(0), s.Y(24), s.Scale(0.9)),
	s.Exit(s.Opacity(0), s.Y(10), s.Scale(0.95)),
)

const toastLife = 4 * time.Second

// notify shows a toast; with a label, its button runs action, and the
// toast goes.
func (a *app) notify(iconName, text, label string, action func()) {
	if !a.windowOpen() || a.toasts == nil {
		return
	}
	a.toastSeq++
	t := toast{ID: a.toastSeq, Icon: iconName, Text: text, ActionLabel: label, action: action}
	a.toasts.Update(func(l []toast) []toast {
		l = append(slices.Clone(l), t)
		if len(l) > 3 {
			l = l[len(l)-3:]
		}
		return l
	})
	a.c.After(toastLife, func() { a.dismiss(t.ID) })
}

// warn shows what went wrong: in a toast, or a dialog without the window.
func (a *app) warn(text string) {
	if a.windowOpen() {
		a.notify("alert", text, "", nil)
		return
	}
	showError(text)
}

// Tests replace it, which needs the app to run.
var showError = func(text string) { go mygo.Dialog.Error(appName, text) }

func (a *app) dismiss(id int) {
	a.toasts.Update(func(l []toast) []toast {
		return slices.DeleteFunc(slices.Clone(l), func(t toast) bool { return t.ID == id })
	})
}

// toastLayer shows the toasts, centered at the bottom of the window,
// letting the clicks around them through.
func (a *app) toastLayer() {
	// Toasts a closed window left go after a while in the new one.
	for _, t := range a.toasts.Peek() {
		a.c.After(toastLife, func() { a.dismiss(t.ID) })
	}
	bottom := func() s.Length {
		if p := a.player.Get(); p != nil && !p.own {
			return s.Px(endBelow) // over the player's bar
		}
		return s.Px(24)
	}
	ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(bottom), s.Gap(8), s.Align(s.Center)).
		PassThrough(true).Children(func() {
		ui.For(a.toasts.Get, func(t toast) int { return t.ID }, func(t toast) {
			ui.Row().Style(toastMotion, s.Gap(10), s.Height(44), s.Padding(0, 6, 0, 16), s.Radius(22), s.Align(s.Center),
				s.Shadow(s.BoxShadow{Y: 10, Blur: 30, Color: s.RGBA(0, 0, 0, 0.25)})).
				Material(glass.Glass{Clarity: 0.35}).Role(ui.RoleStatus).Label(t.Text).Children(func() {
				if t.Icon != "" {
					ui.Icon(icon(t.Icon)).Style(s.Width(16), s.Height(16), s.TextColor(textSoft), s.NoShrink(true))
				}
				ui.Text(t.Text).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.NoWrap(true), s.MaxWidth(420), oneLine)
				if t.ActionLabel != "" {
					// The dialogs' soft capsule, at the toast's inset.
					ui.Row().Style(softCapsule, s.Padding(0, 12), s.Height(32), s.Radius(16), s.Align(s.Center), s.Cursor(s.CursorPointer)).
						Role(ui.RoleButton).Label(t.ActionLabel).OnClick(func() {
						a.dismiss(t.ID)
						if t.action != nil {
							t.action()
						}
					}).Children(func() {
						ui.Text(t.ActionLabel).Style(s.FontSize(13), s.FontWeight(s.Semibold))
					})
				} else {
					ui.Box().Style(s.Width(10))
				}
			})
		})
	})
}
