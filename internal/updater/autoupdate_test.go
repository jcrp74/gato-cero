package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

const testManifestURL = "https://github.com/jcrp74/gato-cero/releases/latest/download/latest.json"

type fakeHTTP struct {
	mu     sync.Mutex
	bodies map[string][]byte
	calls  map[string]int
}

func (f *fakeHTTP) Do(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[req.URL.String()]++
	b, ok := f.bodies[req.URL.String()]
	if !ok {
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(bytes.NewReader(nil))}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(b))}, nil
}

type release struct {
	pub  ed25519.PublicKey
	http *fakeHTTP
	exe  []byte
	url  string
}

func newRelease(t *testing.T, version string, mutate func(*Manifest)) release {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	exe := []byte("MZ-instalador-" + version)
	sum := ComputeSHA256Hex(exe)
	url := AllowedDownloadPrefix + "v" + version + "/GatoCero-Setup.exe"
	m := Manifest{
		Version: version, URL: url, Sha256: sum,
		SignatureEd25519: hex.EncodeToString(ed25519.Sign(priv, SignedManifestMessage(version, sum))),
		ChangelogURL:     "https://github.com/jcrp74/gato-cero/blob/main/CHANGELOG.md",
	}
	if mutate != nil {
		mutate(&m)
	}
	mj, _ := json.Marshal(m)
	return release{pub: pub, exe: exe, url: url, http: &fakeHTTP{
		bodies: map[string][]byte{testManifestURL: mj, url: exe},
		calls:  map[string]int{},
	}}
}

func (r release) checker(t *testing.T, current string) *Checker {
	t.Helper()
	return &Checker{HTTP: r.http, ManifestURL: testManifestURL, PublicKey: r.pub, CurrentVersion: current, UpdatesDir: filepath.Join(t.TempDir(), "updates")}
}

func TestIsNewerNumericByParts(t *testing.T) {
	t.Parallel()
	cases := []struct {
		a, b string
		want bool
	}{
		{"0.8.10", "0.8.9", true},
		{"0.8.9", "0.8.10", false},
		{"0.8.3", "0.8.3", false},
		{"v0.9", "0.8.99", true},
		{"0.8.3", "0.1.0", true},
		{"1.0.0", "1", false},
	}
	for _, c := range cases {
		got, err := IsNewer(c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("IsNewer(%q,%q)=%v,%v want %v", c.a, c.b, got, err, c.want)
		}
	}
	if _, err := IsNewer("0.8.x", "0.8.1"); !errors.Is(err, ErrInvalidVersion) {
		t.Errorf("want ErrInvalidVersion, got %v", err)
	}
}

func TestReleasePublicKeyIsValid(t *testing.T) {
	t.Parallel()
	if _, err := ReleasePublicKey(); err != nil {
		t.Fatalf("ReleasePublicKey: %v", err)
	}
}

func TestCheckDownloadsVerifiesAndReusesCache(t *testing.T) {
	t.Parallel()
	r := newRelease(t, "0.8.5", nil)
	c := r.checker(t, "0.8.4")
	st, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	got, err := os.ReadFile(st.Path)
	if err != nil || !bytes.Equal(got, r.exe) || st.Version != "0.8.5" || st.ChangelogURL == "" {
		t.Fatalf("staged mal: %+v %v", st, err)
	}
	if _, err := c.Check(context.Background()); err != nil {
		t.Fatalf("Check 2: %v", err)
	}
	if n := r.http.calls[r.url]; n != 1 {
		t.Errorf("el instalador se bajó %d veces; esperaba 1 (caché)", n)
	}
}

func TestCheckNoUpdateWhenNotNewer(t *testing.T) {
	t.Parallel()
	r := newRelease(t, "0.8.5", nil)
	if _, err := r.checker(t, "0.8.5").Check(context.Background()); !errors.Is(err, ErrNoUpdate) {
		t.Fatalf("want ErrNoUpdate, got %v", err)
	}
	if r.http.calls[r.url] != 0 {
		t.Error("no debía bajar el instalador")
	}
}

func TestCheckRejectsURLOutsideAllowlist(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{
		"https://evil.example/GatoCero-Setup.exe",
		"https://github.com/jcrp74/gato-cero-fork/releases/download/v1/x.exe",
		"http://github.com/jcrp74/gato-cero/releases/download/v1/x.exe",
		AllowedDownloadPrefix + "../../otro/x.exe",
	} {
		r := newRelease(t, "0.8.5", func(m *Manifest) { m.URL = bad })
		if _, err := r.checker(t, "0.8.4").Check(context.Background()); !errors.Is(err, ErrURLNotAllowed) {
			t.Errorf("%s: want ErrURLNotAllowed, got %v", bad, err)
		}
	}
}

func TestCheckRejectsBadSignatureAndHash(t *testing.T) {
	t.Parallel()
	r := newRelease(t, "0.8.5", func(m *Manifest) { m.Version = "0.8.6" }) // firma hecha para 0.8.5
	if _, err := r.checker(t, "0.8.4").Check(context.Background()); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("want ErrInvalidSignature, got %v", err)
	}
	r2 := newRelease(t, "0.8.5", nil)
	r2.http.bodies[r2.url] = []byte("MZ-otro-binario")
	if _, err := r2.checker(t, "0.8.4").Check(context.Background()); !errors.Is(err, ErrSHA256Mismatch) {
		t.Errorf("want ErrSHA256Mismatch, got %v", err)
	}
}

func TestCheckEnforcesSizeCap(t *testing.T) {
	t.Parallel()
	r := newRelease(t, "0.8.5", nil)
	c := r.checker(t, "0.8.4")
	c.MaxBytes = 4
	if _, err := c.Check(context.Background()); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}

func TestCheckRejectsForeignChangelog(t *testing.T) {
	t.Parallel()
	r := newRelease(t, "0.8.5", func(m *Manifest) { m.ChangelogURL = "https://evil.example/cambios" })
	if _, err := r.checker(t, "0.8.4").Check(context.Background()); !errors.Is(err, ErrURLNotAllowed) {
		t.Fatalf("want ErrURLNotAllowed, got %v", err)
	}
}
