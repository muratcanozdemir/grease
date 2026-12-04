// Command grease turns a company domain, a role/JD, and a resume into
// ready-to-send .eml files — one per contact you choose.
//
// The flow is the pipeline made concrete:
//
//	JD (text or URL) --[ingest]--> text
//	text             --[LLM: extract, grammar-constrained]--> typed struct
//	domain           --[enrich: Hunter or mock]--> contacts
//	contacts+struct  --[filter: deterministic]--> matched / other
//	you              --[select]--> chosen contacts
//	each chosen      --[LLM: draft, unconstrained]--> body
//	body+resume      --[emit: deterministic MIME]--> .eml on disk
//
// You open the .eml files in your own mail client, review, and send. grease
// sends nothing.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/muratcanozdemir/grease/internal/buildinfo"
	"github.com/muratcanozdemir/grease/internal/draft"
	"github.com/muratcanozdemir/grease/internal/emit"
	"github.com/muratcanozdemir/grease/internal/enrich"
	"github.com/muratcanozdemir/grease/internal/extract"
	"github.com/muratcanozdemir/grease/internal/filter"
	"github.com/muratcanozdemir/grease/internal/jd"
	"github.com/muratcanozdemir/grease/internal/llm"
	"github.com/muratcanozdemir/grease/internal/types"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

type config struct {
	domain     string
	jdInput    string
	resumePath string
	resumeText string // optional plain-text resume used only for grounding
	senderName string
	senderAddr string
	outDir     string
	llmURL     string
	useMock    bool
	contacts   string // CSV file used instead of a lookup
	limit      int
	deptSearch bool
	cacheTTL   time.Duration
}

// perStepTimeout bounds each network/model phase of the pipeline. It is
// applied per phase, not once for the whole run, specifically so it never
// covers the interactive contact-selection step: that step waits on a human,
// and a human deciding who to email is not something a fixed deadline should
// be able to starve the rest of the run over.
const perStepTimeout = 10 * time.Minute

