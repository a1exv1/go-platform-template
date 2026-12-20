# Prior art: Go-фреймворки, service chassis и «platform kits» — что их история говорит о дизайне новой модульной платформы

Состояние на 18 декабря 2026. Цифры по звёздам, релизам, архивации, числу `go.mod` и прямым зависимостям сняты в этот день через GitHub API (первичный источник). Звёзды — сигнал внимания, а не использования в продакшене. Поле `pushed_at` у GitHub обновляется и ботами, поэтому для «мёртвых» проектов отдельно указана дата последнего коммита в основную ветку.

## 1. Обзор проектов: раскладка модулей, способ замены компонентов, статус

### Takeaway
Живые и растущие фреймворки (Kratos, go-zero, GoFr, GoFrame, CloudWeGo, Watermill) пришли к одной схеме: небольшое ядро с контрактами плюс интеграции в отдельных Go-модулях (`contrib/` в том же репозитории или отдельная организация `*-contrib`). Ближайший по духу конкурент — Kratos v3 (июнь 2026): он перевёл логирование на `log/slog`, вынес OTel и JWT в contrib и сократил прямые зависимости ядра до 11.

### Cited Findings

Сводная таблица (GitHub API, 2026-12-18):

| Проект | Звёзды | Последний релиз | Модулей `go.mod` в репо | Статус |
|---|---|---|---|---|
| go-kratos/kratos | 26 063 | v3.0.0, 2026-06-26 | 29 (ядро + CLI + 24 contrib) | активен |
| zeromicro/go-zero | 33 478 | v1.11.0, 2026-11-15 | 2 (ядро + goctl) | активен |
| go-kit/kit | 27 385 | v0.13.0, 2023-08-25 | 1 | не архивирован, фактически заморожен |
| uber-go/fx | 7 738 | v1.24.0, 2025-05-13 | 4 (1 рабочий) | не архивирован, активность низкая |
| micro/go-micro | 23 081 | v6.18.0, 2026-11-23 | 6 (1 рабочий) | активен, сменил позиционирование |
| encoredev/encore | 12 862 | ночные сборки v2.1.0 | — | активен, коммерческая платформа |
| goadesign/goa | 6 123 | v3.38.0, 2026-12-18 | 2 | активен |
| gofr-dev/gofr | 20 748 | v1.66.0, 2026-12-17 | 35 (ядро + 29 datasource/экспортёров) | активен, релизы почти еженедельно |
| ThreeDotsLabs/watermill | 9 992 | v1.5.3, 2026-08-25 | ядро + адаптеры в отдельных репозиториях | активен |
| ServiceWeaver/weaver | 4 806 | v0.24.3, 2024-07-12 | — | архивирован |
| dapr/go-sdk | 477 | v1.16.0, 2026-10-22 | 4 | активен (dapr/dapr — 26 250 звёзд) |
| cloudwego/kitex | 8 084 | v0.16.4, 2026-10-10 | 2 | активен |
| cloudwego/hertz | 7 419 | v0.10.6, 2026-08-06 | 2 | активен |
| go-goyave/goyave | 1 788 | v5.12.7, 2026-10-30 | 1 | активен, нишевой |
| gogf/gf (GoFrame) | 13 338 | v2.10.7, 2026-12-07 | 33 (ядро + contrib) | активен |
| go-chassis/go-chassis | 2 726 | v2.8.0, 2025-12-31 | 1 | редкие релизы (предыдущий — 2022-09) |
| douyu/jupiter | 4 570 | v0.11.21, 2025-10-20 | — | вялая активность |
| nytimes/gizmo | 3 767 | v1.3.6, 2020-08-25 | 2 | maintenance mode с апреля 2021 |
| lileio/lile | 1 491 | — | — | последний push 2023-07 |
| monzo/typhon | 787 | v1.1.10, 2024-09-23 | 1 | поддерживается, развивается медленно |
| ardanlabs/service | 4 147 | релизов нет | 1 | активен (стартовый набор, не библиотека) |
| grafana/dskit | 588 | — | 1 | активен, используется в Mimir/Loki/Tempo |
| google/go-cloud (Go CDK) | 9 940 | — | — | активен |
| google/wire | 14 370 | — | — | архивирован, «no longer maintained» |

Раскладка и механизм замены по проектам:

