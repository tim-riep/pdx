package flate

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"
)

// samples are inputs with different entropy: text, runs, pseudo-random bytes.
func samples() map[string][]byte {
	rnd := make([]byte, 100_000)
	x := uint32(1)
	for i := range rnd {
		x = x*1664525 + 1013904223
		rnd[i] = byte(x >> 24)
	}
	return map[string][]byte{
		"empty":  nil,
		"text":   []byte(strings.Repeat("BT /F1 12 Tf 72 720 Td (pdx) Tj ET\n", 500)),
		"runs":   bytes.Repeat([]byte{0}, 200_000),
		"random": rnd,
	}
}

// TestZlibRoundTrip checks that the standard library reads the output.
func TestZlibRoundTrip(t *testing.T) {
	for name, raw := range samples() {
		r, err := zlib.NewReader(bytes.NewReader(Zlib(raw)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, raw) {
			t.Errorf("%s: %d bytes instead of %d, %v", name, len(got), len(raw), err)
		}
	}
}

// TestZlibFixed fixes the bytes: they must not depend on the Go version.
func TestZlibFixed(t *testing.T) {
	want := map[string]string{
		"empty":  "174c8dbe4e5daa15",
		"text":   "e1e2d0f9a25bf177",
		"runs":   "66f02621604bc6d6",
		"random": "0e244ed4925858d6",
	}
	for name, raw := range samples() {
		h := sha256.Sum256(Zlib(raw))
		if got := hex.EncodeToString(h[:8]); got != want[name] {
			t.Errorf("%s: %s instead of %s", name, got, want[name])
		}
	}
}