func run() error {
	cfg, err := parseFlags(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		if errors.Is(err, errVersionRequested) {
			fmt.Println(buildinfo.String())
			return nil
		}
		return err
	}

	// The attachment is -resume as-is. The draft is grounded on text, taken
	// from -resume-text if given. Checked before any model or Hunter call.
	resumeBytes, err := os.ReadFile(cfg.resumePath)
	if err != nil {
		return fmt.Errorf("reading resume %s: %w", cfg.resumePath, err)
	}
	resumeText, err := loadResumeText(cfg, resumeBytes)
	if err != nil {
		return err
	}

	// Phase A: ingest, extract, enrich — all network/model calls, bounded by
	// their own timeout that does not include any waiting on the user.
	lookupCtx, cancelLookup := context.WithTimeout(context.Background(), perStepTimeout)
	defer cancelLookup()

	// Preflight: a missing key or a stopped model server should fail now, not
	// after the work that depends on it.
	provider, err := buildProvider(cfg)
	if err != nil {
		return err
	}
	llama := llm.NewLlamaCpp(cfg.llmURL)
	if err := llama.Ping(lookupCtx); err != nil {
		return err
	}

	// 1. Ingest JD.
	jdText, err := jd.Source(lookupCtx, cfg.jdInput, nil)
	if err != nil {
		return err
	}

	// 2. LLM provider (shared by extraction and drafting), behind the interface.
	var model llm.Completer = llama

	// 3. Extract (grammar-constrained).
	fmt.Fprintln(os.Stderr, "· extracting role details from the job description…")
	ext, err := extract.New(model).Extract(lookupCtx, jdText)
	if err != nil {
		return err
	}
	printExtraction(ext)
	if hunter, ok := provider.(*enrich.HunterProvider); ok && cfg.deptSearch {
		hunter.Department = ext.Department
	}
	provider = withCache(cfg, provider)

	// 4. Enrich, behind the interface.
	source := cfg.domain
	if cfg.contacts != "" {
		source = cfg.contacts
	}
	fmt.Fprintf(os.Stderr, "· looking up contacts in %s…\n", source)
	res, err := provider.FindByDomain(lookupCtx, cfg.domain)
	if err != nil {
		return err
	}
	if len(res.Contacts) == 0 {
		return fmt.Errorf("no contacts found in %s", source)
	}

	// 5. Filter (deterministic partition).
	part := filter.ByDepartment(res.Contacts, ext.Department)

	// 6. Select (interactive, unbounded — waits on the user, not the clock).
	ordered := append(append([]types.Contact{}, part.Matched...), part.Other...)
	chosen, err := selectContacts(os.Stdin, ordered, len(part.Matched), ext.Department)
	if err != nil {
		return err
	}
	if len(chosen) == 0 {
		fmt.Fprintln(os.Stderr, "nothing selected; exiting.")
		return nil
	}

	// Phase B: draft + emit, per chosen contact. Each gets its own timeout, and
	// one failure does not stop the rest.
	if err := os.MkdirAll(cfg.outDir, 0o700); err != nil {
		return fmt.Errorf("creating output dir: %w", err)
	}
	drafter := draft.New(model)
	resumeFilename := filepath.Base(cfg.resumePath)

	writeDraft := func(c types.Contact) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), perStepTimeout)
		defer cancel()

		in := draft.Input{
			Extraction: ext,
			Org:        res.Organization,
			Contact:    c,
			ResumeText: resumeText,
			SenderName: cfg.senderName,
		}
		body, err := drafter.Draft(ctx, in)
		if err != nil {
			return "", fmt.Errorf("drafting: %w", err)
		}
		eml, err := emit.Build(emit.Email{
			FromName:       cfg.senderName,
			FromAddress:    cfg.senderAddr,
			ToName:         c.FullName(),
			ToAddress:      c.Email,
			Subject:        draft.SuggestSubject(in),
			Body:           body,
			Date:           time.Now(),
			ResumeFilename: resumeFilename,
			ResumeBytes:    resumeBytes,
		})
		if err != nil {
			return "", fmt.Errorf("building eml: %w", err)
		}
		return writeNewEml(cfg.outDir, emlBaseName(c), eml)
	}

	failed := 0
	for i, c := range chosen {
		fmt.Fprintf(os.Stderr, "· drafting email %d/%d to %s…\n", i+1, len(chosen), contactLabel(c))
		outPath, err := writeDraft(c)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "  failed for %s: %s\n", sanitizeForTerminal(c.Email), sanitizeForTerminal(err.Error()))
			continue
		}
		fmt.Printf("  wrote %s\n", outPath)
	}

	fmt.Fprintf(os.Stderr, "\nDone. %d .eml file(s) in %s — open them in your mail client to review and send.\n", len(chosen)-failed, cfg.outDir)
	if failed > 0 {
		return fmt.Errorf("%d of %d drafts failed", failed, len(chosen))
	}
	return nil
}

// errVersionRequested signals that -version was passed: parseFlags returns it
// instead of printing and exiting itself, so parseFlags stays a pure function
// callers (and tests) can exercise without a process exit.
var errVersionRequested = errors.New("version requested")

