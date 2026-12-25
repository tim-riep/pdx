// Package image loads images for PDF output. JPEG data is passed
// through unchanged (DCTDecode), PNG is decoded and provided as a
// Flate stream with a separate alpha channel.
package image

import (
	"github.com/tim-riep/pdx/msg"

	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	goimage "image"
	"image/color"
	"image/gif"
	"image/png"
	"math"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/svg"
)

// Format is the source format of an image.
type Format uint8

const (
	// JPEG is embedded unchanged as DCTDecode.
	JPEG Format = iota + 1
	// PNG is decoded and compressed with Flate.
	PNG
	// SVG is embedded as vector graphics.
	SVG
)

// ColorSpace is the color space of the pixel data.
type ColorSpace uint8

const (
	// Gray is DeviceGray.
	Gray ColorSpace = iota + 1
	// RGB is DeviceRGB.
	RGB
	// CMYK is DeviceCMYK.
	CMYK
)

// Image is a loaded image.
type Image struct {
	key    string
	Format Format
	Width  int
	Height int
	Space  ColorSpace
	// BitsPerComponent is always 8 for PNG.
	BitsPerComponent int
	// Data holds the original file for JPEG, for PNG the uncompressed
	// pixels row by row.
	Data []byte
	// Alpha holds one channel value per pixel for PNG with transparency, else nil.
	Alpha []byte
	// InvertCMYK is set for Adobe CMYK JPEGs (inverted values).
	InvertCMYK bool
	// ICC is the embedded profile of a CMYK JPEG. CMYK images without a usable
	// profile are converted to sRGB on loading.
	ICC []byte
	// Vector is the drawing of an SVG file. Data then holds the file.
	Vector *svg.Drawing
	// DPIX and DPIY are the resolution from the file, 0 if unknown.
	DPIX, DPIY float64
}

// Key identifies the image by a hash of the source data.
func (im *Image) Key() string { return im.key }

// PixelSize returns width and height in pixels and satisfies areatree.ImageSource.
func (im *Image) PixelSize() (int, int) { return im.Width, im.Height }

// IntrinsicSize returns the natural size. Without a resolution, 72 dpi
// applies as in Apache FOP, so one pixel per point.
func (im *Image) IntrinsicSize() (w, h areatree.Length) {
	if v := im.Vector; v != nil {
		// 1 px is 1/96 inch (XSL 1.1 5.9.13.1, CSS 2.1).
		return areatree.Points(v.Width * 0.75), areatree.Points(v.Height * 0.75)
	}
	dx, dy := im.DPIX, im.DPIY
	if dx <= 0 || dy <= 0 {
		dx, dy = 72, 72
	}
	return areatree.Points(float64(im.Width) * 72 / dx), areatree.Points(float64(im.Height) * 72 / dy)
}

// Load detects the format from the first bytes and loads the image.
func Load(data []byte) (*Image, error) {
	sum := sha256.Sum256(data)
	key := "sha256:" + hex.EncodeToString(sum[:8])
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		im, err := loadJPEG(data)
		if err != nil {
			return nil, err
		}
		im.key = key
		return im, nil
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		im, err := loadPNG(data)
		if err != nil {
			return nil, err
		}
		im.key = key
		return im, nil
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		im, err := loadGIF(data)
		if err != nil {
			return nil, err
		}
		im.key = key
		return im, nil
	}
	if svg.Is(data) {
		d, err := svg.Parse(data)
		if err != nil {
			return nil, err
		}
		return &Image{key: key, Format: SVG, Data: data, Vector: d,
			Width: int(math.Ceil(d.Width)), Height: int(math.Ceil(d.Height))}, nil
	}
	return nil, msg.New("PDX-IMG-101", "image format not supported, expected JPEG, PNG, GIF or SVG")
}

// loadGIF decodes the first image of a GIF file. Like a PNG it is written
// losslessly with Flate, transparency becomes the alpha mask.
func loadGIF(data []byte) (*Image, error) {
	cfg, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, msg.Errorf("PDX-IMG-102", "GIF: %w", err)
	}
	if cfg.Width*cfg.Height > 100_000_000 {
		return nil, msg.Errorf("PDX-IMG-103", "GIF: %dx%d pixels are too large", cfg.Width, cfg.Height)
	}
	src, err := gif.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, msg.Errorf("PDX-IMG-102", "GIF: %w", err)
	}
	return raster(src, 0, 0), nil
}

