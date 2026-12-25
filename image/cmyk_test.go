package image

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// withICC inserts a profile in parts of n bytes after the SOI marker.
func withICC(jpg, profile []byte, n int) []byte {
	var parts [][]byte
	for p := profile; len(p) > 0; p = p[min(n, len(p)):] {
		parts = append(parts, p[:min(n, len(p))])
	}
	out := append([]byte(nil), jpg[:2]...)
	for i, p := range parts {
		body := append([]byte(iccMarker), byte(i+1), byte(len(parts)))
		body = append(body, p...)
		out = append(out, 0xff, 0xe2)
		out = binary.BigEndian.AppendUint16(out, uint16(len(body)+2))
		out = append(out, body...)
	}
	return append(out, jpg[2:]...)
}

// fakeProfile is a profile header without tags.
func fakeProfile(space, class string) []byte {
	p := make([]byte, 400)
	binary.BigEndian.PutUint32(p, uint32(len(p)))
	p[8] = 2
	copy(p[12:], class)
	copy(p[16:], space)
	copy(p[36:], "acsp")
	return p
}

func TestCMYK(t *testing.T) {
	jpg, err := os.ReadFile(filepath.Join("..", "testdata", "images", "cmyk.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	im, err := Load(jpg)
	if err != nil {
		t.Fatal(err)
	}
	if im.Space != RGB || im.Format != PNG || len(im.Data) != 3*im.Width*im.Height || im.ICC != nil {
		t.Fatalf("not converted: space %d, format %d, %d bytes", im.Space, im.Format, len(im.Data))
	}
	// The image holds stripes of cyan, magenta, yellow and black.
	for i, want := range primariesAt(1, 2, 4, 8) {
		x := im.Width*i/4 + im.Width/8
		got := im.Data[3*(im.Height/2*im.Width+x):]
		for j := range want {
			if d := float64(got[j]) - want[j]; d > 12 || d < -12 {
				t.Errorf("stripe %d: %v, want %v", i, got[:3], want)
				break
			}
		}
	}

	prof := fakeProfile("CMYK", "prtr")
	im, err = Load(withICC(jpg, prof, 150))
	if err != nil {
		t.Fatal(err)
	}
	if im.Space != CMYK || im.Format != JPEG || !bytes.Equal(im.ICC, prof) || !im.InvertCMYK {
		t.Errorf("profile lost: space %d, %d bytes profile, inverted %v", im.Space, len(im.ICC), im.InvertCMYK)
	}
	for name, p := range map[string][]byte{"RGB": fakeProfile("RGB ", "mntr"), "device link": fakeProfile("CMYK", "link"), "short": prof[:100]} {
		im, err = Load(withICC(jpg, p, 60000))
		if err != nil {
			t.Fatal(err)
		}
		if im.Space != RGB {
			t.Errorf("%s: unusable profile accepted", name)
		}
	}
}

func primariesAt(is ...int) (out [][3]float64) {
	for _, i := range is {
		out = append(out, primaries[i])
	}
	return out
}

func TestCMYKToRGB(t *testing.T) {
	if r, g, b := cmykToRGB(0, 0, 0, 0); r != 255 || g != 255 || b != 255 {
		t.Errorf("paper = %d %d %d", r, g, b)
	}
	if r, g, b := cmykToRGB(255, 255, 255, 255); r != 0 || g != 0 || b != 0 {
		t.Errorf("all inks = %d %d %d", r, g, b)
	}
}