func parseFlags(args []string) (config, error) {
	var cfg config
	fs := flag.NewFlagSet("grease", flag.ContinueOnError)
	showVersion := fs.Bool("version", false, "print version and build information, then exit")
	fs.StringVar(&cfg.domain, "domain", "", "company domain to find contacts at, e.g. acme.com (required without -contacts)")
	fs.StringVar(&cfg.jdInput, "jd", "", "job description: raw text, or an http(s) URL to a posting (required)")
	fs.StringVar(&cfg.resumePath, "resume", "", "path to your resume file, attached to each email (required)")
	fs.StringVar(&cfg.resumeText, "resume-text", "", "plain-text version of your resume, used to draft; needed when -resume is a docx or a scanned PDF")
	fs.StringVar(&cfg.senderName, "name", "", "your name, used to sign emails (required)")
	fs.StringVar(&cfg.senderAddr, "from", "", "your email address, used in the From header (required)")
	fs.StringVar(&cfg.outDir, "out", "./grease-out", "directory to write .eml files into")
	fs.StringVar(&cfg.llmURL, "llm", "http://localhost:8080", "base URL of the llama.cpp server")
	fs.BoolVar(&cfg.useMock, "mock", false, "use the mock contact provider (no Hunter key, no network, no credits)")
	fs.IntVar(&cfg.limit, "limit", 10, "most contacts to fetch from Hunter (1-500; its Free plan allows 10)")
	fs.BoolVar(&cfg.deptSearch, "dept-search", false, "also ask Hunter for the role's department only; an extra query that may use credits")
	fs.DurationVar(&cfg.cacheTTL, "cache-ttl", 7*24*time.Hour, "how long to reuse a saved Hunter lookup; 0 disables saving and reuse")
	fs.StringVar(&cfg.contacts, "contacts", "", "CSV file of your own contacts, used instead of Hunter; -domain is then not needed")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}

	// -version short-circuits everything else: it must work without the
	// otherwise-required flags.
	if *showVersion {
		return cfg, errVersionRequested
	}

	if cfg.limit < 1 || cfg.limit > 500 {
		return cfg, fmt.Errorf("-limit must be between 1 and 500, got %d", cfg.limit)
	}

	var missing []string
	if cfg.contacts != "" && cfg.useMock {
		return cfg, errors.New("-contacts and -mock cannot be combined")
	}
	if cfg.domain == "" && cfg.contacts == "" {
		missing = append(missing, "-domain")
	}
	if cfg.jdInput == "" {
		missing = append(missing, "-jd")
	}
	if cfg.resumePath == "" {
		missing = append(missing, "-resume")
	}
	if cfg.senderName == "" {
		missing = append(missing, "-name")
	}
	if cfg.senderAddr == "" {
		missing = append(missing, "-from")
	}
	if len(missing) > 0 {
		return cfg, fmt.Errorf("missing required flags: %s\n\nrun with -h for usage", strings.Join(missing, ", "))
	}
	if err := emit.CheckAddress("-from", cfg.senderAddr); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func buildProvider(cfg config) (enrich.EmailProvider, error) {
	if cfg.contacts != "" {
		f, err := os.Open(cfg.contacts)
		if err != nil {
			return nil, fmt.Errorf("reading contacts: %w", err)
		}
		defer func() { _ = f.Close() }()
		res, err := enrich.ReadCSV(f)
		if err != nil {
			return nil, err
		}
		return enrich.StaticProvider{Result: res}, nil
	}
	if cfg.useMock {
		fmt.Fprintln(os.Stderr, "· using mock contact provider (no Hunter calls)")
		return &enrich.MockProvider{Result: enrich.SampleResult(cfg.domain)}, nil
	}
	hunter, err := enrich.NewHunterFromEnv()
	if err != nil {
		return nil, err // not a typed nil inside the interface
	}
	hunter.Limit = cfg.limit
	hunter.Warn = func(msg string) { fmt.Fprintln(os.Stderr, "  "+sanitizeForTerminal(msg)) }
	return hunter, nil
}

// withCache wraps Hunter lookups in the on-disk cache. Other providers cost
// nothing and are returned unchanged.
func withCache(cfg config, p enrich.EmailProvider) enrich.EmailProvider {
	hunter, ok := p.(*enrich.HunterProvider)
	if !ok || cfg.cacheTTL <= 0 {
		return p
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "  lookups will not be saved:", err)
		return p
	}
	return &enrich.CachingProvider{
		Next:    hunter,
		Dir:     filepath.Join(dir, "grease"),
		TTL:     cfg.cacheTTL,
		Variant: fmt.Sprintf("limit=%d department=%s", hunter.Limit, hunter.Department),
		Notify:  func(msg string) { fmt.Fprintln(os.Stderr, "  "+sanitizeForTerminal(msg)) },
	}
}