// loadJPEG reads size, components and resolution from the markers.
func loadJPEG(data []byte) (*Image, error) {
	im := &Image{Format: JPEG, Data: data}
	var chunks []iccChunk
	parts := 0
	p := 2
	for p+4 <= len(data) {
		if data[p] != 0xff {
			return nil, msg.Errorf("PDX-IMG-104", "JPEG: marker expected at position %d", p)
		}
		marker := data[p+1]
		if marker == 0xff { // fill byte
			p++
			continue
		}
		if marker == 0xd8 || (marker >= 0xd0 && marker <= 0xd7) || marker == 0x01 {
			p += 2
			continue
		}
		seg := int(binary.BigEndian.Uint16(data[p+2:]))
		if seg < 2 || p+2+seg > len(data) {
			return nil, msg.New("PDX-IMG-105", "JPEG: segment truncated")
		}
		body := data[p+4 : p+2+seg]
		switch {
		case marker == 0xe0 && len(body) >= 12 && string(body[:5]) == "JFIF\x00":
			unit := body[7]
			x, y := float64(binary.BigEndian.Uint16(body[8:])), float64(binary.BigEndian.Uint16(body[10:]))
			switch unit {
			case 1:
				im.DPIX, im.DPIY = x, y
			case 2:
				im.DPIX, im.DPIY = x*2.54, y*2.54
			}
		case marker == 0xe2 && len(body) > len(iccMarker)+2 && string(body[:len(iccMarker)]) == iccMarker:
			parts = int(body[len(iccMarker)+1])
			chunks = append(chunks, iccChunk{int(body[len(iccMarker)]), body[len(iccMarker)+2:]})
		case marker == 0xee && len(body) >= 5 && string(body[:5]) == "Adobe":
			im.InvertCMYK = true
		case marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc:
			if marker == 0xc3 || marker == 0xc7 || marker == 0xcb || marker == 0xcf {
				return nil, msg.New("PDX-IMG-106", "JPEG: lossless JPEG is not supported by PDF")
			}
			if len(body) < 6 {
				return nil, msg.New("PDX-IMG-107", "JPEG: SOF segment too short")
			}
			im.BitsPerComponent = int(body[0])
			im.Height = int(binary.BigEndian.Uint16(body[1:]))
			im.Width = int(binary.BigEndian.Uint16(body[3:]))
			switch body[5] {
			case 1:
				im.Space = Gray
			case 3:
				im.Space = RGB
			case 4:
				im.Space = CMYK
			default:
				return nil, msg.Errorf("PDX-IMG-108", "JPEG: %d color components are not supported", body[5])
			}
			if im.BitsPerComponent != 8 {
				return nil, msg.Errorf("PDX-IMG-109", "JPEG: %d bits per component are not supported", im.BitsPerComponent)
			}
			if im.Width == 0 || im.Height == 0 {
				return nil, msg.New("PDX-IMG-110", "JPEG: width or height is 0")
			}
			if im.Space != CMYK {
				im.InvertCMYK = false
				return im, nil
			}
			if p := joinICC(chunks, parts); usableCMYK(p) {
				im.ICC = p
				return im, nil
			}
			return convertCMYK(im)
		case marker == 0xda || marker == 0xd9:
			return nil, msg.New("PDX-IMG-111", "JPEG: no SOF segment before the image data")
		}
		p += 2 + seg
	}
	return nil, msg.New("PDX-IMG-112", "JPEG: no SOF segment found")
}

// loadPNG decodes a PNG into 8 bit gray or RGB plus optional alpha.
func loadPNG(data []byte) (*Image, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, msg.Errorf("PDX-IMG-113", "PNG: %w", err)
	}
	if cfg.Width*cfg.Height > 100_000_000 {
		return nil, msg.Errorf("PDX-IMG-114", "PNG: %dx%d pixels are too large", cfg.Width, cfg.Height)
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, msg.Errorf("PDX-IMG-113", "PNG: %w", err)
	}
	dx, dy := pngDPI(data)
	return raster(src, dx, dy), nil
}

// raster converts a decoded image into 8 bit gray or RGB plus optional
// alpha. It is written with Flate (format PNG).
func raster(src goimage.Image, dpiX, dpiY float64) *Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	im := &Image{Format: PNG, Width: w, Height: h, BitsPerComponent: 8}
	im.DPIX, im.DPIY = dpiX, dpiY

	gray := isGrayModel(src.ColorModel())
	if gray {
		im.Space = Gray
		im.Data = make([]byte, 0, w*h)
	} else {
		im.Space = RGB
		im.Data = make([]byte, 0, 3*w*h)
	}
	alpha := make([]byte, 0, w*h)
	opaque := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBA64Model.Convert(src.At(x, y)).(color.NRGBA64)
			if gray {
				im.Data = append(im.Data, byte(c.R>>8))
			} else {
				im.Data = append(im.Data, byte(c.R>>8), byte(c.G>>8), byte(c.B>>8))
			}
			a := byte(c.A >> 8)
			if a != 0xff {
				opaque = false
			}
			alpha = append(alpha, a)
		}
	}
	if !opaque {
		im.Alpha = alpha
	}
	return im
}

func isGrayModel(m color.Model) bool {
	return m == color.GrayModel || m == color.Gray16Model
}

// pngDPI reads the pHYs chunk if present and given in meters.
func pngDPI(data []byte) (float64, float64) {
	p := 8
	for p+12 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[p:]))
		typ := string(data[p+4 : p+8])
		if n < 0 || p+12+n > len(data) {
			break
		}
		if typ == "pHYs" && n == 9 && data[p+16] == 1 {
			x := float64(binary.BigEndian.Uint32(data[p+8:]))
			y := float64(binary.BigEndian.Uint32(data[p+12:]))
			return x * 0.0254, y * 0.0254
		}
		if typ == "IDAT" {
			break
		}
		p += 12 + n
	}
	return 0, 0
}
