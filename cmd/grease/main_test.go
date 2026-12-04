package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/muratcanozdemir/grease/internal/types"
)

func validArgs() []string {
	return []string{
		"-domain", "acme.com",
		"-jd", "we need a platform engineer",
		"-resume", "resume.txt",
		"-name", "Jane Doe",
		"-from", "jane@example.com",
	}
}

func TestParseFlags_AllRequiredPresent(t *testing.T) {
	cfg, err := parseFlags(validArgs())
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if cfg.domain != "acme.com" || cfg.senderAddr != "jane@example.com" {
		t.Errorf("cfg not populated from flags: %+v", cfg)
	}
	// Defaults.
	if cfg.outDir != "./grease-out" {
		t.Errorf("outDir default = %q", cfg.outDir)
	}
	if cfg.llmURL != "http://localhost:8080" {
		t.Errorf("llmURL default = %q", cfg.llmURL)
	}
	if cfg.useMock {
		t.Error("useMock should default to false")
	}
}

func TestParseFlags_MissingRequiredListsAll(t *testing.T) {
	_, err := parseFlags(nil)
	if err == nil {
		t.Fatal("expected error for missing required flags")
	}
	for _, want := range []string{"-domain", "-jd", "-resume", "-name", "-from"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing-flags error should mention %s, got: %v", want, err)
		}
	}
}

