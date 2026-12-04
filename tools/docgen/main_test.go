package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	out := t.TempDir()
	if err := generate("../..", out); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{
		"index.html":           `href="internal-emit.html"`,
		"internal-emit.html":   `id="Build"`,
		"internal-enrich.html": `id="HunterProvider.FindByDomain"`,
		"cmd-grease.html":      "Command cmd/grease",
		"examples.html":        "contacts.csv",
	} {
		got, err := os.ReadFile(filepath.Join(out, file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(got), want) {
			t.Errorf("%s lacks %q", file, want)
		}
	}
}
