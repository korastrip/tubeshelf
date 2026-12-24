package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

// Where the app keeps its files. A development build has a folder of its
// own, so that trying things never touches the user's library.

const (
	appName    = "TubeShelf"
	devAppName = "TubeShelf Dev" // mygo dev's name for the app
	// devEnv, set to 1, has any build use the development folder.
	devEnv = "TUBESHELF_DEV"
)

// isDev tells whether this is a development run, the app or its MCP server.
var isDev = func() bool {
	exe, _ := os.Executable()
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return devRun(os.Getenv(devEnv), mygo.App.Name(), exe, runtime.GOOS)
}()

// devRun tells whether a run is a development one: asked by devEnv, the
// app of mygo dev, or, on macOS, a program outside of an app, as go run's.
func devRun(env, name, exe, goos string) bool {
	switch {
	case env != "" && env != "0":
		return true
	case strings.HasSuffix(name, " Dev"):
		return true
	}
	return goos == "darwin" && !strings.Contains(filepath.ToSlash(exe), ".app/Contents/MacOS/")
}

// dataName names the folder of the app's files, and the app.
func dataName(dev bool) string {
	if dev {
		return devAppName
	}
	return appName
}

// dataDir is the folder of the library, the settings and what goes with
// them.
func dataDir(dev bool) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, dataName(dev))
}

// libraryPath is where the library is saved.
func libraryPath() string { return filepath.Join(dataDir(isDev), "library.json") }
