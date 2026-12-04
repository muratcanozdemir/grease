package enrich

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CachingProvider saves lookups on disk so a rerun does not query again. The
// entries hold people's contact details: files are private to the user, and
// expired ones are deleted on the next lookup.
type CachingProvider struct {
	Next EmailProvider
	Dir  string
	TTL  time.Duration
	// Variant distinguishes lookups of one domain made with different settings.
	Variant string
	// Notify, if set, receives cache hits and non-fatal cache failures.
	Notify func(string)
}

type cacheEntry struct {
	Saved  time.Time
	Result Result
}

// FindByDomain implements EmailProvider.
func (c *CachingProvider) FindByDomain(ctx context.Context, domain string) (Result, error) {
	c.purge()
	key := strings.ToLower(strings.TrimSpace(domain)) + "\x00" + c.Variant
	path := filepath.Join(c.Dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(key))))

	// An unreadable or corrupt entry is treated as a miss.
	if raw, err := os.ReadFile(path); err == nil {
		var e cacheEntry
		if json.Unmarshal(raw, &e) == nil && time.Since(e.Saved) < c.TTL {
			c.notify(fmt.Sprintf("using the lookup saved on %s (-cache-ttl 0 to query again)", e.Saved.Format(time.DateOnly)))
			return e.Result, nil
		}
	}

	res, err := c.Next.FindByDomain(ctx, domain)
	if err != nil || res.Partial || len(res.Contacts) == 0 {
		return res, err
	}
	if err := c.save(path, cacheEntry{Saved: time.Now(), Result: res}); err != nil {
		c.notify("could not save the lookup: " + err.Error())
	}
	return res, nil
}

func (c *CachingProvider) save(path string, e cacheEntry) error {
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// purge deletes entries older than the TTL, by file modification time.
func (c *CachingProvider) purge() {
	paths, _ := filepath.Glob(filepath.Join(c.Dir, "*.json"))
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) >= c.TTL {
			if err := os.Remove(p); err != nil {
				c.notify("could not delete an expired lookup: " + err.Error())
			}
		}
	}
}

func (c *CachingProvider) notify(msg string) {
	if c.Notify != nil {
		c.Notify(msg)
	}
}
