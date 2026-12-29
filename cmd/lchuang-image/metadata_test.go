package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func metaTIFF(o uint16, little bool) []byte {
	b := make([]byte, 26)
	var ord binary.ByteOrder = binary.BigEndian
	copy(b, "MM")
	if little {
		ord = binary.LittleEndian
		copy(b, "II")
	}
	ord.PutUint16(b[2:], 42)
	ord.PutUint32(b[4:], 8)
	ord.PutUint16(b[8:], 1)
	ord.PutUint16(b[10:], 0x112)
	ord.PutUint16(b[12:], 3)
	ord.PutUint32(b[14:], 1)
	ord.PutUint16(b[18:], o)
	return b
}
func metaPNGChunk(kind string, data []byte) []byte {
	b := make([]byte, 12+len(data))
	binary.BigEndian.PutUint32(b, uint32(len(data)))
	copy(b[4:], kind)
	copy(b[8:], data)
	binary.BigEndian.PutUint32(b[8+len(data):], crc32.ChecksumIEEE(b[4:8+len(data)]))
	return b
}
func metaPNG(t *testing.T, chunks ...[]byte) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 2; x++ {
			im.SetNRGBA(x, y, color.NRGBA{uint8(10 + x + y*2), 20, 30, 128})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	raw := b.Bytes()
	out := append([]byte{}, raw[:33]...)
	for _, c := range chunks {
		out = append(out, c...)
	}
	return append(out, raw[33:]...)
}
func TestRasterOrientationAllEight(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 2; x++ {
			im.SetNRGBA(x, y, color.NRGBA{uint8(1 + x + y*2), 0, 0, 255})
		}
	}
	want := [][]uint8{{1, 2, 3, 4, 5, 6}, {2, 1, 4, 3, 6, 5}, {6, 5, 4, 3, 2, 1}, {5, 6, 3, 4, 1, 2}, {1, 3, 5, 2, 4, 6}, {5, 3, 1, 6, 4, 2}, {6, 4, 2, 5, 3, 1}, {2, 4, 6, 1, 3, 5}}
	for n := 1; n <= 8; n++ {
		for _, little := range []bool{false, true} {
			v, e := exifOrientation(metaTIFF(uint16(n), little))
			if e != nil || v != n {
				t.Fatalf("EXIF %d: %v %d", n, e, v)
			}
		}
		o := orientedRaster{im, n}
		b := o.Bounds()
		if (n < 5 && (b.Dx() != 2 || b.Dy() != 3)) || (n >= 5 && (b.Dx() != 3 || b.Dy() != 2)) {
			t.Fatal("dimensions")
		}
		got := []uint8{}
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				got = append(got, color.NRGBAModel.Convert(o.At(x, y)).(color.NRGBA).R)
			}
		}
		if !bytes.Equal(got, want[n-1]) {
			t.Fatalf("orientation %d: %v", n, got)
		}
	}
}
func TestRasterMetadataTransforms(t *testing.T) {
	raw := metaPNG(t, metaPNGChunk("eXIf", metaTIFF(6, true)))
	in, im, e := decodeVerified(raw)
	if e != nil {
		t.Fatal(e)
	}
	if checkReferenceOrientation(raw) == nil {
		t.Fatal("unoriented reference accepted")
	}
	out, a, e := processVerifiedImage(in, im, Spec{Format: "png", Resize: "native"}, RequestPlan{})
	if e != nil || a.NativeWidth != 2 || a.NativeHeight != 3 || a.Width != 3 || a.Height != 2 || !a.Transformed || !a.HasTransparency {
		t.Fatalf("%+v %v", a, e)
	}
	m, e := inspectMetadata(out)
	if e != nil || m.Orientation != 1 {
		t.Fatal("output orientation not normalized")
	}
	// ICC identification is structural; no decompression or profile claim.
	tagged := metaPNG(t, metaPNGChunk("iCCP", []byte("profile\x00\x00dummy")))
	in, im, e = decodeVerified(tagged)
	if e != nil {
		t.Fatal(e)
	}
	out, a, e = processVerifiedImage(in, im, Spec{Format: "png", Resize: "native"}, RequestPlan{})
	if e != nil || !bytes.Equal(out, tagged) || a.Transformed {
		t.Fatal("profile passthrough", e)
	}
	if _, _, e = processVerifiedImage(in, im, Spec{Format: "jpeg", Resize: "native"}, RequestPlan{}); e == nil {
		t.Fatal("ICC conversion accepted")
	}
	if _, _, e = processVerifiedImage(in, im, Spec{Format: "webp", Resize: "native"}, RequestPlan{}); e == nil {
		t.Fatal("ICC-to-WebP conversion accepted without color management")
	}
	srgb := metaPNG(t, metaPNGChunk("sRGB", []byte{0}))
	in, im, e = decodeVerified(srgb)
	if e != nil {
		t.Fatal(e)
	}
	if out, a, e = processVerifiedImage(in, im, Spec{Format: "png", Resize: "native"}, RequestPlan{}); e != nil || a.Transformed || !bytes.Equal(out, srgb) {
		t.Fatal("explicit sRGB source was not preserved byte-for-byte", e)
	}
	if _, _, e = processVerifiedImage(in, im, Spec{Format: "webp", Resize: "native"}, RequestPlan{}); e == nil {
		t.Fatal("explicit sRGB metadata loss was not blocked")
	}
	gamma := metaPNG(t, metaPNGChunk("gAMA", []byte{0, 0, 0x80, 0}))
	in, im, e = decodeVerified(gamma)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = processVerifiedImage(in, im, Spec{Format: "jpeg", Resize: "native"}, RequestPlan{}); e == nil {
		t.Fatal("unverified gamma conversion accepted")
	}
}
func TestRasterMetadataRejectsMalformedAndAnimated(t *testing.T) {
	for _, b := range [][]byte{metaTIFF(0, true), metaTIFF(9, false), []byte("II\x2a\x00\xff\xff\xff\xff")} {
		if _, e := exifOrientation(b); e == nil {
			t.Fatal("bad TIFF accepted")
		}
	}
	for _, raw := range [][]byte{metaPNG(t, metaPNGChunk("eXIf", metaTIFF(1, true)), metaPNGChunk("eXIf", metaTIFF(1, true))), metaPNG(t, metaPNGChunk("acTL", make([]byte, 8))), metaPNG(t, metaPNGChunk("eXIf", []byte{1, 2})), append(metaPNG(t), 0), []byte("RIFF\xff\xff\xff\xffWEBP")} {
		if _, e := inspectMetadata(raw); e == nil {
			t.Fatal("bad metadata accepted")
		}
	}
}
func TestRasterJPEGAndPrepareOffline(t *testing.T) {
	var buf bytes.Buffer
	if e := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 3)), nil); e != nil {
		t.Fatal(e)
	}
	src := buf.Bytes()
	payload := append([]byte("Exif\x00\x00"), metaTIFF(8, false)...)
	seg := []byte{0xff, 0xe1, 0, byte(len(payload) + 2)}
	raw := append(append(append([]byte{}, src[:2]...), seg...), payload...)
	raw = append(raw, src[2:]...)
	m, e := inspectMetadata(raw)
	if e != nil || m.Orientation != 8 {
		t.Fatalf("%+v %v", m, e)
	}
	dir := t.TempDir()
	p, q := filepath.Join(dir, "原图.jpg"), filepath.Join(dir, "new.png")
	if e = os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if e = prepareImageCommand([]string{"--input", p, "--output", q}); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(q)
	in, e := inspectImage(b)
	if e != nil || in.Width != 3 || in.Height != 2 {
		t.Fatal("prepared dimensions", e)
	}
	old, _ := os.ReadFile(p)
	if !bytes.Equal(old, raw) {
		t.Fatal("source modified")
	}
	webp := filepath.Join(dir, "new.webp")
	if e = prepareImageCommand([]string{"--input", p, "--output", webp}); e != nil {
		t.Fatal(e)
	}
	preparedWebP, e := os.ReadFile(webp)
	if e != nil {
		t.Fatal(e)
	}
	webpImage, e := inspectImage(preparedWebP)
	if e != nil || webpImage.Format != "webp" || webpImage.Width != 3 || webpImage.Height != 2 {
		t.Fatalf("prepared WebP invalid: %+v %v", webpImage, e)
	}
	if prepareImageCommand([]string{"--input", p, "--output", q}) == nil || prepareImageCommand([]string{"--input", p, "--output", p}) == nil {
		t.Fatal("overwrite accepted")
	}
}

// Fuzz metadata framing and TIFF offsets independently of the decoders.
func FuzzRasterMetadata(f *testing.F) {
	f.Add([]byte("\x89PNG\r\n\x1a\n"))
	f.Add([]byte("RIFF\x04\x00\x00\x00WEBP"))
	f.Add([]byte("\xff\xd8\xff\xe1\x00\x02"))
	f.Add(metaTIFF(6, true))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			return
		}
		_, _ = inspectMetadata(b)
		_, _ = exifOrientation(b)
	})
}
