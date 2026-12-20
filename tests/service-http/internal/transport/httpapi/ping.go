// Package httpapi — входящие HTTP-обработчики сервиса.
package httpapi

import "net/http"

// Ping отвечает "pong": пример обработчика, замените своими.
func Ping() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("pong\n"))
	})
}
