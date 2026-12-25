package image

import (
	"bytes"
	goimage "image"
	"image/jpeg"
	"sort"

	"github.com/tim-riep/pdx/msg"
)

// iccChunk is a part of an ICC profile from an APP2 segment.
type iccChunk struct {
	seq  int
	data []byte
}

const iccMarker = "ICC_PROFILE\x00"

// joinICC assembles the parts of a profile. Incomplete profiles count as
// missing.
func joinICC(chunks []iccChunk, total int) []byte {
	if len(chunks) == 0 || len(chunks) != total {
		return nil
	}
	sort.Slice(chunks, func(i, j int) bool { return chunks[i].seq < chunks[j].seq })
	var b []byte
	for i, c := range chunks {
		if c.seq != i+1 {
			return nil
		}
		b = append(b, c.data...)
	}
	return b
}

// usableCMYK reports whether a profile may describe CMYK image data in a PDF
// (ISO 32000-1 8.6.5.5: classes input, display, output and color space, ICC
// up to version 4).
func usableCMYK(p []byte) bool {
	if len(p) < 132 || string(p[36:40]) != "acsp" || string(p[16:20]) != "CMYK" || p[8] < 2 || p[8] > 4 {
		return false
	}
	if n := int(p[0])<<24 | int(p[1])<<16 | int(p[2])<<8 | int(p[3]); n != len(p) {
		return false
	}
	switch string(p[12:16]) {
	case "scnr", "mntr", "prtr", "spac":
		return true
	}
	return false
}

// convertCMYK decodes a CMYK JPEG without a usable profile and converts it to
// sRGB. PDF/A forbids DeviceCMYK next to an sRGB output intent (ISO 19005-3
// 6.2.4.3), and without a profile the meaning of the values is unknown anyway.
func convertCMYK(im *Image) (*Image, error) {
	if im.Width*im.Height > 100_000_000 {
		return nil, msg.Errorf("PDX-IMG-116", "JPEG: %dx%d pixels are too large to convert from CMYK to sRGB", im.Width, im.Height)
	}
	src, err := jpeg.Decode(bytes.NewReader(im.Data))
	if err != nil {
		return nil, msg.Errorf("PDX-IMG-115", "JPEG: the CMYK image cannot be decoded: %w", err)
	}
	c, ok := src.(*goimage.CMYK)
	if !ok {
		return nil, msg.Errorf("PDX-IMG-115", "JPEG: the CMYK image cannot be decoded: %w", jpeg.UnsupportedError("color model"))
	}
	// The three bytes per pixel overwrite the four of the source, large images
	// need no second buffer.
	out := &Image{Format: PNG, Width: im.Width, Height: im.Height, Space: RGB, BitsPerComponent: 8, DPIX: im.DPIX, DPIY: im.DPIY,
		Data: c.Pix[:0]}
	// The decoder inverts only images with an Adobe marker, like PDF viewers.
	var last [4]byte
	r, g, b := cmykToRGB(0, 0, 0, 0)
	for y := 0; y < im.Height; y++ {
		row := c.Pix[y*c.Stride : y*c.Stride+4*im.Width]
		for x := 0; x < len(row); x += 4 {
			if px := [4]byte(row[x : x+4]); px != last {
				last = px
				r, g, b = cmykToRGB(px[0], px[1], px[2], px[3])
			}
			out.Data = append(out.Data, r, g, b)
		}
	}
	return out, nil
}

// primaries are the sRGB values of the 16 full overprints of cyan (bit 0),
// magenta (1), yellow (2) and black (3) in offset printing on coated paper.
var primaries = [16][3]float64{
	{255, 255, 255}, {0, 158, 224}, {230, 0, 126}, {49, 39, 131},
	{255, 237, 0}, {0, 150, 64}, {227, 6, 19}, {54, 47, 45},
	{29, 29, 27}, {0, 18, 25}, {26, 0, 14}, {6, 4, 15},
	{29, 27, 0}, {0, 17, 7}, {26, 1, 2}, {0, 0, 0},
}

// cmykToRGB interpolates between the overprints, weighted by the paper area
// that each of them covers (Neugebauer equations). 0 is no ink.
func cmykToRGB(c, m, y, k byte) (r, g, b byte) {
	ink := [4]float64{float64(c) / 255, float64(m) / 255, float64(y) / 255, float64(k) / 255}
	var sum [3]float64
	for i, p := range primaries {
		w := 1.0
		for bit, v := range ink {
			if i>>bit&1 == 1 {
				w *= v
			} else {
				w *= 1 - v
			}
		}
		if w == 0 {
			continue
		}
		for j := range sum {
			sum[j] += w * p[j]
		}
	}
	return byte(sum[0] + 0.5), byte(sum[1] + 0.5), byte(sum[2] + 0.5)
}
