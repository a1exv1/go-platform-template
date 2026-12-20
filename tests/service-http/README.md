# service-http

Сервис на платформе `go-platform`. Создан из шаблона [go-platform-template](https://github.com/a1exv1/go-platform-template) v0.1.0.

## Запуск

```sh
task --list        # все задачи
SERVICE_NAME=service-http go run ./cmd/service-http
```

Сервис настраивается переменными окружения; имя сервиса `SERVICE_NAME` обязательно. Пример набора для локального запуска — `.env.example`. Debug-сервер (пробы `/livez`, `/readyz`, `/startupz`, pprof) слушает адрес `DEBUG_ADDR`.

## Раскладка

| Каталог | Что лежит |
|---|---|
| `cmd/service-http` | точка входа |
| `internal/domain` | типы и инварианты предметной области; только стандартная библиотека |
| `internal/app` | use case и их порты |
| `internal/adapter` | реализации портов: базы, брокеры, внешние API |
| `internal/transport` | входящие обработчики |
| `internal/bootstrap` | сборка сервиса |
| `internal/config` | конфигурация из окружения |

Правила слоёв проверяют `task arch-lint` и `task lint`.

## Сборка сервиса

`internal/bootstrap` собирает сервис в три шага:

1. `buildInfra` — возможности платформы создают ресурсы и кладут их в `Infra`;
2. `wire` в `bootstrap.go` — ваш код: адаптеры, use case, обработчики, свои компоненты (`in.Add`);
3. `serveInfra` — возможности завершают запуск: создают серверы из зарегистрированных обработчиков.

## Платформа

Версия шаблона и набор возможностей записаны в `.platform.yaml`.

```sh
go run github.com/a1exv1/go-platform-template/cmd/go-platform@v0.1.0 features       # что доступно
go run github.com/a1exv1/go-platform-template/cmd/go-platform@v0.1.0 add postgres   # добавить возможность
go run github.com/a1exv1/go-platform-template/cmd/go-platform@v0.1.0 check          # файлы платформы не изменены
```

Чьи файлы:

- файлы платформы (`*_gen.go`, `internal/bootstrap/infra.go`, `*.platform.yml`, `.platform.yaml`) перезаписываются при обновлении; не редактируйте их;
- `internal/bootstrap/feature_*.go`, `Taskfile.yml`, файлы CI и `.gitignore` обновляются трёхсторонним слиянием: ваши правки сохраняются;
- остальное — ваше: генератор эти файлы больше не трогает.

Свои правила линтера — в `.golangci.local.yml`, свои инструменты — в `.platform-tools.yaml`, свои правила слоёв — в `.go-arch-lint.local.yml`.
