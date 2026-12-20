package bootstrap

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/a1exv1/go-platform-template/tests/service-http/internal/config"
)

func httpInfra(t *testing.T) (*config.Config, *Infra) {
	t.Helper()
	cfg := &config.Config{}
	cfg.HTTP.Addr = "127.0.0.1:0"
	in := newInfra()
	in.Log = slog.New(slog.DiscardHandler)
	if err := addHTTP(t.Context(), cfg, in); err != nil {
		t.Fatalf("addHTTP: %v", err)
	}
	return cfg, in
}

// До serveHTTP сервера нет: wire регистрирует маршруты через in.HTTP.Handle.
func TestHTTPServerNilBeforeServe(t *testing.T) {
	cfg, in := httpInfra(t)
	if in.HTTP.Server() != nil {
		t.Fatal("сервер создан до serveHTTP")
	}
	// wire сервиса не должен обращаться к серверу: до serveHTTP его нет.
	if err := wire(t.Context(), cfg, in); err != nil {
		t.Fatalf("wire: %v", err)
	}
	if err := serveHTTP(t.Context(), cfg, in); err != nil {
		t.Fatalf("serveHTTP: %v", err)
	}
	if in.HTTP.Server() == nil {
		t.Fatal("после serveHTTP сервера нет")
	}
}

// Маршруты, добавленные до и после serveHTTP, доходят до сервера.
func TestHTTPRoutesReachServer(t *testing.T) {
	cfg, in := httpInfra(t)
	in.HTTP.Handle("GET /before", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	if err := serveHTTP(t.Context(), cfg, in); err != nil {
		t.Fatalf("serveHTTP: %v", err)
	}
	in.HTTP.Handle("GET /after", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))

	h := in.HTTP.Server().Handler()
	for path, want := range map[string]int{"/before": http.StatusNoContent, "/after": http.StatusAccepted, "/ping": http.StatusOK} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, http.NoBody))
		if rec.Code != want {
			t.Errorf("GET %s: код %d, нужен %d", path, rec.Code, want)
		}
	}
}

// Опции после создания сервера не применились бы молча — это ошибка сборки.
func TestHTTPUseAfterServePanics(t *testing.T) {
	cfg, in := httpInfra(t)
	if err := serveHTTP(t.Context(), cfg, in); err != nil {
		t.Fatalf("serveHTTP: %v", err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Use после serveHTTP не вызвал панику")
		}
	}()
	in.HTTP.Use()
}
