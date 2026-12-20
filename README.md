# go-platform-template

Генератор `go-platform` и шаблон Go-микросервиса, а также общие документы платформы: соглашения, архитектурные решения и исследования, на которых они стоят.

Генератор создаёт сервис из шаблона, добавляет в него технологии по одной и обновляет его до новой версии шаблона, сохраняя правки автора.

## Быстрый старт

Нужны Go 1.26+, git и [Task](https://taskfile.dev) 3.55+.

```sh
go run github.com/a1exv1/go-platform-template/cmd/go-platform@v0.1.3 new ./orders \
  --module github.com/acme/orders --with http
cd orders
git add -A && git commit -m "chore: create service from go-platform template"
SERVICE_NAME=orders go run ./cmd/orders
```

`new` создаёт репозиторий git (ветка `main`, без коммита) и печатает следующие шаги: переменные окружения из `.env.example`, первый коммит, проверки, запуск. Сервис сразу проходит задачи общего CI: `task lint test tidy-check generate-check arch-lint`.

## Команды

| Команда | Что делает |
|---|---|
| `new <каталог> --module <путь> [--name <имя>] [--with a,b]… [--ci github\|gitlab] [--offline] [--no-git]` | создаёт сервис; каталог должен быть пустым или отсутствовать. `--with` можно повторять. `--no-git` — не создавать репозиторий |
| `add <возможность>… [--with-requires] [--offline] [--allow-dirty]` | добавляет возможности в сервис |
| `upgrade [--to <версия>] [--offline] [--allow-dirty]` | обновляет сервис до версии шаблона |
| `detach <возможность> [--allow-dirty]` | замораживает файлы возможности: `add` и `upgrade` их не трогают |
| `check` | проверяет, что файлы платформы не изменены; сеть не нужна |
| `features` | показывает возможности шаблона, в каталоге сервиса — и их состояние |
| `render --stamp <файл> --out <каталог> [--owners <файл>]` | служебная: чистая генерация по штампу; её вызывает `upgrade` другой версии |
| `version` | версия шаблона |

`add`, `upgrade`, `detach`, `check` и `features` работают в текущем каталоге; другой каталог — флаг `--dir`. Код выхода: 0 — успех, 1 — ошибка или конфликты слияния, 2 — неверный вызов.

В сервисе длинную команду набирать не нужно — у него есть задачи, которые сами запускают генератор нужной версии:

```sh
task features            # возможности шаблона и их состояние в сервисе
task add -- postgres     # добавить возможность (генератор версии из .platform.yaml)
task upgrade             # обновить до последней версии шаблона; до заданной — task upgrade TO=vX.Y.Z
task platform-check      # файлы платформы не изменены
```

Без задач: генератор запускают той версии, из которой создан сервис (`go run github.com/a1exv1/go-platform-template/cmd/go-platform@<версия из .platform.yaml> add …`), а обновляет сервис генератор новой версии (`go run …@vX.Y.Z upgrade`).

### Возможности

| Имя | Что даёт | Требует |
|---|---|---|
| `base` (всегда) | `lifecycle`, конфигурация из окружения, логгер, пробы, debug-сервер, слои, CI, Renovate | — |
| `otel` | провайдеры `otelx`, `/metrics` на debug-сервере | — |
| `http` | публичный сервер `httpserver`; маршруты — `in.HTTP.Handle` | — |
| `connect` | Connect, gRPC и gRPC-Web через `connectx`, генерация из proto (`buf`), `grpc.health.v1` | `http` |
| `postgres` | `pg`, миграции tern, тестовая база `pgtest` | — |

Невыбранная возможность не оставляет в сервисе ни файлов, ни модулей.

### Что происходит при `add` и `upgrade`

Обе команды — трёхстороннее слияние между двумя чистыми генерациями: «базой» (из чего сервис создан) и «новым» (чем он должен стать). Что происходит с файлом, решает его класс:

| Класс | Примеры | При `add` и `upgrade` |
|---|---|---|
| `platform` | `*_gen.go`, `internal/bootstrap/infra.go`, `*.platform.yml` | перезаписывается; править нельзя — проверяет `check` |
| `merge` | `internal/bootstrap/feature_*.go`, `Taskfile.yml`, файлы CI, `.gitignore` | `git merge-file`: правки автора сохраняются |
| `service` | `bootstrap.go`, `config.go`, код примеров, `README.md` | создаётся один раз, дальше не трогается |

- Директива `go`, версии модулей в `go.mod` и версия общего CI (`?ref=`, `@`, `#`) — нижние границы: версия, которую поднял Renovate, не понижается и не даёт конфликта.
- Изменения считаются целиком и записываются после всех проверок. Новый файл шаблона любого класса на месте файла автора — отказ до записи. Символическая ссылка на пути записи — тоже отказ.
- Конфликт слияния — результат, а не ошибка: файл с маркерами записан, команда печатает список и возвращает код 1.
- `add`, `upgrade` и `detach` требуют, чтобы сервис был под git и без незакоммиченных изменений: так правки генератора видны в `git diff` и отменяются. Флаг `--allow-dirty` снимает проверку. Вне git отката нет: с этим флагом команда каждый раз печатает предупреждение.
- После записи команды выполняют `go mod download`, `task generate` и `go mod tidy`. Флаг `--offline` эти шаги пропускает и печатает их.
- В файлах платформы нет ничего, что обновляет Renovate. Версии инструментов платформы (tern в `.platform-tools.platform.yaml`) приходят с версией шаблона. Нужна новее — добавьте в свой `.platform-tools.yaml` запись с тем же `name`: она перекрывает запись платформы, и её Renovate обновляет.
- `detach` — способ сказать «мой `feature_postgres.go` далеко ушёл от шаблона»: поле в `Infra`, вызов и модуль остаются, файлы возможности и версии её модулей больше не обновляются. Команды удаления возможности нет: её файлы и запись в `.platform.yaml` убирают руками.

### Штамп `.platform.yaml`

```yaml
# Пишет go-platform. Руками не редактируется.
template: v0.1.3
module: github.com/acme/orders
name: orders
ci: github
features:
  - name: http
  - name: postgres
    detached: true
platform_files:
  internal/bootstrap/features_gen.go: <sha256>
```

Возможности записаны в порядке сборки; `base` не пишется. `platform_files` — хеши файлов класса `platform` для команды `check`.

## Устройство шаблона

Данные шаблона лежат в `template/` и встроены в генератор: версия генератора целиком определяет результат. Возможность — каталог `template/features/<имя>/`: описание `feature.yaml`, дерево файлов `files/` и части собираемых файлов `parts/`. Ядро генератора (`internal/`) читает описания и о технологиях ничего не знает: новая возможность не требует правки кода.

```yaml
# template/features/postgres/feature.yaml
name: postgres
summary: PostgreSQL через go-platform-pg, миграции tern, тестовая база pgtest
requires: []            # без каких возможностей эта не работает
after: [otel]           # только порядок: если возможность выбрана, эта идёт после неё
conflicts: []
modules:                # модули, которые файлы возможности импортируют напрямую; нижние границы
  - github.com/a1exv1/go-platform-pg v0.1.1
tools: []               # пакеты для директив tool в go.mod
add: addPostgres        # функция первого шага сборки
serve: ""               # функция третьего шага; необязательна
provides:               # поля структуры Infra
  - name: DB
    type: "*pg.DB"
    import: {path: github.com/a1exv1/go-platform-pg, name: pg}
config:                 # поля структуры конфигурации
  - name: Postgres
    type: pg.Config
    import: {path: github.com/a1exv1/go-platform-pg, name: pg}
    envPrefix: PG_
files:
  - {path: internal/bootstrap/feature_postgres.go, owner: merge}   # platform | service | merge
parts:                  # путь собираемого файла платформы → часть
  Taskfile.platform.yml: parts/Taskfile.yml
notes:                  # что дописать автору; печатают new и add
  - "задайте PG_HOST, PG_DATABASE, PG_USER и PG_PASSWORD"
```

Правила:

- Файл дерева лежит в `files/<путь>.tmpl`; `__name__` в пути — имя сервиса; необязательное поле `ci: github|gitlab` оставляет файл только для этого хостинга.
- Разделители шаблона — `<%` и `%>`. Шаблон файла видит `.Module`, `.Name`, `.CI`, `.Template` и `.Vars` (из `template/template.yaml`), но не набор возможностей: текст файла от него не зависит.
- Возможности не пересекаются по файлам. Вклад в общий файл — только через `parts`: части сливаются как YAML (словари вглубь, списки дописываются), собранный файл — класса `platform`, а своё автор пишет в парном файле (`Taskfile.yml`, `.golangci.local.yml`, `.platform-tools.yaml`, `.go-arch-lint.local.yml`).
- Список возможностей и структура конфигурации (`features_gen.go`) и `go.mod` строятся по шаблонам из `template/gen/`.
- Строки с версией, которую в сервисе двигает Renovate, описаны в `template/pins.yaml`; переименования возможностей между версиями — в `template/renames.yaml`.

Сборка сервиса в `internal/bootstrap` идёт в три шага: `buildInfra` (функции `addX` возможностей создают ресурсы и кладут их в `Infra`), `wire` (код автора), `serveInfra` (функции `serveX` завершают запуск). Решения — в [дизайне](docs/superpowers/specs/2026-12-20-template-generator-design.md) и [ADR 0014](docs/adr/0014-generator-verified-stack.md).

### Рецепт: sqlc

Генератора запросов в шаблоне нет: у выпусков sqlc нет файла контрольных сумм, и общий CI не может поставить его проверяемо (ADR 0014). `go-platform-pg` с кодом sqlc совместим: в `sqlc.yaml` укажите `sql_package: pgx/v5`, а сгенерированному `New` передавайте `db.Executor(ctx)` — запрос попадёт в транзакцию use case. Каталог сгенерированного кода добавьте в `.go-arch-lint.local.yml` как компонент адаптера.

## Разработка

```sh
task lint test tidy-check     # быстрые проверки
task test-integration         # сгенерированные сервисы проходят задачи общего CI; нужны сеть и docker
task e2e                      # сквозной сценарий в чистом контейнере — условие выпуска
task fixture                  # пересоздать tests/service-http после правки шаблона
```

Интеграционные тесты генерируют базу, каждую возможность поверх базы и полный набор, прогоняют каждое дерево через `task lint test test-integration tidy-check generate-check arch-lint vuln` и запускают собранный сервис. `tests/service-http` — сгенерированный сервис без `connect`: CI репозитория прогоняет его через весь `go-service.yml` общего CI, а тест сверяет его с генератором. Renovate этот каталог не обновляет (правило в `renovate.json`): версии в нём меняются только вместе с шаблоном, командой `task fixture`. Инварианты «`add` равен `new`», «текст возможности не зависит от набора», детерминированность и `upgrade` на шаблонах-фикстурах проверяют обычные тесты.

## Что здесь лежит

- [Соглашения платформы](docs/platform/conventions.md) — правила для всех репозиториев `go-platform-*`. Единственный экземпляр: остальные репозитории ссылаются сюда.
- [Решения (ADR)](docs/adr/) — почему правила такие.
- [Исследования](docs/research/) — материалы, на которых основаны решения.
- [Указатель документов](docs/README.md).

## Репозитории платформы

| Репозиторий | Назначение |
|---|---|
| [go-platform-core](https://github.com/a1exv1/go-platform-core) | ядро: `lifecycle`, `health`, `config`, `buildinfo`, `logx` |
| [go-platform-otelx](https://github.com/a1exv1/go-platform-otelx) | телеметрия: провайдеры OpenTelemetry, обработчик метрик Prometheus |
| [go-platform-httpserver](https://github.com/a1exv1/go-platform-httpserver) | HTTP-сервер: остановка, цепочка middleware, debug-сервер |
| [go-platform-connect](https://github.com/a1exv1/go-platform-connect) | адаптер Connect к `httpserver` |
| [go-platform-pg](https://github.com/a1exv1/go-platform-pg) | PostgreSQL: пул pgx, транзакции, тестовые хелперы |
| [go-platform-ci](https://github.com/a1exv1/go-platform-ci) | общий CI, эталон линтера, пресеты Renovate |

## Лицензия

[MIT](LICENSE).
