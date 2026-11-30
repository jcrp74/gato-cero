package proto

import (
	"math/bits"
	"strings"
)

// CrockfordAlphabet es el alfabeto Base32 de Crockford (excluye I, L, O, U).
const CrockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// EncodeULID codifica un timestamp de 48 bits (ms) y 80 bits de entropía (randHi: 16 bits, randLo: 64 bits)
// en una cadena ULID Crockford Base32 de 26 caracteres.
func EncodeULID(timestampMs uint64, randHi uint16, randLo uint64) string {
	ts := timestampMs & 0x0000FFFFFFFFFFFF
	hi := (ts << 16) | uint64(randHi)
	lo := randLo

	var out [26]byte
	for i := 25; i >= 0; i-- {
		out[i] = CrockfordAlphabet[lo&0x1F]
		lo = (lo >> 5) | (hi << 59)
		hi >>= 5
	}
	return string(out[:])
}

// IsValidULID valida que s sea un ULID Crockford Base32 bien formado de 26 caracteres.
func IsValidULID(s string) bool {
	if len(s) != 26 {
		return false
	}
	if s[0] < '0' || s[0] > '7' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(CrockfordAlphabet, s[i]) < 0 {
			return false
		}
	}
	return true
}

// ULIDGenerator genera ULIDs deterministas y estrictamente monótonos con reloj inyectado nowMs.
type ULIDGenerator struct {
	lastMs     uint64
	lastRandHi uint16
	lastRandLo uint64
	prngState  uint64
}

// NewULIDGenerator crea un generador determinista de ULID sembrado con seed.
func NewULIDGenerator(seed uint64) *ULIDGenerator {
	return &ULIDGenerator{
		prngState: seed ^ 0x9E3779B97F4A7C15,
	}
}

// Generate produce el siguiente ULID de 26 caracteres para el instante nowMs.
func (g *ULIDGenerator) Generate(nowMs uint64) string {
	ts := nowMs & 0x0000FFFFFFFFFFFF
	if ts > g.lastMs {
		g.lastMs = ts
		lo := g.nextU64()
		hi := uint16(g.nextU64() & 0xFFFF) //nolint:gosec // máscara explícita a 16 bits
		g.lastRandHi = hi
		g.lastRandLo = lo
	} else {
		newLo, carry := bits.Add64(g.lastRandLo, 1, 0)
		g.lastRandLo = newLo
		if carry != 0 {
			g.lastRandHi++
		}
	}
	return EncodeULID(g.lastMs, g.lastRandHi, g.lastRandLo)
}

func (g *ULIDGenerator) nextU64() uint64 {
	g.prngState += 0x9E3779B97F4A7C15
	z := g.prngState
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}
