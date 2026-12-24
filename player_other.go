//go:build !darwin || ios

package main

import "errors"

// openEngine reads a video; only macOS has the player.
var openEngine = func(string) (videoEngine, error) { return nil, errors.ErrUnsupported }
