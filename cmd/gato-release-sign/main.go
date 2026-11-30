// Package main firma un instalador y escribe latest.json para la actualización automática.
// Uso (en la Action): gato-release-sign -version 0.8.N -file GatoCero-Setup.exe -url <url> -out latest.json
// La semilla Ed25519 (hex) llega solo por la variable GATO_UPDATE_SIGNING_KEY; nunca se imprime.
package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"gato-cero-go/internal/updater"
)

func main() {
	if err := run(os.Args[1:], os.Getenv("GATO_UPDATE_SIGNING_KEY")); err != nil {
		fmt.Fprintf(os.Stderr, "gato-release-sign: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, seedHex string) error {
	fs := flag.NewFlagSet("gato-release-sign", flag.ContinueOnError)
	version := fs.String("version", "", "versión, p. ej. 0.8.12")
	file := fs.String("file", "", "instalador a firmar")
	url := fs.String("url", "", "URL pública del instalador")
	changelog := fs.String("changelog", "https://github.com/jcrp74/gato-cero/blob/main/CHANGELOG.md", "enlace «Qué cambió»")
	out := fs.String("out", "latest.json", "archivo de salida")
	if err := fs.Parse(args); err != nil {
		return err
	}
	seed, err := hex.DecodeString(strings.TrimSpace(seedHex))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("GATO_UPDATE_SIGNING_KEY ausente o con formato inválido")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub, err := updater.ReleasePublicKey()
	if err != nil {
		return err
	}
	if !bytes.Equal(priv.Public().(ed25519.PublicKey), pub) {
		return errors.New("la llave de firma no corresponde a la llave pública del código")
	}
	data, err := os.ReadFile(*file) //nolint:gosec // G304: ruta dada por la Action
	if err != nil {
		return err
	}
	sum := updater.ComputeSHA256Hex(data)
	sig := hex.EncodeToString(ed25519.Sign(priv, updater.SignedManifestMessage(*version, sum)))
	m := updater.Manifest{Version: *version, URL: *url, Sha256: sum, SignatureEd25519: sig, ChangelogURL: *changelog}
	if err := m.Validate(); err != nil {
		return err
	}
	if err := updater.VerifyArtifact(*version, data, sum, sig, pub); err != nil {
		return err
	}
	js, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(*out, append(js, '\n'), 0o600); err != nil {
		return err
	}
	fmt.Printf("latest.json: v%s sha256=%s\n", *version, sum)
	return nil
}
