# Генератор `go-platform` и шаблон сервиса: план реализации

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

Статус: выполнен, выпуск `v0.1.0`

**Goal:** команда `go-platform` создаёт сервис из шаблона, добавляет возможности и обновляет сервис трёхсторонним слиянием; выпуск `v0.1.0`.

**Architecture:** данные шаблона (`template/`) встроены в бинарник через `embed`; ядро (`internal/…`) читает `feature.yaml`, ничего не знает о технологиях и собирает дерево файлов в памяти. `add` и `upgrade` — одно слияние между двумя чистыми генерациями; результат считается в памяти и пишется после всех проверок.

**Tech Stack:** Go (директива `go 1.26.0`), стандартная библиотека, `go.yaml.in/yaml/v4` v4.0.0, `text/template`, `embed`, внешние команды `git` и `go`.

**Spec:** [дизайн](../specs/2026-12-20-template-generator-design.md), уточнения — [ADR 0014](../../adr/0014-generator-verified-stack.md). Исполнитель читает оба.

## Global Constraints

- Зависимости генератора: стандартная библиотека и `go.yaml.in/yaml/v4`. Других нет.
- Ядро не содержит имён технологий. Единственное известное ему имя возможности — `base`.
- Чистая генерация не обращается к сети и к часам; результат зависит только от версии шаблона и штампа.
- Текст файла возможности не зависит от набора возможностей: шаблон файла получает только `Module`, `Name`, `CI`, `Go`, `CIRef`, `Template`.
- Внешние команды запускаются списком аргументов, без оболочки. Пути с пробелами и не-ASCII работают.
- Сообщения об ошибках — на русском, называют файл или возможность и действие, которое исправит ошибку.
- Версии модулей и закрепление `ci` в данных шаблона — из таблицы ADR 0014; `ci` — v0.7.0 после его выпуска, до того v0.6.0.
- Коммиты — Conventional Commits на английском; в отслеживаемых файлах нет абсолютных локальных путей.
- TDD: тест, падение, код, успех, коммит.

## Review Focus

1. Каталог сервиса с пробелом и не-ASCII в пути: `new`, `add`, `upgrade` работают — тест в задачах 6 и 9.
2. `add` в грязной рабочей копии git: отказ до записи с подсказкой `--allow-dirty` — задача 9.
3. Файл в CRLF или без завершающего перевода строки у автора: слияние не даёт ложного конфликта на нетронутых строках — задача 8.
4. Штамп, испорченный руками (неизвестная возможность, нет `template:`, дубль): ошибка называет поле; файлы не меняются — задача 5.
5. Сбой записи посередине (каталог на месте файла, нет прав): уже записанные файлы возвращаются к исходным — задача 9.

## Раскладка

```
cmd/go-platform/main.go        os.Exit(cli.Main(...))
internal/version/              Version (var, значение по умолчанию — версия выпуска)
internal/semver/               сравнение версий vX.Y.Z[-pre]
internal/tree/                 Tree: путь → содержимое, класс, владелец
internal/feature/              feature.yaml: модель, загрузка, проверки, порядок
internal/yamlmerge/            слияние YAML-частей
internal/render/               чистая генерация: Render(fs, Spec) (*tree.Tree, error)
internal/stamp/                .platform.yaml: чтение, запись, хеши
internal/pins/                 закрепления-нижние границы (pins.yaml)
internal/gomod/                go.mod: чтение через `go mod edit -json`, подъём границ
internal/merge/                трёхстороннее слияние деревьев → Plan
internal/apply/                запись Plan с откатом
internal/cli/                  команды и вывод
internal/archtest/             правила слоёв генератора
template/embed.go              package template; FS
template/template.yaml         go, ci, образ postgres для примеров
template/pins.yaml, renames.yaml
template/gen/*.tmpl            features_gen.go (bootstrap, config), go.mod
template/features/<имя>/feature.yaml, files/…, parts/…
testdata/                      шаблоны-фикстуры v1 и v2, возможность-фикстура
test/e2e/                      сквозной сценарий в контейнере
```

Правила данных шаблона:

- Каждый файл дерева лежит в `files/<путь>.tmpl`; в пути `__name__` заменяется именем сервиса. Суффикс `.tmpl` обязателен: иначе `*.go`, `.gitignore` и workflows шаблона подействовали бы на сам репозиторий.
- Разделители шаблона — `<%` и `%>`: `{{` занят Taskfile и манифестом инструментов.
- Все файлы из `files/` перечислены в `feature.yaml`, и наоборот — проверка при загрузке.

## Формат `feature.yaml`