func printExtraction(ext types.Extraction) {
	fmt.Fprintf(os.Stderr, "  role:       %s\n", sanitizeForTerminal(ext.Role))
	if ext.Company != "" {
		fmt.Fprintf(os.Stderr, "  company:    %s\n", sanitizeForTerminal(ext.Company))
	}
	if len(ext.TechStack) > 0 {
		fmt.Fprintf(os.Stderr, "  tech stack: %s\n", sanitizeForTerminal(strings.Join(ext.TechStack, ", ")))
	}
	fmt.Fprintf(os.Stderr, "  department: %s\n", ext.Department)
}

// selectContacts renders the partitioned contacts and reads the user's choice
// from r. Matched contacts (department equals the extracted guess) are listed
// first, then a divider, then the rest — nothing hidden.
//
// r is a parameter (rather than reading os.Stdin directly) so this — the only
// interactive step in the pipeline — is exercisable in tests without a real
// terminal.
func selectContacts(r io.Reader, ordered []types.Contact, matchedCount int, dept types.Department) ([]types.Contact, error) {
	fmt.Println()
	fmt.Println("Contacts found:")
	for i, c := range ordered {
		if i == 0 && matchedCount > 0 {
			fmt.Printf("  — matching department (%s) —\n", dept)
		}
		if i == matchedCount {
			if matchedCount > 0 {
				fmt.Println("  — other departments —")
			} else {
				fmt.Println("  — (no department match; showing all) —")
			}
		}
		fmt.Printf("  [%d] %s\n", i+1, contactLine(c))
	}
	fmt.Println()

	// A bad answer re-prompts: exiting here would throw away a paid lookup.
	reader := bufio.NewReader(r)
	for {
		fmt.Print("Select contacts to email (comma-separated numbers, 'a' for all matched, or blank to cancel): ")
		line, readErr := reader.ReadString('\n')
		if readErr != nil && line == "" {
			return nil, fmt.Errorf("reading selection: %w", readErr)
		}
		chosen, err := parseSelection(strings.TrimSpace(line), ordered, matchedCount)
		if err == nil {
			return chosen, nil
		}
		if readErr != nil {
			return nil, err // input is exhausted; nothing left to ask
		}
		fmt.Println(sanitizeForTerminal(err.Error()))
	}
}

// parseSelection turns one answer into contacts. A blank line selects nobody.
func parseSelection(line string, ordered []types.Contact, matchedCount int) ([]types.Contact, error) {
	if line == "" {
		return nil, nil
	}
	if line == "a" || line == "A" {
		if matchedCount == 0 {
			return nil, errors.New("no contacts matched the department; choose by number")
		}
		return ordered[:matchedCount], nil
	}

	var chosen []types.Contact
	seen := map[int]bool{}
	for tok := range strings.SplitSeq(line, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		n, err := strconv.Atoi(tok)
		if err != nil {
			return nil, fmt.Errorf("invalid selection %q", tok)
		}
		if n < 1 || n > len(ordered) {
			return nil, fmt.Errorf("selection %d out of range (1-%d)", n, len(ordered))
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		chosen = append(chosen, ordered[n-1])
	}
	return chosen, nil
}

func contactLine(c types.Contact) string {
	name := c.FullName()
	if name == "" {
		name = c.Email
	}
	parts := []string{sanitizeForTerminal(name)}
	if c.Position != "" {
		parts = append(parts, sanitizeForTerminal(c.Position))
	}
	parts = append(parts, sanitizeForTerminal(c.Email))
	if c.Department != "" && c.Department != types.DeptUnknown {
		parts = append(parts, fmt.Sprintf("[%s]", sanitizeForTerminal(string(c.Department))))
	}
	if c.Confidence > 0 {
		parts = append(parts, fmt.Sprintf("conf %d", c.Confidence))
	}
	return strings.Join(parts, " · ")
}

// sanitizeForTerminal strips ASCII control bytes (CR, LF, ANSI escape, etc.)
// from text before it is printed to the terminal. Role, company, tech stack,
// and contact position all originate outside grease's control — the JD text
// (possibly fetched from an attacker-hostile URL) via the LLM, or the
// enrichment provider's response — so none of it is trusted to be safe to
// write to a terminal verbatim; an embedded escape sequence could otherwise
// manipulate the terminal display.
func sanitizeForTerminal(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return -1
		}
		return r
	}, s)
}

