package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	// Coursera's pictures are often WebP.
	_ "golang.org/x/image/webp"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := serveMCP(libraryPath(), os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	a := newApp(libraryPath())
	if t := a.theme.Peek(); t != "" {
		mygo.Theme.SetSource(mygo.ThemeSource(t))
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:         "TubeShelf",
			Width:         1320,
			Height:        860,
			MinWidth:      760,
			MinHeight:     520,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHiddenInset,
			// The traffic lights sit in the sidebar, as far in from its
			// side as its rows' icons, and on the line of the buttons of
			// its band and the window's title bar.
			TrafficLightPosition: &mygo.Point{X: sideMargin + sidePad + sideInset - 4, Y: sideMargin + bandH/2 - 7},
			// The whole window is Liquid Glass: the desktop shows through,
			// frosted (macOS 26; Acrylic on Windows 11).
			Transparent: true,
			Vibrancy:    mygo.VibrancyGlass,
			Content:     ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
