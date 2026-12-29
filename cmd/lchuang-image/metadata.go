package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
)

// Bounded structural metadata checks, not an ICC color transform. No metadata
// is decompressed or interpreted as code. Encoded dimensions remain native.
type rasterMetadata struct {
	Orientation int  `json:"exif_orientation"`
	ICC         bool `json:"embedded_icc"`
	SRGB        bool `json:"explicit_srgb"`
	OtherColor  bool `json:"other_color_encoding"`
	Animated    bool `json:"animated"`
	exifSeen    bool
}

func exifOrientation(b []byte) (int, error) {
	if bytes.HasPrefix(b, []byte("Exif\x00\x00")) {
		b = b[6:]
	}
	if len(b) < 8 {
		return 0, errors.New("invalid EXIF TIFF header")
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0, errors.New("invalid EXIF byte order")
	}
	if order.Uint16(b[2:4]) != 42 {
		return 0, errors.New("invalid EXIF TIFF magic")
	}
	off := uint64(order.Uint32(b[4:8]))
	if off < 8 || off+2 > uint64(len(b)) {
		return 0, errors.New("invalid EXIF IFD offset")
	}
	n := uint64(order.Uint16(b[off : off+2]))
	if n > 4096 || off+2+n*12+4 > uint64(len(b)) {
		return 0, errors.New("invalid EXIF IFD length")
	}
	orientation := 1
	seen := false
	for i := uint64(0); i < n; i++ {
		p := off + 2 + i*12
		a := b[p : p+12]
		if order.Uint16(a[:2]) != 0x0112 {
			continue
		}
		if seen || order.Uint16(a[2:4]) != 3 || order.Uint32(a[4:8]) != 1 {
			return 0, errors.New("invalid or duplicate EXIF orientation")
		}
		seen = true
		orientation = int(order.Uint16(a[8:10]))
		if orientation < 1 || orientation > 8 {
			return 0, errors.New("invalid EXIF orientation value")
		}
	}
	return orientation, nil
}
func (m *rasterMetadata) addEXIF(b []byte) error {
	if m.exifSeen {
		return errors.New("duplicate EXIF metadata")
	}
	m.exifSeen = true
	n, e := exifOrientation(b)
	if e == nil {
		m.Orientation = n
	}
	return e
}
func inspectMetadata(b []byte) (rasterMetadata, error) {
	m := rasterMetadata{Orientation: 1}
	bad := errors.New("invalid raster metadata framing")
	switch {
	case len(b) >= 8 && bytes.Equal(b[:8], []byte("\x89PNG\r\n\x1a\n")):
		var gammaOrChroma bool
		end := false
		for p := 8; p < len(b); {
			if len(b)-p < 12 {
				return m, bad
			}
			n := uint64(binary.BigEndian.Uint32(b[p : p+4]))
			if n > uint64(len(b)-p-12) {
				return m, bad
			}
			size := int(n)
			kind := string(b[p+4 : p+8])
			data := b[p+8 : p+8+size]
			p += size + 12
			switch kind {
			case "eXIf":
				if e := m.addEXIF(data); e != nil {
					return m, e
				}
			case "iCCP":
				m.ICC = true
			case "gAMA", "cHRM":
				gammaOrChroma = true
			case "sRGB":
				m.SRGB = true
			case "cICP", "mDCv", "cLLi":
				m.OtherColor = true
			case "acTL", "fcTL", "fdAT":
				m.Animated = true
			case "IEND":
				if size != 0 {
					return m, bad
				}
				end = true
			}
			if end {
				if p != len(b) {
					return m, bad
				}
				break
			}
		}
		if !end {
			return m, bad
		}
		m.OtherColor = m.OtherColor || (gammaOrChroma && !m.SRGB)
	case len(b) >= 2 && b[0] == 0xff && b[1] == 0xd8:
		// JPEG metadata is defined in the header before the first scan. Do not
		// search compressed pixel data for marker-like byte strings.
		for p := 2; p < len(b); {
			if b[p] != 0xff {
				return m, bad
			}
			for p < len(b) && b[p] == 0xff {
				p++
			}
			if p >= len(b) {
				return m, bad
			}
			mark := b[p]
			p++
			if mark == 0xda || mark == 0xd9 {
				break
			}
			if mark == 0x01 || (mark >= 0xd0 && mark <= 0xd7) {
				continue
			}
			if mark == 0 || mark == 0xd8 || len(b)-p < 2 {
				return m, bad
			}
			n := int(binary.BigEndian.Uint16(b[p : p+2]))
			if n < 2 || n > len(b)-p {
				return m, bad
			}
			data := b[p+2 : p+n]
			p += n
			if mark == 0xe1 && bytes.HasPrefix(data, []byte("Exif\x00\x00")) {
				if e := m.addEXIF(data); e != nil {
					return m, e
				}
			}
			if mark == 0xe2 && bytes.HasPrefix(data, []byte("ICC_PROFILE\x00")) {
				m.ICC = true
			}
		}
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		if uint64(binary.LittleEndian.Uint32(b[4:8]))+8 != uint64(len(b)) {
			return m, bad
		}
		for p := 12; p < len(b); {
			if len(b)-p < 8 {
				return m, bad
			}
			kind := string(b[p : p+4])
			n := uint64(binary.LittleEndian.Uint32(b[p+4 : p+8]))
			p += 8
			if n+(n&1) > uint64(len(b)-p) {
				return m, bad
			}
			data := b[p : p+int(n)]
			p += int(n + (n & 1))
			switch kind {
			case "ICCP":
				m.ICC = true
			case "EXIF":
				if e := m.addEXIF(data); e != nil {
					return m, e
				}
			case "ANIM", "ANMF":
				m.Animated = true
			case "VP8X":
				if len(data) != 10 {
					return m, bad
				}
				m.Animated = m.Animated || data[0]&2 != 0
				m.ICC = m.ICC || data[0]&0x20 != 0
			}
		}
	}
	if m.Animated {
		return m, errors.New("animated raster rejected; use a reviewed still frame")
	}
	return m, nil
}

