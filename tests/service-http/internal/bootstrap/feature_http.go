package bootstrap

import (
	"context"
	"fmt"
	"net/http"

	"github.com/a1exv1/go-platform-core/lifecycle"
	httpserver "github.com/a1exv1/go-platform-httpserver"

	"github.com/a1exv1/go-platform-template/tests/service-http/internal/config"
	"github.com/a1exv1/go-platform-template/tests/service-http/internal/transport/httpapi"
)

// HTTP — публичный сервер. До запуска маршруты и опции копятся здесь: сервер
// принимает опции только при создании, поэтому его создаёт serveHTTP — после
// кода сервиса (wire).
type HTTP struct {
	routes []route
	opts   []httpserver.Option
	srv    *httpserver.Server
}

type route struct {
	pattern string
	handler http.Handler
}

// Handle регистрирует обработчик (шаблоны Go 1.22+). Сигнатура совпадает с
// connecthttp.ServeMux. После запуска сервера — паника: маршруты задаются до
// запуска.
func (h *HTTP) Handle(pattern string, handler http.Handler) {
	if h.srv != nil {
		h.srv.Handle(pattern, handler)
		return
	}
	h.routes = append(h.routes, route{pattern: pattern, handler: handler})
}

// Use добавляет опции сервера: middleware (httpserver.WithMiddleware),
// заголовки CORS протокола. Вызывается в wire или в addX возможности; после
// создания сервера — паника: опции уже применены.
func (h *HTTP) Use(opts ...httpserver.Option) {
	if h.srv != nil {
		panic("bootstrap: HTTP.Use после создания сервера: добавляйте опции в wire")
	}
	h.opts = append(h.opts, opts...)
}

// Server возвращает сервер. В wire и в addX возможностей он ещё не создан, и
// метод возвращает nil: сервер появляется в serveHTTP. Маршруты регистрируют
// через Handle, а не через Server.
func (h *HTTP) Server() *httpserver.Server { return h.srv }

// addHTTP готовит публичный сервер и регистрирует пример обработчика.
func addHTTP(_ context.Context, _ *config.Config, in *Infra) error {
	in.HTTP = &HTTP{}
	// Сервис за балансировщиком: пауза drain перед остановкой.
	in.Lifecycle(lifecycle.ServicePreset())
	in.HTTP.Handle("GET /ping", httpapi.Ping())
	return nil
}

// serveHTTP создаёт сервер из накопленных маршрутов и опций.
func serveHTTP(_ context.Context, cfg *config.Config, in *Infra) error {
	opts := append([]httpserver.Option{httpserver.WithLogger(in.Log)}, in.HTTP.opts...)
	srv, err := httpserver.New(cfg.HTTP, opts...)
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}
	for _, r := range in.HTTP.routes {
		srv.Handle(r.pattern, r.handler)
	}
	in.HTTP.srv = srv
	in.HTTP.routes = nil
	in.Lifecycle(lifecycle.OnShutdown(srv.Drain))
	in.Add("http", srv)
	return nil
}
