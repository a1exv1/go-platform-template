# Готовность к open source: аудит репозиториев и решения

Состояние на 2026-12-18. Пометка «не проверено» означает: утверждение взято из общих знаний и в этой сессии не сверено с первоисточником.

Пути к локальным файлам даны относительно каталога с репозиториями платформы (`core/`, `ci/`, `template/`, `httpserver/`, `pg/`). Имена аккаунтов и групп намеренно не приводятся.

## Аудит локальных репозиториев: несоответствия и блокеры

### Takeaway
Сейчас репозитории описывают три разные платформы: приватную на GitLab (соглашения и `core`), публичную на личном аккаунте GitHub (`ci`) и ещё не начатую (`template`, `httpserver`, `pg`). Блокеры публикации: нет единого пути модулей и имени, нет лицензии в четырёх из пяти репозиториев, вся документация и godoc на русском, источник правды (соглашения) противоречит уже принятому ADR.

### Cited Findings

Хостинг, пути модулей, имена:
- `core/go.mod` и `core/tools/go.mod` объявляют модуль под путём приватной группы GitLab. Тот же путь зашит в `go get` в `core/README.md` и в `-ldflags -X …/buildinfo.version` там же.
- Тег `v0.1.0` у `core` уже выпущен под этим путём. Remote у `core`, `template`, `httpserver`, `pg` один, на GitLab. У `ci` два remote: GitLab и GitHub.
- `ci/README.md`, `ci/CLAUDE.md`, `ci/renovate.json`, комментарии в `ci/.github/workflows/*.yml` и ссылки в `ci/CHANGELOG.md` указывают на личный аккаунт GitHub. Схема имён там другая: `go-platform-<repo>` вместо `<группа>/<repo>`.
- Слова в названии переставлены: на GitLab платформа называется `platform-go`, на GitHub — `go-platform`. Единого имени проекта нет.
- `ci/docs/adr/0001-verified-stack.md` фиксирует решение перенести платформу на публичный GitHub в личный аккаунт, сменить путь модуля `core` и перевыпустить его как `v0.2.0`. В `core` это не сделано.
- `template/docs/platform/conventions.md` (объявлен источником правды) по-прежнему требует путь приватной группы GitLab, `.gitlab-ci.yml` и GitLab CI. Копии в `core`, `ci`, `httpserver`, `pg` побайтно совпадают с оригиналом. `ci/CLAUDE.md` прямо называет свою копию устаревшей.
- Ссылки на ADR внутри `conventions.md` ведут на приватный GitLab (`…/-/blob/main/docs/adr/…`). Для внешнего читателя это 404.

Приватные модули:
- Раздел «Приватные модули» в `conventions.md` требует `GOPRIVATE`, `git config insteadOf`, `.netrc` с `CI_JOB_TOKEN` и Job token permissions. Для публичного проекта раздел не нужен и вреден: `GOPRIVATE` отключает прокси и базу контрольных сумм.
- Правило Renovate «в сервисах обновлять всё, кроме модулей платформы» в `conventions.md` привязано к приватному пути.

Лицензия:
- `LICENSE` есть только в `ci` (MIT, правообладатель — физическое лицо). В `core`, `template`, `httpserver`, `pg` файла нет.
- `core` v0.1.0 выпущен без лицензии. Раздел «Лицензия» есть только в `ci/README.md`.

Язык:
- `conventions.md`, раздел «Документация и язык»: godoc, README, CHANGELOG и `docs/` — на русском. Это правило, а не случайность.
- В `core` кириллица есть в 62 из 72 файлов `.go` (godoc и комментарии). Пример: `core/lifecycle/options.go`, `core/lifecycle/signal.go`.
- На русском: `core/README.md`, `ci/README.md`, оба `CHANGELOG.md` (включая заголовки Keep a Changelog: «Добавлено», «Не сделано»), все ADR, комментарии в `core/.gitlab-ci.yml`, поля `description` в `core/renovate.json` и `ci/renovate.json`, описания входов workflow в примерах `ci/README.md`.
- `ci` публикует текст раздела CHANGELOG как GitHub Release. Значит, релизные заметки тоже выйдут на русском.
- Уже на английском: идентификаторы, строки ошибок (`core/logx/config.go`, `core/health/health.go`), сообщения логов (`core/lifecycle/lifecycle.go`), коммиты и ветки.

Различия CI между репозиториями:
- `core` собирается через `.gitlab-ci.yml`; `core/renovate.json` включает менеджер `gitlabci` и regex по `.gitlab-ci.yml`.
- `ci` содержит только GitHub Actions: `go-library.yml`, `go-service.yml`, `release.yml`, `platform-upgrade.yml`. Эквивалента для GitLab нет.
- `core` не использует `ci`: свой `Taskfile.yml`, свой `.golangci.yml`, свой `renovate.json`.
- Инструменты: `conventions.md` и `core` требуют отдельный `tools/go.mod` и `go tool -modfile=…`. `ci/CHANGELOG.md` говорит обратное: инструменты запускаются через `go run`, «`tools/go.mod` у потребителей не нужен».
- Эталон golangci-lint: по `conventions.md` — в `core`; по `ci/README.md` — `ci/golangci/base.yml` плюс `.golangci.local.yml`.
- Привязки `ci` к GitHub: образы в `ghcr.io`, SARIF в code scanning (`github/codeql-action/upload-sarif`), приложение Mend Renovate для GitHub, GitHub Release, rulesets.
- `ci/CHANGELOG.md`, раздел «Не сделано»: нет аттестации происхождения образа; ruleset на теги `v*` не настроить, потому что репозиторий личного аккаунта не принимает GitHub Actions в список обхода; `KO_BASE_IMAGE` закреплён тегом, а не digest.

