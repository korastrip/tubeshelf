//go:build darwin && !ios

package main

import "testing"

// TestUptime reads it as the app does at launch, before any video.
func TestUptime(t *testing.T) {
	if a, b := uptime(), uptime(); a <= 0 || b < a {
		t.Fatalf("%v then %v", a, b)
	}
}