```yaml
name: postgres
summary: PostgreSQL через go-platform-pg, миграции tern, тестовая база
requires: []
after: [otel]
conflicts: []
modules:
  - github.com/a1exv1/go-platform-pg v0.1.1
tools: []                       # пакеты для директив tool в go.mod
add: addPostgres                # функция шага 1; обязательна
serve: ""                       # функция шага 3; необязательна
provides:
  - name: DB
    type: "*pg.DB"
    import: {path: github.com/a1exv1/go-platform-pg, name: pg}
config:                         # список: у базы три поля
  - name: Postgres
    type: pg.Config
    import: {path: github.com/a1exv1/go-platform-pg, name: pg}
    envPrefix: PG_
files:
  - path: internal/bootstrap/feature_postgres.go
    owner: merge                # platform | service | merge
    ci: ""                      # github | gitlab — файл только для этого хостинга
parts:                          # путь собираемого файла → часть
  Taskfile.platform.yml: parts/Taskfile.yml
```

Неизвестный ключ — ошибка загрузки (`yaml.WithKnownFields`).

## Формат штампа

```yaml
# Пишет go-platform. Руками не редактируется.
template: v0.1.0
module: github.com/example/orders
name: orders
ci: github
features:
  - name: http
  - name: postgres
    detached: true
platform_files:
  internal/bootstrap/features_gen.go: <sha256, 64 hex>
```

Порядок возможностей — порядок сборки; `platform_files` — по пути. `base` в `features` не пишется. Хеши файлов отсоединённой возможности не пишутся.

---

## Этап 1. Инфраструктура репозитория

### Task 1: модуль, CI, выпуск

**Files:** `go.mod`, `README.md`, `CHANGELOG.md`, `LICENSE` (есть), `Taskfile.yml`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `renovate.json`, `.golangci.local.yml`, `.gitignore`, `CLAUDE.md`, `internal/archtest/archtest_test.go`, `internal/version/version.go`, `cmd/go-platform/main.go`.

Образец — репозиторий библиотеки `connect` (те же файлы). Отличия:

- workflow `ci` вызывает `go-library.yml` (обоснование — ADR 0014, п. 11);
- `renovate.json`: пресет `library` и `customManagers` — версии модулей в `template/features/*/feature.yaml` (datasource `go`) и закрепление `ci` в `template/template.yaml` (`github-tags`);
- `CLAUDE.md`: абзац о запрете Go-кода заменить: «Архитектура утверждена дизайном генератора; код — по плану»; добавить раздел о данных шаблона (суффикс `.tmpl`, разделители).

- [x] Тест `internal/version`: `TestVersionMatchesChangelog` — `Version` равен верхнему разделу `CHANGELOG.md` с версией, либо разделу `[Unreleased]` соответствует следующий выпуск, записанный в `Version`.
- [x] Тест `internal/archtest`: пакеты `internal/*` кроме `cli` не импортируют `internal/cli`; `internal/render` не импортирует `os/exec`; в модуле нет зависимостей, кроме `go.yaml.in/yaml/v4`.
- [x] `task --trusted-hosts github.com lint test tidy-check vuln` — зелёные.
- [x] Коммит `build: add module, ci and release scaffolding`.

## Этап 2. Ядро, база, `new`

### Task 2: `internal/semver`, `internal/tree`

**Produces:**
- `semver.Compare(a, b string) (int, error)` — `vX.Y.Z` с необязательными `-pre` и `+build`; псевдоверсии Go сравниваются как предвыпуски.
- `tree.Class` (`Platform`, `Service`, `Merge`); `tree.File{Path string; Data []byte; Class Class; Feature string; Mode fs.FileMode}`; `tree.Tree` с `Add(File) error` (дубль пути — ошибка с именами обеих возможностей), `Get(path)`, `Paths() []string` (отсортированы), `WriteTo(dir string) error`.

Тесты: порядок версий `v0.1.0 < v0.1.1-rc.1 < v0.1.1 < v0.10.0`; дубль пути; `Paths` отсортирован; `WriteTo` в каталог с пробелом и кириллицей.

### Task 3: `internal/feature`

**Produces:** `feature.Load(fsys fs.FS) (*Set, error)`; `(*Set).Resolve(names []string) ([]*Feature, error)` — `base` первой, затем топологический порядок по `requires` и `after`, при равенстве по имени; `(*Set).Names()`.

Ошибки (каждая — тест): неизвестная возможность; не хватает `requires` (в тексте — список недостающих); `conflicts`; цикл; два поставщика одного поля `provides`; два поля конфигурации с одним именем или префиксом; файл есть в `files/`, но не описан, и наоборот; неизвестный ключ; `owner` вне трёх значений; имя не по `^[a-z][a-z0-9]*$`; `add` пуст.

