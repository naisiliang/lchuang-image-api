package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const maxInputImage = 24 << 20
const maxInputTotal = 40 << 20
const maxRequest = 64 << 20
const maxResponse = 128 << 20
const maxOutputImage = 90 << 20
const maxPixels = 67108864
const maxTasks = 100

type Capability struct {
	Family       string   `json:"family"`
	Protocol     string   `json:"protocol,omitempty"`
	FlexibleSize bool     `json:"flexible_size,omitempty"`
	Ratios       []string `json:"ratios,omitempty"`
	Tiers        []string `json:"tiers,omitempty"`
	Quality      []string `json:"quality,omitempty"`
	Background   bool     `json:"background,omitempty"`
	Mask         bool     `json:"mask,omitempty"`
	MaxImages    int      `json:"max_input_images,omitempty"`
	LegacyGemini bool     `json:"legacy_gemini,omitempty"`
	Source       string   `json:"source,omitempty"`
}
type Registry map[string]Capability

var modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$`)

func loadRegistry(root string) (Registry, error) {
	r := Registry{}
	for _, n := range []string{"models.json", "user-models.json"} {
		p := filepath.Join(root, "registry", n)
		b, e := readLimited(p, maxConfig)
		if os.IsNotExist(e) && n == "user-models.json" {
			continue
		}
		if e != nil {
			return nil, fmt.Errorf("missing registry %s", n)
		}
		var v Registry
		if e = strictJSON(b, &v); e != nil {
			return nil, fmt.Errorf("invalid registry %s", n)
		}
		for k, c := range v {
			if !modelPattern.MatchString(k) || c.Family != "openai" && c.Family != "gemini" || c.MaxImages < 0 || c.MaxImages > 16 || c.Protocol != "" && !validProtocol(c.Protocol) {
				return nil, fmt.Errorf("invalid registry entry in %s", n)
			}
			r[k] = c
		}
	}
	return r, nil
}
func validProtocol(p string) bool {
	return has([]string{"openai", "gemini", "gemini-v1", "gemini-interactions", "openai-responses"}, p)
}
func has(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}

var basicRatios = []string{"1:1", "2:3", "3:2", "3:4", "4:3", "4:5", "5:4", "9:16", "16:9", "21:9"}

func modelCapability(r Registry, s Spec) (Capability, bool, error) {
	if !modelPattern.MatchString(s.Model) || strings.Contains(s.Model, "..") || strings.Contains(s.Model, "//") {
		return Capability{}, false, errors.New("invalid model ID")
	}
	if c, ok := r[s.Model]; ok {
		if s.Family != "" && c.Family != s.Family {
			return c, true, errors.New("family conflicts with registry")
		}
		return c, true, nil
	}
	m := strings.ToLower(s.Model)
	family := ""
	switch {
	case strings.HasPrefix(m, "gpt-image-"):
		family = "openai"
	case strings.HasPrefix(m, "nano-banana") || strings.HasPrefix(m, "gemini-") && (strings.Contains(m, "nano-banana") || strings.Contains(m, "image")):
		family = "gemini"
	}
	if s.Family != "" {
		if family != "" && s.Family != family {
			return Capability{}, false, errors.New("family conflicts with model name")
		}
		family = s.Family
	}
	if family == "" && validProtocol(s.Protocol) {
		family = "openai"
		if strings.HasPrefix(s.Protocol, "gemini") {
			family = "gemini"
		}
	}
	if family != "openai" && family != "gemini" {
		return Capability{}, false, errors.New("unknown image model family; use --family and --protocol or add a registry entry")
	}
	c := Capability{Family: family, MaxImages: 4, Source: "conservative dynamic model; advanced capabilities unverified"}
	if family == "gemini" {
		c.Ratios = basicRatios
		// Unknown models can pass a basic ratio; explicit tiers require a registry entry.
	}
	return c, false, nil
}

type Spec struct {
	Name         string   `json:"name,omitempty"`
	Model        string   `json:"model,omitempty"`
	Family       string   `json:"family,omitempty"`
	Protocol     string   `json:"protocol,omitempty"`
	Prompt       string   `json:"prompt"`
	Images       []string `json:"images,omitempty"`
	Mask         string   `json:"mask,omitempty"`
	Ratio        string   `json:"ratio,omitempty"`
	Resolution   string   `json:"resolution,omitempty"`
	Size         string   `json:"size,omitempty"`
	Quality      string   `json:"quality,omitempty"`
	Background   string   `json:"background,omitempty"`
	Format       string   `json:"format,omitempty"`
	Resize       string   `json:"resize,omitempty"`
	AllowUpscale bool     `json:"allow_upscale,omitempty"`
	Workflow     string   `json:"workflow,omitempty"`
	NoOptimize   bool     `json:"no_optimize,omitempty"`
	Preserve     string   `json:"preserve,omitempty"`
	Negative     string   `json:"negative,omitempty"`
}
type RequestPlan struct {
	Model            string   `json:"model"`
	Family           string   `json:"family"`
	Protocol         string   `json:"protocol"`
	Known            bool     `json:"known_model"`
	CapabilitySource string   `json:"capability_source"`
	URL              string   `json:"url"`
	NativeSize       string   `json:"native_size,omitempty"`
	TargetWidth      int      `json:"target_width,omitempty"`
	TargetHeight     int      `json:"target_height,omitempty"`
	Ratio            string   `json:"ratio,omitempty"`
	Tier             string   `json:"tier,omitempty"`
	RequestBytes     int      `json:"request_bytes"`
	Fingerprint      string   `json:"request_fingerprint,omitempty"`
	Warnings         []string `json:"warnings,omitempty"`
	Body             []byte   `json:"-"`
	ContentType      string   `json:"-"`
	Endpoint         Endpoint `json:"-"`
	Spec             Spec     `json:"-"`
}

func defaults(s Spec, c LocalConfig) Spec {
	if s.Model == "" {
		s.Model = c.Defaults.Model
		if s.Model == "" {
			s.Model = defaultModel
		}
	}
	if s.Format == "" {
		s.Format = c.Defaults.Format
		if s.Format == "" {
			s.Format = "png"
		}
	}
	if s.Resize == "" {
		s.Resize = c.Defaults.Resize
		if s.Resize == "" {
			s.Resize = "pad"
		}
	}
	if s.Quality == "" {
		s.Quality = c.Defaults.Quality
	}
	if s.Protocol == "auto" {
		s.Protocol = ""
	}
	if s.Quality == "auto" {
		s.Quality = ""
	}
	if s.Background == "auto" {
		s.Background = ""
	}
	s.Resolution = strings.ToUpper(s.Resolution)
	s.Format = strings.ToLower(s.Format)
	if s.Format == "jpg" {
		s.Format = "jpeg"
	}
	return s
}
func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
func ratioNum(r string) (float64, string, error) {
	if r == "" || r == "auto" {
		return 0, "", nil
	}
	a := strings.Split(r, ":")
	if len(a) != 2 {
		return 0, "", errors.New("ratio must be WIDTH:HEIGHT")
	}
	w, e := strconv.Atoi(a[0])
	h, e2 := strconv.Atoi(a[1])
	if e != nil || e2 != nil || w < 1 || h < 1 || w > 8192 || h > 8192 || float64(w)/float64(h) > 8 || float64(h)/float64(w) > 8 {
		return 0, "", errors.New("ratio outside 1:8..8:1")
	}
	g := gcd(w, h)
	return float64(w) / float64(h), fmt.Sprintf("%d:%d", w/g, h/g), nil
}
func dimensions(s string) (int, int, error) {
	if s == "" || s == "auto" {
		return 0, 0, nil
	}
	parts := strings.Split(strings.ReplaceAll(strings.ToLower(s), "×", "x"), "x")
	if len(parts) != 2 {
		return 0, 0, errors.New("size must be WIDTHxHEIGHT or auto")
	}
	w, e := strconv.Atoi(parts[0])
	h, e2 := strconv.Atoi(parts[1])
	if e != nil || e2 != nil || w < 64 || h < 64 || w > 8192 || h > 8192 || int64(w)*int64(h) > maxPixels || float64(w)/float64(h) > 8 || float64(h)/float64(w) > 8 {
		return 0, 0, errors.New("invalid target dimensions (64..8192 each, <=64Mi pixels, ratio 1:8..8:1)")
	}
	return w, h, nil
}
func nativeOpenAI(r float64, w, h int, tier string, flex bool) (string, error) {
	if r == 0 && w == 0 && tier == "" {
		return "", nil
	}
	if r == 0 {
		r = 1
	}
	if !flex {
		if tier != "" && tier != "1K" {
			return "", errors.New("unverified native resolution for this model; add a capability entry or omit tier")
		}
		switch {
		case r > 1.2:
			return "1536x1024", nil
		case r < .83:
			return "1024x1536", nil
		default:
			return "1024x1024", nil
		}
	}
	if r > 3 || r < 1.0/3 {
		return "", errors.New("configured GPT native size ratio exceeds 3:1")
	}
	if tier == "8K" {
		return "", errors.New("8K native GPT not verified for this capability profile")
	}
	if w == 0 || tier != "" {
		long := 1024.0
		if tier == "2K" {
			long = 2048
		} else if tier == "4K" {
			long = 3840
		} else if r != 1 {
			long = 1536
		}
		if r >= 1 {
			w = int(long)
			h = int(long / r)
		} else {
			h = int(long)
			w = int(long * r)
		}
	}
	scale := math.Min(1, math.Min(3840/float64(max(w, h)), math.Sqrt(8294400/float64(w*h))))
	scale = math.Max(scale, math.Sqrt(655360/float64(w*h)))
	dw, dh := float64(w)*scale, float64(h)*scale
	best := math.Inf(1)
	bw, bh := 0, 0
	for x := 16; x <= 3840; x += 16 {
		y0 := int(math.Round(float64(x)/r/16)) * 16
		for y := y0 - 32; y <= y0+32; y += 16 {
			if y < 16 || y > 3840 || x*y < 655360 || x*y > 8294400 || float64(x)/float64(y) > 3 || float64(y)/float64(x) > 3 {
				continue
			}
			cost := 4*math.Abs(math.Log(float64(x)/float64(y)/r)) + math.Abs(math.Log(float64(x)/dw)) + math.Abs(math.Log(float64(y)/dh))
			if cost < best {
				best = cost
				bw, bh = x, y
			}
		}
	}
	if bw == 0 {
		return "", errors.New("no verified native size")
	}
	return fmt.Sprintf("%dx%d", bw, bh), nil
}
func closestRatio(r float64, ratios []string) string {
	best := math.Inf(1)
	res := ""
	for _, x := range ratios {
		v, _, e := ratioNum(x)
		if e != nil || v <= 0 {
			continue
		}
		d := math.Abs(math.Log(v / r))
		if d < best {
			best = d
			res = x
		}
	}
	return res
}
func optimize(s Spec) string {
	if s.NoOptimize {
		return s.Prompt
	}
	var extra string
	switch s.Workflow {
	case "commercial-poster":
		extra = "Create a coherent visual hierarchy, clear focal product, intentional negative space for copy, polished commercial lighting and material detail. Use only supplied brand and wording."
	case "product-detail":
		extra = "Use the shared product references as the identity anchor on every panel; preserve visible shape, proportions, color, logos, interfaces and materials. Design distinct useful views with a consistent art direction. Never invent dimensions, specifications, certifications or performance claims."
	case "product-photography":
		extra = "Use physically plausible reflections, controlled studio lighting, realistic materials, and an uncluttered product-focused composition."
	case "product-macro":
		extra = "Show only visible, reference-supported construction and material details. Use purposeful macro framing, coherent reflections and realistic depth of field. Do not invent internals, specifications or labels."
	case "editorial-layout":
		extra = "Use intentional typography hierarchy, reading order, margins and negative space. Preserve supplied wording exactly; leave room for later typesetting when exact text cannot be assured."
	case "architecture":
		extra = "Respect spatial geometry, perspective, material scale, requested architectural style and plausible lighting. Do not invent floor plan dimensions or structural claims."
	case "brand-identity":
		extra = "Keep supplied brand identity, palette, typography and layout rules consistent; do not invent marks or certifications."
	case "social-media":
		extra = "Use a clear focal point, legible hierarchy and safe margins appropriate for the requested platform."
	case "cinematic":
		extra = "Use intentional framing, coherent lighting, depth and color grading suited to the requested narrative."
	case "portrait":
		extra = "Preserve the subject identity and requested pose; use natural anatomy, coherent perspective and appropriate skin texture."
	case "landscape":
		extra = "Use layered composition, natural atmospheric perspective and coherent environmental lighting."
	case "illustration":
		extra = "Respect the chosen illustration medium, line quality, palette and stylistic constraints."
	case "background-removal":
		extra = "Isolate the original subject; preserve edges, fine details and original appearance; do not recreate product features."
	case "restoration":
		extra = "Repair only requested defects; retain historically or personally meaningful features, texture and identity."
	case "image-edit":
		extra = "Change only the requested regions. Preserve all other visible content and text as closely as the model allows."
	default:
		extra = "Respect the requested medium, composition and constraints; use coherent lighting and avoid unintended artifacts."
	}
	p := s.Prompt + "\n\nProduction guidance: " + extra
	if len(s.Images) > 0 {
		p += "\nTreat attached reference images as the authoritative visible appearance. Do not infer unseen product specifications."
	}
	if s.Preserve != "" {
		p += "\nPreserve: " + s.Preserve
	}
	if s.Negative != "" {
		p += "\nAvoid: " + s.Negative
	}
	if s.Ratio != "" && s.Ratio != "auto" {
		p += "\nCompose for aspect ratio " + s.Ratio + "."
	}
	if s.Background == "transparent" {
		p += "\nUse a genuine transparent background where supported, not a checkerboard illustration."
	}
	return p
}

type InputImage struct {
	Data          []byte
	Format        string
	Width, Height int
}

func readInputs(s Spec, cap Capability) ([]InputImage, *InputImage, error) {
	limit := cap.MaxImages
	if limit == 0 {
		limit = 4
	}
	if len(s.Images) > limit {
		return nil, nil, fmt.Errorf("reference count exceeds configured limit %d", limit)
	}
	var imgs []InputImage
	total := 0
	for _, p := range s.Images {
		b, e := readLimited(p, maxInputImage)
		if e != nil {
			return nil, nil, errors.New("reference image unreadable or exceeds size cap")
		}
		im, e := inspectImage(b)
		if e != nil {
			return nil, nil, fmt.Errorf("reference image rejected: %w", e)
		}
		if e = checkReferenceOrientation(b); e != nil {
			return nil, nil, e
		}
		total += len(b)
		if total > maxInputTotal {
			return nil, nil, errors.New("combined reference bytes exceed 40 MiB")
		}
		imgs = append(imgs, im)
	}
	if s.Mask == "" {
		return imgs, nil, nil
	}
	if len(imgs) == 0 {
		return nil, nil, errors.New("mask requires reference image")
	}
	b, e := readLimited(s.Mask, maxInputImage)
	if e != nil {
		return nil, nil, errors.New("mask unreadable or too large")
	}
	im, e := inspectImage(b)
	if e != nil || im.Format != "png" || im.Width != imgs[0].Width || im.Height != imgs[0].Height {
		return nil, nil, errors.New("mask must be valid PNG matching first image dimensions")
	}
	if e = checkReferenceOrientation(b); e != nil {
		return nil, nil, errors.New("mask orientation must be normalized and aligned with reference")
	}
	if total+len(b) > maxInputTotal {
		return nil, nil, errors.New("combined images and mask exceed limit")
	}
	return imgs, &im, nil
}
func modelOutputFormat(format string) string {
	if format == "webp" {
		return "png"
	}
	return format
}

func makePlan(root string, b Binding, c LocalConfig, r Registry, s Spec, approved bool) (RequestPlan, error) {
	var p RequestPlan
	s = defaults(s, c)
	cap, known, e := modelCapability(r, s)
	if e != nil {
		return p, e
	}
	ep, e := resolveEndpoint(b, c, cap.Family, approved)
	if e != nil {
		return p, e
	}
	proto := s.Protocol
	if proto == "" {
		proto = ep.Protocol
	}
	if proto == "" || proto == "auto" {
		proto = cap.Protocol
	}
	if proto == "" {
		proto = cap.Family
	}
	if !validProtocol(proto) {
		return p, errors.New("unsupported protocol")
	}
	if len(strings.TrimSpace(s.Prompt)) == 0 || len(s.Prompt) > 64000 {
		return p, errors.New("prompt must be 1..64000 bytes")
	}
	if !has([]string{"png", "jpeg", "webp"}, s.Format) {
		return p, errors.New("format must be PNG, JPEG or static lossless WebP")
	}
	if !has([]string{"pad", "crop", "native", "stretch"}, s.Resize) {
		return p, errors.New("resize must be pad, crop, native or stretch")
	}
	if s.Background != "" && !has([]string{"transparent", "opaque"}, s.Background) {
		return p, errors.New("invalid background")
	}
	if s.Background == "transparent" && !has([]string{"png", "webp"}, s.Format) {
		return p, errors.New("transparent output requires PNG or WebP")
	}
	if s.Background != "" && !cap.Background {
		return p, errors.New("explicit background capability unverified; use a verified registry profile")
	}
	if s.Quality != "" && !has(cap.Quality, s.Quality) {
		return p, errors.New("quality not verified for this model; use default or verified registry entry")
	}
	if s.Mask != "" && (!cap.Mask || proto != "openai") {
		return p, errors.New("mask requires verified OpenAI Images edit capability")
	}
	if s.Resolution != "" && !has([]string{"1K", "2K", "4K", "8K"}, s.Resolution) {
		return p, errors.New("invalid resolution tier")
	}
	if s.Resolution != "" && !known {
		return p, errors.New("native resolution tier unverified for this dynamic model; register verified capability or omit tier")
	}
	w, h, e := dimensions(s.Size)
	if e != nil {
		return p, e
	}
	rn, rs, e := ratioNum(s.Ratio)
	if e != nil {
		return p, e
	}
	if s.Size == "auto" && (rn > 0 || s.Resolution != "") {
		return p, errors.New("size auto cannot be combined with ratio or tier")
	}
	if w > 0 {
		rr := float64(w) / float64(h)
		if rn > 0 && math.Abs(rr/rn-1) > .015 {
			return p, errors.New("ratio conflicts with exact size")
		}
		rn = rr
		if rs == "" {
			g := gcd(w, h)
			rs = fmt.Sprintf("%d:%d", w/g, h/g)
		}
		if s.Resize == "native" {
			return p, errors.New("exact size requires a local resizing strategy, not native")
		}
	}
	s.Ratio = rs
	imgs, mask, e := readInputs(s, cap)
	if e != nil {
		return p, e
	}
	p = RequestPlan{Model: s.Model, Family: cap.Family, Protocol: proto, Known: known, CapabilitySource: cap.Source, Endpoint: ep, Spec: s, TargetWidth: w, TargetHeight: h, Ratio: rs, Tier: s.Resolution}
	if !known {
		p.Warnings = append(p.Warnings, "Dynamic model: advanced capabilities are not verified. No automatic fallback.")
	}
	prompt := optimize(s)
	base := strings.TrimSuffix(strings.TrimSuffix(ep.URL, "/v1beta"), "/v1")
	fields := map[string]any{"model": s.Model, "prompt": prompt}
	var body any
	if proto == "openai" || proto == "openai-responses" {
		if s.Resolution != "" && len(cap.Tiers) > 0 && !has(cap.Tiers, s.Resolution) {
			return p, errors.New("resolution tier not verified for model")
		}
		size, e := nativeOpenAI(rn, w, h, s.Resolution, cap.FlexibleSize)
		if e != nil {
			return p, e
		}
		if s.Size == "auto" {
			size = "auto"
		}
		p.NativeSize = size
		if size != "" {
			fields["size"] = size
		}
		if s.Quality != "" {
			fields["quality"] = s.Quality
		}
		if s.Background != "" {
			fields["background"] = s.Background
		}
		if proto == "openai-responses" {
			if ep.ResponsesModel == "" || !modelPattern.MatchString(ep.ResponsesModel) {
				return p, errors.New("openai-responses requires configured responses_model (mainline model)")
			}
			tool := map[string]any{"type": "image_generation", "model": s.Model}
			for _, k := range []string{"size", "quality", "background"} {
				if v, ok := fields[k]; ok {
					tool[k] = v
				}
			}
			content := []any{map[string]any{"type": "input_text", "text": prompt}}
			for _, im := range imgs {
				content = append(content, map[string]any{"type": "input_image", "image_url": "data:image/" + im.Format + ";base64," + base64.StdEncoding.EncodeToString(im.Data)})
			}
			body = map[string]any{"model": ep.ResponsesModel, "input": []any{map[string]any{"role": "user", "content": content}}, "tools": []any{tool}, "tool_choice": map[string]any{"type": "image_generation"}}
			p.URL = base + "/v1/responses"
			p.Warnings = append(p.Warnings, "Explicit Responses adapter: gateway must support image_generation tool and mainline model.")
		} else if len(imgs) > 0 {
			p.URL = base + "/v1/images/edits"
			var buf bytes.Buffer
			mw := multipart.NewWriter(&buf)
			// Derive a stable boundary from the ordered semantic payload. The
			// fingerprint must remain identical when rebuilding a multipart plan.
			seed, _ := json.Marshal(fields)
			parts := []string{digest(seed)}
			for _, im := range imgs {
				parts = append(parts, digest(im.Data))
			}
			if mask != nil {
				parts = append(parts, "mask:"+digest(mask.Data))
			}
			if e = mw.SetBoundary("lchuang-" + digest([]byte(strings.Join(parts, "|")))[:48]); e != nil {
				return p, e
			}
			for _, k := range []string{"model", "prompt", "size", "quality", "background"} {
				if v, ok := fields[k]; ok {
					if e = mw.WriteField(k, v.(string)); e != nil {
						return p, e
					}
				}
			}
			add := func(name string, im InputImage, i int) error {
				header := textproto.MIMEHeader{}
				header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="reference-%d.%s"`, name, i, im.Format))
				header.Set("Content-Type", "image/"+im.Format)
				part, e := mw.CreatePart(header)
				if e != nil {
					return e
				}
				_, e = part.Write(im.Data)
				return e
			}
			for i, im := range imgs {
				name := "image"
				if len(imgs) > 1 {
					name = "image[]"
				}
				if e = add(name, im, i+1); e != nil {
					return p, e
				}
			}
			if mask != nil {
				if e = add("mask", *mask, 0); e != nil {
					return p, e
				}
			}
			if e = mw.Close(); e != nil {
				return p, e
			}
			p.Body = buf.Bytes()
			p.ContentType = mw.FormDataContentType()
		} else {
			p.URL = base + "/v1/images/generations"
			body = fields
		}
	} else {
		if strings.ContainsAny(s.Model, "/:") {
			return p, errors.New("native Gemini model ID must be a single name")
		}
		if s.Quality != "" {
			return p, errors.New("OpenAI quality not accepted on native Gemini")
		}
		ratios := cap.Ratios
		if len(ratios) == 0 {
			ratios = basicRatios
		}
		aspect := ""
		if rn > 0 {
			if has(ratios, rs) {
				aspect = rs
			} else if w > 0 {
				aspect = closestRatio(rn, ratios)
				p.Warnings = append(p.Warnings, "Exact size uses nearest verified native ratio then local processing.")
			} else {
				return p, errors.New("ratio not verified for native Gemini model")
			}
		}
		tier := s.Resolution
		if tier == "" && w > 0 && !cap.LegacyGemini && known {
			area := int64(w) * int64(h)
			tier = "1K"
			if area > 1048576 {
				tier = "2K"
			}
			if area > 4194304 {
				tier = "4K"
			}
			if area > 16777216 {
				tier = "8K"
			}
		}
		if tier != "" && !has(cap.Tiers, tier) {
			return p, errors.New("native Gemini tier not verified for model; choose supported tier or register capability")
		}
		if cap.LegacyGemini {
			tier = ""
		}
		p.NativeSize = strings.TrimSpace(tier + " " + aspect)
		p.Tier = tier
		parts := []any{}
		input := []any{}
		for _, im := range imgs {
			v := base64.StdEncoding.EncodeToString(im.Data)
			parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": "image/" + im.Format, "data": v}})
			input = append(input, map[string]any{"type": "image", "mime_type": "image/" + im.Format, "data": v})
		}
		parts = append(parts, map[string]any{"text": prompt})
		input = append(input, map[string]any{"type": "text", "text": prompt})
		ic := map[string]any{}
		if aspect != "" {
			ic["aspectRatio"] = aspect
		}
		if tier != "" {
			ic["imageSize"] = tier
		}
		if s.Background != "" {
			ic["background"] = s.Background
		}
		if proto == "gemini-interactions" {
			if ep.Revision == "" {
				return p, errors.New("Gemini Interactions is explicit-only and requires api_revision in gateway config")
			}
			rf := map[string]any{"type": "image", "mime_type": "image/" + modelOutputFormat(s.Format)}
			if aspect != "" {
				rf["aspect_ratio"] = aspect
			}
			if tier != "" {
				rf["image_size"] = tier
			}
			if s.Background != "" {
				rf["background"] = s.Background
			}
			body = map[string]any{"model": s.Model, "input": input, "response_format": rf, "response_modalities": []string{"text", "image"}}
			p.URL = base + "/v1beta/interactions"
			p.Warnings = append(p.Warnings, "Interactions protocol is gateway/revision specific.")
		} else {
			v := "v1beta"
			if proto == "gemini-v1" {
				v = "v1"
			}
			p.URL = base + "/" + v + "/models/" + url.PathEscape(s.Model) + ":generateContent"
			gen := map[string]any{"responseModalities": []string{"TEXT", "IMAGE"}}
			if len(ic) > 0 {
				gen["imageConfig"] = ic
			}
			body = map[string]any{"contents": []any{map[string]any{"role": "user", "parts": parts}}, "generationConfig": gen}
		}
	}
	if p.Body == nil {
		p.Body, e = json.Marshal(body)
		p.ContentType = "application/json"
		if e != nil {
			return p, e
		}
	}
	p.RequestBytes = len(p.Body)
	if p.RequestBytes > maxRequest {
		return p, errors.New("encoded request exceeds 64 MiB")
	}
	if ep.Header == "x-goog-api-key" && (proto == "openai" || proto == "openai-responses") {
		return p, errors.New("OpenAI protocol requires Bearer authentication")
	}
	// Bind the exact encoded payload, routing and local delivery settings to the plan.
	// No credential, credential hash, or absolute input path is included.
	semantic := s
	semantic.Family, semantic.Protocol = p.Family, p.Protocol
	semantic.Images = nil
	semantic.Mask = ""
	inputHashes := make([]string, 0, len(imgs))
	for _, im := range imgs {
		inputHashes = append(inputHashes, digest(im.Data))
	}
	maskHash := ""
	if mask != nil {
		maskHash = digest(mask.Data)
	}
	canonical, e := json.Marshal(struct {
		Spec                                                           Spec
		URL, Header, Revision, ContentType, BodyHash, NativeSize, Tier string
		Inputs                                                         []string
		Mask                                                           string
		Width, Height                                                  int
	}{semantic, p.URL, ep.Header, ep.Revision, p.ContentType, digest(p.Body), p.NativeSize, p.Tier, inputHashes, maskHash, p.TargetWidth, p.TargetHeight})
	if e != nil {
		return p, e
	}
	p.Fingerprint = digest(canonical)
	return p, nil
}
