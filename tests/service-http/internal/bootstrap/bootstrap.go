// Package bootstrap собирает сервис: возможности платформы создают ресурсы
// (buildInfra), wire связывает их с кодом сервиса, serveInfra завершает запуск.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/a1exv1/go-platform-core/lifecycle"

	"github.com/a1exv1/go-platform-template/tests/service-http/internal/config"
)

// Main запускает сервис и возвращает код выхода процесса.
func Main() int {
	ctx, stop := lifecycle.NotifyContext(context.Background())
	defer stop()
	if err := Run(ctx); err != nil {
		// Составная ошибка (несколько незаданных переменных) — запись на каждую строку.
		for _, line := range strings.Split(err.Error(), "\n") {
			slog.ErrorContext(ctx, "service stopped with error", slog.String("err", line))
		}
		return 1
	}
	return 0
}

// Run собирает сервис и работает до отмены ctx.
func Run(ctx context.Context, opts ...Option) (err error) {
	cfg, err := config.Load()
	if err != nil {
		return err //nolint:wrapcheck // ошибка уже начинается с «config:»
	}
	in := newInfra(opts...)
	defer func() { err = errors.Join(err, in.close(ctx)) }()

	if err := buildInfra(ctx, cfg, in); err != nil {
		return err
	}
	if err := wire(ctx, cfg, in); err != nil {
		return fmt.Errorf("wire: %w", err)
	}
	if err := serveInfra(ctx, cfg, in); err != nil {
		return err
	}
	return in.run(ctx)
}

// wire — код сервиса: из Infra собираются адаптеры и use case, обработчики
// регистрируются на транспортах, свои компоненты добавляются через in.Add.
func wire(_ context.Context, _ *config.Config, _ *Infra) error {
	return nil
}