func TestParseFlags_PartiallyMissing(t *testing.T) {
	_, err := parseFlags([]string{"-domain", "acme.com", "-jd", "text"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "-domain") || strings.Contains(err.Error(), "-jd") {
		t.Errorf("error should not list flags that were supplied: %v", err)
	}
	if !strings.Contains(err.Error(), "-resume") || !strings.Contains(err.Error(), "-name") || !strings.Contains(err.Error(), "-from") {
		t.Errorf("error should list the still-missing flags: %v", err)
	}
}

func TestParseFlags_Version(t *testing.T) {
	_, err := parseFlags([]string{"-version"})
	if !errors.Is(err, errVersionRequested) {
		t.Errorf("expected errVersionRequested, got: %v", err)
	}
}

func TestParseFlags_VersionBypassesRequiredFlags(t *testing.T) {
	// -version must work standalone, with none of the otherwise-required flags.
	_, err := parseFlags([]string{"-version"})
	if !errors.Is(err, errVersionRequested) {
		t.Errorf("expected errVersionRequested even with no other flags, got: %v", err)
	}
}

func TestParseFlags_Help(t *testing.T) {
	_, err := parseFlags([]string{"-h"})
	if !errors.Is(err, flag.ErrHelp) {
		t.Errorf("expected flag.ErrHelp, got: %v", err)
	}
}

func TestParseFlags_UnknownFlag(t *testing.T) {
	_, err := parseFlags([]string{"-bogus"})
	if err == nil {
		t.Error("expected error for unknown flag")
	}
}

func TestParseFlags_Mock(t *testing.T) {
	args := append(validArgs(), "-mock")
	cfg, err := parseFlags(args)
	if err != nil {
		t.Fatalf("parseFlags: %v", err)
	}
	if !cfg.useMock {
		t.Error("expected useMock = true")
	}
}

func contactFixture(first, last, email string, dept types.Department) types.Contact {
	return types.Contact{FirstName: first, LastName: last, Email: email, Department: dept}
}

func TestSelectContacts_BlankCancels(t *testing.T) {
	ordered := []types.Contact{contactFixture("Ada", "Lovelace", "ada@acme.com", types.DeptIT)}
	got, err := selectContacts(strings.NewReader("\n"), ordered, 1, types.DeptIT)
	if err != nil {
		t.Fatalf("selectContacts: %v", err)
	}
	if got != nil {
		t.Errorf("blank input should cancel (nil selection), got %v", got)
	}
}

func TestSelectContacts_AllMatched(t *testing.T) {
	ordered := []types.Contact{
		contactFixture("Ada", "Lovelace", "ada@acme.com", types.DeptIT),
		contactFixture("Grace", "Hopper", "grace@acme.com", types.DeptIT),
		contactFixture("Kay", "Finance", "kay@acme.com", types.DeptFinance),
	}
	got, err := selectContacts(strings.NewReader("a\n"), ordered, 2, types.DeptIT)
	if err != nil {
		t.Fatalf("selectContacts: %v", err)
	}
	if len(got) != 2 || got[0].Email != "ada@acme.com" || got[1].Email != "grace@acme.com" {
		t.Errorf("'a' should select all matched contacts, got %+v", got)
	}
}

func TestSelectContacts_IndividualSelectionWithDedup(t *testing.T) {
	ordered := []types.Contact{
		contactFixture("Ada", "Lovelace", "ada@acme.com", types.DeptIT),
		contactFixture("Grace", "Hopper", "grace@acme.com", types.DeptIT),
		contactFixture("Kay", "Finance", "kay@acme.com", types.DeptFinance),
	}
	got, err := selectContacts(strings.NewReader("1, 3, 1\n"), ordered, 2, types.DeptIT)
	if err != nil {
		t.Fatalf("selectContacts: %v", err)
	}
	if len(got) != 2 || got[0].Email != "ada@acme.com" || got[1].Email != "kay@acme.com" {
		t.Errorf("expected [ada, kay] with duplicate collapsed, got %+v", got)
	}
}

func TestSelectContacts_OutOfRangeRejected(t *testing.T) {
	ordered := []types.Contact{contactFixture("Ada", "Lovelace", "ada@acme.com", types.DeptIT)}
	_, err := selectContacts(strings.NewReader("5\n"), ordered, 1, types.DeptIT)
	if err == nil {
		t.Error("expected out-of-range rejection")
	}
}

func TestSelectContacts_MalformedTokenRejected(t *testing.T) {
	ordered := []types.Contact{contactFixture("Ada", "Lovelace", "ada@acme.com", types.DeptIT)}
	// A trailing non-digit must not be silently truncated into a valid number.
	_, err := selectContacts(strings.NewReader("1x\n"), ordered, 1, types.DeptIT)
	if err == nil {
		t.Error("expected rejection of malformed token \"1x\"")
	}
}

func TestSelectContacts_NoTrailingNewlineStillWorks(t *testing.T) {
	ordered := []types.Contact{contactFixture("Ada", "Lovelace", "ada@acme.com", types.DeptIT)}
	got, err := selectContacts(strings.NewReader("1"), ordered, 1, types.DeptIT)
	if err != nil {
		t.Fatalf("selectContacts: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("expected 1 selected contact, got %+v", got)
	}
}

func TestContactLine_SanitizesControlBytes(t *testing.T) {
	c := contactFixture("Evil\x1b[31m", "Name", "evil@acme.com", types.DeptIT)
	c.Position = "Boss\r\nX-Injected: yes"
	line := contactLine(c)
	if strings.ContainsAny(line, "\r\n\x1b") {
		t.Errorf("contactLine should strip control bytes, got %q", line)
	}
}

func TestContactLabel(t *testing.T) {
	named := contactFixture("Ada", "Lovelace", "ada@acme.com", types.DeptIT)
	if got := contactLabel(named); got != "Ada Lovelace" {
		t.Errorf("contactLabel(named) = %q", got)
	}
	unnamed := types.Contact{Email: "info@acme.com"}
	if got := contactLabel(unnamed); got != "info@acme.com" {
		t.Errorf("contactLabel(unnamed) = %q", got)
	}
}

func TestEmlBaseName(t *testing.T) {
	cases := []struct {
		c    types.Contact
		want string
	}{
		{contactFixture("Ada", "Lovelace", "ada@acme.com", types.DeptIT), "ada-lovelace"},
		{types.Contact{Email: "info@acme.com"}, "info-acme-com"},
		{types.Contact{}, "contact"},
	}
	for _, tc := range cases {
		if got := emlBaseName(tc.c); got != tc.want {
			t.Errorf("emlBaseName(%+v) = %q, want %q", tc.c, got, tc.want)
		}
	}
}

func TestWriteNewEml_NeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	// "john", "john", "john-2" used to land on john-2.eml twice; the same
	// directory is also reused across runs.
	seen := map[string]bool{}
	for i, base := range []string{"john", "john", "john-2", "john"} {
		path, err := writeNewEml(dir, base, []byte{byte('a' + i)})
		if err != nil {
			t.Fatal(err)
		}
		if seen[path] {
			t.Fatalf("%s written twice", path)
		}
		seen[path] = true
		if got, err := os.ReadFile(path); err != nil || string(got) != string(rune('a'+i)) {
			t.Errorf("%s = %q, %v", path, got, err)
		}
	}
}

func TestResumeTextForGrounding(t *testing.T) {
	for _, name := range []string{"cv.txt", "cv.rtf", "cv"} {
		got, err := resumeTextForGrounding(name, []byte("Jane Doe, Software Engineer"))
		if err != nil || got != "Jane Doe, Software Engineer" {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
	for name, data := range map[string]string{
		"cv.docx":   "PK\x03\x04 word/document.xml",
		"cv.bin":    "a\x00b",
		"empty.txt": "",
	} {
		if _, err := resumeTextForGrounding(name, []byte(data)); err == nil {
			t.Errorf("%s accepted as text", name)
		}
	}
}

func TestLoadResumeText_PrefersResumeText(t *testing.T) {
	txt := filepath.Join(t.TempDir(), "cv.txt")
	if err := os.WriteFile(txt, []byte("real text"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadResumeText(config{resumePath: "cv.pdf", resumeText: txt}, []byte("%PDF-1.7"))
	if err != nil || got != "real text" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestLooksTextual(t *testing.T) {
	if looksTextual(nil) {
		t.Error("empty data should not look textual")
	}
	if !looksTextual([]byte("plain ascii text with some\nnewlines\tand tabs")) {
		t.Error("plain ASCII should look textual")
	}
	if looksTextual([]byte{0x00, 0x01, 0x02, 'a', 'b', 'c'}) {
		t.Error("data containing a NUL byte should never look textual")
	}
	mostlyControl := make([]byte, 100)
	for i := range mostlyControl {
		mostlyControl[i] = 0x01 // nonprintable, but not NUL, to exercise the ratio check
	}
	if looksTextual(mostlyControl) {
		t.Error("mostly-control-byte data should not look textual")
	}
}

func TestContactOutput_SanitizesEmail(t *testing.T) {
	c := types.Contact{Email: "a\x1b[2J\u009b@x.com"}
	for _, got := range []string{contactLine(c), contactLabel(c)} {
		if strings.ContainsAny(got, "\x1b\u009b") {
			t.Errorf("control characters survived: %q", got)
		}
	}
}

func TestSelectContacts_RepromptsUntilValid(t *testing.T) {
	ordered := []types.Contact{{Email: "a@x.com"}, {Email: "b@x.com"}}
	// A typo, an out-of-range number, and "a" with nothing matched.
	got, err := selectContacts(strings.NewReader("x\n9\na\n2\n"), ordered, 0, types.DeptIT)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Email != "b@x.com" {
		t.Errorf("got %v", got)
	}
}

func TestParseFlags_RejectsBadFromAddress(t *testing.T) {
	_, err := parseFlags([]string{"-domain", "acme.com", "-jd", "x", "-resume", "cv.txt", "-name", "J", "-from", "Jane <j@x.com>"})
	if err == nil || !strings.Contains(err.Error(), "-from") {
		t.Errorf("err = %v", err)
	}
}

// testPDF builds a one-page PDF showing text; an empty string gives a page
// with no text layer.
func testPDF(text string) []byte {
	content := ""
	if text != "" {
		content = "BT /F1 12 Tf 72 720 Td (" + text + ") Tj ET"
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}

func TestResumeTextForGrounding_PDF(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("CI must have pdftotext installed")
		}
		t.Skip("pdftotext not installed")
	}
	got, err := resumeTextForGrounding("cv.pdf", testPDF("Jane Doe, Platform Engineer"))
	if err != nil || got != "Jane Doe, Platform Engineer" {
		t.Errorf("got %q, %v", got, err)
	}
	for name, data := range map[string][]byte{"scan": testPDF(""), "broken": []byte("%PDF-1.7\nnot really")} {
		if _, err := resumeTextForGrounding(name+".pdf", data); err == nil || !strings.Contains(err.Error(), "-resume-text") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestResumeTextForGrounding_PDFWithoutPdftotext(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := resumeTextForGrounding("cv.pdf", testPDF("x"))
	if err == nil || !strings.Contains(err.Error(), "poppler") {
		t.Errorf("err = %v", err)
	}
}
