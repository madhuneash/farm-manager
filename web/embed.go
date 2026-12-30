// Package web embeds the browser app (HTML, CSS, JS) into the server binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static shop
var files embed.FS

// Shop returns the customers' website, which is served on an address of its own.
func Shop() fs.FS {
	sub, err := fs.Sub(files, "shop")
	if err != nil {
		panic(err)
	}
	return sub
}

// Files returns the web app files with "static/" stripped.
func Files() fs.FS {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