- **Kratos.** Один репозиторий, 29 модулей: корневой, три CLI/генератора и 24 модуля в `contrib/` (config: apollo, consul, etcd, kubernetes, nacos, polaris; registry: 9 реализаций; middleware: jwt, oauth2, validate; otel; encoding; errortracker/sentry; transport/mcp). — [go-kratos/kratos](https://github.com/go-kratos/kratos)
- Прямые зависимости ядра Kratos v3: fsnotify, go-playground/form, google/uuid, gorilla/mux, gorilla/websocket, x/sync, genproto (api, rpc), grpc, protobuf, yaml.v3. — [go.mod](https://github.com/go-kratos/kratos/blob/main/go.mod)
- Контракт жизненного цикла Kratos — интерфейс из двух методов: `type Server interface { Start(context.Context) error; Stop(context.Context) error }`. Приложение собирается вручную: `kratos.New(kratos.Name(...), kratos.Server(httpSrv, grpcSrv))`. — [transport/transport.go](https://github.com/go-kratos/kratos/blob/main/transport/transport.go), [README](https://github.com/go-kratos/kratos)
- Kratos v3 описывает себя так: «small, explicit APIs for transport, middleware, registry, configuration, logging, encoding, and code generation», «Standard-library `log/slog` based logging with OpenTelemetry extensions in contrib packages». — [README](https://github.com/go-kratos/kratos)
- Цель v3, заявленная в proposal (открыт 2026-05-10): «clean up historical design issues accumulated in v2, reduce coupling between the framework and specific external dependencies, and align with newer standards in the Go ecosystem». В списке работ: собственный интерфейс логгера заменён фасадом над `slog`, OTel подключается через contrib, JWT вынесен в contrib, зависимость от `aegis` убрана, `dario.cat/mergo` убран. — [issue #3820](https://github.com/go-kratos/kratos/issues/3820)
- Миграция v2→v3 требует смены путей импорта на `/v3` у ядра и у каждого contrib-модуля, перевода логирования на `*slog.Logger` и перегенерации кода. — [v2-to-v3.md](https://github.com/go-kratos/kratos/blob/main/docs/migration/v2-to-v3.md)
- Шаблон сервиса Kratos — отдельный репозиторий `kratos-layout` (504 звезды) с каталогами `api/`, `cmd/server`, `configs`, `internal/{biz,conf,data,server,service}`; создаётся командой `kratos new`. — [kratos-layout](https://github.com/go-kratos/kratos-layout)
- **go-zero.** Два модуля на весь репозиторий (ядро и `goctl`). Прямые зависимости ядра включают etcd client, `k8s.io/client-go`, mongo-driver, go-redis, mysql, pgx, OTel SDK с экспортёрами, prometheus, pyroscope, MCP SDK. — [go.mod](https://github.com/zeromicro/go-zero/blob/master/go.mod)
- go-zero строится вокруг генератора `goctl` и собственного DSL `.api`; заявляет «builtin chained timeout control, concurrency control, rate limit, adaptive circuit breaker, adaptive load shedding, even no configuration needed». Расширения лежат в `zero-contrib` (216 звёзд). — [README](https://github.com/zeromicro/go-zero), [zero-contrib](https://github.com/zeromicro/zero-contrib)
- **GoFr.** Создан 2023-10-24, 20 748 звёзд за три года, в CNCF Landscape. Позиционирование: «An Opinionated Microservice Development Framework» с фокусом на Kubernetes и «out-of-the-box observability». Точка входа — `gofr.New()`; зависимости достаются через контекст фреймворка. — [README](https://github.com/gofr-dev/gofr)
- Ядро GoFr напрямую зависит от mysql, lib/pq, go-redis, kafka-go, Google Pub/Sub, MQTT, graphql-go, modernc sqlite, grpc, OTel SDK. Более новые источники данных (mongo, cassandra, clickhouse, pgx, nats, sqs, s3 и др.) вынесены в 29 отдельных модулей под `pkg/gofr/datasource/`. — [go.mod](https://github.com/gofr-dev/gofr/blob/development/go.mod), [дерево репозитория](https://github.com/gofr-dev/gofr/tree/development/pkg/gofr/datasource)
- **go-kit.** Один модуль; прямые зависимости: aws-sdk-go v1 и v2, casbin, consul, etcd v2 и v3, zookeeper, nats-server, opentracing, opencensus, zipkin, logrus, zap, hystrix-go, influxdb1-client. — [go.mod](https://github.com/go-kit/kit/blob/master/go.mod)
- Цели go-kit: «Pluggable serialization and transport», «Operate within existing infrastructures — no mandates for specific tools or technologies». Не-цели: «Having opinions on operational concerns: deployment, configuration, process supervision, orchestration». — [README](https://github.com/go-kit/kit)
- **Fx.** «Fx is a dependency injection system for Go», «the backbone of nearly all Go services at Uber». Строгий SemVer v1. Прямые зависимости: dig, zap, multierr, x/sys. — [README](https://github.com/uber-go/fx), [go.mod](https://github.com/uber-go/fx/blob/master/go.mod)
- **go-micro.** «Each component uses a Go interface with a default implementation that can be replaced». Один рабочий модуль; прямые зависимости ядра: consul, etcd, nats-server, rabbitmq, redis, mysql, pgx, lib/pq, sqlite3, zap, OTel. Текущая версия — v6, требуется Go 1.26+. — [README](https://github.com/micro/go-micro), [go.mod](https://github.com/micro/go-micro/blob/master/go.mod)
- **Encore.** Лицензия MPL-2.0. README: «The agentic development platform for building distributed systems in your own cloud»; инфраструктура объявляется в коде приложения; развёртывание в свой AWS/GCP через Encore Platform требует платного тарифа. SDK есть для TypeScript, Python, Rust, Go. — [README](https://github.com/encoredev/encore)
- **Goa.** Design-first DSL с генерацией кода; расширения — в `goadesign/plugins` (69 звёзд), наблюдаемость — в `goadesign/clue` (76 звёзд). Релизы в декабре 2026 идут несколько раз в месяц. — [goa](https://github.com/goadesign/goa), [plugins](https://github.com/goadesign/plugins), [clue](https://github.com/goadesign/clue)
- **Watermill.** Ядро с интерфейсами Publisher/Subscriber в одном репозитории; каждый брокер — отдельный репозиторий: `watermill-kafka`, `watermill-amqp`, `watermill-nats`, `watermill-sql`, `watermill-redisstream`, `watermill-googlecloud`, `watermill-aws`, `watermill-jetstream`, `watermill-sqlite` и др. — [организация ThreeDotsLabs](https://github.com/ThreeDotsLabs)
- **wild-workouts-go-ddd-example** — 6 510 звёзд: это пример приложения, а не библиотека. — [репозиторий](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example)
- **CloudWeGo.** Kitex и Hertz держат по два модуля в основном репозитории; расширения живут в отдельных организациях: `hertz-contrib` (37 публичных репозиториев) и `kitex-contrib` (28). — [hertz-contrib](https://github.com/hertz-contrib), [kitex-contrib](https://github.com/kitex-contrib)
- **GoFrame.** 33 модуля: ядро плюс `contrib/` с драйверами БД (13 штук), config, registry, метриками OTel, redis. — [gogf/gf](https://github.com/gogf/gf)
- **Goyave.** «opinionated all-in-one Golang web framework focused on REST APIs»; цель — «all-in-one package with no setup friction», при этом «Stay open and hackable despite being opinionated». Один модуль. — [README](https://github.com/go-goyave/goyave)
- **Dapr.** Переносимость достигается не Go-интерфейсами, а sidecar-процессом; Go SDK — клиент к нему. — [dapr/go-sdk](https://github.com/dapr/go-sdk), [dapr/dapr](https://github.com/dapr/dapr)
- **Go CDK.** «stable, idiomatic interfaces for common uses like storage and databases. Think `database/sql` for cloud products»; выбор реализации — по схеме URL (`blob.OpenBucket(ctx, "s3://my-bucket")`). — [README](https://github.com/google/go-cloud)

Что реально опубликовали компании:

- **Monzo: typhon** — «a wrapper around Go's net/http library that we use at Monzo to build RPC servers and clients»; middleware оформлены как «filters». Рядом лежат `monzo/terrors` (ошибки, 89 звёзд) и `monzo/slog` (логирование, 50 звёзд). — [typhon](https://github.com/monzo/typhon), [terrors](https://github.com/monzo/terrors), [monzo/slog](https://github.com/monzo/slog)
- Monzo держит все сервисы в одном монорепозитории; это вместе с проверками в CI позволяет принудительно обновлять общие библиотеки сразу в 2800 сервисах. — [Monzo: How we run migrations across 2800 microservices](https://monzo.com/blog/how-we-run-migrations-across-2800-microservices)
- **Grafana: dskit** — «utilities that are useful for building distributed services», в том числе «A services model, to manage start-up and shut-down», пакеты `modules`, `server`, `middleware`, `signals`, `tracing`. Собран из кода Mimir, Loki, Tempo, Pyroscope. — [grafana/dskit](https://github.com/grafana/dskit)
- **Uber:** Fx (DI и жизненный цикл), `uber-go/config` (479 звёзд), zap, `yarpc-go` (446 звёзд), `tchannel-go` (513 звёзд). — [fx](https://github.com/uber-go/fx), [config](https://github.com/uber-go/config), [yarpc-go](https://github.com/yarpc/yarpc-go)
- **NYTimes: gizmo** — «Standardized configuration and logging», «Health check endpoints»; в README: «As of late April, 2021 Gizmo has been placed in maintenance mode». — [nytimes/gizmo](https://github.com/nytimes/gizmo)
- **Beat: patron** — «framework for creating microservices», 127 звёзд, активен. — [beatlabs/patron](https://github.com/beatlabs/patron)
- **Outreach: gobox** — «A collection of libraries that are useful for implementing Go services», 11 звёзд; README несёт метку «Generated via Bootstrap» и блоки шаблонизатора Stencil, то есть репозитории компании генерируются и обновляются из шаблона. — [getoutreach/gobox](https://github.com/getoutreach/gobox)
- **Infoblox: atlas-app-toolkit** — 101 звезда, активен. — [репозиторий](https://github.com/infobloxopen/atlas-app-toolkit)
- **Weaveworks: common** — 133 звезды, последний push 2023-11. — [weaveworks/common](https://github.com/weaveworks/common)
- **Pace: bricks** — «A standard library for microservices», 178 звёзд. — [pace/bricks](https://github.com/pace/bricks)
- **Cloudflare, Sourcegraph, HashiCorp, Tailscale** опубликовали не chassis, а точечные библиотеки: `cloudflare/tableflip` (3 229 звёзд), `sourcegraph/conc` (10 428), `sourcegraph/log` (13), `hashicorp/go-hclog` (350), `hashicorp/go-metrics` (1 586), `hashicorp/go-plugin` (6 146). — [tableflip](https://github.com/cloudflare/tableflip), [conc](https://github.com/sourcegraph/conc), [sourcegraph/log](https://github.com/sourcegraph/log), [go-hclog](https://github.com/hashicorp/go-hclog), [go-metrics](https://github.com/hashicorp/go-metrics), [go-plugin](https://github.com/hashicorp/go-plugin)
- **Mercari, Grab, Lyft:** найдены только узкие библиотеки (`mercari/go-circuitbreaker`, 383 звезды, push 2022; `mercari/grpc-http-proxy`, push 2023; `lyft/gostats`, 58 звёзд; `grab/async`, 30 звёзд). Репозитория `mercari/go-grpc-kit` не существует. — [go-circuitbreaker](https://github.com/mercari/go-circuitbreaker), [gostats](https://github.com/lyft/gostats), [grab/async](https://github.com/grab/async)

### Inferences
- Корпоративные «chassis», выложенные как есть, почти не набирают внешнюю аудиторию: typhon — 787 звёзд за 11 лет, patron — 127, gobox — 11, dskit — 588. Аудиторию набирают либо точечные библиотеки (conc, tableflip, go-plugin), либо фреймворки с генератором, документацией и сообществом (Kratos, go-zero, GoFr).
- Наборы «ядро в одном модуле со всеми интеграциями» (go-kit, go-micro, go-zero, ядро GoFr) тянут в `go.mod` потребителя десятки тяжёлых зависимостей. Проекты, которые развиваются сейчас, уходят от этого: Kratos v3 вычищал ядро отдельным мажорным релизом, GoFr выносит новые источники данных в отдельные модули.
- Два работающих способа размещения адаптеров: много модулей в одном репозитории (Kratos, GoFrame, GoFr) и отдельные репозитории/организация (Watermill, CloudWeGo). Первый проще согласованно релизить, второй позволяет адаптерам иметь разных владельцев и темп.
- Цена многомодульности видна на миграции Kratos v3: путь `/v3` пришлось менять у ядра и у каждого contrib-модуля одновременно.

### Gaps
- Не проверено, использует ли `kratos-layout` в декабре 2026 по-прежнему `google/wire` для сборки зависимостей. До середины 2026 использовал; Wire при этом архивирован.
- Число реальных продакшен-пользователей ни по одному проекту из первичных источников не получено; есть только звёзды и заявления в README.
- Внутренние платформы Lyft, Grab, Mercari, Cloudflare в виде открытого chassis не найдены. Это отсутствие результата поиска, а не доказательство отсутствия.
- Документация Fx (uber-go.github.io/fx) не загрузилась; утверждения о Fx взяты только из README и `go.mod`.

## 2. Кто умер или застыл и почему

### Takeaway
Причины повторяются: ядро-монолит с десятками интеграций, которое некому сопровождать (go-kit, gizmo); ломающие мажорные версии и смена лицензии и позиционирования (go-micro); требование переписать приложение под модель фреймворка (Service Weaver); зависимость от одного спонсора или одного мейнтейнера (Wire, go-kit).

### Cited Findings
- **Service Weaver.** Объявление мейнтейнеров в README: «we realized that it was hard for users to adopt Service Weaver directly since it required rewriting large parts of existing applications. Therefore, Service Weaver did not see much direct use»; maintenance mode с 5 декабря 2024, заморозка и архивация — 6 июня 2025. Репозиторий архивирован. — [ServiceWeaver/weaver](https://github.com/ServiceWeaver/weaver)
- **go-kit.** Последний релиз v0.13.0 — 2023-08-25, предыдущий v0.12.0 — 2021-09-23. Коммитов в основную ветку: 46 за 2019, 86 за 2021, 4 за 2023, 1 за 2024, 0 за 2025, 0 за 2026. Последний коммит — 2024-03-13. Репозиторий не архивирован. — [releases](https://github.com/go-kit/kit/releases), [commits](https://github.com/go-kit/kit/commits/master)
- В go-kit открыты без движения issue «Drop AWS SDK for Go v1 and upgrade to v2 before EOL» (2025-02-17) и «Update usage of deprecated io/ioutil library» (2024-05-13). — [#1303](https://github.com/go-kit/kit/issues/1303), [#1292](https://github.com/go-kit/kit/issues/1292)
- В `go.mod` go-kit остаются opentracing и opencensus (оба заменены OpenTelemetry), etcd client v2, aws-sdk-go v1. — [go.mod](https://github.com/go-kit/kit/blob/master/go.mod)
- Пакет логирования go-kit был вынесен в отдельный модуль `go-kit/log`; его последний релиз v0.2.1 — 2022-05-14. — [go-kit/log](https://github.com/go-kit/log)
- **go-micro.** Мажорные версии: v2.0.0 — 2020-01-30, v3.0.0 — 2021-01-20, v4.0.0 — 2021-10-12, v5.0.0 — 2024-06-04, v6.0.0 — 2026-06-18. — [releases](https://github.com/micro/go-micro/releases)
- История файла LICENSE go-micro: 2024-06-04 «Update LICENSE (#2712)» — в теге v5.0.0 лежит текст Business Source License; 2024-07-07 — «Revert license to Apache 2». Сейчас Apache-2.0. — [история LICENSE](https://github.com/micro/go-micro/commits/master/LICENSE), [LICENSE в v5.0.0](https://github.com/micro/go-micro/blob/v5.0.0/LICENSE)
- Ранее проект переименовывался в Nitro, а go-micro v2 и плагины уходили в архив `micro-community`; плагины Nitro описаны как пригодные только в рамках лицензии Polyform Shield. — [micro-community/nitro](https://github.com/micro-community/nitro)
- Micro 3.0 автор описывал как переход от Go-фреймворка к отдельному серверу и хостинг-платформе M3O. — [dev.to: Micro 3.0](https://dev.to/m3o/micro-3-0-m3o-is-a-platform-for-cloud-native-development-49on)
- В декабре 2026 go-micro описывает себя как «framework for building applications with services and agents»: агенты, MCP-шлюз, `micro chat`. Плагины в `go-micro/plugins` (119 звёзд) не обновлялись с 2025-05. — [README](https://github.com/micro/go-micro), [go-micro/plugins](https://github.com/go-micro/plugins)
- **Gizmo.** Maintenance mode с конца апреля 2021; последний релиз v1.3.6 — 2020-08-25. — [nytimes/gizmo](https://github.com/nytimes/gizmo)
- **Wire.** README: «This project is no longer maintained. If you wish to update or extend wire, please do so in a fork». Архивирован. — [google/wire](https://github.com/google/wire)
- **Fx.** Последний релиз v1.24.0 — 2025-05-13; последний коммит в master — 2025-12-27 (исправление опечаток в документации). `uber-go/dig` — последний push 2025-05-13. Оба не архивированы. — [fx releases](https://github.com/uber-go/fx/releases), [dig](https://github.com/uber-go/dig)
- **Прочие застывшие:** `lileio/lile` (push 2023-07), `revel/revel` (push 2023-10), `rookie-ninja/rk-boot` (push 2024-10), `alibaba/IOC-golang` (push 2023-06), go-spring (репозиторий переименован в `go-spring-rip/spring-core` и архивирован). — [lile](https://github.com/lileio/lile), [revel](https://github.com/revel/revel), [rk-boot](https://github.com/rookie-ninja/rk-boot), [IOC-golang](https://github.com/alibaba/IOC-golang), [spring-core](https://github.com/go-spring-rip/spring-core)
- **go-chassis:** между v2.7.0 (2022-09-23) и v2.7.1 (2025-12-31) прошло больше трёх лет. — [releases](https://github.com/go-chassis/go-chassis/releases)
- Encore в 2026 сместил акцент: SDK для четырёх языков, слоган про «agentic development platform», «Keep the framework you use for HTTP». — [README](https://github.com/encoredev/encore)

### Inferences
- go-kit не закрывали официально: он остановился. Его единый модуль привязан к устаревшим SDK (opentracing, opencensus, etcd v2, AWS SDK v1), и обновить их без ломающего релиза нельзя. Это прямое следствие того, что адаптеры не были отдельными модулями со своим жизненным циклом.
- go-micro демонстрирует стоимость нестабильности: пять мажорных версий за шесть лет, поглощение платформой, переименование, месяц под BSL, затем разворот к AI-агентам. Звёзды остались, но доверие как к основе для сервисов подорвано — оценка по совокупности фактов, прямых опросов не найдено.
- Service Weaver — самый чистый урок от самих авторов: фреймворк, который требует перестроить приложение вокруг себя, не внедряется в существующие кодовые базы даже при поддержке Google.
- Fx стабилен, но почти не развивается вне Uber: год без содержательных коммитов. Проект с единственным корпоративным владельцем живёт ровно столько, сколько он нужен владельцу.
- И go-micro, и GoFr, и Encore в 2026 добавили LLM/MCP/агентов. Это либо погоня за вниманием, либо реальный спрос; данных, чтобы различить, нет.

### Gaps
- Публичного заявления Питера Бургона или других мейнтейнеров go-kit о прекращении разработки не найдено. Интервью Sourcegraph «Peter Bourgon on the history of Go kit and what's next» по старому адресу отдаёт 404.
- Причины архивации Wire мейнтейнеры в README не объясняют.
- Причины и точная дата закрытия хостинга M3O из первичных источников не получены.

## 3. Скепсис Go-сообщества к фреймворкам и что он значит для принятия платформы

### Takeaway
Скепсис реален, но направлен против «магии» и захвата структуры приложения, а не против общих библиотек. Одновременно официальный опрос Go показывает неудовлетворённый спрос ровно на то, что даёт платформа: главная жалоба разработчиков — как убедиться, что код следует лучшим практикам, третья — как найти заслуживающие доверия модули.

### Cited Findings
- Go Developer Survey 2025 (опубликован 2026-01-21, 5 379 ответов в анализе): главные фрустрации — «Ensuring code follows best practices / Go idioms» (33%), отсутствие возможностей из других языков (28%), «Finding trustworthy Go modules and packages» (26%). Респонденты просили больше официальных рекомендаций, в том числе о структуре проекта. — [go.dev/blog/survey2025](https://go.dev/blog/survey2025)
- Там же: 55% респондентов делают и CLI, и API-сервисы; более трети — инструменты облачной инфраструктуры; 96% развёртывают на Linux, включая контейнеры. — [go.dev/blog/survey2025](https://go.dev/blog/survey2025)
- По данным JetBrains за 2025 год Gin используют 48% Go-разработчиков (41% в 2020), Gorilla — 17%, Echo — 16%, Fiber — 11%. Цифры получены из выдачи поиска: сама страница отдала 403. — [JetBrains: Go Ecosystem in 2025](https://blog.jetbrains.com/go/2025/11/10/go-language-trends-ecosystem-2025/)
- Звёзды как косвенный сигнал: gin — 89 731, fiber — 41 080, echo — 32 925, chi — 23 297, pgx — 14 571, sqlc — 18 623, connect-go — 4 188. — [gin](https://github.com/gin-gonic/gin), [fiber](https://github.com/gofiber/fiber), [echo](https://github.com/labstack/echo), [chi](https://github.com/go-chi/chi), [pgx](https://github.com/jackc/pgx), [sqlc](https://github.com/sqlc-dev/sqlc), [connect-go](https://github.com/connectrpc/connect-go)
- FAQ go-kit формулирует канон: «you should wire up your entire component graph in your func main»; зависимости нужно «pass them explicitly as parameters to constructors»; так удаётся «avoid leaning on global state as a shortcut». — [gokit.io/faq](https://gokit.io/faq/)
- Там же о логировании: «a good logging package should be based on a minimal interface and should enforce so-called structured logging»; «Collecting, shipping, and aggregating logs is the responsibility of the platform, not individual services». — [gokit.io/faq](https://gokit.io/faq/)
- Там же о различии с Micro: Micro «takes a broader view, encoding expectations and opinions about the infrastructure and architecture», а «Go kit, in contrast, wants to integrate into your platform». — [gokit.io/faq](https://gokit.io/faq/)
- Encore (апрель 2025, автор — сотрудник Encore, текст рекламный): у сообщества сильная антифреймворковая культура; без общих соглашений команды получают споры об архитектуре, «snowflake»-сервисы и дорогой онбординг; цитата инженера: «every Go service» — «its own little world». CTO Bookshop.org: «We didn't have the conventions we were used to, and that created inconsistency in our applications». — [dev.to/encore](https://dev.to/encore/go-doesnt-believe-in-frameworks-but-teams-still-need-them-2ikm)
- Возражения в комментариях к той же статье: сильный техлид и ревью решают большинство этих проблем; навязчивые фреймворки мешают зрелым проектам; фоновые задачи и маршрутизация закрываются стандартной библиотекой. — [комментарии](https://dev.to/encore/go-doesnt-believe-in-frameworks-but-teams-still-need-them-2ikm/comments)
- r/golang, тред «Why do Go users avoid frameworks» (ноябрь 2024), как свидетельство настроений: аргумент «стандартной библиотеки достаточно» соседствует с возражением, что сообщество на Reddit — не то же самое, что большинство работающих Go-разработчиков, и что Gin в ряде стран — отраслевой стандарт. — [тред](https://redlib.hbubli.cc/r/golang/comments/1gs1cxq/why_do_go_users_avoid_frameworks)
- Пословицы Go: «A little copying is better than a little dependency», «The bigger the interface, the weaker the abstraction», «Clear is better than clever». В этой сессии страница не перезагружалась. — [go-proverbs.github.io](https://go-proverbs.github.io/)
- `golang-standards/project-layout` — 56 764 звезды при том, что это не официальный стандарт; `evrone/go-clean-template` — 7 739; `ardanlabs/service` — 4 147. — [project-layout](https://github.com/golang-standards/project-layout), [go-clean-template](https://github.com/evrone/go-clean-template), [ardanlabs/service](https://github.com/ardanlabs/service)

### Inferences
- Спрос на «канон» подтверждён цифрами: 33% и 26% в официальном опросе, 56 тысяч звёзд у неофициального layout-репозитория. Платформа должна продавать себя как ответ на эти два вопроса («как правильно» и «чему доверять»), а не как фреймворк.
- Запреты проекта (нет DI-контейнера, ручная сборка в `main`, `slog`, явные конструкторы) совпадают с каноном из FAQ go-kit почти дословно. Это снижает трение с англоязычным сообществом, где скепсис сильнее всего.
- Массово принимаются: маленькие библиотеки с одной задачей (chi, pgx, sqlc, conc, tableflip), фреймворки с простым входом (Gin) и — отдельно — шаблоны и примеры (project-layout, go-clean-template, wild-workouts, ardanlabs/service). «Микросервисные» фреймворки с высокой звёздностью (go-zero, Kratos, GoFrame, Kitex) имеют преимущественно китайскоязычное сообщество; GoFr — индийское. В англоязычной среде сопоставимого по принятию microservice-фреймворка нет.
- Слово «framework» в названии и README — маркетинговый риск. Go kit называл себя «toolkit», dskit — «kit», Go CDK — «development kit».
- Скепсис к статье Encore оправдан: это вендор. Но её тезис о цене отсутствия соглашений подтверждается независимым источником — опросом Go.

### Gaps
- В опросе Go 2025 нет вопроса о фреймворках и нет доли `net/http`; утверждение «большинство пишет на голой стандартной библиотеке» цифрами не подтверждено.
- Данные JetBrains не проверены по первичной странице (403).
- Нет данных о том, какая доля компаний строит внутренний chassis; есть только отдельные примеры (Monzo, Uber, Grafana, Outreach, Beat).

## 4. Паттерн «золотой путь с заменяемыми модулями»: как его делают

### Takeaway
Работающая схема состоит из четырёх слоёв: (1) ядро с крошечными контрактами и минимумом зависимостей; (2) адаптеры в отдельных модулях, каждый со своим `go.mod`; (3) стандартные интерфейсы экосистемы как точки замены вместо собственных; (4) шаблон и генератор, которые собирают рекомендованный набор. Лучше всего это реализовано в Kratos v3 и Watermill; подход «заменяемость через стандарт» — в Go CDK.

### Cited Findings
- **Минимальный контракт жизненного цикла.** У Kratos сервер — это `Start(context.Context) error` и `Stop(context.Context) error`; любой компонент с этими двумя методами регистрируется в приложении через `kratos.Server(...)`. — [transport.go](https://github.com/go-kratos/kratos/blob/main/transport/transport.go)
- dskit предлагает «services model, to manage start-up and shut-down» и отдельный пакет `modules` для зависимостей между компонентами; на этом построены Mimir, Loki, Tempo. — [grafana/dskit](https://github.com/grafana/dskit)
- `oklog/run` — «A universal mechanism to manage goroutine lifecycles», 1 723 звезды: пример контракта жизненного цикла как отдельной маленькой библиотеки. — [oklog/run](https://github.com/oklog/run)
- **Стандарт вместо собственного интерфейса.** Kratos v3 заменил собственный `log.Logger` на `*slog.Logger`; в proposal это названо выравниванием по «newer standards in the Go ecosystem». Опции приложения и middleware теперь принимают `*slog.Logger`. — [issue #3820](https://github.com/go-kratos/kratos/issues/3820), [v2-to-v3.md](https://github.com/go-kratos/kratos/blob/main/docs/migration/v2-to-v3.md)
- Go CDK описывает подход как «Think `database/sql` for cloud products»: стабильный идиоматичный интерфейс плюс драйверы. — [google/go-cloud](https://github.com/google/go-cloud)
- **Адаптеры отдельными модулями.** Kratos: 24 contrib-модуля; при этом JWT вынесли из ядра, чтобы проект тянул `golang-jwt` только при использовании. — [v2-to-v3.md](https://github.com/go-kratos/kratos/blob/main/docs/migration/v2-to-v3.md)
- Watermill: один интерфейс Pub/Sub в ядре и по репозиторию на каждый брокер. — [ThreeDotsLabs](https://github.com/ThreeDotsLabs)
- GoFr: 29 модулей datasource под `pkg/gofr/datasource/`. — [дерево](https://github.com/gofr-dev/gofr/tree/development/pkg/gofr/datasource)
- **Реестр плагинов через `init`.** Kratos регистрирует кодеки побочным импортом (`_ ".../encoding/json"`); в руководстве по миграции прямо предупреждают: не регистрировать два JSON-кодека в одном процессе, иначе более поздний импорт заменит более ранний. — [v2-to-v3.md](https://github.com/go-kratos/kratos/blob/main/docs/migration/v2-to-v3.md)
- **Заменяемость через функциональные опции и фабрики.** Kratos v3 для своего circuit breaker ввёл `WithBreakerFactory`, чтобы подключать стороннюю реализацию без зависимости ядра от неё. — [v2-to-v3.md](https://github.com/go-kratos/kratos/blob/main/docs/migration/v2-to-v3.md)
- **Шаблон и генератор.** Kratos: `kratos new` + `kratos-layout`, флаг `--repo` позволяет указать собственный шаблон (добавлен в v3). go-zero: `goctl`. go-micro: `micro new`. — [релиз Kratos v3.0.0](https://github.com/go-kratos/kratos/releases/tag/v3.0.0), [go-zero](https://github.com/zeromicro/go-zero), [go-micro](https://github.com/micro/go-micro)
- **Обновление из шаблона.** Вне Go для этого есть универсальные инструменты: `copier` (3 790 звёзд, активен) и `cruft` (1 594 звезды, последний push 2024-12). У Outreach репозитории помечены «Generated via Bootstrap» и содержат блоки шаблонизатора Stencil для повторной генерации. — [copier](https://github.com/copier-org/copier), [cruft](https://github.com/cruft/cruft), [getoutreach/gobox](https://github.com/getoutreach/gobox)
- **Альтернатива — DI-контейнер.** Fx решает ту же задачу графом зависимостей и хуками жизненного цикла: «Fx lets teams within your organization build loosely-coupled and well-integrated shareable components». — [uber-go/fx](https://github.com/uber-go/fx)
- **Альтернатива — вынос за процесс.** Dapr переносит заменяемость в sidecar: код обращается к SDK, а конкретный брокер или хранилище выбирается конфигурацией рантайма. — [dapr/dapr](https://github.com/dapr/dapr)

### Inferences
- Самая устойчивая точка замены — тип из стандартной библиотеки или де-факто стандарта: `*slog.Logger` и `slog.Handler`, `http.Handler` и middleware вида `func(http.Handler) http.Handler`, `context.Context`, `TracerProvider`/`MeterProvider` из OTel API, `database/sql` или `pgxpool`. Собственный интерфейс логгера Kratos продержался до v3 и был выброшен ломающим релизом; у go-kit он остался в замороженном модуле.
- Собственные интерфейсы оправданы только там, где стандарта нет: жизненный цикл компонента (`Start`/`Stop` или `Run(ctx)`), проверка готовности, источник конфигурации.
- Заменяемость и запрет одновременно не уживаются. Если платформа заявляет «каждый модуль заменяем», а линтер шаблона запрещает zap и viper, то это правила шаблона (золотого пути), а не ядра. Ядро должно принимать `slog.Handler`, под который подходит любой бэкенд; запрет остаётся рекомендацией шаблона, которую пользователь вправе отключить.
- Реестр через `init` и побочные импорты — источник неявного поведения, о котором Kratos вынужден предупреждать в документации. При ручной сборке в `main` реестр не нужен: адаптер передаётся значением.
- Проверка честности модульности: шаблон должен собираться, если убрать любой необязательный модуль, а `go.mod` ядра не должен содержать ни одной зависимости от конкретного транспорта, БД или брокера. У Kratos v3 это не выполнено полностью: grpc, protobuf и gorilla/mux остались в ядре.
- Обновление сервисов из шаблона в открытых Go-фреймворках не решено: `kratos new` и `goctl` создают проект, но не обновляют его. Monzo решает задачу монорепозиторием, Outreach — собственным шаблонизатором.

### Gaps
- Не найдено публичных описаний, как Kratos или GoFr тестируют совместимость contrib-модулей с ядром между релизами.
- Устройство Stencil/Bootstrap у Outreach по первичной документации не изучалось; вывод сделан по меткам в README.
- Внутренний паттерн Uber (как Fx-модули распространяются между командами) первичными источниками не подтверждён, кроме формулировки в README.

## 5. Есть ли свободная ниша в 2026 году

### Takeaway
Ниша сузилась, но не закрыта. «slog + OTel + небольшое ядро + contrib-модули» уже есть у Kratos v3; полностью свободной остаётся комбинация: ядро без транспорта в зависимостях, connect-go как транспорт по умолчанию, ручная сборка в `main` без генератора DI, и главное — инструмент обновления сервиса из шаблона плюс общий CI как часть платформы.

### Cited Findings
- Kratos v3 закрывает «slog-native» и «OTel через contrib», но ядро по-прежнему зависит от `google.golang.org/grpc`, protobuf, gorilla/mux и gorilla/websocket. — [go.mod](https://github.com/go-kratos/kratos/blob/main/go.mod)
- У Kratos нет транспорта connect-go среди contrib-модулей: в `contrib/transport/` только `mcp`. — [дерево contrib](https://github.com/go-kratos/kratos/tree/main/contrib)
- connect-go: 4 188 звёзд, v2.2.0 от 2026-12-09, активная разработка; отдельный модуль инструментирования `otelconnect-go` (160 звёзд). — [connect-go](https://github.com/connectrpc/connect-go), [otelconnect-go](https://github.com/connectrpc/otelconnect-go)
- GoFr закрывает «Kubernetes + наблюдаемость из коробки», но приложение пишется против его собственного контекста и контейнера (`gofr.New()`, datasources через контекст), а ядро тянет mysql, redis, kafka, Google Pub/Sub, MQTT, GraphQL. — [README](https://github.com/gofr-dev/gofr), [go.mod](https://github.com/gofr-dev/gofr/blob/development/go.mod)
- go-zero требует собственного DSL и генератора и несёт `k8s.io/client-go`, etcd, mongo, redis в ядре. — [go.mod](https://github.com/zeromicro/go-zero/blob/master/go.mod)
- Fx даёт жизненный цикл и модульность, но это DI-контейнер на рефлексии (`dig`) с прямой зависимостью от zap. — [go.mod](https://github.com/uber-go/fx/blob/master/go.mod)
- Encore требует своей платформы для развёртывания (платный тариф) и объявляет инфраструктуру в коде приложения. — [README](https://github.com/encoredev/encore)
- `ardanlabs/service` — «Starter-kit for writing services in Go using Kubernetes»: без релизов, один модуль, код предполагается копировать, а не подключать как зависимость. — [ardanlabs/service](https://github.com/ardanlabs/service)
- dskit ближе всего к «набору библиотек с моделью сервисов без фреймворка», но он вырос из баз данных Grafana: в нём `ring`, `kv` на memberlist, `tenant`, `httpgrpc` — специфика их систем; шаблона сервиса нет. — [grafana/dskit](https://github.com/grafana/dskit)
- Мелкие составные части ниши существуют как отдельные живые библиотеки: `caarlos0/env` (6 368 звёзд), `sethvargo/go-envconfig` (1 240), `alexliesenfeld/health` (834), `hellofresh/health-go` (588), `exaring/otelpgx` (231), `XSAM/otelsql` (425), `oklog/run` (1 723). — [caarlos0/env](https://github.com/caarlos0/env), [go-envconfig](https://github.com/sethvargo/go-envconfig), [alexliesenfeld/health](https://github.com/alexliesenfeld/health), [health-go](https://github.com/hellofresh/health-go), [otelpgx](https://github.com/exaring/otelpgx), [otelsql](https://github.com/XSAM/otelsql), [oklog/run](https://github.com/oklog/run)
- `heptiolabs/healthcheck` (библиотека проб Kubernetes) перенесена в `vmware-archive` и архивирована. — [vmware-archive/healthcheck](https://github.com/vmware-archive/healthcheck)
- Спрос на проверенный набор подтверждён опросом: 26% называют поиск заслуживающих доверия модулей среди трёх главных проблем. — [go.dev/blog/survey2025](https://go.dev/blog/survey2025)

### Inferences
- Сравнение по признакам (по данным выше):

| Признак | Kratos v3 | GoFr | go-zero | Fx | dskit | ardanlabs/service |
|---|---|---|---|---|---|---|
| Логи на `slog` | да | не проверено | не проверено | нет (zap) | нет (go-kit/log, не проверено) | не проверено |
| OTel отдельным модулем | да | в ядре | в ядре | — | — | — |
| Ядро без транспорта и БД | нет (grpc, mux) | нет | нет | да | нет | — |
| Без DI-контейнера и генератора DI | не проверено (исторически Wire) | свой контейнер | генератор | нет | да | да |
| connect-go | нет | нет | нет | — | нет | нет |
| Шаблон сервиса | да | нет | генератор | нет | нет | сам является шаблоном |
| Обновление сервиса из шаблона | нет | нет | нет | нет | нет | нет |
| Общий CI как часть платформы | нет | нет | нет | нет | нет | нет |

- Ближайшие конкуренты по убыванию близости: Kratos v3 (та же архитектура «ядро + contrib», но gRPC-центричный и с китайскоязычным сообществом), GoFr (тот же сценарий «микросервис в Kubernetes с наблюдаемостью», но противоположная философия — всё в одном объекте приложения), dskit (та же философия «набор библиотек», но без золотого пути), `ardanlabs/service` (тот же вкус — стандартная библиотека и явность, но это учебный образец для копирования).
- Уникальное предложение проекта — не ядро: ядро с lifecycle/config/logging/OTel/health воспроизводит то, что уже есть у Kratos и в россыпи мелких библиотек. Незанятыми остаются путь обновления сервиса из шаблона и CI как продукт. Именно это отличает «платформу» от «ещё одного набора библиотек».
- Риск: без этих двух частей проект конкурирует с Kratos v3, у которого 26 тысяч звёзд, семь лет истории и готовая экосистема contrib.
- Ниша «всё для любого Go-приложения» занята стандартной библиотекой и отдельными библиотеками: Cloudflare, HashiCorp и Sourcegraph публикуют для CLI и инфраструктурных инструментов точечные пакеты, а не chassis. Осмысленная область платформы — сетевые сервисы с жизненным циклом и наблюдаемостью; CLI и библиотекам из неё нужны разве что `buildinfo`, логирование и CI.

### Gaps
- Ячейки «не проверено» в таблице — исходный код GoFr, go-zero, dskit и `ardanlabs/service` на предмет логгера не читался.
- Не искались малоизвестные проекты (менее ~500 звёзд), которые могут занимать ту же нишу: поиск шёл по известным именам. Отсутствие прямого аналога — результат такого поиска, а не исчерпывающего обзора.
- Нет данных о том, сколько команд выбирают connect-go вместо gRPC; 4 188 звёзд — слабый сигнал по сравнению с grpc-go.

## 6. Рекомендации и антипаттерны для нового проекта

### Takeaway
Направление «золотой путь с заменяемыми модулями, без DI-контейнера, на стандартах» согласуется с тем, куда история привела выживших. Основные риски — не в архитектуре, а в объёме обещаний («универсально для всего»), в стабильности API и в зависимости от одного мейнтейнера.

### Cited Findings
Факты, на которые опираются рекомендации (все приведены выше с источниками):

- Service Weaver закрыт, потому что «it required rewriting large parts of existing applications». — [ServiceWeaver/weaver](https://github.com/ServiceWeaver/weaver)
- go-kit: один модуль с ~30 интеграциями, 0 коммитов за 2025–2026, устаревшие SDK в `go.mod`. — [go.mod](https://github.com/go-kit/kit/blob/master/go.mod), [commits](https://github.com/go-kit/kit/commits/master)
- go-micro: мажорные версии в 2020, 2021 (дважды), 2024, 2026; лицензия менялась на BSL и обратно за месяц. — [releases](https://github.com/micro/go-micro/releases), [история LICENSE](https://github.com/micro/go-micro/commits/master/LICENSE)
- Kratos потратил мажорный релиз на вынос зависимостей из ядра и замену собственного логгера на `slog`. — [issue #3820](https://github.com/go-kratos/kratos/issues/3820)
- Fx обещает: «No breaking changes will be made to exported APIs before v2.0.0» и держит v1 с 2017 года. — [uber-go/fx](https://github.com/uber-go/fx)
- Не-цель go-kit: «Having opinions on operational concerns: deployment, configuration, process supervision, orchestration». — [go-kit/kit](https://github.com/go-kit/kit)
- Goyave явно перечисляет не-цели: «Small projects and prototypes», «Hyper-optimisation and performance». — [go-goyave/goyave](https://github.com/go-goyave/goyave)
- Опрос Go 2025: 33% — проблема следования лучшим практикам, 26% — поиск надёжных модулей. — [go.dev/blog/survey2025](https://go.dev/blog/survey2025)
- Wire архивирован; `heptiolabs/healthcheck` архивирован. — [google/wire](https://github.com/google/wire), [vmware-archive/healthcheck](https://github.com/vmware-archive/healthcheck)

### Inferences

Рекомендации:

1. **Сузить заявленную область.** «Платформа для любых Go-приложений» повторяет ошибку широких обещаний. Формулировка, которая выдерживает проверку историей: платформа для сетевых сервисов (в первую очередь микросервисов в Kubernetes); CLI, библиотеки и воркеры получают подмножество — ядро без транспорта и CI. Явный список не-целей в README, как у go-kit и Goyave.
2. **Ядро — контракты и стандартная библиотека.** В `go.mod` ядра не должно быть транспорта, драйвера БД или брокера. OTel SDK — кандидат на отдельный модуль: ядро может зависеть от OTel API, а настройку SDK и экспортёров стоит держать отдельно, как сделал Kratos v3. Критерий: `go mod graph` сервиса, которому нужен только lifecycle и конфиг, остаётся коротким.
3. **«All-in-one» допустим на уровне пакетов, а не зависимостей.** Один модуль ядра с пакетами lifecycle/config/buildinfo/logging/health не противоречит модульности, пока пакеты не зависят друг от друга без необходимости и не тянут тяжёлые внешние зависимости. Противоречит модульности общий объект-«приложение», через который обязаны проходить все компоненты (модель GoFr), и интеграции в ядре (go-kit, go-zero).
4. **Точки замены — стандартные типы.** `slog.Handler`, `http.Handler`, OTel-провайдеры, `context.Context`. Собственные интерфейсы — только для жизненного цикла и проб, по 1–2 метода.
5. **Один адаптер — один модуль.** Начать с многомодульного монорепозитория или с небольшого числа репозиториев; заранее выбрать схему версионирования адаптеров, чтобы мажор ядра не заставлял перевыпускать всё (урок миграции Kratos `/v3`).
6. **Развести запреты и контракты.** Запрет viper, zap, DI-контейнеров — это правила шаблона (линтеры золотого пути), а не свойство ядра. Иначе тезис «каждый модуль заменяем» опровергается первым же пользователем с zap.
7. **Постепенное внедрение.** Каждый пакет ядра должен быть полезен в существующем сервисе по отдельности, без шаблона и остальных пакетов. Это прямой урок Service Weaver.
8. **Стабильность как функция продукта.** Долго оставаться в v0, затем v1 с обещанием уровня Fx. Не менять лицензию. Не менять позиционирование вслед за модой.
9. **Вкладываться в то, чего нет у конкурентов:** обновление сервиса из шаблона и независимый от CI-хостинга пайплайн. Логику проверок держать в переносимом слое (Taskfile, скрипты, контейнер), а GitHub Actions и GitLab CI — тонкими обёртками над ним.
10. **Английский язык документации и godoc**, если цель — открытый проект «для всех»: Kratos и go-zero ведут README на двух языках с английским по умолчанию.
11. **Снизить риск одного мейнтейнера:** зафиксировать решения в ADR, описать управление проектом, держать объём ядра таким, чтобы его можно было форкнуть и сопровождать силами одной команды.
12. **Не называть проект фреймворком.** «Kit», «platform libraries», «service template» вызывают меньше отторжения и точнее описывают устройство.

Антипаттерны (каждый подтверждён примером):

- Единый модуль со всеми интеграциями — go-kit, go-micro, go-zero.
- Собственные абстракции поверх того, что позже стандартизует экосистема — логгеры go-kit и Kratos v2, opentracing/opencensus в go-kit.
- Фреймворк как точка входа, владеющая `main` и структурой приложения — Service Weaver, Encore, GoFr (последние два живы, но ценой привязки).
- Глобальные реестры и побочные импорты для выбора реализации — кодеки Kratos, плагины go-micro.
- Частые мажорные версии и смена лицензии — go-micro.
- Зависимость от инструмента генерации, который могут закрыть — Wire.
- Публикация внутреннего chassis без документации и золотого пути — typhon, gobox, patron: код открыт, внешних пользователей почти нет.
- Расширение области вслед за трендом (агенты, MCP, LLM в ядре) — go-micro, GoFr, go-zero в 2026.

Оценка направления: текущий дизайн (ядро lifecycle/config/buildinfo/logging/OTel/health, отдельные модули для HTTP на connect-go и Postgres на pgx, шаблон с инструментом обновления, общий CI, ручная сборка в `main`) совпадает со схемой, к которой пришли выжившие проекты, и с каноном go-kit. Спорные места: формулировка «максимально универсальная», OTel SDK внутри ядра, запреты на уровне платформы вместо уровня шаблона, CI, привязанный к одному хостингу.

### Gaps
- Рекомендации — выводы из истории чужих проектов; прямых исследований «что повышает принятие Go-библиотек» не найдено.
- Не изучались модели управления (governance) и финансирования выживших проектов: кто платит мейнтейнерам Kratos, go-zero, GoFr.
- Не проверялось, как конкуренты устроили CI для потребителей; вывод «общего CI ни у кого нет» основан на отсутствии упоминаний в README, а не на полном обзоре.
