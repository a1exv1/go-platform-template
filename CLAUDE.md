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
- Без запроса пользователя нельзя создавать файлы в корне и Go-код (`go.mod`, `*.go`), пока архитектура не утверждена спецификацией.
