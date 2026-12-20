# 0014. Генератор и шаблон: проверенный стек и уточнения дизайна

Статус: принято · 2026-12-21 · уточняет [0013](0013-template-features.md) и [дизайн шаблона и генератора](../superpowers/specs/2026-12-20-template-generator-design.md)

## Контекст

Дизайн оставил исполнителю точные сигнатуры, форму полей `Infra`, инструмент миграций и сверку с общим CI. До плана сервис с полным набором возможностей (`otel`, `http`, `connect`, `postgres`) собран вручную на выпущенных библиотеках и прогнан через задачи общего CI. Ниже — что проверено и что уточнено. Следующий агент эти пункты заново не проверяет, а сверяет только версии.

## Проверенные версии (2026-12-21)

Источники: `proxy.golang.org` (`@latest`, `.mod`), выпуски GitHub, исходники и README модулей платформы.

| Зависимость | Версия | Роль |
|---|---|---|
| `go-platform-core` | v0.5.0 | `lifecycle`, `config`, `buildinfo`, `logx`, `health` |
| `go-platform-httpserver` | v0.1.1 | debug-сервер (база), публичный сервер (`http`) |
| `go-platform-otelx` | v0.3.0 | `otel` |
| `go-platform-connect` | v0.1.0 | `connect` |
| `go-platform-pg` | v0.1.1 | `postgres`, `pgtest` |
| `go-platform-ci` | v0.6.0 | workflows, Taskfile, пресеты Renovate, инструменты |
| `connectrpc.com/connect/v2` | v2.2.0 | сгенерированный код и плагин `protoc-gen-connect-go` |
| `google.golang.org/protobuf` | v1.36.12 | сообщения и плагин `protoc-gen-go` |
| `github.com/jackc/pgx/v5` | v5.13.0 | драйвер; v6 нет |
| `github.com/jackc/tern/v2` | v2.4.3 (2026-08-23) | миграции |
| `go.yaml.in/yaml/v4` | v4.0.0 (2026-11-04, стабильный) | единственная зависимость генератора; без своих зависимостей |
| Go | директива `go 1.26.0`, сборка на 1.27.5 | политика N-1 |

Инструменты `buf` v1.76.0, `go-arch-lint` v1.19.3, `golangci-lint` v2.16.0, `gotestsum`, `ko`, `govulncheck` приходят из манифеста `ci` v0.6.0.

## Уточнения дизайна

### 1. Сборка без `app` в сигнатурах

`lifecycle.App` принимает хуки и значения времени только в `lifecycle.New`, а публичный сервер и его `Drain` появляются на третьем шаге, после кода автора. Поэтому `Infra` копит части приложения, а `App` создаётся последним:

```go
func addX(ctx context.Context, cfg *config.Config, in *Infra) error   // шаг 1
func wire(ctx context.Context, cfg *config.Config, in *Infra) error   // шаг 2, код автора
func serveX(ctx context.Context, cfg *config.Config, in *Infra) error // шаг 3, необязательна
```

- `in.Add(name, component, opts...)` — компонент; запуск в порядке `Add`, остановка в обратном.
- `in.Lifecycle(opts...)` — опции `lifecycle.App`. База ставит `WorkerPreset` (без паузы drain), `http` — `ServicePreset` поверх: пауза нужна только сервису за балансировщиком.
- `in.AtExit(fn)` — выполняется после остановки и при ошибке сборки, бюджет 5 с на функцию.
- Конфиг передаётся целиком: у `connect` своего поля нет, у базы их три.

Помощники лежат в `internal/bootstrap/infra.go` (класс `platform`), `Infra` встраивает их тип.

### 2. База — возможность, включённая всегда

`internal/bootstrap/feature_base.go` (класс `merge`): `buildinfo`, `logx`, `health`, debug-сервер. В штамп не пишется. Debug-сервер создаётся на первом шаге и добавляется первым: он останавливается последним, пробы отвечают до конца остановки. `bootstrap.go` (класс `service`) содержит `Main`, `Run` и `wire`.

### 3. Публичный сервер: накопитель маршрутов вместо `*http.ServeMux`

`in.HTTP` — тип из `feature_http.go`: `Handle(pattern, handler)`, `Use(...httpserver.Option)`, `Server()`. Сервер создаёт `serveHTTP`. Причины:

- `httpserver` определяет маршрут по собственному mux; вложенный mux на `/` дал бы `http.route="/"` для всех запросов;
- `connectx.Mount` принимает только `*httpserver.Server`;
- заголовки CORS протоколов Connect — опция `httpserver.New`, и `connect` передаёт её через `in.HTTP.Use` до создания сервера.

### 4. Телеметрия

`otel` вызывает `otelx.Setup` (глобальные провайдеры), регистрирует сброс через `in.AtExit(tel.Shutdown)` и `/metrics` через `in.Debug.Handle`. Телеметрия — не компонент `App`: сброс идёт и при ошибке сборки. Условие README `httpserver` (при CORS `Setup` — до первого `Handler` или `Start`) выполняется: цепочка сервера собирается в `Start`.

Проверено на пробе: `feature_postgres.go` побайтно одинаков с `otel` и без него; без `otel` в `go.mod` и в `go list -m all` нет `otelx` и клиента Prometheus.

### 5. `connect`

- Пример — `api/proto/ping/v1/ping.proto`; код генерируется в `internal/gen`; плагины `protoc` — директивы `tool` в `go.mod` сервиса (запрет директивы `tool` относится к библиотекам).
- `buf.yaml` и `buf.gen.yaml` лежат в корне: `proto-lint` общего CI запускается там. Директива `//go:generate buf generate` — в корневом `buf.go`.
- `go-arch-lint` с глубоким анализом считает внедрение обработчика в сгенерированную функцию `Register…` зависимостью `gen` от `transport`. Компоненту `gen` разрешены любые зависимости, а регистрация обработчиков живёт в пакете транспорта (`rpc.Register`), так что `bootstrap` сгенерированный код не импортирует.