// Lazy orientation view: no second full raster allocation solely for EXIF.
type orientedRaster struct {
	image.Image
	orientation int
}

func (o orientedRaster) Bounds() image.Rectangle {
	b := o.Image.Bounds()
	w, h := b.Dx(), b.Dy()
	if o.orientation >= 5 {
		w, h = h, w
	}
	return image.Rect(0, 0, w, h)
}
func (o orientedRaster) At(x, y int) color.Color {
	b := o.Image.Bounds()
	w, h := b.Dx(), b.Dy()
	sx, sy := x, y
	switch o.orientation {
	case 2:
		sx = w - 1 - x
	case 3:
		sx, sy = w-1-x, h-1-y
	case 4:
		sy = h - 1 - y
	case 5:
		sx, sy = y, x
	case 6:
		sx, sy = y, h-1-x
	case 7:
		sx, sy = w-1-y, h-1-x
	case 8:
		sx, sy = w-1-y, x
	}
	return o.Image.At(b.Min.X+sx, b.Min.Y+sy)
}
func (o orientedRaster) Opaque() bool { return !transparent(o.Image) }

func checkReferenceOrientation(b []byte) error {
	m, e := inspectMetadata(b)
	if e != nil {
		return e
	}
	if m.Orientation != 1 {
		return errors.New("reference EXIF orientation is not normalized; use offline prepare-image on a separate copy (and align any mask)")
	}
	return nil
}

// Offline helper: no credentials, registry, network or job mutation. Explicit
// destination and extension, with original preserved and no overwrite.
func prepareImageCommand(args []string) error {
	f := flag.NewFlagSet("prepare-image", flag.ContinueOnError)
	_ = f.String("skill-dir", skillRoot(), "unused; offline command")
	input := f.String("input", "", "source raster")
	output := f.String("output", "", "new PNG, JPEG or static lossless WebP file")
	if e := f.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return nil
		}
		return e
	}
	if f.NArg() != 0 || *input == "" || *output == "" {
		return errors.New("--input and --output required; no positional arguments")
	}
	format := strings.ToLower(filepath.Ext(*output))
	switch format {
	case ".png":
		format = "png"
	case ".jpg", ".jpeg":
		format = "jpeg"
	case ".webp":
		format = "webp"
	default:
		return errors.New("output must end in .png, .jpg, .jpeg or .webp")
	}
	if _, e := os.Lstat(*output); !os.IsNotExist(e) {
		return errors.New("destination already exists or cannot be inspected; choose a new file")
	}
	b, e := readLimited(*input, maxOutputImage)
	if e != nil {
		return errors.New("cannot read source image")
	}
	in, im, e := decodeVerified(b)
	if e != nil {
		return e
	}
	m, e := inspectMetadata(b)
	if e != nil {
		return e
	}
	data, a, e := processVerifiedImage(in, im, Spec{Format: format, Resize: "native"}, RequestPlan{})
	if e != nil {
		return e
	}
	if len(data) > maxOutputImage {
		return errors.New("prepared file exceeds image limit")
	}
	if e = saveNoOverwriteOrSame(*output, data); e != nil {
		return e
	}
	a.File = *output
	a.NativeSHA256 = digest(b)
	printJSON(map[string]any{"status": "PASS", "network_request": false, "source_metadata": m, "artifact": a, "color_conversion": "not_performed", "visual_review": "not_performed"})
	return nil
}
