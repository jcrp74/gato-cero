package proto

import "testing"

func TestULIDFormatAndMonotonicity(t *testing.T) {
	t.Parallel()

	gen := NewULIDGenerator(42)
	a := gen.Generate(1_763_825_400_000)
	b := gen.Generate(1_763_825_400_000)
	c := gen.Generate(1_763_825_400_001)

	for _, u := range []string{a, b, c} {
		if !IsValidULID(u) {
			t.Errorf("expected valid ULID, got %q", u)
		}
		if len(u) != 26 {
			t.Errorf("expected len 26, got %d", len(u))
		}
	}
	if a >= b {
		t.Errorf("same-ms ULIDs must be strictly monotonic: %q >= %q", a, b)
	}
	if b >= c {
		t.Errorf("increasing-ms ULIDs must sort lexicographically: %q >= %q", b, c)
	}
}

func TestULIDIsDeterministicForSameSeedAndClock(t *testing.T) {
	t.Parallel()

	g1 := NewULIDGenerator(1337)
	g2 := NewULIDGenerator(1337)
	for _, ts := range []uint64{1000, 1000, 1001, 5000} {
		u1 := g1.Generate(ts)
		u2 := g2.Generate(ts)
		if u1 != u2 {
			t.Errorf("at %d: %q != %q", ts, u1, u2)
		}
	}
}

func TestInvalidULIDsRejected(t *testing.T) {
	t.Parallel()

	for _, invalid := range []string{
		"too-short",
		"01JDX00000000000000000000I", // 'I' prohibido
		"81JDX000000000000000000000", // overflow (> '7')
	} {
		if IsValidULID(invalid) {
			t.Errorf("expected %q to be rejected", invalid)
		}
	}
}
