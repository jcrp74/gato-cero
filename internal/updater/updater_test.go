package updater

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyArtifactEd25519AndSHA256(t *testing.T) {
	t.Parallel()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	artifact := []byte("MZ-win11-gato-core-v0.2.0-binary-payload")
	shaHex := ComputeSHA256Hex(artifact)
	sig := ed25519.Sign(priv, SignedManifestMessage("0.2.0", shaHex))
	sigHex := hex.EncodeToString(sig)

	if err := VerifyArtifact("0.2.0", artifact, shaHex, sigHex, pub); err != nil {
		t.Fatalf("VerifyArtifact valid failed: %v", err)
	}

	tampered := append([]byte(nil), artifact...)
	tampered[0] ^= 0xff
	if err := VerifyArtifact("0.2.0", tampered, shaHex, sigHex, pub); !errors.Is(err, ErrSHA256Mismatch) {
		t.Errorf("expected ErrSHA256Mismatch on tampered artifact, got %v", err)
	}

	badSig := append([]byte(nil), sig...)
	badSig[4] ^= 0x55
	if err := VerifyArtifact("0.2.0", artifact, shaHex, hex.EncodeToString(badSig), pub); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("expected ErrInvalidSignature on corrupted signature, got %v", err)
	}

	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	if err := VerifyArtifact("0.2.0", artifact, shaHex, sigHex, otherPub); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("expected ErrInvalidSignature on wrong public key, got %v", err)
	}
}

func TestApplyAtomicSwapCreatesBackupAndReplacesTarget(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "gato-core.exe")
	staged := filepath.Join(dir, "gato-core.exe.new")

	oldBytes := []byte("old-binary-v0.1.0")
	newBytes := []byte("new-binary-v0.2.0")

	if err := os.WriteFile(target, oldBytes, 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.WriteFile(staged, newBytes, 0o600); err != nil {
		t.Fatalf("write staged: %v", err)
	}

	if err := ApplyAtomicSwap(target, staged); err != nil {
		t.Fatalf("ApplyAtomicSwap: %v", err)
	}

	gotActive, err := os.ReadFile(target) //nolint:gosec // G304: ruta temporal de test
	if err != nil || !bytes.Equal(gotActive, newBytes) {
		t.Fatalf("active binary mismatch: %v", err)
	}

	gotBackup, err := os.ReadFile(target + ".old") //nolint:gosec // G304: ruta temporal de test
	if err != nil || !bytes.Equal(gotBackup, oldBytes) {
		t.Fatalf("backup .old mismatch: %v", err)
	}
}
