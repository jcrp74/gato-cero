//go:build !windows

package store

import (
	"bytes"
	"errors"
)

// simProtector implements Protector with a deterministic reversible obfuscation
// for non-Windows (test) environments. The on-disk blob carries a magic header
// followed by an XOR-masked payload so the plaintext secret is never stored
// in clear text.
type simProtector struct{}

// simHeader is the magic prefix written before the XOR-masked payload.
var simHeader = []byte("DPAPISIM1:")

// simMask is a fixed 16-byte XOR key (non-trivial, not a single repeated byte).
var simMask = []byte{
	0xA7, 0x3C, 0xF1, 0x52,
	0x8E, 0x4D, 0xB9, 0x06,
	0x73, 0xE8, 0x1A, 0xC4,
	0x5F, 0x92, 0xD6, 0x2B,
}

// Protect obfuscates plain by prepending simHeader and XOR-ing each payload
// byte with the cycling simMask.
func (simProtector) Protect(plain []byte) ([]byte, error) {
	out := make([]byte, 0, len(simHeader)+len(plain))
	out = append(out, simHeader...)
	for i, b := range plain {
		out = append(out, b^simMask[i%len(simMask)])
	}
	return out, nil
}

// Unprotect validates the magic header and reverses the XOR to recover the
// original plaintext.
func (simProtector) Unprotect(cipher []byte) ([]byte, error) {
	if len(cipher) < len(simHeader) || !bytes.Equal(cipher[:len(simHeader)], simHeader) {
		return nil, errors.New("store: invalid DPAPI simulation header")
	}
	payload := cipher[len(simHeader):]
	out := make([]byte, len(payload))
	for i, b := range payload {
		out[i] = b ^ simMask[i%len(simMask)]
	}
	return out, nil
}

// newDefaultProtector returns the default Protector for non-Windows test
// environments (deterministic XOR obfuscation behind the Protector interface).
func newDefaultProtector() Protector {
	return simProtector{}
}
