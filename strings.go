package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/egoist/mygo/i18n"
)

// MyGo has no French: these are its words that the shortcut field shows.
//
//go:embed strings/fr.json
var stringFiles embed.FS

func init() {
	files, err := fs.Sub(stringFiles, "strings")
	if err != nil {
		log.Println("strings:", err)
		return
	}
	words, err := i18n.NewCatalog(files, "fr")
	if err != nil {
		log.Println("strings:", err)
		return
	}
	i18n.Register(words)
}
