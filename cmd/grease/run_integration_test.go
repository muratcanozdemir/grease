package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeLlamaCppServer mimics enough of llama.cpp's /completion endpoint to
// drive both LLM nodes: a request carrying a "grammar" field is the
// extraction call and gets back a fixed, valid Extraction JSON payload;
// anything else is the drafting call and gets back a short prose body.
// A drafting prompt containing failFor gets a server error.
func fakeLlamaCppServer(t *testing.T, failFor ...string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("fake server: request body not valid JSON: %v", err)
		}

		var content string
		if g, ok := body["grammar"].(string); ok && g != "" {
			content = `{"company":"Acme Payments","role":"Platform Engineer","tech_stack":["Go","Kubernetes"],"seniority":"senior","department":"it"}`
		} else {
			prompt, _ := body["prompt"].(string)
			for _, name := range failFor {
				if strings.Contains(prompt, name) {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
			}
			content = "Hi,\n\nI would love to talk about the Platform Engineer role.\n\nBest,\nApplicant"
		}

		resp, _ := json.Marshal(map[string]any{"content": content})
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(resp)
	}))
}

// TestRun_HappyPathEndToEnd drives the whole pipeline — the exact path split
// across two context timeouts (lookup phase, then interactive selection, then
// draft phase) — through a fake LLM backend and the mock contact provider,
// and checks it lands the expected .eml files on disk without colliding
// filenames.
func TestRun_HappyPathEndToEnd(t *testing.T) {
	llmSrv := fakeLlamaCppServer(t)
	defer llmSrv.Close()

	outDir, err := runMock(t, llmSrv.URL)
	if err != nil {
		t.Fatalf("run(): %v", err)
	}
	// SampleResult's IT contacts (ada, grace, alan) are the department-matched
	// set for an extraction that resolves to "it"; "a" selects all of them.
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatalf("reading out dir: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	wantAny := []string{"ada-lovelace.eml", "grace-hopper.eml", "alan-turing.eml"}
	if len(names) != len(wantAny) {
		t.Fatalf("wrote %d files (%v), want %d", len(names), names, len(wantAny))
	}
	for _, want := range wantAny {
		found := slices.Contains(names, want)
		if !found {
			t.Errorf("expected output file %q, got %v", want, names)
		}
	}

	// Each file should be a parseable .eml with the drafted body and the
	// resume attached (spot-check one).
	raw, err := os.ReadFile(filepath.Join(outDir, "ada-lovelace.eml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `To: "Ada Lovelace" <ada.lovelace@acme.com>`) {
		t.Errorf("eml missing expected To header: %s", raw)
	}
	if !strings.Contains(string(raw), "Platform Engineer role") {
		t.Errorf("eml missing drafted body: %s", raw)
	}
}

func TestRun_OneFailedDraftDoesNotStopTheRest(t *testing.T) {
	llmSrv := fakeLlamaCppServer(t, "Grace Hopper")
	defer llmSrv.Close()

	outDir, err := runMock(t, llmSrv.URL)
	if err == nil || !strings.Contains(err.Error(), "1 of 3") {
		t.Fatalf("err = %v, want 1 of 3 failed", err)
	}
	for _, name := range []string{"ada-lovelace.eml", "alan-turing.eml"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// runMock runs the whole pipeline against llmURL and the mock provider,
// answering the selection prompt with "a", and returns the output directory.
func runMock(t *testing.T, llmURL string) (string, error) {
	t.Helper()
	tmp := t.TempDir()
	resumePath := filepath.Join(tmp, "resume.txt")
	if err := os.WriteFile(resumePath, []byte("Jane Doe — Platform Engineer, 8 years Go and Kubernetes."), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(tmp, "out")

	oldArgs := os.Args
	os.Args = []string{
		"grease",
		"-domain", "acme.com",
		"-jd", "Senior Platform Engineer, Go and Kubernetes required.",
		"-resume", resumePath,
		"-name", "Jane Doe",
		"-from", "jane@example.com",
		"-out", outDir,
		"-llm", llmURL,
		"-mock",
	}
	defer func() { os.Args = oldArgs }()

	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()
	if _, err := w.WriteString("a\n"); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()

	return outDir, run()
}

func TestRun_ContactsFileNeedsNoDomainOrHunter(t *testing.T) {
	llmSrv := fakeLlamaCppServer(t)
	defer llmSrv.Close()
	t.Setenv("HUNTER_API_KEY", "")

	dir := t.TempDir()
	resume, contacts, out := filepath.Join(dir, "cv.txt"), filepath.Join(dir, "c.csv"), filepath.Join(dir, "out")
	for path, body := range map[string]string{resume: "Go engineer", contacts: "email,first_name,department\nzed@x.com,Zed,it\n"} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldArgs, oldStdin := os.Args, os.Stdin
	defer func() { os.Args, os.Stdin = oldArgs, oldStdin }()
	os.Args = []string{"grease", "-contacts", contacts, "-jd", "Platform Engineer", "-resume", resume,
		"-name", "J", "-from", "j@x.com", "-out", out, "-llm", llmSrv.URL}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = r
	_, _ = w.WriteString("a\n")
	_ = w.Close()

	if err := run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "zed.eml")); err != nil {
		t.Error(err)
	}
}