### Task 4: `internal/yamlmerge`

**Produces:** `yamlmerge.Merge(parts []Part) ([]byte, error)`, `Part{Source string; Data []byte}`. Словари сливаются вглубь с сохранением порядка первого появления ключа; списки дописываются; равные скаляры допустимы; разные — ошибка с путём ключа и обоими источниками. Вывод: отступ 2, первая строка — комментарий «Собирается go-platform из частей возможностей. Не редактировать.».

Тесты: порядок ключей; списки; конфликт скаляров; пустая часть; повторный вызов даёт тот же результат побайтно.

### Task 5: `internal/stamp`

**Produces:** `stamp.Stamp{Template, Module, Name, CI string; Features []Feature; PlatformFiles map[string]string}`; `stamp.Parse([]byte) (*Stamp, error)`; `(*Stamp).Bytes() []byte`; `stamp.Hash([]byte) string`; `stamp.File = ".platform.yaml"`.

Тесты: `Parse(Bytes(s)) == s`; первая содержательная строка начинается с `template: `; ошибки с именем поля — нет `template`, дубль возможности, `base` в списке, `ci` вне `github|gitlab`, неизвестный ключ (Review Focus 4).

### Task 6: `internal/render` и возможность `base`

**Produces:** `render.Spec{Module, Name, CI string; Features []string; Detached []string}`; `render.Render(fsys fs.FS, version string, spec Spec) (*tree.Tree, error)` — файлы возможностей, собираемые файлы, `features_gen.go` обоих пакетов, `go.mod`, штамп; `render.Validate(spec)` — имя по `^[a-z][a-z0-9-]*$`, путь модуля.

Файлы `base` — по пробе (ADR 0014): `cmd/__name__/main.go`, `internal/config/config.go`, `internal/bootstrap/{bootstrap.go, infra.go, infra_test.go, feature_base.go}`, `internal/{domain,app,adapter,transport}/doc.go`, `Taskfile.yml`, `renovate.json`, `.gitignore`, `.golangci.local.yml`, workflows `ci` и `release` (`ci: github`), `.gitlab-ci.yml` (`ci: gitlab`), `README.md`, `CHANGELOG.md`, `CLAUDE.md`; части — задача `generate`, слои, depguard.

`infra_test.go` (platform) в сервисе: остановка в порядке, обратном `Add`; функции `AtExit` выполняются в обратном порядке и при ошибке сборки; опции `Lifecycle` поздней возможности перекрывают ранние.

Тесты генератора: детерминированность (два вызова — равные деревья); `go.mod` содержит только модули выбранных возможностей; независимость текста — шаблон файла, обратившийся к `.Features`, даёт ошибку; `gofmt` не меняет ни один `*.go` результата; путь результата с пробелом и кириллицей (Review Focus 1); в результате нет строк `<%`.

### Task 7: `internal/cli`: `new`, `features`, `version`, `render`

**Produces:** `cli.Main(args []string, stdout, stderr io.Writer) int`.

- `new <каталог> --module M [--name N] [--with a,b] [--ci github|gitlab] [--offline]`: каталог не существует или пуст; после записи — `go mod download`, `task --trusted-hosts github.com generate`, `go mod tidy`, `gofmt -w` не нужен. Сбой шага после записи: дерево остаётся, код 1, напечатано, что выполнить руками.
- `render --stamp F --out D` — замороженный контракт между версиями: чистое дерево по штампу; версия штампа не равна своей — ошибка.
- `features` — имя, описание, требования; `base` помечена «всегда»; в каталоге сервиса — столбец состояния.
- Неизвестная команда или флаг — код 2 и справка.

Интеграционный тест (`cli_integration_test.go`): `new` базы с сетью, затем в дереве `git init`, коммит и `task lint test tidy-check generate-check arch-lint`.

## Этап 3. Возможности

### Task 8: `otel`, `http`, `connect`, `postgres`

Файлы — по пробе и ADR 0014, пп. 3–6. У каждой возможности тест в сгенерированном сервисе:

- `http`: `feature_http_test.go` — `Server()` до `serveHTTP` равен `nil`; маршруты и опции, добавленные в `wire`, доходят до сервера; `Handle` после `serveHTTP` — паника с понятным текстом.
- `connect`: тест обработчика `Ping`.
- `postgres`: интеграционный тест адаптера на `pgtest` с миграциями.

