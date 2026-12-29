package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type repeatFlag []string

func (r *repeatFlag) String() string     { return strings.Join(*r, ",") }
func (r *repeatFlag) Set(v string) error { *r = append(*r, v); return nil }
func printJSON(v any)                    { enc := json.NewEncoder(os.Stdout); enc.SetIndent("", "  "); _ = enc.Encode(v) }
func skillRoot() string {
	e, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(filepath.Dir(e))
}
func confirm(word string) bool {
	fmt.Fprint(os.Stderr, "Type "+word+" to confirm: ")
	v, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimSpace(v) == word
}
func usage() {
	fmt.Fprintln(os.Stderr, "lchuang-image-api "+version+`
Commands: doctor, bind, plan, run, batch, batch-plan, audit, capabilities, prepare-image, review, resume, recover, status, migrate, retry, unlock, models, version
Every command accepts --skill-dir PATH (otherwise parent of bin directory).
Install/bind is a human-only action. plan/doctor never send network requests.
run --prompt TEXT [--model ID] [--ratio 16:9] [--resolution 2K] [--size 1920x1080]
    [--image FILE repeated] [--mask FILE] [--n COUNT] [--out-dir DIR]
    [--workflow product-detail] [--format png|jpeg|webp] [--resize pad|crop|stretch|native]
    [--allow-upscale] [--protocol openai|gemini|gemini-v1|gemini-interactions|openai-responses]
batch --plan FILE [--out-dir DIR]
New run/batch: up to 2 retries per image (3 attempts total); --no-retry disables them.
resume --job DIR [--continue-pending]; recover --job DIR (no paid POST)
migrate --job DIR (explicit human approval of legacy pending plans; no paid POST)
review --job DIR --task TASK-ID --review-file FILE (manual visual QA; no network)
retry --job DIR --task TASK-ID (explicit human approval, creates NEW job)
Use --help after a command for all flags.`)
}
func addSpec(f *flag.FlagSet, s *Spec, imgs *repeatFlag, promptFile *string, n *int, out *string) {
	f.StringVar(&s.Name, "name", "", "output task slug")
	f.StringVar(&s.Model, "model", "", "exact image model ID")
	f.StringVar(&s.Family, "family", "", "openai or gemini for custom aliases")
	f.StringVar(&s.Protocol, "protocol", "", "explicit compatible protocol")
	f.StringVar(&s.Prompt, "prompt", "", "image prompt")
	f.StringVar(promptFile, "prompt-file", "", "UTF-8 prompt file")
	f.Var(imgs, "image", "reference image (repeatable)")
	f.StringVar(&s.Mask, "mask", "", "PNG edit mask")
	f.StringVar(&s.Ratio, "ratio", "", "aspect ratio")
	f.StringVar(&s.Resolution, "resolution", "", "native resolution tier 1K/2K/4K/8K")
	f.StringVar(&s.Size, "size", "", "exact final pixels or auto")
	f.StringVar(&s.Quality, "quality", "", "model quality (verified capabilities)")
	f.StringVar(&s.Background, "background", "", "transparent/opaque/auto")
	f.StringVar(&s.Format, "format", "", "png, jpeg or static lossless webp (local verified encoding)")
	f.StringVar(&s.Resize, "resize", "", "pad/crop/native/stretch")
	f.BoolVar(&s.AllowUpscale, "allow-upscale", false, "allow local upscale, reported separately")
	f.StringVar(&s.Workflow, "workflow", "", "professional visual workflow")
	f.StringVar(&s.Preserve, "preserve", "", "protected edit elements")
	f.StringVar(&s.Negative, "negative", "", "elements to avoid")
	f.BoolVar(&s.NoOptimize, "no-optimize", false, "do not change literal prompt")
	f.IntVar(n, "n", 1, "serial independent requests, 1..100")
	f.StringVar(out, "out-dir", "", "parent output directory")
}
func main() {
	if e := execute(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", e)
		os.Exit(1)
	}
}
func execute(args []string) error {
	if len(args) == 0 {
		usage()
		return nil
	}
	cmd := args[0]
	if cmd == "prepare-image" {
		return prepareImageCommand(args[1:])
	}
	if cmd == "review" {
		return reviewCommand(args[1:])
	}
	if has([]string{"audit", "batch-plan", "capabilities"}, cmd) {
		return professionalCommand(cmd, args[1:])
	}
	if cmd == "version" || cmd == "--version" {
		fmt.Println(version)
		return nil
	}
	if cmd == "help" || cmd == "--help" {
		usage()
		return nil
	}
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	root := f.String("skill-dir", skillRoot(), "actual installed skill directory")
	var spec Spec
	var imgs repeatFlag
	var promptFile, out, planFile, job, task, configPath, authPath, provider, family, localConfigPath string
	var n int
	var yes, unapproved, cont, recoverUpscale, unlockRoot, noRetry bool
	switch cmd {
	case "bind":
		f.StringVar(&configPath, "config", "", "Codex config.toml path or directory")
		f.StringVar(&authPath, "auth", "", "Codex auth.json path")
		f.StringVar(&provider, "image-provider", "", "explicit configured provider; empty follows active configuration")
		f.StringVar(&localConfigPath, "local-config", "", "installer-only: validate and import an explicit local JSON file after gateway approval")
		f.BoolVar(&yes, "yes", false, "explicit human approval of displayed gateway(s), for scripted installation only")
	case "doctor":
		f.BoolVar(&unapproved, "unapproved", false, "show candidate gateways without approving")
	case "plan", "run":
		addSpec(f, &spec, &imgs, &promptFile, &n, &out)
		f.BoolVar(&noRetry, "no-retry", false, "only one generation attempt per image")
	case "batch":
		f.StringVar(&planFile, "plan", "", "batch JSON path")
		f.StringVar(&out, "out-dir", "", "parent output directory")
		f.BoolVar(&noRetry, "no-retry", false, "only one generation attempt per image")
	case "resume", "recover", "status", "unlock", "migrate":
		f.StringVar(&job, "job", "", "job directory")
		if cmd == "unlock" {
			f.BoolVar(&unlockRoot, "output-root", false, "remove a stale output-root creation lock")
		}
		if cmd == "recover" {
			f.BoolVar(&recoverUpscale, "allow-upscale", false, "allow local upscale of saved original, never sends paid request")
		}
		if cmd == "resume" {
			f.BoolVar(&cont, "continue-pending", false, "continue unsent tasks after previous uncertain/failed item; never resends it")
		}
	case "retry":
		f.StringVar(&job, "job", "", "job directory")
		f.StringVar(&task, "task", "", "task ID")
		f.StringVar(&out, "out-dir", "", "new job parent directory")
	case "models":
		f.StringVar(&family, "family", "openai", "gateway family for read-only model discovery")
	default:
		usage()
		return errors.New("unknown command")
	}
	if e := f.Parse(args[1:]); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return nil
		}
		return e
	}
	if f.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	*root, _ = filepath.Abs(*root)
	if has([]string{"status", "recover", "unlock"}, cmd) {
		if job == "" {
			return errors.New("--job required")
		}
		job, _ = filepath.Abs(job)
		if cmd == "unlock" {
			if !confirm("UNLOCK") {
				return errors.New("not confirmed; ensure previous process is stopped first")
			}
			if unlockRoot {
				return unlockOutputRoot(job)
			}
			return os.RemoveAll(filepath.Join(job, ".job-lock"))
		}
		m, e := loadJob(job)
		if e != nil {
			return e
		}
		if cmd == "status" {
			unlock, e := lockJob(job)
			if e != nil {
				return e
			}
			defer unlock()
			m, e = loadJob(job)
			if e != nil {
				return e
			}
			rep, e := reportJob(job, m)
			if e == nil {
				printJSON(rep)
			}
			return e
		}
		c, e := loadLocal(*root)
		if e != nil {
			return e
		}
		rep, e := runJob(*root, job, Binding{}, c, nil, true, false, recoverUpscale)
		printJSON(rep)
		return e
	}
	b, e := loadBinding(*root)
	if e != nil {
		return e
	}
	var c LocalConfig
	var importBytes []byte
	importRequested := false
	if cmd == "bind" {
		f.Visit(func(fl *flag.Flag) {
			if fl.Name == "local-config" {
				importRequested = true
			}
		})
	}
	if importRequested {
		if strings.TrimSpace(localConfigPath) == "" {
			return errors.New("explicit local configuration path is empty")
		}
		importBytes, e = readLimited(localConfigPath, maxConfig)
		if e != nil {
			return errors.New("cannot read explicitly selected local configuration; no fallback attempted")
		}
		c, e = parseLocal(importBytes)
		if e != nil {
			return e
		}
		fmt.Fprintln(os.Stderr, "CONFIG_IMPORT: validated explicit local JSON (credentials hidden; no network)")
	} else {
		c, e = loadLocal(*root)
		if e != nil {
			return e
		}
	}
	if cmd == "bind" {
		if configPath != "" {
			if st, e := os.Stat(configPath); e == nil && st.IsDir() {
				configPath = filepath.Join(configPath, "config.toml")
			}
			b.ConfigPath, _ = filepath.Abs(configPath)
			b.AuthPath = filepath.Join(filepath.Dir(b.ConfigPath), "auth.json")
		}
		if authPath != "" {
			b.AuthPath, _ = filepath.Abs(authPath)
		}
		// A plain rebind keeps the existing explicit provider; switching config
		// paths or an explicitly supplied provider is a deliberate new selection.
		providerSet := false
		f.Visit(func(fl *flag.Flag) {
			if fl.Name == "image-provider" {
				providerSet = true
			}
		})
		if configPath != "" || providerSet {
			b.Provider = provider
		}
		b.Approved = map[string]string{}
		eps, e := endpoints(b, c, false)
		if e != nil {
			return e
		}
		printJSON(eps)
		fmt.Fprintln(os.Stderr, "No network requests. Approve these EXACT gateway URLs and credential sources only if you trust them.")
		if !yes && !confirm("YES") {
			return errors.New("gateway approval cancelled")
		}
		for _, ep := range eps {
			b.Approved[ep.Family] = ep.URL
		}
		// Installers call bind in an isolated staging directory. Import the exact
		// approved bytes, not a reserialization, and only after approval.
		if importRequested {
			if e = writeAtomic(filepath.Join(*root, "config.local.json"), importBytes); e != nil {
				return errors.New("cannot persist approved local configuration in skill directory")
			}
		}
		if e = writeJSON(filepath.Join(*root, "config-paths.json"), b); e != nil {
			return e
		}
		fmt.Println("BIND: PASS")
		return nil
	}
	if cmd == "doctor" {
		eps, e := endpoints(b, c, !unapproved)
		if e != nil {
			return e
		}
		if _, e = loadRegistry(*root); e != nil {
			return e
		}
		printJSON(map[string]any{"version": version, "gateways": eps, "config_path": b.ConfigPath, "network_request": false, "status": "PASS"})
		return nil
	}
	if cmd == "models" {
		if family != "openai" && family != "gemini" {
			return errors.New("invalid model family")
		}
		ep, e := resolveEndpoint(b, c, family, true)
		if e != nil {
			return e
		}
		return listModels(ep)
	}
	r, e := loadRegistry(*root)
	if e != nil {
		return e
	}
	if cmd == "migrate" {
		if job == "" {
			return errors.New("--job required")
		}
		job, _ = filepath.Abs(job)
		fmt.Fprintln(os.Stderr, "Review the existing manifest. Legacy pending tasks lack a full request fingerprint; adopting their current plans authorizes later resume only. No network now.")
		if !confirm("MIGRATE") {
			return errors.New("migration cancelled")
		}
		if e := migrateLegacy(*root, job, b, c, r); e != nil {
			return e
		}
		fmt.Println("MIGRATE: PASS (no network)")
		return nil
	}
	if cmd == "resume" {
		if job == "" {
			return errors.New("--job required")
		}
		job, _ = filepath.Abs(job)
		rep, e := runJobPolicy(*root, job, b, c, r, false, cont, true)
		printJSON(rep)
		return e
	}
	var specs []Spec
	switch cmd {
	case "retry":
		if job == "" || task == "" {
			return errors.New("--job and --task required")
		}
		job, _ = filepath.Abs(job)
		m, e := loadJob(job)
		if e != nil {
			return e
		}
		unlock, e := lockJob(job)
		if e != nil {
			return e
		}
		defer unlock()
		for _, t := range m.Tasks {
			if t.ID == task {
				s, e := taskSpec(job, t)
				if e != nil {
					return e
				}
				specs = []Spec{s}
				break
			}
		}
		if len(specs) == 0 {
			return errors.New("task ID not found")
		}
		fmt.Fprintln(os.Stderr, "This creates a new paid request. The original may already have been billed.")
		if !confirm("RETRY") {
			return errors.New("retry cancelled")
		}
	case "batch":
		if planFile == "" {
			return errors.New("--plan required")
		}
		specs, e = readBatch(planFile)
		if e != nil {
			return e
		}
	case "run", "plan":
		if promptFile != "" {
			if spec.Prompt != "" {
				return errors.New("choose --prompt or --prompt-file")
			}
			raw, e := readLimited(promptFile, 64000)
			if e != nil {
				return e
			}
			spec.Prompt = strings.TrimPrefix(string(raw), "\ufeff")
		}
		spec.Images = imgs
		if n < 1 || n > maxTasks {
			return errors.New("--n must be 1..100")
		}
		if cmd == "plan" {
			p, e := makePlan(*root, b, c, r, spec, true)
			if e != nil {
				return e
			}
			maxRequests := n * maxGenerationAttempts
			if noRetry { maxRequests = n }
			printJSON(map[string]any{"plan": p, "planned_requests": n, "max_requests": maxRequests, "network_request": false})
			return nil
		}
		for i := 0; i < n; i++ {
			s := spec
			if s.Name == "" {
				s.Name = fmt.Sprintf("image-%02d", i+1)
			} else if n > 1 {
				s.Name = fmt.Sprintf("%s-%02d", s.Name, i+1)
			}
			specs = append(specs, s)
		}
	}
	limit := maxGenerationAttempts
	if noRetry || cmd == "retry" {
		limit = 1
	}
	dir, _, e := createJob(*root, out, b, c, r, specs, limit)
	if e != nil {
		return e
	}
	fmt.Fprintln(os.Stderr, "JOB_DIR:", dir)
	rep, e := runJobPolicy(*root, dir, b, c, r, false, false, !noRetry && (cmd == "run" || cmd == "batch"))
	printJSON(rep)
	return e
}
func endpoints(b Binding, c LocalConfig, approved bool) ([]Endpoint, error) {
	var a []Endpoint
	for _, f := range []string{"openai", "gemini"} {
		if mergeGateway(c.Gateway, c.Providers[f]).Disabled {
			continue
		}
		ep, e := resolveEndpoint(b, c, f, approved)
		if e != nil {
			return nil, fmt.Errorf("%s: %w", f, e)
		}
		a = append(a, ep)
	}
	if len(a) == 0 {
		return nil, errors.New("both model families disabled")
	}
	return a, nil
}
func listModels(ep Endpoint) error {
	ids, complete, e := discoverModels(ep)
	if e != nil {
		return e
	}
	printJSON(map[string]any{"models": ids, "complete": complete, "note": "Availability only; does not prove image or parameter support. No image request sent."})
	return nil
}
func discoverModels(ep Endpoint) ([]string, bool, error) {
	base := strings.TrimSuffix(strings.TrimSuffix(ep.URL, "/v1beta"), "/v1")
	path := "/v1/models"
	if ep.Family == "gemini" && ep.Protocol != "openai" && ep.Protocol != "openai-responses" && ep.Protocol != "gemini-v1" {
		path = "/v1beta/models"
	}
	cl := apiClient(30)
	defer cl.CloseIdleConnections()
	ids := []string{}
	seen := map[string]bool{}
	tokens := map[string]bool{}
	token := ""
	for page := 0; page < 20; page++ {
		u := base + path
		if token != "" {
			u += "?pageToken=" + url.QueryEscape(token)
		}
		req, e := http.NewRequest("GET", u, nil)
		if e != nil {
			return nil, false, errors.New("model list request invalid")
		}
		if ep.Header == "x-goog-api-key" {
			req.Header.Set("x-goog-api-key", ep.Key)
		} else {
			req.Header.Set("Authorization", "Bearer "+ep.Key)
		}
		res, e := cl.Do(req)
		if e != nil {
			return nil, false, errors.New("model discovery unavailable")
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return nil, false, errors.New(httpHint(res.StatusCode))
		}
		raw, e := io.ReadAll(io.LimitReader(res.Body, maxConfig+1))
		res.Body.Close()
		if e != nil || len(raw) > maxConfig {
			return nil, false, errors.New("model list exceeds cap")
		}
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			return nil, false, errors.New("invalid model list")
		}
		add := func(id string) {
			if modelPattern.MatchString(id) && !strings.Contains(id, ep.Key) && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		for _, v := range array(m["data"]) {
			add(str(object(v)["id"]))
		}
		for _, v := range array(m["models"]) {
			add(strings.TrimPrefix(str(object(v)["name"]), "models/"))
		}
		token = str(m["nextPageToken"])
		if token == "" {
			return ids, m["has_more"] != true, nil
		}
		if len(token) > 2048 || tokens[token] || strings.Contains(token, ep.Key) {
			return ids, false, nil
		}
		tokens[token] = true
	}
	return ids, false, nil
}
