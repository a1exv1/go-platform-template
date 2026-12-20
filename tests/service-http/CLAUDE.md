# CLAUDE.md

Сервис `service-http` (`github.com/a1exv1/go-platform-template/tests/service-http`) на платформе `go-platform`.

## Правила

- Слои: `internal/domain` — только стандартная библиотека; `internal/app` — use case и порты, без модулей технологий; `internal/adapter` — реализации портов; `internal/transport` — входящие обработчики. Проверка: `task arch-lint`, `task lint`.
- Сборка сервиса — в `internal/bootstrap/bootstrap.go`, функция `wire`.
- Файлы платформы не редактируются: `*_gen.go`, `internal/bootstrap/infra.go`, `internal/bootstrap/infra_test.go`, `*.platform.yml`, `.platform-tools.platform.yaml`, `.platform.yaml`. Проверка: команда `check` генератора `go-platform`.
- Возможности платформы добавляет генератор (`go-platform add <имя>`), а не ручное копирование.
- Перед коммитом: `task lint test tidy-check generate-check arch-lint`.
- Соглашения платформы: <https://github.com/a1exv1/go-platform-template/blob/main/docs/platform/conventions.md>.
