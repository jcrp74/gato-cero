//go:build tools

// Package tools fija dependencias que aún no importa el código, para que
// `go mod tidy` no las elimine de go.mod.
package tools

import (
	_ "github.com/wailsapp/wails/v3/pkg/application"
)