Пустые репозитории:
- В `template`, `httpserver`, `pg` отслеживается один файл: `README.md` со стандартной заглушкой GitLab. `docs/`, `CLAUDE.md`, `.gitignore` не закоммичены.

Файлы ИИ-агентов:
- `CLAUDE.md` отслеживается в `core` и `ci`. `conventions.md` включает `CLAUDE.md` в «единый облик репозитория» как обязательный корневой файл.
- Отслеживаются `docs/superpowers/specs/` и `docs/superpowers/plans/` в `core` и `ci`. README `core` ссылается на спецификацию как на документацию.
- `conventions.md` написан для агентов: раздел «Проверяй, а не верь» («Агенты работают с памятью, которая отстаёт от реальности»), мотивация «библиотеки разрабатываются параллельно, разными агентами».

Допущения «один приватный владелец»:
- «Обсуди с пользователем», «только с согласия пользователя» — в `conventions.md`, `core/CLAUDE.md`, `ci/CLAUDE.md`. ADR ссылаются на «решение пользователя» (`ci/docs/adr/0001-verified-stack.md`).
- Критерий `v1.0.0` в `conventions.md` внутренний: «когда шаблон работает на библиотеке без обходных путей». Политики совместимости для внешних потребителей нет.
- Имя `core/docs/adr/0012-review-2026-12-17.md` называет событие, а не решение.
- `ci/docs/adr/0001-verified-stack.md` описывает личное домашнее оборудование как вариант раннера.

