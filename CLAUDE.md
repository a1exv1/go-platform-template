# CLAUDE.md

Репозиторий `go-platform-template` (`github.com/a1exv1/go-platform-template`) — шаблон, из которого создаются Go-микросервисы, и общие документы платформы: соглашения, ADR, исследования. Общение и документы — на русском.

## Где агенты хранят файлы

Все документы, которые создают агенты, лежат в `docs/`. Правила и указатель — в [docs/README.md](docs/README.md).

- Исследование: `docs/research/YYYY-MM-DD-<slug>/report.md` и заметки `notes/<topic>.md`. Для deep-research это значит, что заметки нужно класть в `notes/`, а отчёт — в `report.md` этого же каталога. Каталоги `research_notes/` и `reports/` в корне не создаются.
- Дизайн: `docs/superpowers/specs/YYYY-MM-DD-<slug>-design.md`.
- Планы: `docs/superpowers/plans/YYYY-MM-DD-<slug>.md`.
- Решения: `docs/adr/NNNN-<slug>.md`.
- Временное (handoff, черновики, промежуточные выводы): `.scratch/`. Этот каталог не коммитится.
- Имена латиницей в kebab-case. После добавления документа обнови указатель в `docs/README.md`.
- Без запроса пользователя нельзя создавать файлы в корне.

## Код

Архитектура утверждена [дизайном генератора](docs/superpowers/specs/2026-12-20-template-generator-design.md) и [ADR 0014](docs/adr/0014-generator-verified-stack.md); код пишется по [плану](docs/superpowers/plans/2026-12-21-template-generator.md).

- `cmd/go-platform` — команда; `internal/` — ядро: оно читает описания возможностей и не содержит имён технологий, кроме возможности `base`.
- `template/` — данные шаблона, встроены в бинарник. Новая возможность — каталог `template/features/<имя>/` с `feature.yaml`; код генератора при этом не меняется.
- Файлы шаблона лежат с суффиксом `.tmpl` (иначе `*.go`, `.gitignore` и workflows шаблона подействовали бы на сам репозиторий); разделители шаблона — `<%` и `%>`; имя сервиса в пути — `__name__`.
- Текст файла возможности не зависит от набора возможностей: шаблон видит только `.Module`, `.Name`, `.CI`, `.Template`, `.Vars`.
- Зависимости генератора: стандартная библиотека и `go.yaml.in/yaml/v4` (проверяет `internal/archtest`).
- Интеграционные тесты (`*_integration_test.go`, тег `integration`) генерируют сервисы и прогоняют их через задачи общего CI; им нужны сеть и docker.
- `tests/service-http` — сгенерированный сервис для проверки на `go-service.yml`; руками не правится, после правки шаблона — `task fixture`.
- Проверка перед коммитом: `task lint test tidy-check`.
