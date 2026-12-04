package enrich

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/muratcanozdemir/grease/internal/types"
)

// pagedServer serves "total" general contacts, plus the department query's
// own contact and one shared with the general list. It fails from failAt.
func pagedServer(t *testing.T, total, failAt int, queries *[]string) *HunterProvider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		*queries = append(*queries, q.Get("department")+"/"+q.Get("limit")+"/"+q.Get("offset"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		if failAt > 0 && offset >= failAt {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"errors":[{"id":"pagination_error","code":400,"details":"plan limit"}]}`)
			return
		}
		var emails []string
		if q.Get("department") != "" {
			emails = []string{`{"value":"it@x.com"}`, `{"value":"P0@x.com"}`}
		} else {
			for i := offset; i < min(offset+limit, total); i++ {
				emails = append(emails, fmt.Sprintf(`{"value":"p%d@x.com"}`, i))
			}
		}
		_, _ = fmt.Fprintf(w, `{"data":{"organization":"X","emails":[%s]}}`, strings.Join(emails, ","))
	}))
	t.Cleanup(srv.Close)
	return &HunterProvider{APIKey: "k", BaseURL: srv.URL, HTTP: srv.Client()}
}

func TestFindByDomain_Pages(t *testing.T) {
	var queries []string
	h := pagedServer(t, 130, 0, &queries)
	h.Limit = 250
	res, err := h.FindByDomain(context.Background(), "x.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Contacts) != 130 || !slices.Equal(queries, []string{"/100/", "/100/100"}) {
		t.Errorf("%d contacts, queries %v", len(res.Contacts), queries)
	}
}

func TestFindByDomain_DepartmentFirstWithoutDuplicates(t *testing.T) {
	var queries []string
	h := pagedServer(t, 3, 0, &queries)
	h.Department = types.DeptIT
	res, err := h.FindByDomain(context.Background(), "x.com")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range res.Contacts {
		got = append(got, c.Email)
	}
	if want := []string{"it@x.com", "P0@x.com", "p1@x.com", "p2@x.com"}; !slices.Equal(got, want) {
		t.Errorf("contacts = %v", got)
	}
	if !slices.Equal(queries, []string{"it/10/", "/10/"}) {
		t.Errorf("queries = %v", queries)
	}
}

func TestFindByDomain_LaterFailureKeepsPaidResults(t *testing.T) {
	var queries []string
	h := pagedServer(t, 300, 100, &queries)
	h.Limit = 200
	var warned string
	h.Warn = func(s string) { warned = s }
	res, err := h.FindByDomain(context.Background(), "x.com")
	if err != nil || !res.Partial || len(res.Contacts) != 100 || !strings.Contains(warned, "plan limit") || len(queries) != 2 {
		t.Errorf("err %v, %d contacts, warned %q, queries %v", err, len(res.Contacts), warned, queries)
	}
}