Что уже соответствует ожиданиям от открытого проекта:
- Actions закреплены по SHA с комментарием версии; `persist-credentials: false`; `permissions: {}` на верхнем уровне; zizmor и actionlint в CI (`ci/.github/workflows/`).
- govulncheck в каждом пайплайне и по расписанию; Renovate с `minimumReleaseAge: 3 days` и OSV-оповещениями (`core/renovate.json`).
- Keep a Changelog и SemVer; выпуск по кнопке с проверками и неизменяемым релизом (`ci/README.md`).
- Матрица Go 1.26.12 и 1.27.5 совпадает с поддерживаемыми выпусками Go на декабрь 2026 — [Go release history](https://go.dev/doc/devel/release).
- `Example`-тесты, `internal/archtest`, depguard, запрет DI-контейнеров и `init()` — хорошо ложатся в позиционирование «без магии».

### Inferences
- Смена пути модуля `core` сейчас почти бесплатна. `v0.1.0` выпущен под приватным путём с `GOPRIVATE`, значит, в публичный прокси он не попадал, внешних потребителей нет.
- Главный риск — не объём работ, а порядок. Пока имя, хостинг и путь не выбраны, перевод документации и правка путей будут делаться дважды.
- Невозможность настроить ruleset на теги в личном аккаунте — практический довод за организацию, а не личный аккаунт.
- Перед публикацией нужна проверка истории git всех репозиториев, а не только текущего дерева: приватные пути, личные детали, описания чужой платформы.

### Gaps
- История коммитов не проверялась на чувствительные данные (только текущее дерево).
- Каталоги `.scratch/` и файлы `CLAUDE.local.md` по условию задачи не читались.
- Содержимое `ci/taskfiles/`, `ci/scripts/` и самих workflow проверено выборочно (закрепление actions, права), а не построчно.

## Канонический хостинг и путь модуля

### Takeaway
Канонический хостинг для Go OSS — GitHub: бесплатные раннеры без лимита для публичных репозиториев и работающий Scorecard. Путь модуля лучше сделать vanity на своём домене: это единственный способ не зависеть от кузницы, и до первого публичного релиза он стоит дешевле всего.

### Cited Findings
- Стандартные GitHub-hosted раннеры в публичных репозиториях бесплатны и не расходуют включённую квоту; крупные раннеры платные и там — [GitHub Docs: Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions).
- GitLab.com Free: 400 compute minutes в месяц на пространство имён — [GitLab Docs: compute minutes](https://docs.gitlab.com/ci/pipelines/compute_minutes/).
- Скидка для публичных проектов (коэффициент 0.5) действует только в программе GitLab for Open Source; для форков таких проектов — 0.008 — [GitLab Docs: compute minutes](https://docs.gitlab.com/ci/pipelines/compute_minutes/).
- Программа GitLab for Open Source: каждый проект пространства имён под OSI-лицензией, без извлечения прибыли, всё публично. Даёт Ultimate и 50 000 compute minutes. Продление ежегодное, по заявке; без продления аккаунт понижается; поддержки нет — [GitLab for Open Source](https://about.gitlab.com/solutions/open-source/join/).
- OpenSSF Scorecard: проверки CI-Tests, Contributors, Packaging, Pinned-Dependencies, SAST, Signed-Releases и Token-Permissions работают только для GitHub — [Scorecard checks](https://github.com/ossf/scorecard/blob/main/docs/checks.md).
- `GOPROXY` по умолчанию — `https://proxy.golang.org,direct`; `GOSUMDB` — `sum.golang.org` — [Go Modules Reference](https://go.dev/ref/mod).
- Команда `go` для пути `corp.example.com/mod` делает GET `https://corp.example.com/mod?go-get=1` и берёт URL репозитория из ответа — [Go Modules Reference](https://go.dev/ref/mod).
- pkg.go.dev берёт данные из proxy.golang.org и следит за индексом модулей; пакет можно добавить запросом версии через прокси — [pkg.go.dev: About](https://pkg.go.dev/about).
- GitLab: для приватных проектов в подгруппах неаутентифицированный `go get` не работает; обход — суффикс `.git` в пути модуля. `GOAUTH` со значением `git dir` не работает для вложенности глубже одной подгруппы — [GitLab Docs: Go packages](https://docs.gitlab.com/user/project/use_project_as_go_package/).
- Тег нельзя удалять или переносить: «If a tag is modified, clients may see a security error… Even after a tag is deleted, its content may remain available on module proxies» — [Go Modules Reference](https://go.dev/ref/mod).
- Опубликованные версии нельзя изменить или переиспользовать; скрыть можно только через `retract` — [pkg.go.dev: About](https://pkg.go.dev/about).
- Vanity-пути используют Kubernetes (`k8s.io/*`), gRPC (`google.golang.org/grpc`), Uber (`go.uber.org/*`), OpenTelemetry (`go.opentelemetry.io/*`), etcd (`go.etcd.io/*`), Knative (`knative.dev/*`) — [Go Vanity Import Paths](https://halyph.github.io/blog/2026/2026-06-04-go-vanity-import-paths/).
- Варианты хостинга vanity: статический HTML (GitHub Pages, Netlify) или динамический сервер. Инструменты: vangen (статика), sally (сервер Uber) — [Go Vanity Import Paths](https://halyph.github.io/blog/2026/2026-06-04-go-vanity-import-paths/).
- Довод «за»: «migrate from GitHub → GitLab → self-hosted without breaking downstream imports». Довод «против»: для малых проектов (меньше 5 пакетов, без планов переезда) «the overhead isn't worth it» — [Go Vanity Import Paths](https://halyph.github.io/blog/2026/2026-06-04-go-vanity-import-paths/).
- Мета-тег читается только из `<head>`; несовпадение префикса в теге с путём импорта ломает разрешение — [Go Vanity Import Paths](https://halyph.github.io/blog/2026/2026-06-04-go-vanity-import-paths/); [golang/go#34445](https://golang.org/issue/34445).

### Inferences
- Проблема GitLab с подгруппами касается приватных проектов. Публичный проект в группе первого уровня работает без обходов. То есть аргумент против GitLab — квота CI и экосистема, а не `go get`.
- Сбой vanity-домена (истёк, сломан DNS) не ломает уже опубликованные версии сразу: прокси продолжает их отдавать. Ломаются новые версии и сборки с `GOPROXY=direct`. Захват истёкшего домена чужим лицом — риск подмены новых версий; старые защищены базой контрольных сумм.
- Цена vanity: домен с автопродлением, статическая страница на каждый модуль, проверка в CI, что `?go-get=1` отдаёт верный тег.
- Если «GitHub и GitLab равноправны» относится к потребителям, vanity-путь не обязателен для этой цели: потребитель на GitLab без проблем тянет модуль с GitHub через прокси. Vanity нужен для другого — чтобы сам проект мог переехать и чтобы имя было брендом, а не чужим аккаунтом.
- Смена пути после публичного релиза — это новый модуль: старый путь навсегда остаётся в прокси, потребители правят импорты. До публичного релиза цена — правка `go.mod`, README и `-ldflags`.
- Зеркало на GitLab имеет смысл как push-зеркало только для чтения. Issues и MR на двух кузницах одному сопровождающему не вытянуть.

### Gaps
- Не проверено в этой сессии: как именно хостят vanity `connectrpc.com`, `golang.org/x`, `gopkg.in`; точный текст ошибки `go` при несовпадении директивы `module` с путём запроса.
- Не найдено данных о доле Go-проектов на GitHub и GitLab и о влиянии кузницы на обнаруживаемость (звёзды, поиск).
- Не проверены текущие лимиты GitLab на хранилище и число участников для Free.
- Реальные случаи потери vanity-домена Go-проектом не найдены.

## Имя и структура

### Takeaway
Нужны одна организация и одно имя проекта. Документация Go рекомендует один модуль на репозиторий; нынешняя схема «репозиторий = модуль» с ней совпадает. Обобщённое имя `platform-go` — слабое место.

### Cited Findings
- «Designing your repository so that it hosts a single module at its root directory will help keep maintenance simpler» — [Go: Managing module source](https://go.dev/doc/modules/managing-source).
- В репозитории с несколькими модулями тег версии обязан иметь префикс подкаталога: `module1/v1.2.3` — [Go: Managing module source](https://go.dev/doc/modules/managing-source).
- Имя должно быть запоминающимся, давать представление о назначении и не конфликтовать с существующими проектами и товарными знаками — [Open Source Guides: Starting a project](https://opensource.guide/starting-a-project/).

### Inferences
- Монорепозиторий с несколькими модулями упростил бы атомарные изменения, но усложнил бы теги и релизный workflow из `ci` (он рассчитан на теги `vX.Y.Z`). Отдельный вопрос для другого исследователя; здесь важно лишь, что документация Go на стороне текущей схемы.
- `platform-go` и `go-platform` — описательные словосочетания, а не имя. Поиск по ним выдаёт чужие проекты, а пакет `core` на pkg.go.dev неотличим от сотен других `core`. Собственное короткое имя решает и это, и выбор vanity-домена.
- Префикс `go-` в имени репозитория нужен только в личном аккаунте. В организации с именем проекта хватит `core`, `httpserver`, `pg`, `template`, `ci`.

### Gaps
- Свободность конкретных имён, доменов и организаций не проверялась: имя ещё не выбрано, а запросы с именами проекта вовне запрещены условиями задачи.
- Не найдено количественных данных о вреде обобщённых имён для обнаруживаемости.

## Язык

### Takeaway
Для международной аудитории английский — основной язык кода, godoc, README, CHANGELOG и issues. Двуязычные проекты держат английский README главным и кладут перевод рядом. Перевод сейчас дешевле, чем после появления `httpserver`, `pg` и шаблона.

### Cited Findings
- go-zero: основной README английский, рядом `readme-cn.md` и `readme-ko.md`, вверху переключатель «English | 简体中文 | 한국어»; лицензия MIT; около 33.5 тыс. звёзд — [zeromicro/go-zero](https://github.com/zeromicro/go-zero).
- Чек-лист запуска: «The code is clearly commented, documenting intentions and edge cases» — [Open Source Guides: Starting a project](https://opensource.guide/starting-a-project/).
- pkg.go.dev генерирует документацию из исходников, то есть показывает godoc на том языке, на котором он написан — [pkg.go.dev: About](https://pkg.go.dev/about).

### Inferences
- Русский godoc на pkg.go.dev закрывает проект для большинства аудитории: читатель не поймёт контракт `lifecycle.Component`, не открыв исходники и переводчик.
- Объём перевода в `core`: 62 файла с godoc, README, CHANGELOG, 12 ADR, спецификация. Плюс `ci`: README (около 530 строк), 2 ADR, комментарии в workflow. Каждая новая библиотека увеличивает счёт.
- Разумное разделение: английский — код, godoc, README, CHANGELOG, CONTRIBUTING, SECURITY, ADR, описания входов workflow. Русский — необязательный `README.ru.md` и личные рабочие документы вне публичного дерева.
- Правило «общение и документы — на русском» в `CLAUDE.md` и `conventions.md` нужно заменить: общение с агентом может остаться русским, но всё, что коммитится, пишется по-английски.

### Gaps
- Не проверено в этой сессии: язык godoc и структура i18n-документации у kratos и gin.
- Не найдено данных о влиянии языка документации на принятие Go-проектов.

## Лицензия

### Takeaway
Выбор между MIT и Apache-2.0; обе распознаются pkg.go.dev. Без файла лицензии код юридически не open source, а pkg.go.dev показывает урезанную страницу. Решить нужно до первого публичного тега и до первого внешнего вклада.

### Cited Findings
- «Making your GitHub project public is not the same as licensing your project»; без лицензии действует исключительное авторское право — [Open Source Guides: Legal](https://opensource.guide/legal/).
- «It's hard to go wrong with the MIT License if you're starting with a blank slate» — [Open Source Guides: Legal](https://opensource.guide/legal/).
- Apache-2.0 содержит явный патентный грант: «A large business may be comforted by an express patent license from all contributors»; MIT такого гранта не содержит — [Open Source Guides: Legal](https://opensource.guide/legal/).
- Смена лицензии позже может потребовать согласия всех правообладателей; при разрешительной лицензии это проще — [Open Source Guides: Legal](https://opensource.guide/legal/).
- Если распространяемая лицензия не обнаружена, pkg.go.dev показывает «only limited package and module information» — [pkg.go.dev: License policy](https://pkg.go.dev/license-policy).
- MIT, Apache-2.0, BSD-3-Clause, BSD-2-Clause, MPL-2.0 входят в список распознаваемых; изменённый текст лицензии или необычное имя файла мешают распознаванию — [pkg.go.dev: License policy](https://pkg.go.dev/license-policy).
- По данным OSI за 2023 год среди Go-компонентов Apache-2.0 — 32.49%, MIT — 20.1%, без лицензии — 29.67% — [OSI: most popular licenses for each language 2023](https://opensource.org/blog/the-most-popular-licenses-for-each-language-2023).

### Inferences
- Одна лицензия на все репозитории проще для потребителя. Сейчас MIT есть только в `ci`.
- Apache-2.0 логичнее для «платформы для компаний» (патентный грант, привычна юристам, её используют основные зависимости стека наблюдаемости). MIT проще и короче. Оба выбора нормальны; важно выбрать один.
- Шаблон — особый случай. Сгенерированный сервис становится чужим кодом, и требование сохранять уведомление об авторстве в каждом сервисе мешает. Варианты: оставить ту же лицензию и явно написать в README, что сгенерированный код можно лицензировать как угодно, либо выпустить шаблон под лицензией без требования атрибуции (MIT-0, 0BSD).
- Правообладатель в `ci/LICENSE` — физическое лицо. Для проекта «для всех» обычно пишут «The <Project> Authors»; это решение владельца.

### Gaps
- Не проверено в этой сессии: какие лицензии у конкретных проектов (zap, OpenTelemetry Go, connect-go, chi, pgx, kratos, gin, сам Go).
- Не проверено, входят ли MIT-0 и 0BSD в список распознаваемых pkg.go.dev.
- Не найдено первоисточника о практике лицензирования сгенерированного шаблонного кода в Go-проектах.
- Юридическая сторона (права работодателя на код, написанный в свободное время) — вне исследования; чек-лист opensource.guide требует это выяснить.

## Стабильность API и версионирование

### Takeaway
`v0` — законный статус «нестабильно», но pkg.go.dev помечает такие модули как экспериментальные. Проекту нужна публичная политика: что ломается в `v0`, критерий `v1`, поддерживаемые версии Go, порядок устаревания. Текущая политика N-1 по Go совпадает с политикой команды Go.

### Cited Findings
- `v0`: «makes no stability or backward compatibility guarantees… a developer with code consuming functions in a v0 module is responsible for adapting to incompatible changes until v1 is released» — [Go: Module version numbering](https://go.dev/doc/modules/version-numbers).
- pkg.go.dev, признак «Stable version»: проекты на `v0` считаются экспериментальными — [pkg.go.dev: About](https://pkg.go.dev/about).
- С `v1` автор обязуется не ломать публичный API и не удалять экспортируемые типы; новое — в минорных версиях — [Go: Module release workflow](https://go.dev/doc/modules/release-workflow).
- С `v2` путь модуля обязан иметь суффикс `/v2`; потребители правят путь во всех импортах; мажорную версию поднимают «only when necessary» — [Go Modules Reference](https://go.dev/ref/mod); [Go: Module version numbering](https://go.dev/doc/modules/version-numbers).
- Предрелизы (`v1.0.0-rc.1`) нужно запрашивать явно; команда `go` предпочитает релизные версии — [Go: Module release workflow](https://go.dev/doc/modules/release-workflow).
- Команда Go поддерживает выпуск, пока не выйдут два более новых. На декабрь 2026 это 1.26 и 1.27; последние патчи — 1.27.5 и 1.26.12 от 2026-12-08 — [Go release history](https://go.dev/doc/devel/release).
- gorelease (экспериментальный) сравнивает API с базовой версией, предлагает минимальную версию по SemVer и завершается с ошибкой, если для `v1+` найдены несовместимые изменения — [gorelease](https://pkg.go.dev/golang.org/x/exp/cmd/gorelease).
- Ретракция скрывает версию от `@latest` и автоматических обновлений, но версия остаётся доступной — [Go Modules Reference](https://go.dev/ref/mod).

### Inferences
- Критерий `v1` из `conventions.md` («шаблон работает без обходных путей») годится как внутренний, но внешнему потребителю нужен публичный: срок жизни API без поломок, обратная связь от внешних пользователей, покрытие примерами.
- gorelease или apidiff стоит добавить в `go-library.yml` уже в `v0`, как информационную проверку: она покажет в PR, что изменение ломающее и должно попасть в CHANGELOG.
- Релизный поезд шаблона (ADR 0003 в `template`) нужно описать для потребителей как таблицу совместимости версий библиотек.
- Политика устаревания для `v1`: комментарий `// Deprecated:`, минимум одна-две минорные версии до удаления в следующей мажорной. Записать до `v1`.
- Мажорная версия платформы дорога вдвойне: суффикс `/v2` у каждой библиотеки плюс обновление шаблона и всех сервисов. Довод не спешить с `v1`.

### Gaps
- Не проверено в этой сессии: какую политику версий Go декларируют крупные библиотеки (OpenTelemetry Go, pgx, connect-go) и отличается ли она от N-1.
- Статус apidiff и планы вынести gorelease из `x/exp` не проверялись.

## Доверие и цепочка поставок

### Takeaway
Обязательный минимум для библиотек: лицензия, SECURITY.md, закреплённые actions с минимальными правами, govulncheck, инструмент обновления зависимостей, защита ветки и тегов. Основа в `ci` уже есть. Подписи и SLSA важны для бинарников и образов, то есть для `go-service.yml`, а не для библиотек.

### Cited Findings
- Проверки Scorecard критического и высокого риска: Dangerous-Workflow, Webhooks, Binary-Artifacts, Branch-Protection, Code-Review, Dependency-Update-Tool, Maintained, Signed-Releases, Token-Permissions, Vulnerabilities — [Scorecard checks](https://github.com/ossf/scorecard/blob/main/docs/checks.md).
- Среднего и низкого риска: Fuzzing, Packaging, Pinned-Dependencies, SAST, SBOM, Security-Policy, CI-Tests, CII-Best-Practices, Contributors, License — [Scorecard checks](https://github.com/ossf/scorecard/blob/main/docs/checks.md).
- Code-Review не делает исключения для проектов с одним сопровождающим; Contributors требует коммиты минимум от 3 организаций — [Scorecard checks](https://github.com/ossf/scorecard/blob/main/docs/checks.md).
- Signed-Releases проверяет подписи у артефактов релиза, высший балл — за SLSA provenance — [Scorecard checks](https://github.com/ossf/scorecard/blob/main/docs/checks.md).
- Целостность Go-модулей обеспечивает база контрольных сумм: содержимое версии не меняется, «even if the module's author subsequently alters the tags» — [Go Modules Reference](https://go.dev/ref/mod).

### Inferences
- Уже покрыто в `ci`: Pinned-Dependencies, Token-Permissions, Dangerous-Workflow (zizmor), Dependency-Update-Tool, Vulnerabilities, CI-Tests, частично SAST (golangci-lint с gosec в SARIF).
- Не покрыто: Security-Policy, License в четырёх репозиториях, Branch-Protection и защита тегов (упирается в личный аккаунт), Signed-Releases и provenance образов (записано в «Не сделано»), SBOM, Fuzzing.
- Низкие баллы Code-Review и Contributors у проекта одного автора неизбежны. Это лучше честно объяснить в документе об управлении, чем изображать ревью.
- Для библиотек подпись тегов — жест доверия, а не техническая защита: потребитель получает код через прокси и sumdb. Для шаблона и `go-service.yml` аттестация образа и SBOM — ожидаемая возможность, потому что сервисы потребителей наследуют пайплайн.
- Scorecard на GitLab работает частично. Это ещё один довод за GitHub как канонический хостинг самих библиотек.
- Политика зависимостей уже есть в `conventions.md` (stdlib сначала, списки разрешённого и запрещённого). Её нужно перевести и подать как преимущество.

### Gaps
- Не проверены в этой сессии: текущие требования OpenSSF Best Practices Badge, состояние SLSA для Go, способы аттестации в GitLab CI.
- Не найдено данных о том, какие из этих признаков реально влияют на решение взять Go-библиотеку.

## Сообщество и сопровождение

### Takeaway
До анонса нужен минимальный набор: README, LICENSE, CONTRIBUTING, CODE_OF_CONDUCT, SECURITY и рабочий «быстрый старт». DCO легче CLA. Для проекта одного автора решают сигналы сопровождения: регулярные релизы, ответы на issues, честный статус.

### Cited Findings
- Чек-лист запуска: LICENSE; README, CONTRIBUTING, CODE_OF_CONDUCT; понятное имя без конфликтов; упорядоченные issues; единые соглашения по коду; «no sensitive materials in the revision history, issues, or pull requests» — [Open Source Guides: Starting a project](https://opensource.guide/starting-a-project/).
- README отвечает на вопросы: что делает проект, чем полезен, как начать, где получить помощь — [Open Source Guides: Starting a project](https://opensource.guide/starting-a-project/).
- Для организаций: «At least two people have administrative access to the project»; «Someone is committed to managing community interactions» — [Open Source Guides: Starting a project](https://opensource.guide/starting-a-project/).
- CLA «can create administrative work for project maintainers»; DCO — более лёгкий способ подтвердить право на вклад — [Open Source Guides: Legal](https://opensource.guide/legal/).
- Scorecard, проверка Maintained: ожидается регулярная активность, порядка коммита в неделю за 90 дней; архивные проекты получают минимум — [Scorecard checks](https://github.com/ossf/scorecard/blob/main/docs/checks.md).

### Inferences
- Документация: для библиотек достаточно pkg.go.dev и README с `Example`-тестами (они уже обязательны по `conventions.md`). Отдельный сайт нужен для шаблона и сквозного руководства; с ним можно подождать до рабочего шаблона.
- Планка «за 5 минут»: одна команда создаёт сервис, вторая запускает его локально с пробами, логами и метриками. Пока `template`, `httpserver` и `pg` пусты, показывать нечего. Анонс до этого момента преждевременен.
- Управление для одного автора: короткий GOVERNANCE или раздел в README. Кто принимает решения, как предлагать изменения (issue до PR), какой срок ответа ожидать, статус проекта. Второй администратор организации снижает риск «автобуса».
- ADR — сильная сторона: открытые обоснования решений редки. Но только на английском и без внутренних деталей.
- Шаблоны issue и PR, а также разделы CONTRIBUTING должны существовать для обеих кузниц, если зеркало на GitLab принимает вклад. Проще принимать вклад в одном месте.
- Страницу сравнений с другими фреймворками лучше писать сдержанно: «когда это не подходит» вызывает больше доверия, чем таблица побед.

### Gaps
- Не найдено исследований о причинах успеха и провала Go-проектов с одним сопровождающим; выводы выше — суждения, а не данные.
- Не сравнивались генераторы сайтов документации (Hugo, MkDocs, Docusaurus) и практика отдельных репозиториев с примерами.
- Не проверено, какие проекты уровня CNCF используют DCO, а какие CLA.

## Артефакты ИИ-агентов в публичных репозиториях

### Takeaway
К концу 2026 года файл инструкций для агентов в корне репозитория — массовая практика, а нейтральным стандартом стал `AGENTS.md`. Раскрытие участия ИИ становится нормой. Оставить стоит общие инструкции для агентов и ADR; убрать — личные рабочие документы, планы сессий и текст, обращённый к «пользователю».

### Cited Findings
- Оценка числа репозиториев с `AGENTS.md` в корне — около 719 тыс. без форков и архивных; `AGENTS.md` описан как открытое, не привязанное к инструменту соглашение — [arXiv 2510.21413](https://arxiv.org/abs/2510.21413v4); [The New Stack: AGENTS.md](https://thenewstack.io/agents-md-instruction-files/).
- Claude Code по умолчанию ищет `CLAUDE.md`; руководство Scientific Python советует симлинк `ln -s AGENTS.md CLAUDE.md` — [Scientific Python: AI guide](https://learn.scientific-python.org/development/guides/ai).
- Исследование 1000 популярных репозиториев GitHub (2026): 118 политик по ИИ; 78% разрешают вклад с помощью ИИ, 22% явно не поощряют; 51% требуют раскрытия; 74% требуют участия человека — [arXiv 2605.16706](https://arxiv.org/abs/2605.16706).
- Apache Software Foundation различает метки «Assisted-by» и «Generated-by» — [ASF: Generative Tooling](https://apache.org/legal/generative-tooling-agents.html).
- OpenShadingLanguage требует строку `Assisted-by: TOOL / MODEL` в коммите и описании PR — [OSL AI Policy](https://raw.githubusercontent.com/AcademySoftwareFoundation/OpenShadingLanguage/main/docs/dev/AI_Policy.md).
- Подборка политик проектов по вкладу с ИИ — [open-source-ai-contribution-policies](https://github.com/melissawm/open-source-ai-contribution-policies).

### Inferences
- Сам факт `CLAUDE.md` или `AGENTS.md` в репозитории сегодня не вредит. Вредит содержание: «общение на русском», «с согласия пользователя», ссылки на неотслеживаемый `CLAUDE.local.md`.
- Рекомендуемая раскладка: `AGENTS.md` на английском с правилами для любого агента и любого контрибьютора (команды проверки, структура, запреты), `CLAUDE.md` — симлинк или короткий указатель. Личные предпочтения — в неотслеживаемых файлах, как уже сделано.
- Каталоги `docs/superpowers/specs|plans` названы по инструменту и содержат планы сессий. Спецификации имеет смысл превратить в `docs/design/` на английском, планы — убрать из публичного дерева.
- Раздел «Проверяй, а не верь» полезен и людям. Его можно переписать как общие правила вклада, без слова «агент».
- Доверие к проекту, написанному с ИИ, дают не декларации, а проверяемые вещи: тесты, `Example`, archtest, ADR с датами проверки версий. Честная строка в README о том, как ведётся разработка и кто отвечает за ревью, лучше умолчания.
- В CONTRIBUTING нужна политика внешнего вклада с ИИ: раскрытие и ответственность человека за код.

### Gaps
- Не найдено данных о том, как наличие агентских файлов или признание ИИ-разработки влияет на принятие Go-библиотек.
- Цифра числа репозиториев с `AGENTS.md` и рост «в 70 раз за год» взяты из одной работы и одной публикации; независимой проверки нет.
- Точные доли из arXiv 2605.16706 взяты из поисковой выдачи, сама статья не прочитана.

## Позиционирование

### Takeaway
Сообщество Go устойчиво скептично к фреймворкам и к анонсам, похожим на рекламу. Проект стоит подавать как набор независимых библиотек поверх stdlib с необязательным шаблоном, а слово «фреймворк» не использовать.

### Cited Findings
- Пост поставщика фреймворка признаёт «strong culture against using framework»; в комментариях его спрашивают, не реклама ли это — [DEV: Go doesn't believe in frameworks](https://dev.to/encore/go-doesnt-believe-in-frameworks-but-teams-still-need-them-2ikm).
- Типичные доводы против: архитектурные ограничения и потеря гибкости; stdlib уже даёт маршрутизацию, middleware и HTTP-сервер — [DEV: Why Go developers avoid frameworks](https://dev.to/devflex-pro/why-go-developers-avoid-frameworks-and-when-their-use-is-justified-5gee).
- Небольшие библиотеки поверх stdlib (chi и подобные) принимаются спокойно — [DEV: Stick to the standard library](https://dev.to/rengas/go-stick-to-the-standard-library-fill-the-gaps-with-chi-zap-and-migrate-1ben).
- Обсуждение «Why do Go users avoid frameworks» — [r/golang](https://redlib.hbubli.cc/r/golang/comments/1gs1cxq/why_do_go_users_avoid_frameworks).

### Inferences
- Нынешний `core/README.md` уже формулирует нужное: «Фреймворка и DI-контейнера нет: сервис собирается в `main` вручную». Это стоит сделать первой строкой английского README.
- Тезисы, подтверждаемые кодом: каждый пакет используется отдельно; `slog`, `net/http`, `context` вместо своих абстракций; нет рефлексии, `init()` и глобального состояния; граф зависимостей проверяется тестом.
- «Золотой путь с заменой» нужно показать примером: тот же сервис без `pg` или с другим транспортом. Иначе заявление о модульности останется декларацией.
- Жёсткие запреты (DI-контейнеры, gRPC, viper, сторонние логгеры) — правила самого проекта. В публичной подаче их стоит разделить: что запрещено внутри библиотек, а что лишь не рекомендуется сервисам.
- Слово «platform» в имени читается как «тяжёлый внутренний фреймворк». Ещё один довод за собственное имя.

### Gaps
- Не найдено разборов конкретных удачных запусков Go-проектов с измеримым результатом; источники здесь — блоги и обсуждения, а не данные.
- Тред r/golang открыт через зеркало; содержание в этой сессии не прочитано, использован как указатель.

## Приоритизированный список

### Takeaway
Сначала четыре решения владельца (имя, хостинг и путь, лицензия, язык), затем приведение пяти репозиториев к одному виду, затем анонс — и только когда шаблон создаёт работающий сервис.

### Cited Findings
Основания пунктов — в разделах выше; здесь только порядок.

Решения, которые блокируют всё остальное:
1. Имя проекта и организация (не личный аккаунт).
2. Канонический хостинг и схема пути модуля: путь кузницы или vanity-домен.
3. Одна лицензия на все репозитории и отдельное решение для сгенерированного шаблоном кода.
4. Язык: английский для всего, что коммитится.
5. Что из агентских документов остаётся публичным.
6. Где принимается вклад, если есть зеркало.

Обязательно до первого публичного анонса:
- Сменить путь модуля `core` и `tools`, перевыпустить; обновить README и `-ldflags`.
- Добавить LICENSE во все репозитории — [pkg.go.dev: License policy](https://pkg.go.dev/license-policy).
- Переписать `conventions.md`: убрать приватные модули и `GOPRIVATE`, привязку к одной CI-системе, ссылки на приватные ADR; устранить противоречия с ADR 0001 в `ci` (инструменты, эталон линтера).
- Перевести godoc, README, CHANGELOG, ADR, комментарии CI и описания входов workflow.
- Проверить историю git на чувствительные материалы; при необходимости опубликовать с чистой историей — [Open Source Guides: Starting a project](https://opensource.guide/starting-a-project/).
- Добавить README (вместо заглушек), CONTRIBUTING, CODE_OF_CONDUCT, SECURITY.
- Привести агентские файлы к публичному виду: `AGENTS.md`, без «пользователя» и личных правил.
- Перевести `core` на общий `ci`, чтобы платформа сама пользовалась своим инструментарием.
- Реализовать и проверить на фикстурах поддержку GitLab CI в `ci`, раз она заявлена равноправной.
- Довести `httpserver`, `pg` и шаблон до работающего «быстрого старта».
- Включить защиту ветки и тегов в организации.

Желательно до `v1`:
- Публичная политика совместимости, устаревания и поддерживаемых версий Go — [Go: Module release workflow](https://go.dev/doc/modules/release-workflow).
- Проверка совместимости API в CI — [gorelease](https://pkg.go.dev/golang.org/x/exp/cmd/gorelease).
- Scorecard и значок; аттестация и SBOM образов в `go-service.yml` — [Scorecard checks](https://github.com/ossf/scorecard/blob/main/docs/checks.md).
- Таблица совместимости версий библиотек и шаблона.
- Сайт документации со сквозным руководством; пример замены компонента «золотого пути».
- Документ об управлении, второй администратор, политика вклада с ИИ.
- Обратная связь хотя бы от нескольких внешних пользователей.

Может подождать:
- Перевод README на другие языки.
- Fuzzing, значок OpenSSF Best Practices.
- Страница сравнений и бенчмарков.
- Заявка в GitLab for Open Source — [GitLab for Open Source](https://about.gitlab.com/solutions/open-source/join/).
- Подписанные теги библиотек.
- Публичная дорожная карта сверх списка issues.

### Inferences
- Пункты «перевод» и «смена путей» нужно делать после выбора имени и за один проход по каждому репозиторию, иначе работа удвоится.
- Поддержка GitLab CI — самый крупный по объёму пункт. Если её не успеть, честнее анонсировать «GitHub сейчас, GitLab в плане», чем заявлять равноправие без проверенного пайплайна.
- Публиковать репозитории можно раньше анонса: открытый код без рекламы даёт время получить первые отзывы и исправить пути без ущерба репутации.

### Gaps
- Трудоёмкость пунктов не оценивалась.
- Архитектура переносимого CI (общее ядро в Taskfile и тонкие обёртки для двух систем) — предмет другого исследования; здесь она только отмечена как блокер.
