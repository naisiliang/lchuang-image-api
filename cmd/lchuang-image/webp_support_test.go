package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"testing"
)

func TestStaticWebPInputAndPNGDelivery(t *testing.T) {
	// 2x3 RGBA lossless still, generated independently with libwebp.
	raw, e := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAYAAEAdQqOIVpYCBiOh/AAA=")
	if e != nil {
		t.Fatal(e)
	}
	in, im, e := decodeVerified(raw)
	if e != nil || in.Format != "webp" || in.Width != 2 || in.Height != 3 || !transparent(im) {
		t.Fatalf("WebP decode: %v %dx%d %s", e, in.Width, in.Height, in.Format)
	}
	out, a, e := processVerifiedImage(in, im, Spec{Format: "png", Resize: "native"}, RequestPlan{})
	if e != nil || a.Format != "png" || a.Width != 2 || a.Height != 3 || !a.HasTransparency || !a.Transformed {
		t.Fatalf("WebP delivery: %+v %v", a, e)
	}
	if _, e = inspectImage(out); e != nil {
		t.Fatal(e)
	}
	pass, passedArtifact, e := processVerifiedImage(in, im, Spec{Format: "webp", Resize: "native"}, RequestPlan{})
	if e != nil || passedArtifact.Transformed || !bytes.Equal(pass, raw) {
		t.Fatalf("native WebP pass-through changed source bytes: %+v %v", passedArtifact, e)
	}
	pngInput, pngRaster, e := decodeVerified(out)
	if e != nil {
		t.Fatal(e)
	}
	encoded, webpArtifact, e := processVerifiedImage(pngInput, pngRaster, Spec{Format: "webp", Resize: "native"}, RequestPlan{})
	if e != nil || webpArtifact.Format != "webp" || webpArtifact.Width != 2 || webpArtifact.Height != 3 || !webpArtifact.HasTransparency || !webpArtifact.Transformed {
		t.Fatalf("WebP encoding: %+v %v", webpArtifact, e)
	}
	webpInput, webpRaster, e := decodeVerified(encoded)
	if e != nil || webpInput.Format != "webp" || webpInput.Width != 2 || webpInput.Height != 3 || !transparent(webpRaster) {
		t.Fatalf("WebP output did not fully decode with alpha: %+v %v", webpInput, e)
	}
	for _, bad := range [][]byte{raw[:len(raw)-1], append(append([]byte{}, raw...), 0)} {
		if _, _, e = decodeVerified(bad); e == nil {
			t.Fatal("bad RIFF accepted")
		}
	}
	anim := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00"), []byte{2, 0, 0, 0, 1, 0, 0, 2, 0, 0}...)
	binary.LittleEndian.PutUint32(anim[4:8], uint32(len(anim)-8))
	if _, _, e = decodeVerified(anim); e == nil {
		t.Fatal("animated WebP accepted")
	}
}