Тесты генератора (интеграционные, параллельно по деревьям): база; `otel`; `http`; `http`+`connect`; `postgres`; полный набор — каждое дерево проходит `task lint test test-integration tidy-check generate-check arch-lint vuln`. Независимость текста: файлы возможности побайтно равны в «только она» и в полном наборе. Граф: `go list -m all` дерева без возможности не содержит её модулей. Запуск: собранный сервис базы с `http` отвечает на `/livez` и `/ping`, по SIGTERM останавливает `http` раньше `debug`.

Расширяемость: возможность-фикстура из `testdata/features/sample` генерируется ядром без правки кода.

До выхода `ci` v0.7.0 тестовая обвязка подставляет итоговые файлы линтера и слоёв сама; подстановка помечена `TODO(ci v0.7.0)` и удаляется при подъёме закрепления.

## Этап 4. `add`, `upgrade`, `detach`, `check`

### Task 9: `internal/pins`, `internal/gomod`, `internal/merge`, `internal/apply`

**Produces:**
- `pins.Load(fsys) (*Set, error)`; `(*Set).Align(path string, base, next, current []byte) (b, n []byte, err error)` — база получает значение сервиса, новое — наибольшее из сервиса и шаблона.
- `gomod.Raise(dir string, requires map[string]string, tools []string) ([]byte, error)` — `go mod edit` в копии; версия не понижается.
- `merge.Merge(in Input) (*Plan, error)`, `Input{Base, Next *tree.Tree; BaseStamp, NextStamp *stamp.Stamp; Dir string; Detached map[string]bool}`, `Plan{Writes map[string][]byte; Deletes []string; Conflicts []Conflict}`. Правила по файлам — раздел 6 дизайна, шаг 2; слияние — `git merge-file -p` с метками `сервис`, `шаблон <V>`, `шаблон <W>`.
- `apply.Apply(dir string, p *Plan) error` — запись через временный файл и переименование; при ошибке записанное возвращается.

Тесты — таблица по правилам раздела 6: каждое правило — случай. Плюс: автор удалил файл `merge` — не возвращается; удалил `platform` — возвращается; файл есть у автора и нов в шаблоне — ошибка до записи, план пуст; CRLF и файл без перевода строки в конце (Review Focus 3); сбой записи третьего файла из пяти — первые два как были (Review Focus 5); закрепление выше, ниже и между версиями шаблона; отсоединённая возможность не трогается.

### Task 10: команды `add`, `upgrade`, `detach`, `check`

- `add <имя>… [--with-requires] [--offline] [--allow-dirty]`; отказ: возможность уже есть; не хватает `requires` (список); версия генератора не равна версии штампа (подсказка: `go run …@V` или `upgrade`); рабочая копия git с изменениями (Review Focus 2).
- `upgrade [--to W]`: `W` не равна своей версии — запуск `go run <модуль>/cmd/go-platform@W upgrade`. Базу версии `V` даёт `render` этой версии: бинарник `go-platform@V` из каталога `GO_PLATFORM_BIN_DIR`, иначе `go run …@V`. Переименования — `renames.yaml`; удалённая возможность или новый `requires` — остановка до записи.
- `detach <имя>`; `check` — хеши файлов `platform` против штампа, без сети; код 1 и список при расхождении.
- Конфликты: список файлов, код 1; файлы с маркерами записаны.

Тесты на шаблонах-фикстурах `testdata/template-v1` и `-v2`: `add` равен `new` для каждой возможности настоящего шаблона (чистая генерация, без `go.sum`); `upgrade` v1 → v2 без конфликтов в нетронутом сервисе и в сервисе с закреплениями и версиями модулей выше шаблона; `upgrade` с правкой автора в файле `merge` сохраняет правку; `check` после правки файла `platform` — код 1.

## Этап 5. Выпуск

### Task 11: сквозной сценарий, документация, выпуск

- `test/e2e/run.sh` в чистом контейнере: `go run …/cmd/go-platform@<коммит> new` (база) → `add http` → `add postgres` → `add connect` → `add otel`; результат побайтно равен `new` с полным набором (кроме `go.sum`); правка автора в `feature_postgres.go` и `Taskfile.yml`, подъём закрепления `ci`; `upgrade` на версию-фикстуру (бинарник с другим значением `version.Version` и правкой шаблона) — без конфликтов.
- README (команды, формат `feature.yaml` и штампа, рецепт sqlc), CHANGELOG `0.1.0`, `docs/README.md`.
- Ревью ветки, исправления.
- Внешние действия — после подтверждения ведущей сессии: PR, слияние, настройки репозитория, выпуск `v0.1.0` workflow `release`.
- Хвосты: проба в `.scratch/probe` удалена; подстановка `TODO(ci v0.7.0)` удалена; `[Unreleased]` пуст; статус плана — «выполнен, выпуск `v0.1.0`»; отчёт ведущей сессии.
