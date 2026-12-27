package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	release "lchuang-image-api"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var version = release.Version

const defaultModel = "gpt-image-2"
const maxConfig = 2 << 20

type Gateway struct {
	BaseURL        string `json:"base_url,omitempty"`
	APIKey         string `json:"api_key,omitempty"`
	APIKeyEnv      string `json:"api_key_env,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	AuthHeader     string `json:"auth_header,omitempty"`
	ResponsesModel string `json:"responses_model,omitempty"`
	APIRevision    string `json:"api_revision,omitempty"`
	ReuseCodexKey  bool   `json:"reuse_codex_key,omitempty"`
	Disabled       bool   `json:"disabled,omitempty"`
}
type LocalConfig struct {
	Gateway   Gateway            `json:"gateway,omitempty"`
	Providers map[string]Gateway `json:"providers,omitempty"`
	Defaults  struct {
		Model     string `json:"model,omitempty"`
		OutputDir string `json:"output_dir,omitempty"`
		Quality   string `json:"quality,omitempty"`
		Format    string `json:"format,omitempty"`
		Resize    string `json:"resize,omitempty"`
		Timeout   int    `json:"timeout_seconds,omitempty"`
	} `json:"defaults,omitempty"`
	Security struct {
		AllowHTTPLoopback bool `json:"allow_http_loopback,omitempty"`
		AllowURLResponse  bool `json:"allow_url_response,omitempty"`
	} `json:"security,omitempty"`
}
type Binding struct {
	ConfigPath string            `json:"ConfigTomlPath"`
	AuthPath   string            `json:"AuthJsonPath"`
	Provider   string            `json:"ImageProvider,omitempty"`
	Approved   map[string]string `json:"ApprovedGatewayByFamily,omitempty"`
}
type Endpoint struct {
	Family         string `json:"family"`
	URL            string `json:"base_url"`
	Source         string `json:"source"`
	KeySource      string `json:"key_source"`
	ChatProvider   string `json:"chat_provider,omitempty"`
	ImageProvider  string `json:"image_provider,omitempty"`
	Protocol       string `json:"protocol,omitempty"`
	Header         string `json:"auth_header"`
	ResponsesModel string `json:"-"`
	Revision       string `json:"-"`
	Key            string `json:"-"`
	Approved       bool   `json:"approved"`
}

func readLimited(p string, n int64) ([]byte, error) {
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, n+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > n {
		return nil, errors.New("file exceeds size limit")
	}
	return b, nil
}

// Reject exact duplicate JSON keys before decoding. The stdlib otherwise
// silently accepts last-value-wins, including configuration and task fields.
func uniqueJSON(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 100 {
			return errors.New("JSON nesting exceeds limit")
		}
		t, e := d.Token()
		if e != nil {
			return e
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, e := d.Token()
				if e != nil {
					return e
				}
				k, ok := key.(string)
				if !ok || seen[k] {
					return errors.New("duplicate or invalid JSON field")
				}
				seen[k] = true
				if e = walk(depth + 1); e != nil {
					return e
				}
			}
		case '[':
			for d.More() {
				if e = walk(depth + 1); e != nil {
					return e
				}
			}
		default:
			return errors.New("invalid JSON container")
		}
		_, e = d.Token()
		return e
	}
	if e := walk(0); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}
func strictJSON(b []byte, v any) error {
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	if e := uniqueJSON(b); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}
func writeAtomic(p string, b []byte) error {
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(tmp, p)
}
func writeJSON(p string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return writeAtomic(p, append(b, '\n'))
}
func home() string {
	if x := strings.TrimSpace(os.Getenv("CODEX_HOME")); x != "" {
		return x
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".codex")
}
func loadBinding(root string) (Binding, error) {
	b := Binding{ConfigPath: filepath.Join(home(), "config.toml"), AuthPath: filepath.Join(home(), "auth.json"), Approved: map[string]string{}}
	x, e := readLimited(filepath.Join(root, "config-paths.json"), maxConfig)
	if os.IsNotExist(e) {
		return b, nil
	}
	if e != nil {
		return b, errors.New("cannot read config-paths.json")
	}
	if e = strictJSON(x, &b); e != nil {
		return b, errors.New("invalid config-paths.json")
	}
	if b.Approved == nil {
		b.Approved = map[string]string{}
	}
	return b, nil
}
func loadLocal(root string) (LocalConfig, error) {
	var c LocalConfig
	b, e := readLimited(filepath.Join(root, "config.local.json"), maxConfig)
	if os.IsNotExist(e) {
		return c, nil
	}
	if e != nil {
		return c, errors.New("cannot read config.local.json")
	}
	return parseLocal(b)
}

// The explicit installation import uses the same strict validation as runtime
// loading. It must never treat a missing source file as an empty configuration.
func parseLocal(b []byte) (LocalConfig, error) {
	var c LocalConfig
	if e := strictJSON(b, &c); e != nil {
		return c, errors.New("invalid config.local.json (details suppressed to protect credentials)")
	}
	for k := range c.Providers {
		if k != "openai" && k != "gemini" {
			return c, errors.New("providers must be openai or gemini")
		}
	}
	if c.Defaults.Timeout < 0 || c.Defaults.Timeout > 1800 {
		return c, errors.New("timeout_seconds must be 0..1800")
	}
	return c, nil
}

// This is a deliberately scoped TOML reader for Codex gateway string fields. It
// tokenizes multiline values, comments, quoted/dotted keys and table headers.
// Unrelated values are ignored; unsupported relevant values fail closed.
// It is not advertised as a general-purpose TOML implementation.
func statements(s string) ([]string, error) {
	s = strings.TrimPrefix(s, "\ufeff")
	var out []string
	var buf strings.Builder
	var q byte
	triple := false
	depth := 0
	comment := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if comment {
			if c != '\n' {
				continue
			}
			comment = false
		}
		if q != 0 {
			buf.WriteByte(c)
			if q == '"' && c == '\\' {
				if i+1 >= len(s) {
					return nil, errors.New("unterminated TOML escape")
				}
				i++
				buf.WriteByte(s[i])
				continue
			}
			if c == q {
				if triple {
					if i+2 < len(s) && s[i+1] == q && s[i+2] == q {
						buf.WriteString(s[i+1 : i+3])
						i += 2
						q = 0
						triple = false
					}
				} else {
					q = 0
				}
			}
			continue
		}
		switch c {
		case '#':
			comment = true
		case '\'', '"':
			q = c
			buf.WriteByte(c)
			if i+2 < len(s) && s[i+1] == c && s[i+2] == c {
				buf.WriteString(s[i+1 : i+3])
				i += 2
				triple = true
			}
		case '[', '{':
			depth++
			buf.WriteByte(c)
		case ']', '}':
			depth--
			if depth < 0 {
				return nil, errors.New("unbalanced TOML delimiters")
			}
			buf.WriteByte(c)
		case '\n':
			if depth == 0 {
				if x := strings.TrimSpace(buf.String()); x != "" {
					out = append(out, x)
				}
				buf.Reset()
			} else {
				buf.WriteByte(c)
			}
		default:
			buf.WriteByte(c)
		}
	}
	if q != 0 || depth != 0 {
		return nil, errors.New("unterminated TOML value")
	}
	if x := strings.TrimSpace(buf.String()); x != "" {
		out = append(out, x)
	}
	return out, nil
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func keyParts(s string) ([]string, error) {
	var parts []string
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, errors.New("empty TOML key")
		}
		var p string
		if s[0] == '"' || s[0] == '\'' {
			q := s[0]
			end := 1
			for end < len(s) {
				if q == '"' && s[end] == '\\' {
					end += 2
					continue
				}
				if s[end] == q {
					break
				}
				end++
			}
			if end >= len(s) {
				return nil, errors.New("unterminated key")
			}
			var e error
			p, e = tomlString(s[:end+1])
			if e != nil {
				return nil, e
			}
			s = s[end+1:]
		} else {
			i := strings.IndexByte(s, '.')
			if i < 0 {
				i = len(s)
			}
			p = strings.TrimSpace(s[:i])
			if !bareKey.MatchString(p) {
				return nil, errors.New("invalid bare key")
			}
			s = s[i:]
		}
		if strings.Contains(p, "\x00") {
			return nil, errors.New("invalid key")
		}
		parts = append(parts, p)
		s = strings.TrimSpace(s)
		if s == "" {
			return parts, nil
		}
		if s[0] != '.' {
			return nil, errors.New("invalid dotted key")
		}
		s = s[1:]
	}
}
func tomlString(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return "", errors.New("expected TOML string")
	}
	if s[0] == '\'' && s[len(s)-1] == '\'' && !strings.Contains(s[1:len(s)-1], "'") {
		return s[1 : len(s)-1], nil
	}
	if s[0] == '"' && s[len(s)-1] == '"' && !strings.HasPrefix(s, `"""`) {
		v, e := strconv.Unquote(s)
		if e == nil && !strings.ContainsAny(v, "\r\n\x00") {
			return v, nil
		}
	}
	return "", errors.New("gateway field must be a single-line TOML string")
}
func assignAt(s string) int {
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if q != 0 {
			if q == '"' && c == '\\' {
				i++
				continue
			}
			if c == q {
				q = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			q = c
		} else if c == '=' {
			return i
		}
	}
	return -1
}
func relevant(p []string) bool {
	n := len(p)
	if n == 1 {
		return p[0] == "model_provider" || p[0] == "openai_base_url" || p[0] == "profile" || p[0] == "model_providers" || p[0] == "profiles"
	}
	if n == 2 && (p[0] == "model_providers" || p[0] == "profiles") {
		return true
	}
	return n == 3 && ((p[0] == "model_providers" && (p[2] == "base_url" || p[2] == "env_key")) || (p[0] == "profiles" && (p[2] == "model_provider" || p[2] == "openai_base_url")))
}

// Split only top-level comma separators; strings and nested containers are
// opaque. This extends the scoped gateway reader, not a general TOML parser.
func inlineFields(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 2 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		return nil, errors.New("expected inline gateway table")
	}
	raw = raw[1 : len(raw)-1]
	var q byte
	triple := false
	var stack []byte
	start := 0
	out := []string{}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if q != 0 {
			if q == '"' && c == '\\' {
				i++
				continue
			}
			if c == q {
				if triple {
					if i+2 < len(raw) && raw[i+1] == q && raw[i+2] == q {
						i += 2
						q = 0
						triple = false
					}
				} else {
					q = 0
				}
			}
			continue
		}
		switch c {
		case '\'', '"':
			q = c
			if i+2 < len(raw) && raw[i+1] == c && raw[i+2] == c {
				i += 2
				triple = true
			}
		case '{', '[':
			stack = append(stack, c)
		case '}', ']':
			if len(stack) == 0 || (c == '}' && stack[len(stack)-1] != '{') || (c == ']' && stack[len(stack)-1] != '[') {
				return nil, errors.New("invalid inline table delimiters")
			}
			stack = stack[:len(stack)-1]
		case ',':
			if len(stack) == 0 {
				x := strings.TrimSpace(raw[start:i])
				if x == "" {
					return nil, errors.New("empty inline field")
				}
				out = append(out, x)
				start = i + 1
			}
		}
	}
	if q != 0 || len(stack) != 0 {
		return nil, errors.New("unterminated inline table value")
	}
	x := strings.TrimSpace(raw[start:])
	if x != "" {
		out = append(out, x)
	} else if len(out) > 0 {
		return nil, errors.New("trailing comma in inline gateway table")
	}
	return out, nil
}
func collectGateway(m map[string]string, p []string, raw string) error {
	if !relevant(p) {
		return nil
	}
	if len(p) <= 2 && (p[0] == "model_providers" || p[0] == "profiles") {
		fields, e := inlineFields(raw)
		if e != nil {
			return errors.New("unsupported relevant TOML table; use ordinary or inline gateway tables")
		}
		for _, field := range fields {
			i := assignAt(field)
			if i < 0 {
				return errors.New("invalid inline table assignment")
			}
			k, e := keyParts(field[:i])
			if e != nil {
				return e
			}
			path := append(append([]string{}, p...), k...)
			if e = collectGateway(m, path, field[i+1:]); e != nil {
				return e
			}
		}
		return nil
	}
	k := strings.Join(p, "\x00")
	if _, ok := m[k]; ok {
		return errors.New("duplicate relevant TOML key")
	}
	v, e := tomlString(raw)
	if e != nil {
		return errors.New("unsupported or invalid Codex gateway field; use explicit provider or local configuration")
	}
	m[k] = v
	return nil
}
func parseCodex(s string) (map[string]string, error) {
	rows, e := statements(s)
	if e != nil {
		return nil, e
	}
	m := map[string]string{}
	var table []string
	arrayTable := false
	for _, r := range rows {
		if strings.HasPrefix(r, "[") {
			arrayTable = strings.HasPrefix(r, "[[")
			if arrayTable {
				if !strings.HasSuffix(r, "]]") {
					return nil, errors.New("invalid TOML table")
				}
				r = r[2 : len(r)-2]
			} else {
				if !strings.HasSuffix(r, "]") {
					return nil, errors.New("invalid TOML table")
				}
				r = r[1 : len(r)-1]
			}
			table, e = keyParts(r)
			if e != nil {
				return nil, e
			}
			if arrayTable && len(table) > 0 && (table[0] == "model_providers" || table[0] == "profiles") {
				return nil, errors.New("gateway array tables unsupported")
			}
			continue
		}
		i := assignAt(r)
		if i < 0 {
			return nil, errors.New("invalid TOML assignment")
		}
		p, e := keyParts(r[:i])
		if e != nil {
			return nil, e
		}
		p = append(append([]string{}, table...), p...)
		if arrayTable || !relevant(p) {
			continue
		}
		if e = collectGateway(m, p, r[i+1:]); e != nil {
			return nil, e
		}
	}
	return m, nil
}
func canonicalURL(raw string, allowHTTP bool) (string, error) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return "", errors.New("gateway URL must be absolute, without credentials, query or fragment")
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" && !(allowHTTP && u.Scheme == "http" && (host == "localhost" || net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback())) {
		return "", errors.New("gateway requires HTTPS (HTTP loopback is opt-in)")
	}
	if strings.Contains(u.EscapedPath(), "%") || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "\\") || strings.Contains(u.Path, "//") {
		return "", errors.New("ambiguous gateway path")
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/v1") && !strings.HasSuffix(u.Path, "/v1beta") {
		return "", errors.New("gateway base_url must end in /v1 or /v1beta")
	}
	return u.String(), nil
}
func codexEndpoint(b Binding, allowHTTP bool, needKey bool) (Endpoint, error) {
	var ep Endpoint
	raw, e := readLimited(b.ConfigPath, maxConfig)
	if e != nil {
		return ep, errors.New("cannot read Codex config.toml; select its actual path or configure a complete local gateway")
	}
	m, e := parseCodex(string(raw))
	if e != nil {
		return ep, e
	}
	chat := m["model_provider"]
	base := m["openai_base_url"]
	if p := m["profile"]; p != "" {
		if x := m["profiles\x00"+p+"\x00model_provider"]; x != "" {
			chat = x
		}
		if x := m["profiles\x00"+p+"\x00openai_base_url"]; x != "" {
			base = x
		}
	}
	if chat == "" {
		chat = "openai"
	}
	ep.ChatProvider = chat
	providers := map[string]string{}
	for k, v := range m {
		p := strings.Split(k, "\x00")
		if len(p) == 3 && p[0] == "model_providers" && p[2] == "base_url" && v != "" {
			providers[p[1]] = v
		}
	}
	chosen := b.Provider
	switch {
	case chosen != "":
		base = providers[chosen]
		if base == "" {
			return ep, errors.New("selected image provider has no explicit base_url")
		}
		ep.Source = "model_providers." + chosen
	case providers[chat] != "":
		chosen = chat
		base = providers[chat]
		ep.Source = "model_providers." + chat
	case base != "":
		chosen = chat
		ep.Source = "openai_base_url"
	case len(providers) == 1:
		for k, v := range providers {
			chosen = k
			base = v
		}
		ep.Source = "sole configured provider: " + chosen
	default:
		var names []string
		for k := range providers {
			names = append(names, k)
		}
		sort.Strings(names)
		return ep, fmt.Errorf("no unambiguous explicit gateway; choose image provider (%s); no official fallback", strings.Join(names, ", "))
	}
	ep.ImageProvider = chosen
	ep.URL, e = canonicalURL(base, allowHTTP)
	if e != nil {
		return ep, e
	}
	if !needKey {
		return ep, nil
	}
	env := m["model_providers\x00"+chosen+"\x00env_key"]
	if env != "" {
		ep.Key = strings.TrimSpace(os.Getenv(env))
		ep.KeySource = "Codex provider env_key"
		if ep.Key == "" {
			return ep, errors.New("Codex provider env_key is unset")
		}
		return ep, nil
	}
	auth, e := readLimited(b.AuthPath, maxConfig)
	if e != nil {
		return ep, errors.New("cannot read Codex auth.json; choose its actual path")
	}
	var a struct {
		Mode string `json:"auth_mode"`
		Key  string `json:"OPENAI_API_KEY"`
	}
	if e = json.Unmarshal(bytes.TrimPrefix(auth, []byte{0xef, 0xbb, 0xbf}), &a); e != nil {
		return ep, errors.New("invalid Codex auth.json")
	}
	if a.Mode != "" && a.Mode != "apikey" && a.Mode != "api_key" {
		return ep, errors.New("Codex authentication is not API-key mode; session tokens are never reused")
	}
	ep.Key = strings.TrimSpace(a.Key)
	ep.KeySource = "Codex auth.json"
	if ep.Key == "" {
		return ep, errors.New("Codex OPENAI_API_KEY missing")
	}
	return ep, nil
}
func mergeGateway(a, b Gateway) Gateway { // Override key source as a pair, never inherit a stale key field.
	if b.BaseURL != "" {
		changed := b.BaseURL != a.BaseURL
		a.BaseURL = b.BaseURL
		if changed && b.APIKey == "" && b.APIKeyEnv == "" {
			a.APIKey = ""
			a.APIKeyEnv = ""
			a.ReuseCodexKey = b.ReuseCodexKey
		}
	}
	if b.APIKey != "" || b.APIKeyEnv != "" {
		a.APIKey = b.APIKey
		a.APIKeyEnv = b.APIKeyEnv
	}
	if b.Protocol != "" {
		a.Protocol = b.Protocol
	}
	if b.AuthHeader != "" {
		a.AuthHeader = b.AuthHeader
	}
	if b.ResponsesModel != "" {
		a.ResponsesModel = b.ResponsesModel
	}
	if b.APIRevision != "" {
		a.APIRevision = b.APIRevision
	}
	a.ReuseCodexKey = a.ReuseCodexKey || b.ReuseCodexKey
	a.Disabled = a.Disabled || b.Disabled
	return a
}
func resolveEndpoint(b Binding, c LocalConfig, family string, requireApproved bool) (Endpoint, error) {
	g := mergeGateway(c.Gateway, c.Providers[family])
	ep := Endpoint{Family: family, Header: "bearer"}
	if g.Disabled {
		return ep, errors.New("model family disabled in config.local.json")
	}
	if g.APIKey != "" && g.APIKeyEnv != "" {
		return ep, errors.New("choose api_key or api_key_env, not both")
	}
	var ce Endpoint
	var e error
	needCodex := g.BaseURL == "" || (g.APIKey == "" && g.APIKeyEnv == "")
	if os.Getenv("LCHUANG_INSTALL_DIAGNOSTICS") == "1" {
		fmt.Fprintf(os.Stderr, "DIAG resolve family=%s common_url=%t common_key=%t common_env=%t family_override=%t effective_url=%t effective_key=%t effective_env=%t need_codex=%t\n",
			family, c.Gateway.BaseURL != "", c.Gateway.APIKey != "", c.Gateway.APIKeyEnv != "", c.Providers[family] != (Gateway{}), g.BaseURL != "", g.APIKey != "", g.APIKeyEnv != "", needCodex)
	}

	if needCodex {
		ce, e = codexEndpoint(b, c.Security.AllowHTTPLoopback, g.APIKey == "" && g.APIKeyEnv == "")
		if e != nil {
			return ep, e
		}
		ep = ce
		ep.Family = family
		ep.Header = "bearer"
	}
	if g.BaseURL != "" {
		ep.URL, e = canonicalURL(g.BaseURL, c.Security.AllowHTTPLoopback)
		if e != nil {
			return ep, e
		}
		ep.Source = "Skill config.local.json"
		if needCodex && g.APIKey == "" && g.APIKeyEnv == "" && ep.URL != ce.URL && !g.ReuseCodexKey {
			return ep, errors.New("custom gateway must have its own key, or explicitly set reuse_codex_key=true")
		}
	}
	if g.APIKeyEnv != "" {
		ep.Key = strings.TrimSpace(os.Getenv(g.APIKeyEnv))
		ep.KeySource = "Skill environment variable"
	} else if g.APIKey != "" {
		ep.Key = strings.TrimSpace(g.APIKey)
		ep.KeySource = "Skill config.local.json"
	}
	if ep.Key == "" || strings.ContainsAny(ep.Key, "\r\n\x00") {
		return ep, errors.New("API key is missing or invalid")
	}
	if g.AuthHeader != "" {
		ep.Header = g.AuthHeader
	}
	if ep.Header != "bearer" && ep.Header != "x-goog-api-key" {
		return ep, errors.New("unsupported auth_header")
	}
	ep.Protocol = g.Protocol
	ep.ResponsesModel = g.ResponsesModel
	ep.Revision = g.APIRevision
	ep.Approved = b.Approved[family] == ep.URL
	if requireApproved && !ep.Approved {
		return ep, errors.New("gateway changed or not approved; run bind manually to approve it before sending credentials")
	}
	return ep, nil
}
