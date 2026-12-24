//go:build !darwin || ios

package main

import (
	"errors"

	"github.com/egoist/mygo"
)

// openEngine reads a video; only macOS has the player.
var openEngine = func(string) (videoEngine, error) { return nil, errors.ErrUnsupported }

func keepShape(*mygo.Window, float64, float64) {}
