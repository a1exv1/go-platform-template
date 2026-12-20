package bootstrap

import (
	"context"
	"fmt"

	"github.com/a1exv1/go-platform-core/buildinfo"
	"github.com/a1exv1/go-platform-core/health"
	"github.com/a1exv1/go-platform-core/lifecycle"
	"github.com/a1exv1/go-platform-core/logx"
	httpserver "github.com/a1exv1/go-platform-httpserver"

	"github.com/a1exv1/go-platform-template/tests/service-http/internal/config"
)

// addBase — основа сервиса: сведения о сборке, логгер, пробы и debug-сервер.
func addBase(_ context.Context, cfg *config.Config, in *Infra) error {
	in.Info = buildinfo.New(cfg.Service)
	in.Log = logx.New(cfg.Log, in.Info)
	logx.SetDefault(in.Log)

	in.Health = health.New(health.WithLogger(in.Log))
	// Без публичного сервера балансировщика нет: пауза drain не нужна.
	// Возможность http ставит lifecycle.ServicePreset поверх.
	in.Lifecycle(
		lifecycle.WorkerPreset(),
		lifecycle.WithLogger(in.Log),
		lifecycle.OnStarted(in.Health.MarkStarted),
		lifecycle.OnShutdown(in.Health.MarkShuttingDown),
	)

	dbg, err := httpserver.NewDebug(cfg.Debug, in.Health, nil, httpserver.WithLogger(in.Log))
	if err != nil {
		return fmt.Errorf("debug server: %w", err)
	}
	in.Debug = dbg
	// Debug-сервер — первым: останавливается последним, пробы отвечают до конца остановки.
	in.Add("debug", dbg)
	return nil
}
