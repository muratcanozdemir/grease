package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPing(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.WriteHeader(status)
	}))
	model := NewLlamaCpp(srv.URL)
	if err := model.Ping(context.Background()); err != nil {
		t.Errorf("healthy server: %v", err)
	}
	status = http.StatusServiceUnavailable
	if err := model.Ping(context.Background()); err == nil {
		t.Error("loading server accepted")
	}
	srv.Close()
	if err := model.Ping(context.Background()); err == nil {
		t.Error("stopped server accepted")
	}
}
