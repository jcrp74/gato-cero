package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsMissingOrForeignKey(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exe := filepath.Join(dir, "GatoCero-Setup.exe")
	if err := os.WriteFile(exe, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-version", "0.8.1", "-file", exe, "-url", "https://github.com/jcrp74/gato-cero/releases/download/v0.8.1/GatoCero-Setup.exe", "-out", filepath.Join(dir, "latest.json")}
	if err := run(args, ""); err == nil || !strings.Contains(err.Error(), "GATO_UPDATE_SIGNING_KEY") {
		t.Fatalf("sin llave: %v", err)
	}
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	if err := run(args, hex.EncodeToString(priv.Seed())); err == nil || !strings.Contains(err.Error(), "no corresponde") {
		t.Fatalf("llave ajena: %v", err)
	}
}
