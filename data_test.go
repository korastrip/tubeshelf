package main

import (
	"path/filepath"
	"testing"
)

// TestDevRun keeps development runs away from the user's library, and the
// installed app on it.
func TestDevRun(t *testing.T) {
	const installed = "/Applications/TubeShelf.app/Contents/MacOS/TubeShelf"
	for _, c := range []struct {
		env, name, exe, goos string
		want                 bool
	}{
		{"", "TubeShelf", installed, "darwin", false},
		{"0", "TubeShelf", installed, "darwin", false},
		{"1", "TubeShelf", installed, "darwin", true},
		{"", "TubeShelf Dev", "/p/.mygo/dev/TubeShelf Dev.app/Contents/MacOS/TubeShelf Dev", "darwin", true},
		{"", "tubeshelf", "/tmp/go-build1/b001/exe/tubeshelf", "darwin", true},
		{"", "tubeshelf", "/usr/bin/tubeshelf", "linux", false},
	} {
		if got := devRun(c.env, c.name, c.exe, c.goos); got != c.want {
			t.Errorf("devRun(%q, %q, %q, %s) = %t", c.env, c.name, c.exe, c.goos, got)
		}
	}
}

func TestDataDir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	release, dev := dataDir(false), dataDir(true)
	if filepath.Base(release) != "TubeShelf" || filepath.Base(dev) != "TubeShelf Dev" || filepath.Dir(release) != filepath.Dir(dev) {
		t.Errorf("release %q, dev %q", release, dev)
	}
	// The tests are a development run themselves.
	if got := libraryPath(); got != filepath.Join(dev, "library.json") {
		t.Errorf("library of a development run: %q", got)
	}
}
