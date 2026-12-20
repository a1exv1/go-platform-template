# go-platform-template

Шаблон Go-микросервиса и общие документы платформы `go-platform`: соглашения, архитектурные решения и исследования, на которых они стоят.

Кода шаблона здесь пока нет: сначала выпускаются библиотеки, шаблон собирается на них.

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
