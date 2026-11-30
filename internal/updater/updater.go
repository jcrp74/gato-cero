// Package updater implementa la verificación criptográfica (SHA-256 + Ed25519)
// y el intercambio atómico sin permisos de administrador (A/B .old swap) para
// actualizaciones preparadas en espacio de usuario (%LOCALAPPDATA%\Programs\GatoCero).
package updater

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Errores centinela de validación y aplicación de actualizaciones.
var (
	ErrEmptyArtifact     = errors.New("updater: artifact vacío")
	ErrSHA256Mismatch    = errors.New("updater: digest SHA-256 no coincide")
	ErrInvalidPublicKey  = errors.New("updater: clave pública Ed25519 inválida")
	ErrInvalidSignature  = errors.New("updater: firma Ed25519 inválida")
	ErrMissingStagedFile = errors.New("updater: binario preparado no existe")
)

// ComputeSHA256Hex devuelve el hash SHA-256 en minúsculas hexadecimales.
func ComputeSHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SignedManifestMessage construye el mensaje canónico firmado por Ed25519 ("<version>\n<sha256hex>").
func SignedManifestMessage(version, sha256Hex string) []byte {
	return []byte(strings.TrimSpace(version) + "\n" + strings.ToLower(strings.TrimSpace(sha256Hex)))
}

// VerifyArtifact comprueba que artifact coincida con expectedSHA256Hex y que sigHex sea
// una firma Ed25519 válida de SignedManifestMessage(version, expectedSHA256Hex) bajo pubKey.
func VerifyArtifact(version string, artifact []byte, expectedSHA256Hex string, sigHex string, pubKey ed25519.PublicKey) error {
	if len(artifact) == 0 {
		return ErrEmptyArtifact
	}
	if len(pubKey) != ed25519.PublicKeySize {
		return ErrInvalidPublicKey
	}
	gotHex := ComputeSHA256Hex(artifact)
	wantHex := strings.ToLower(strings.TrimSpace(expectedSHA256Hex))
	if gotHex != wantHex {
		return fmt.Errorf("%w: got %s, want %s", ErrSHA256Mismatch, gotHex, wantHex)
	}
	sigBytes, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return ErrInvalidSignature
	}
	msg := SignedManifestMessage(version, wantHex)
	if !ed25519.Verify(pubKey, msg, sigBytes) {
		return ErrInvalidSignature
	}
	return nil
}

// ApplyAtomicSwap reemplaza targetExe con stagedExe dentro de la carpeta del usuario
// conservando targetExe + ".old" como respaldo de reversión inmediata sin requerir UAC.
func ApplyAtomicSwap(targetExe, stagedExe string) error {
	info, err := os.Stat(stagedExe)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return ErrMissingStagedFile
	}
	backupExe := targetExe + ".old"
	hadTarget := false
	if _, statErr := os.Stat(targetExe); statErr == nil {
		hadTarget = true
		_ = os.Remove(backupExe)
		if renErr := os.Rename(targetExe, backupExe); renErr != nil {
			return fmt.Errorf("updater: backup rename: %w", renErr)
		}
	}
	if renErr := os.Rename(stagedExe, targetExe); renErr != nil {
		if hadTarget {
			_ = os.Rename(backupExe, targetExe)
		}
		return fmt.Errorf("updater: stage activation: %w", renErr)
	}
	return nil
}
