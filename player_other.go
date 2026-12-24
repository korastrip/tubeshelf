//go:build !darwin || ios

package main

import "errors"

// playerOptions are what the player plays, and what it tells; only macOS
// has the player.
type playerOptions struct {
	Path, Title string
	Start       float64
	OnTick      func(pos, dur float64)
	OnClose     func(pos, dur float64)
	OnFail      func()
}

func focusPlayer(string) bool { return false }

func openPlayer(playerOptions) error { return errors.ErrUnsupported }
