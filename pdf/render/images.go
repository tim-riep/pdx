package render

import (
	"strconv"

	"github.com/tim-riep/pdx/areatree"
	"github.com/tim-riep/pdx/image"
	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/pdf"
)

// imageSet embeds each image once as an XObject, on first use.
type imageSet struct {
	r    *renderer
	refs map[areatree.ImageID]pdf.Ref
}

func newImageSet(r *renderer) *imageSet {
	return &imageSet{r: r, refs: map[areatree.ImageID]pdf.Ref{}}
}

func (is *imageSet) ref(id areatree.ImageID) (pdf.Ref, error) {
	if ref, ok := is.refs[id]; ok {
		return ref, nil
	}
	if int(id) < 0 || int(id) >= len(is.r.doc.Images) {
		return pdf.Ref{}, msg.Errorf("PDX-PDF-212", "image %d is not declared in the document", id)
	}
	im, ok := is.r.doc.Images[id].Source.(*image.Image)
	if !ok {
		return pdf.Ref{}, msg.Errorf("PDX-PDF-213", "image %d has no loadable image source", id)
	}
	ref, err := is.embed(im)
	if err != nil {
		return pdf.Ref{}, msg.Errorf("PDX-PDF-214", "image %s: %w", im.Key(), err)
	}
	is.refs[id] = ref
	return ref, nil
}

func colorSpaceName(s image.ColorSpace) pdf.Name {
	switch s {
	case image.Gray:
		return "DeviceGray"
	case image.CMYK:
		return "DeviceCMYK"
	}
	return "DeviceRGB"
}

func (is *imageSet) embed(im *image.Image) (pdf.Ref, error) {
	if im.Vector != nil {
		return is.vector(im.Vector)
	}
	d := is.r.d
	if im.Space == image.CMYK && im.ICC == nil {
		// With the sRGB output intent, DeviceCMYK would not be allowed under PDF/A
		// (ISO 19005-3 6.2.4.3). The image package converts such images, this
		// only affects images that a caller built itself.
		return pdf.Ref{}, msg.Errorf("PDX-PDF-215", "CMYK images need an ICC profile")
	}
	dict := pdf.D(
		"Type", pdf.Name("XObject"),
		"Subtype", pdf.Name("Image"),
		"Width", pdf.Int(im.Width),
		"Height", pdf.Int(im.Height),
		"ColorSpace", colorSpaceName(im.Space),
		"BitsPerComponent", pdf.Int(im.BitsPerComponent),
	)
	if im.ICC != nil {
		prof := d.Add(pdf.NewFlateStream(pdf.D("N", pdf.Int(4)), im.ICC))
		dict.Set("ColorSpace", pdf.Array{pdf.Name("ICCBased"), prof})
		if im.InvertCMYK {
			dict.Set("Decode", pdf.Array{pdf.Int(1), pdf.Int(0), pdf.Int(1), pdf.Int(0), pdf.Int(1), pdf.Int(0), pdf.Int(1), pdf.Int(0)})
		}
	}
	switch im.Format {
	case image.JPEG:
		dict.Set("Filter", pdf.Name("DCTDecode"))
		return d.Add(pdf.NewStream(dict, im.Data)), nil
	case image.PNG:
		if im.Alpha != nil {
			if err := d.Use(pdf.Transparency); err != nil {
				return pdf.Ref{}, msg.Errorf("PDX-PDF-216", "image with alpha channel: %w", err)
			}
			smask := d.Add(pdf.NewFlateStream(pdf.D(
				"Type", pdf.Name("XObject"),
				"Subtype", pdf.Name("Image"),
				"Width", pdf.Int(im.Width),
				"Height", pdf.Int(im.Height),
				"ColorSpace", pdf.Name("DeviceGray"),
				"BitsPerComponent", pdf.Int(8),
			), im.Alpha))
			dict.Set("SMask", smask)
		}
		return d.Add(pdf.NewFlateStream(dict, im.Data)), nil
	}
	return pdf.Ref{}, msg.Errorf("PDX-PDF-217", "unknown image format")
}

// image draws an image scaled to its rectangle.
func (pc *pageCtx) image(a *areatree.Image) error {
	ref, err := pc.r.images.ref(a.Image)
	if err != nil {
		return err
	}
	name := pdf.Name("Im" + strconv.Itoa(int(a.Image)))
	pc.res.xobjects.Set(name, ref)
	pc.c.Save()
	if v := pc.r.doc.Images[a.Image].Source.(*image.Image).Vector; v != nil {
		k := vectorScale(v)
		pc.c.Transform(a.W.Pt()/(v.Width*k), 0, 0, -a.H.Pt()/(v.Height*k), pc.x(a.X), pc.y(a.Y))
	} else {
		pc.c.Transform(a.W.Pt(), 0, 0, a.H.Pt(), pc.x(a.X), pc.y(a.Y+a.H))
	}
	pc.c.XObject(name)
	pc.c.Restore()
	return nil
}