func contactLabel(c types.Contact) string {
	if n := c.FullName(); n != "" {
		return sanitizeForTerminal(n)
	}
	return sanitizeForTerminal(c.Email)
}

// emlBaseName derives a filesystem-safe base name (no extension) from a
// contact. Not unique on its own — contacts can share a name, or all fall
// back to the same "contact" default — so files are written with writeNewEml.
func emlBaseName(c types.Contact) string {
	base := c.Email
	if n := c.FullName(); n != "" {
		base = n
	}
	base = strings.ToLower(base)
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '@' || r == '.' || r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "" {
		name = "contact"
	}
	return name
}

// writeNewEml writes data to dir/base.eml, or base-2.eml, base-3.eml and so
// on, never replacing a file from this run or an earlier one.
func writeNewEml(dir, base string, data []byte) (string, error) {
	for n := 1; ; n++ {
		name := base + ".eml"
		if n > 1 {
			name = fmt.Sprintf("%s-%d.eml", base, n)
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		return path, errors.Join(err, f.Close())
	}
}

func loadResumeText(cfg config, resume []byte) (string, error) {
	path, data := cfg.resumePath, resume
	if cfg.resumeText != "" {
		path = cfg.resumeText
		var err error
		if data, err = os.ReadFile(path); err != nil {
			return "", fmt.Errorf("reading resume text %s: %w", path, err)
		}
	}
	return resumeTextForGrounding(path, data)
}

// resumeTextForGrounding returns the text to ground the draft on. PDFs are
// run through pdftotext. A file with no readable text is an error: drafting
// without the real resume invites the model to invent experience.
func resumeTextForGrounding(path string, data []byte) (string, error) {
	// Checked by signature: PDFs often open with enough ASCII to pass
	// looksTextual.
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		text, err := pdfText(data)
		if err != nil {
			return "", fmt.Errorf("reading text from %s: %w (or pass a plain-text version with -resume-text)", path, err)
		}
		return text, nil
	}
	// "PK" is the zip behind docx.
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) || !looksTextual(data) {
		return "", fmt.Errorf("cannot read text from %s; pass a plain-text version with -resume-text", path)
	}
	return string(data), nil
}

// pdfText extracts a PDF's text with poppler's pdftotext. The document goes in
// on stdin, so no file name reaches the command line.
func pdfText(data []byte) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.New("pdftotext is not installed (package poppler-utils, or poppler on macOS)")
		}
		return "", fmt.Errorf("pdftotext: %w: %s", err, sanitizeForTerminal(strings.TrimSpace(stderr.String())))
	}
	text := strings.TrimSpace(out.String())
	if text == "" {
		return "", errors.New("the PDF has no text layer (is it a scan?)")
	}
	return text, nil
}

func looksTextual(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	sample := data
	if len(sample) > 1024 {
		sample = sample[:1024]
	}
	nonPrintable := 0
	for _, b := range sample {
		if b == 0 {
			return false
		}
		if b < 9 || (b > 13 && b < 32) {
			nonPrintable++
		}
	}
	return nonPrintable*20 < len(sample)
}
