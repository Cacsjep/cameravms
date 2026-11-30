package main

import (
	"embed"
	"io/fs"
	"log"
)

// The built frontend. build.ps1 copies the Vite output into backend/ui before compiling; a plain
// `go build` embeds only the placeholder, and the UI then answers 404.
//
//go:embed all:ui
var uiFiles embed.FS

func builtUI() fs.FS {
	sub, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(err)
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		log.Printf("no UI in this build: run build.ps1, not go build")
	}
	return sub
}
