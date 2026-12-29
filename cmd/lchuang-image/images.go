package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/HugoSmits86/nativewebp"
)

func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// Decode only once when the caller also needs pixels. Metadata checks run
// before allocating the raster, and the decoded dimensions must agree.
func decodeVerified(b []byte) (InputImage, image.Image, error) {
	im := InputImage{}
	if len(b) == 0 || len(b) > maxOutputImage {
		return im, nil, errors.New("image exceeds byte limit or is empty")
	}
	if _, e := inspectMetadata(b); e != nil {
		return im, nil, e
	}
	cfg, f, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || f != "png" && f != "jpeg" && f != "webp" {
		return im, nil, errors.New("unsupported or corrupt raster (PNG/JPEG/static WebP only)")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return im, nil, errors.New("image pixel limit exceeded")
	}
	decoded, f2, e := image.Decode(bytes.NewReader(b))
	if e != nil || f != f2 || decoded.Bounds().Dx() != cfg.Width || decoded.Bounds().Dy() != cfg.Height {
		return im, nil, errors.New("full image decoding failed")
	}
	return InputImage{b, f, cfg.Width, cfg.Height}, decoded, nil
}
func inspectImage(b []byte) (InputImage, error) { im, _, e := decodeVerified(b); return im, e }

type Artifact struct {
	File            string   `json:"file"`
	Format          string   `json:"format"`
	Width           int      `json:"width"`
	Height          int      `json:"height"`
	SHA256          string   `json:"sha256"`
	NativeWidth     int      `json:"native_width"`
	NativeHeight    int      `json:"native_height"`
	NativeSHA256    string   `json:"native_sha256,omitempty"`
	Bytes           int      `json:"bytes"`
	HasTransparency bool     `json:"has_transparency"`
	Transformed     bool     `json:"transformed"`
	Duplicate       bool     `json:"duplicate,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
}

// Native tiers describe upstream pixels, not the locally resized result. For
// GPT tier requests use a conservative minimum native raster contract, not
// exact equality with the gateway's requested size parameter. Strict native
// mode still requires exact dimensions. Gemini uses its documented tier floor.
// Neither check is proof of optical detail.
func nativeMismatch(s Spec, p RequestPlan, w, h int) string {
	if w <= 0 || h <= 0 {
		return "native dimensions unavailable; review required"
	}
	if p.Protocol == "openai" || p.Protocol == "openai-responses" {
		if s.Resolution != "" || (s.Resize == "native" && p.NativeSize != "" && p.NativeSize != "auto") {
			nw, nh, e := dimensions(p.NativeSize)
			if e != nil || nw == 0 || nh == 0 {
				return "native size cannot be verified"
			}
			if s.Resize == "native" {
				if w != nw || h != nh {
					return fmt.Sprintf("native pixel mismatch: requested %dx%d, received %dx%d; strict native mode requires exact pixels", nw, nh, w, h)
				}
			} else {
				if w < nw || h < nh {
					return fmt.Sprintf("native tier below requested pixel floor %dx%d: received %dx%d; local upscale does not satisfy native tier", nw, nh, w, h)
				}
				if absRatio(w, h, float64(nw)/float64(nh)) > .025 {
					return fmt.Sprintf("native aspect mismatch: requested %dx%d, received %dx%d", nw, nh, w, h)
				}
			}
		}
		return ""
	}
	tier := p.Tier
	if tier == "" {
		tier = s.Resolution
	}
	if tier != "" {
		floor := map[string]int{"1K": 870, "2K": 1740, "4K": 3480, "8K": 6960}[tier]
		if floor == 0 || max(w, h) < floor {
			return fmt.Sprintf("native %s tier below conservative pixel floor: received %dx%d", tier, w, h)
		}
	}
	for _, part := range strings.Fields(p.NativeSize) {
		if r, _, e := ratioNum(part); e == nil && r > 0 && absRatio(w, h, r) > .025 {
			return fmt.Sprintf("native aspect mismatch: requested %s, received %dx%d", part, w, h)
		}
	}
	return ""
}
func transparent(im image.Image) bool {
	if a, ok := im.(interface{ Opaque() bool }); ok {
		return !a.Opaque()
	}
	r := im.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			_, _, _, a := im.At(x, y).RGBA()
			if a < 65535 {
				return true
			}
		}
	}
	return false
}

// Bilinear interpolation in premultiplied alpha. The default pad strategy never
// crops product content. Cropping and stretching require explicit selection.
func scaled(im image.Image, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	b := im.Bounds()
	sw, sh := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		fy := math.Max(0, math.Min(float64(sh-1), (float64(y)+.5)*float64(sh)/float64(h)-.5))
		y0 := int(fy)
		y1 := min(y0+1, sh-1)
		dy := fy - float64(y0)
		for x := 0; x < w; x++ {
			fx := math.Max(0, math.Min(float64(sw-1), (float64(x)+.5)*float64(sw)/float64(w)-.5))
			x0 := int(fx)
			x1 := min(x0+1, sw-1)
			dx := fx - float64(x0)
			r1, g1, b1, a1 := im.At(b.Min.X+x0, b.Min.Y+y0).RGBA()
			r2, g2, b2, a2 := im.At(b.Min.X+x1, b.Min.Y+y0).RGBA()
			r3, g3, b3, a3 := im.At(b.Min.X+x0, b.Min.Y+y1).RGBA()
			r4, g4, b4, a4 := im.At(b.Min.X+x1, b.Min.Y+y1).RGBA()
			mix := func(a, b, c, d uint32) uint8 {
				return uint8(math.Round(((1-dy)*((1-dx)*float64(a)+dx*float64(b)) + dy*((1-dx)*float64(c)+dx*float64(d))) / 257))
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i] = mix(r1, r2, r3, r4)
			dst.Pix[i+1] = mix(g1, g2, g3, g4)
			dst.Pix[i+2] = mix(b1, b2, b3, b4)
			dst.Pix[i+3] = mix(a1, a2, a3, a4)
		}
	}
	return dst
}
func processImage(in InputImage, s Spec, p RequestPlan) ([]byte, Artifact, error) {
	verified, im, e := decodeVerified(in.Data)
	if e != nil {
		return nil, Artifact{}, e
	}
	return processVerifiedImage(verified, im, s, p)
}
func processVerifiedImage(in InputImage, im image.Image, s Spec, p RequestPlan) ([]byte, Artifact, error) {
	a := Artifact{NativeWidth: in.Width, NativeHeight: in.Height}
	if s.Format != "png" && s.Format != "jpeg" && s.Format != "webp" {
		return nil, a, errors.New("unsupported delivery format")
	}
	var e error
	w, h := p.TargetWidth, p.TargetHeight
	m, e := inspectMetadata(in.Data)
	if e != nil {
		return nil, a, e
	}
	srcAlpha := transparent(im)
	displayW, displayH := in.Width, in.Height
	if m.Orientation >= 5 {
		displayW, displayH = displayH, displayW
	}
	willTransform := m.Orientation != 1 || s.Format != in.Format || (w > 0 && (w != displayW || h != displayH)) || (s.Format == "jpeg" && srcAlpha)
	_, cmyk := im.(*image.CMYK)
	if willTransform && (m.ICC || m.SRGB || m.OtherColor || cmyk) {
		return nil, a, errors.New("color-managed source requires external verified color conversion; original retained, no silent ICC/profile loss")
	}
	if m.ICC || m.SRGB || m.OtherColor {
		a.Warnings = append(a.Warnings, "Original color metadata retained; color appearance not certified.")
	}
	if m.Orientation != 1 {
		im = orientedRaster{im, m.Orientation}
		a.Transformed = true
		a.Warnings = append(a.Warnings, "EXIF orientation normalized; native dimensions describe encoded original.")
	}
	out := im
	if w > 0 && (w != displayW || h != displayH) {
		sx, sy := float64(w)/float64(displayW), float64(h)/float64(displayH)
		f := math.Min(sx, sy)
		if s.Resize == "crop" {
			f = math.Max(sx, sy)
		}
		if s.Resize == "stretch" {
			f = math.Max(sx, sy)
		}
		if f > 1.0001 && !s.AllowUpscale {
			return nil, a, errors.New("exact target would require upscaling; raw response retained; explicit allow_upscale needed")
		}
		nw, nh := w, h
		if s.Resize != "stretch" {
			nw = max(1, int(math.Round(float64(displayW)*f)))
			nh = max(1, int(math.Round(float64(displayH)*f)))
		}
		if nw > 16384 || nh > 16384 || int64(nw)*int64(nh) > maxPixels {
			return nil, a, errors.New("resizing intermediate exceeds pixel limit")
		}
		scale := scaled(im, nw, nh)
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		if !srcAlpha || s.Format == "jpeg" {
			draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		}
		x, y := (w-nw)/2, (h-nh)/2
		draw.Draw(dst, image.Rect(x, y, x+nw, y+nh), scale, image.Point{}, draw.Over)
		out = dst
		a.Transformed = true
		if s.Resize == "pad" && (nw != w || nh != h) {
			a.Warnings = append(a.Warnings, "Local padding applied to preserve full composition.")
		}
		if f > 1.0001 {
			a.Warnings = append(a.Warnings, "Locally upscaled; not native model resolution.")
		}
		if s.Resize == "crop" {
			a.Warnings = append(a.Warnings, "Local crop applied; review framing.")
		}
	}
	if s.Background == "transparent" && !transparent(out) {
		a.Warnings = append(a.Warnings, "Requested transparency absent; review required.")
	}
	if s.Background == "opaque" && transparent(out) {
		a.Warnings = append(a.Warnings, "Requested opaque background but alpha pixels present.")
	}
	if s.Format == "jpeg" && transparent(out) {
		dst := image.NewRGBA(out.Bounds())
		draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(dst, dst.Bounds(), out, out.Bounds().Min, draw.Over)
		out = dst
		a.Transformed = true
	}
	data := in.Data
	if a.Transformed || s.Format != in.Format {
		var buf bytes.Buffer
		switch s.Format {
		case "jpeg":
			e = jpeg.Encode(&buf, out, &jpeg.Options{Quality: 95})
		case "webp":
			e = nativewebp.Encode(&buf, out, nil)
		default:
			e = png.Encode(&buf, out)
		}
		if e != nil {
			return nil, a, errors.New("image encoding failed")
		}
		data = buf.Bytes()
		a.Transformed = true
	}
	// An unchanged original was already fully decoded and verified. Only
	// newly encoded bytes require another full validation pass.
	verified := in
	if a.Transformed {
		verified, e = inspectImage(data)
		if e != nil {
			return nil, a, e
		}
	}
	if w > 0 && (verified.Width != w || verified.Height != h) {
		return nil, a, errors.New("final exact dimension mismatch")
	}
	a.Width = verified.Width
	a.Height = verified.Height
	a.Format = verified.Format
	a.SHA256 = digest(data)
	a.Bytes = len(data)
	a.HasTransparency = transparent(out)
	if r, _, _ := ratioNum(p.Ratio); r > 0 && math.Abs(float64(a.Width)/float64(a.Height)/r-1) > .025 {
		a.Warnings = append(a.Warnings, "Actual aspect differs from requested aspect; review or request exact pixels.")
	}
	if p.Tier != "" {
		a.Warnings = append(a.Warnings, "Native resolution tier is a request, not proof of delivered resolution; actual pixels recorded.")
	}
	return data, a, nil
}

// Unauthenticated URL retrieval is disabled by default. When enabled, resolve
// once, require every result to be public, dial a vetted IP, keep TLS hostname
// validation, forbid redirects and proxies, and stream with a hard byte cap.
var blockedPrefixes = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("100::/64")}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}
func downloadImage(raw string) ([]byte, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.Port() != "" && u.Port() != "443" {
		return nil, errors.New("unsafe external image URL")
	}
	host := u.Hostname()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil || len(ips) == 0 {
		return nil, errors.New("external image DNS failed")
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, errors.New("external image URL resolved to non-public IP")
		}
	}
	tr := &http.Transport{DisableKeepAlives: true, DisableCompression: true, Proxy: nil, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		h, _, e := net.SplitHostPort(addr)
		if e != nil || !strings.EqualFold(h, host) {
			return nil, errors.New("unexpected download host")
		}
		return (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ips[0].String(), "443"))
	}}
	defer tr.CloseIdleConnections()
	cl := &http.Client{Transport: tr, Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil {
		return nil, errors.New("invalid download request")
	}
	req.Header.Set("Accept", "image/png,image/jpeg,image/webp")
	res, e := cl.Do(req)
	if e != nil {
		return nil, errors.New("external image download failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > maxOutputImage {
		return nil, errors.New("external image download rejected")
	}
	ct := strings.ToLower(res.Header.Get("Content-Type"))
	if ct != "" && !strings.HasPrefix(ct, "image/") && !strings.HasPrefix(ct, "application/octet-stream") {
		return nil, errors.New("external response is not an image")
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, maxOutputImage+1))
	if e != nil || len(b) > maxOutputImage {
		return nil, errors.New("external image download exceeded limit or failed")
	}
	return b, nil
}
func object(v any) map[string]any { x, _ := v.(map[string]any); return x }
func array(v any) []any           { x, _ := v.([]any); return x }
func str(v any) string            { x, _ := v.(string); return x }

type ImageSource struct{ Encoded, URL string }

func imageSources(b []byte, proto string) ([]ImageSource, error) {
	var root map[string]any
	if e := json.Unmarshal(b, &root); e != nil || root == nil {
		return nil, errors.New("response is not valid JSON")
	}
	var src []ImageSource
	add := func(enc, uri string) {
		if enc != "" || uri != "" {
			src = append(src, ImageSource{enc, uri})
		}
	}
	switch proto {
	case "openai":
		for _, v := range array(root["data"]) {
			m := object(v)
			add(str(m["b64_json"]), str(m["url"]))
		}
	case "openai-responses":
		for _, v := range array(root["output"]) {
			m := object(v)
			if str(m["type"]) == "image_generation_call" {
				add(str(m["result"]), "")
			}
		}
	case "gemini-interactions":
		for _, v := range array(root["steps"]) {
			m := object(v)
			if str(m["type"]) == "model_output" {
				for _, q := range array(m["content"]) {
					p := object(q)
					if str(p["type"]) == "image" {
						add(str(p["data"]), "")
					}
				}
			}
		}
		if len(src) == 0 {
			add(str(object(root["output_image"])["data"]), "")
		}
	default:
		for _, v := range array(root["candidates"]) {
			for _, q := range array(object(object(v)["content"])["parts"]) {
				m := object(q)
				if m["thought"] == true {
					continue
				}
				d := object(m["inlineData"])
				if d == nil {
					d = object(m["inline_data"])
				}
				mime := str(d["mimeType"])
				if mime == "" {
					mime = str(d["mime_type"])
				}
				if strings.HasPrefix(mime, "image/") {
					add(str(d["data"]), "")
				}
			}
		}
	}
	if len(src) == 0 {
		return nil, errors.New("gateway returned no final raster image (possibly blocked, unsupported protocol or asynchronous result)")
	}
	if len(src) > 8 {
		return nil, errors.New("unexpectedly many output images; raw response retained")
	}
	return src, nil
}
func sourceBytes(s ImageSource, allow bool) ([]byte, error) {
	if s.Encoded != "" {
		if base64.StdEncoding.DecodedLen(len(s.Encoded)) > maxOutputImage {
			return nil, errors.New("encoded image exceeds limit")
		}
		b, e := base64.StdEncoding.Strict().DecodeString(s.Encoded)
		if e != nil {
			return nil, errors.New("invalid base64 image")
		}
		return b, nil
	}
	if !allow {
		return nil, errors.New("external URL response disabled; raw response retained; enable only if gateway requires it")
	}
	return downloadImage(s.URL)
}
func artifactFromRaw(b []byte, s Spec, p RequestPlan) ([]byte, Artifact, error) {
	in, im, e := decodeVerified(b)
	if e != nil {
		return nil, Artifact{}, e
	}
	return processVerifiedImage(in, im, s, p)
}
func imageName(i int, format string) string {
	ext := format
	if ext == "jpeg" {
		ext = "jpg"
	}
	return fmt.Sprintf("image-%02d.%s", i, ext)
}
