# Changelog

Формат — [Keep a Changelog](https://keepachangelog.com/ru/1.1.0/), версии — [SemVer](https://semver.org/lang/ru/).

## [Unreleased]

## [0.1.0] - 2026-12-20

Первая версия генератора `go-platform` и шаблона сервиса.

### Добавлено

- Генератор `go-platform` (`cmd/go-platform`): команды `new`, `add`, `upgrade`, `detach`, `check`, `features`, `render`, `version`.
- Шаблон сервиса: возможность `base` (жизненный цикл, конфигурация из окружения, логгер, пробы, debug-сервер, слои, CI для GitHub и GitLab, Renovate) и возможности `otel`, `http`, `connect`, `postgres`.
- `add` и `upgrade` — трёхстороннее слияние между двумя чистыми генерациями: файлы платформы перезаписываются, файлы автора не трогаются, остальные сливаются `git merge-file`. Версии модулей в `go.mod` и версия общего CI — нижние границы.
- `new` создаёт репозиторий git и печатает следующие шаги; `add` печатает, что дописать автору.
- Штамп `.platform.yaml`: версия шаблона, набор возможностей, хеши файлов платформы.

Версии, на которых проверен шаблон: Go 1.26, `go-platform-core` v0.5.1, `go-platform-httpserver` v0.1.1, `go-platform-otelx` v0.3.0, `go-platform-connect` v0.1.0, `go-platform-pg` v0.1.1, `go-platform-ci` v0.7.0. Решения — [дизайн](docs/superpowers/specs/2026-12-20-template-generator-design.md), [ADR 0013](docs/adr/0013-template-features.md), [ADR 0014](docs/adr/0014-generator-verified-stack.md).

[Unreleased]: https://github.com/a1exv1/go-platform-template/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/a1exv1/go-platform-template/releases/tag/v0.1.0