### 6. `postgres`: миграции — tern, генератора запросов нет

- **tern v2.** Работает с `*pgx.Conn` — сигнатура совпадает с `pgtest.WithMigrate`; не нужен `database/sql`; в графе модулей нет gRPC. У goose v3.30.2 в `go.mod` перечислены драйверы его CLI (ClickHouse, YDB, gRPC), и они попали бы в граф модулей сервиса. golang-migrate и Atlas работают через `database/sql` или собственный формат.
- Последний выпуск tern — v2.4.3 от 2026-08-23, в `go.mod` — pgx v5, sprig, cobra (только CLI). Граф модулей пробы (`go list -m all`): tern не добавляет ни gRPC, ни драйверов `database/sql` (`lib/pq`, MySQL, SQLite, ClickHouse); `google.golang.org/grpc` в графе полного набора приходит от `otelx` (известное исключение) и testcontainers.
- Библиотека используется в `migrations/migrations.go` (`embed`, функция `Up`) и в интеграционном тесте адаптера. CLI для задач `migrate` и `migrate-new` ставит `platform-ci tool` по записи в `.platform-tools.yaml`: у выпуска tern есть файл сумм.
- Применение миграций при развёртывании в шаблон не входит: это часть дизайна развёртывания.
- **Генератор запросов в первую версию не входит.** У sqlc v1.31.1 в выпуске нет файла сумм, поэтому `platform-ci` может поставить его только сборкой из исходников (cgo, минуты). `pg` совместим с кодом sqlc; подключение — рецептом. Вернуться, когда у sqlc появится файл сумм или `ci` научится ставить инструмент без него.

### 7. Порядок шагов после чистой генерации

`go mod download` → `task generate` → `go mod tidy`. `go mod tidy` до генерации падает: пакета `internal/gen` ещё нет.

### 8. Собираемые файлы

Задачи, правила линтера, инструменты и правила слоёв собираются слиянием YAML-частей возможностей: словари сливаются вглубь, списки дописываются, разные скаляры по одному ключу — ошибка сборки. Ядро генератора форматов этих файлов не знает. В шаблонах `go-arch-lint` корневой пакет вендора и его подпакеты перечисляются отдельно: `pkg/**` корень не покрывает.

Собираемый файл всегда класса `platform`, а своё автор пишет в отдельном файле, который подключается поверх. Объявить собираемый файл классом `merge` нельзя: списки частей и правки автора в одном файле конфликтовали бы при каждом `add`. Два источника в `ci` v0.6.0 умеет только Taskfile (`Taskfile.yml` подключает `Taskfile.platform.yml`); для остальных трёх нужна доработка `ci` (находки 3–5 ниже).

| Собирается из частей (`platform`) | Файл автора | Кто сводит |
|---|---|---|
| `Taskfile.platform.yml` | `Taskfile.yml` (`merge`) | Task, `includes` |
| `.golangci.platform.yml` | `.golangci.local.yml` (`service`) | `platform-ci lint-config` → `.golangci.yml` |
| `.platform-tools.platform.yaml` | `.platform-tools.yaml` (шаблон не создаёт) | `platform-ci tool` |
| `.go-arch-lint.platform.yml` | `.go-arch-lint.local.yml` (шаблон не создаёт) | `platform-ci arch-config` → `.go-arch-lint.yml` |

Три нижние строки появляются в `ci` v0.7.0; шаблон `v0.1.0` закрепляет эту версию. Раздел 4 дизайна и пример `parts` в разделе 2 поправлены под эту раскладку: в дизайне `.golangci.local.yml` был классом `merge` и одновременно собираемым файлом.

### 9. CI самого репозитория

Репозиторий шаблона подключает `go-library.yml`: `go-service.yml` требует `.go-arch-lint.yml`, proto и образ, которых у генератора нет. Проверки раздела 8 дизайна — интеграционные тесты (`*_integration_test.go`), их выполняет задача `integration`.

### 10. Версия шаблона

Версия шаблона — константа в коде генератора, равная версии модуля; тест сверяет её с верхним разделом `CHANGELOG.md`. `debug.ReadBuildInfo` не подходит: при сборке из рабочей копии версии нет.

## Находки для `ci`

1. **Блокирует сервис без `connect`.** `task proto-lint` без `.proto` падает: `Failure: Module "path: "."" had no .proto files`. Задача `proto` в `go-service.yml` выполняется всегда. `proto-breaking` в том же случае пропускается. Нужен пропуск `proto-lint` без `.proto` и правка README («`buf.yaml` обязателен»).
2. В `taskfiles` нет задачи `generate`, только `generate-check`: каждый потребитель пишет её сам с обёртками `tool shims`.
3. `platform-ci lint-config` читает один локальный файл (`-local`): слоя платформы между эталоном и файлом автора нет.
4. `platform-ci tool` читает одно дополнение манифеста (`--overlay`).
5. `go-arch-lint` читает один файл и не умеет include; задача `arch-lint` не собирает его из частей.

## Последствия

- Сигнатуры в сгенерированных файлах отличаются от примеров дизайна (нет `app`, конфиг целиком); смысл трёх шагов сохранён.
- Формат `feature.yaml` получает поля для двух функций (`add`, `serve`), директив `tool` и частей собираемых файлов.
- Выпуск `v0.1.0` шаблона зависит от выпуска `ci` с исправлением находки 1 и с двумя источниками для линтера, инструментов и правил слоёв (находки 3–5).
