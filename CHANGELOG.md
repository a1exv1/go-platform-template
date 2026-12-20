# Changelog

Формат — [Keep a Changelog](https://keepachangelog.com/ru/1.1.0/), версии — [SemVer](https://semver.org/lang/ru/).

## [Unreleased]

## [0.1.3] - 2026-12-21

### Изменено

- Версия общего CI в шаблоне, в репозитории и в сервис-фикстуре поднята с `v0.8.0` до `v0.8.1`: пресет Renovate прибирает `go.sum` вложенных модулей (`gomodTidyAll`), PR обновлений приходят зелёными.

## [0.1.2] - 2026-12-20

### Добавлено

- Задачи сервиса `task upgrade`, `task add -- <имя>`, `task features` и `task platform-check` в `Taskfile.platform.yml`: сами запускают генератор нужной версии (для `upgrade` — последней, для остальных — версии из `.platform.yaml`). Длинную команду `go run …/cmd/go-platform@<версия>` помнить не нужно. Сервис, созданный раньше, получает задачи командой `upgrade`.

### Изменено

- `new` печатает в разделе «Дальше» задачи вместо длинной команды; README сервиса — тоже.

## [0.1.1] - 2026-12-20

### Изменено

- Версия общего CI в шаблоне поднята с `v0.7.0` до `v0.8.0`: сервис в приватном репозитории проходит CI без настроек (задача `lint` не падает на загрузке отчёта в code scanning), замечания линтера видны в сводке задачи и аннотациях, скачивание инструментов печатает размер и итог.
- Сам репозиторий и сервис-фикстура `tests/service-http` переведены на `go-platform-ci` v0.8.0.

## [0.1.0] - 2026-12-20

Первая версия генератора `go-platform` и шаблона сервиса.

### Добавлено

- Генератор `go-platform` (`cmd/go-platform`): команды `new`, `add`, `upgrade`, `detach`, `check`, `features`, `render`, `version`.
- Шаблон сервиса: возможность `base` (жизненный цикл, конфигурация из окружения, логгер, пробы, debug-сервер, слои, CI для GitHub и GitLab, Renovate) и возможности `otel`, `http`, `connect`, `postgres`.
- `add` и `upgrade` — трёхстороннее слияние между двумя чистыми генерациями: файлы платформы перезаписываются, файлы автора не трогаются, остальные сливаются `git merge-file`. Версии модулей в `go.mod` и версия общего CI — нижние границы.
- `new` создаёт репозиторий git и печатает следующие шаги; `add` печатает, что дописать автору.
- Штамп `.platform.yaml`: версия шаблона, набор возможностей, хеши файлов платформы.

Версии, на которых проверен шаблон: Go 1.26, `go-platform-core` v0.5.1, `go-platform-httpserver` v0.1.1, `go-platform-otelx` v0.3.0, `go-platform-connect` v0.1.0, `go-platform-pg` v0.1.1, `go-platform-ci` v0.7.0. Решения — [дизайн](docs/superpowers/specs/2026-12-20-template-generator-design.md), [ADR 0013](docs/adr/0013-template-features.md), [ADR 0014](docs/adr/0014-generator-verified-stack.md).

[Unreleased]: https://github.com/a1exv1/go-platform-template/compare/v0.1.3...HEAD
[0.1.3]: https://github.com/a1exv1/go-platform-template/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/a1exv1/go-platform-template/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/a1exv1/go-platform-template/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/a1exv1/go-platform-template/releases/tag/v0.1.0
