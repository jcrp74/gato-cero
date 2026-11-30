//go:build !windows

// Package main provee un stub de compilación fuera de Windows; el binario de
// producción gato-cara.exe se compila exclusivamente para Windows 11 x64
// (CGO_ENABLED=0 GOOS=windows GOARCH=amd64).
package main

import "fmt"

func main() {
	fmt.Println("gato-cara targets Windows 11 x64 (GOOS=windows GOARCH=amd64)")
}
