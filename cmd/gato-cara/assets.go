//go:build windows

// Package main ejecuta gato-cara, el compañero visual de escritorio en Wails v3.1.0.
package main

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var rawDistFS embed.FS

// bundledFrontendAssets expone el árbol estático compilado por Vite para Wails v3.
func bundledFrontendAssets() fs.FS {
	sub, err := fs.Sub(rawDistFS, "dist")
	if err != nil {
		return rawDistFS
	}
	return sub
}
