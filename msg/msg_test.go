package msg

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"
)

func TestInnermostCodeWins(t *testing.T) {
	inner := New("PDX-IMG-101", "broken")
	err := Errorf("PDX-FO-301", "image %q: %w", "a.png", inner)
	if got, want := err.Error(), `PDX-IMG-101: image "a.png": broken`; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if !errors.Is(err, inner) {
		t.Error("the wrapped error is lost")
	}
	if got := Code(fmt.Errorf("outside: %w", err)); got != "PDX-IMG-101" {
		t.Errorf("Code = %q", got)
	}
}

func TestForeignErrorGetsCode(t *testing.T) {
	err := Errorf("PDX-FO-301", "image %q: %w", "a.png", fs.ErrNotExist)
	if got, want := err.Error(), `PDX-FO-301: image "a.png": file does not exist`; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Error("the wrapped error is lost")
	}
	if Code(fs.ErrNotExist) != "" {
		t.Error("foreign errors have no code")
	}
}
