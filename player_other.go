//go:build !darwin || ios

package main

import (
	"errors"

	"github.com/egoist/mygo"
)

// openEngine reads a video; only macOS has the player.
var openEngine = func(string) (videoEngine, error) { return nil, errors.ErrUnsupported }

func uptime() float64 { return 0 }

func eventTime() float64 { return 1 }

func keepShape(*mygo.Window, float64, float64) {}
