package enrich

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/muratcanozdemir/grease/internal/types"
)

type countingProvider struct {
	calls   int
	partial bool
}

func (p *countingProvider) FindByDomain(context.Context, string) (Result, error) {
	p.calls++
	return Result{Contacts: []types.Contact{{Email: "a@x.com"}}, Partial: p.partial}, nil
}

func TestCachingProvider(t *testing.T) {
	next := &countingProvider{}
	c := &CachingProvider{Next: next, Dir: filepath.Join(t.TempDir(), "c"), TTL: time.Hour}
	find := func(domain string) {
		t.Helper()
		res, err := c.FindByDomain(context.Background(), domain)
		if err != nil || len(res.Contacts) != 1 {
			t.Fatalf("%v %v", res, err)
		}
	}

	find("x.com")
	find("X.com")
	if next.calls != 1 {
		t.Fatalf("calls = %d, want a cache hit", next.calls)
	}
	files, _ := filepath.Glob(filepath.Join(c.Dir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("files = %v", files)
	}
	if info, err := os.Stat(files[0]); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}

	c.Variant = "other settings"
	find("x.com")
	if next.calls != 2 {
		t.Errorf("calls = %d, variant must miss", next.calls)
	}

	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(files[0], old, old); err != nil {
		t.Fatal(err)
	}
	next.partial = true
	c.Variant = ""
	find("x.com") // the expired entry is deleted; a partial result is not saved
	if _, err := os.Stat(files[0]); !os.IsNotExist(err) {
		t.Errorf("expired or partial entry on disk: %v", err)
	}
}
