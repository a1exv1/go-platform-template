# Шаблон и обновления: оценка модели «шаблон как релизный поезд»

Состояние на 18 декабря 2026 года. Версии и даты релизов взяты из публичного GitHub API и официальной документации в день исследования. Всё, что не удалось проверить по первоисточнику, вынесено в подразделы «Пробелы».

Короткий вывод для автора отчёта: алгоритм обновления из плана (чистая генерация старой и новой версии, трёхстороннее слияние, штамп происхождения в файле) совпадает с тем, что делают `copier update` и `kubebuilder alpha update`, то есть это проверенный приём. Спорная часть плана другая: правило «библиотеки платформы приходят в сервис только вместе с шаблоном». В Go его нельзя обеспечить технически, и оно противоречит цели «публичная модульная платформа».

## 1. Обзор инструментов генерации и обновления проектов

### Takeaway

Автоматическое обновление уже созданного проекта умеют только три класса инструментов: трёхстороннее слияние по штампу версии (copier, cruft, `kubebuilder alpha update`), миграции-кодмоды, которые поставляет сама библиотека (`nx migrate`, `ng update`), и полная пересинтезация нередактируемых файлов (projen). Генераторы из экосистемы Go (`gonew`, go-blueprint, `kratos`, `goctl`) проект после создания не обновляют.

### Cited Findings

**copier (Python)**

- Актуальный релиз v9.19.1 от 13 октября 2026 года, репозиторий активен (последний push 17 декабря 2026), около 3,8 тыс. звёзд — [GitHub API: copier-org/copier](https://api.github.com/repos/copier-org/copier), [релизы](https://api.github.com/repos/copier-org/copier/releases/latest)
- Алгоритм обновления: заново сгенерировать проект из той версии шаблона, с которой он создан; взять разницу между этой чистой копией и текущим проектом (это правки пользователя); применить миграции «до», обновить проект до новой версии шаблона; наложить сохранённую разницу обратно; выполнить миграции «после» — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- Условия: в проекте есть корректный `.copier-answers.yml`, шаблон версионируется git-тегами, проект — git-репозиторий с чистым `git status`. Теги сравниваются по PEP 440 — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- Конфликты: `--conflict inline` (по умолчанию) пишет в файл маркеры в стиле git, `--conflict rej` кладёт рядом файлы `.rej`. Документация советует pre-commit-хук, запрещающий коммит маркеров и `.rej` — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- Файлы, которые пользователь удалил из проекта, исключаются из будущих обновлений; вернуть их можно командой `copier recopy` — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- Ручная правка `.copier-answers.yml` названа неподдерживаемым способом обновления: она сбивает алгоритм сравнения — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- `copier recopy` — запасной путь, когда умное обновление сломалось: проект генерируется заново и локальные правки перезаписываются — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- Жалоба пользователя: если файл шаблона обновляется ещё и внешним инструментом (в примере — версии хуков в конфигурации pre-commit), каждый `copier update` даёт конфликт в этих строках — [обсуждение copier-org #1572](https://github.com/orgs/copier-org/discussions/1572)
- Сопровождающие шаблонов советуют при большом отставании обновляться по шагам через промежуточные версии (`--vcs-ref`), иначе конфликтов слишком много — [python-copier-template: how to update](https://diamondlightsource.github.io/python-copier-template/main/how-to/update-template.html)

**cruft и cookiecutter**

- cruft: последний релиз 2.16.0 от 25 декабря 2024 года, после этого push-ей в репозиторий нет, то есть около двух лет без релизов — [GitHub API: cruft/cruft](https://api.github.com/repos/cruft/cruft)
- cruft хранит штамп в `.cruft.json`, умеет `cruft check` и `cruft update`; в документации есть пример планового CI-задания, которое открывает PR с обновлением — [cruft на GitHub](https://github.com/cruft/cruft)
- Появился проект rebake, который называет себя «духовным преемником cruft» и читает `.cruft.json`; версия 0.0.4, то есть ранняя — [rebake на PyPI](https://pypi.org/project/rebake/)
- cookiecutter: релиз v2.7.1 от 4 марта 2026 года, около 25 тыс. звёзд — [GitHub API: cookiecutter/cookiecutter](https://api.github.com/repos/cookiecutter/cookiecutter)

**gonew**

- Описание: команда «starts a new Go module by copying a template module»; статус — «highly experimental and subject to change». Она копирует модуль-образец (можно с версией) и меняет путь модуля — [pkg.go.dev: golang.org/x/tools/cmd/gonew](https://pkg.go.dev/golang.org/x/tools/cmd/gonew)
- Страница не описывает ни параметризацию шаблона, ни обновление существующего проекта — [pkg.go.dev: golang.org/x/tools/cmd/gonew](https://pkg.go.dev/golang.org/x/tools/cmd/gonew)

**kubebuilder**

- Актуальный релиз v4.16.0 от 10 сентября 2026 года — [GitHub API: kubernetes-sigs/kubebuilder](https://api.github.com/repos/kubernetes-sigs/kubebuilder/releases/latest)
- `kubebuilder alpha update` делает трёхстороннее слияние средствами git. Создаются три временные ветки: Ancestor (чистый каркас старой версии), Original (снимок кода пользователя), Upgrade (чистый каркас новой версии). Original сливается в Upgrade, затем запускается `make manifests generate fmt vet lint-fix`, результат пишется в ветку `kubebuilder-update-from-<from>-to-<to>` — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Старая версия берётся из поля `cliVersion` файла `PROJECT`; оно появилось в проектах, созданных с v4.6.0. Проекты старше v4.5.0 должны один раз выполнить `alpha generate` — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Конфликты: по умолчанию команда останавливается и ничего не коммитит. С `--force` коммит создаётся вместе с маркерами конфликтов; этот режим предназначен для CI и cron — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- `--restore-path` сохраняет указанные пути (например, CI-конфигурацию) из базовой ветки; `--open-gh-issue` открывает задачу со списком проверок; плагин `autoupdate.kubebuilder.io/v1-alpha` генерирует плановое задание GitHub Actions, которое запускает обновление — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Команда до сих пор в группе `alpha` — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Архитектура плагинная: несколько плагинов задаются при `kubebuilder init --plugins=a,b,c`, тот же флаг работает в `create api`, `create webhook`, `edit`; пользователь может «opt-in or opt-out for specific features»; есть внешние плагины — [Kubebuilder Book: Plugins](https://book.kubebuilder.io/plugins/plugins)

**projen**

- Актуальный релиз v0.105.40 от 17 декабря 2026 года, релизы почти ежедневные — [GitHub API: projen/projen](https://api.github.com/repos/projen/projen/releases/latest)
- Конфигурационные файлы (`package.json`, `tsconfig.json`, `.gitignore`, файлы GitHub workflows) синтезируются из типизированного описания проекта. «The generated files are never manually edited»: меняется описание и заново запускается CLI. Для организации можно сделать свой тип проекта — [projen: Introduction](https://projen.io/docs/introduction/)

**Backstage Software Templates**

- Встроенного способа донести изменения шаблона до уже созданных репозиториев найти не удалось. Red Hat Developer Hub добавляет версионирование шаблонов и «scaffolding provenance»: компонент хранит ссылку на исходный шаблон и его версию, а владелец получает уведомление при выходе новой версии — [Red Hat Developer Hub 1.9: Configuring templates](https://docs.redhat.com/de/documentation/red_hat_developer_hub/1.9/html/customizing_red_hat_developer_hub/configuring-templates)
- Документация Spotify Portal советует узкие шаблоны под конкретный сценарий, потому что их проще сопровождать — [Spotify Portal: scaffolder how-to guides](https://backstage.spotify.com/docs/portal/core-features-and-plugins/scaffolder/how-to-guides.md)

**Nx**

- `nx migrate` работает в две фазы. Первая обновляет версии в `package.json` и пишет `migrations.json` со списком миграций; вторая (`nx --run-migrations`) применяет их по одной. Миграции поставляет каждый плагин для своей области (например, плагин Vite обновляет конфигурацию Vite). Рекомендуется идти по одной мажорной версии за раз — [Nx: Automate updating dependencies](https://nx.dev/docs/features/automate-updating-dependencies)
- Кроме миграций-генераторов появились «prompt-based» миграции, которые выполняет ИИ-агент, и гибридные; Nx может коммитить каждую миграцию отдельно и проверять lint, сборку и тесты затронутых проектов — [Nx: Automate updating dependencies](https://nx.dev/docs/features/automate-updating-dependencies)

**Angular**

- `ng update` обновляет пакеты и запускает их миграции. Флаги: `--migrate-only` (только миграции), `--from`/`--to` (диапазон версий), `--name` (одна миграция), `--create-commits`, `--allow-dirty` (по умолчанию команда отказывается работать в репозитории с незакоммиченными изменениями) — [angular.dev: ng update](https://angular.dev/cli/update)

**Rails**

- `bin/rails app:update` для каждого изменённого файла спрашивает, перезаписать ли его; `d` показывает разницу. Инструменты сравнения и слияния задаются переменными `THOR_DIFF` и `THOR_MERGE` — [Rails Guides: Upgrading Ruby on Rails](https://guides.rubyonrails.org/upgrading_ruby_on_rails.html)
- Пользователи описывают ручную настройку `THOR_MERGE` (vimdiff, VS Code), чтобы получить слияние вместо выбора «перезаписать или оставить» — [dev.to: Updating Rails applications with vimdiff](https://dev.to/rodreegez/updating-rails-applications-with-vimdiff-3a75), [форум Rails](https://discuss.rubyonrails.org/t/update-rails-vscode-merge/89388)
- Ведомственное руководство советует принимать изменения через `git add --patch` и просматривать разницу перед коммитом — [GOV.UK: How to upgrade Rails](https://docs.publishing.service.gov.uk/manual/how-to-upgrade-rails)

**Spring Boot**

- Каждый релиз Spring Boot даёт «curated list of dependencies»; версии этих зависимостей в сборке указывать не нужно, и «when you upgrade Spring Boot itself, these dependencies are upgraded as well in a consistent way». Список доступен как BOM `spring-boot-dependencies` — [Spring Boot: Build Systems](https://docs.spring.io/spring-boot/reference/using/build-systems.html)
- Переопределение разрешено: «You can still specify a version and override Spring Boot's recommendations if you need to do so» — [Spring Boot: Build Systems](https://docs.spring.io/spring-boot/reference/using/build-systems.html)
- Стартеры — наборы описаний зависимостей под сценарий (`spring-boot-starter-data-jpa`) с «consistent, supported set of managed transitive dependencies» — [Spring Boot: Build Systems](https://docs.spring.io/spring-boot/reference/using/build-systems.html)

**Генераторы из экосистемы Go**

- Kratos: релиз v3.0.0 от 26 июня 2026 года — [GitHub API: go-kratos/kratos](https://api.github.com/repos/go-kratos/kratos/releases/latest). Команда `kratos upgrade` обновляет сам CLI и плагины protoc через `go install ...@latest` и файлы проекта не трогает — [описание kratos upgrade (сторонний сайт документации)](https://www.mintlify.com/go-kratos/kratos/cli/kratos-upgrade). Переход v2→v3 описан руководством по миграции с шагами `go generate ./...` и `go mod tidy` — [Kratos: v2-to-v3 migration](https://raw.githubusercontent.com/go-kratos/kratos/main/docs/migration/v2-to-v3.md)
- go-zero: `goctl upgrade` обновляет сам `goctl`; `goctl api new` создаёт новый проект — [go-zero: goctl commands](https://go-zero.dev/reference/goctl/commands)
- go-blueprint: около 9 тыс. звёзд, последний релиз v0.10.11 от 10 июля 2025 года — [GitHub API: Melkeydev/go-blueprint](https://api.github.com/repos/Melkeydev/go-blueprint). Установка через `go install ...@latest`, npm или brew. Варианты выбираются флагами при создании: `--framework` (Chi, Gin, Fiber, HttpRouter, Gorilla/mux, Echo), `--driver` (MySQL, Postgres, SQLite, MongoDB, Redis, ScyllaDB), `--advanced` с `--feature` (HTMX, GitHub Actions, WebSocket, Tailwind, Docker, React). Команды обновления или добавления возможности в существующий проект README не описывает — [go-blueprint README](https://github.com/Melkeydev/go-blueprint)

**Инструменты «как copier, но одним бинарником»**

- copier-go — порт copier на Go: тот же формат `copier.yml`, файл ответов, команды `copy`/`recopy`/`update`/`check-update`. Шаблоны рендерит `pongo2`, а не Jinja2, поэтому часть синтаксиса не поддерживается (фильтры с несколькими аргументами, `is defined`, расширения на Python). Версия v0.1.1 от 9 октября 2026 года, 0 звёзд, готовых бинарников README не упоминает — [copier-go README](https://github.com/fyltr/copier-go), [GitHub API: fyltr/copier-go](https://api.github.com/repos/fyltr/copier-go)
- rootstock — инструмент на Rust, автор заявляет трёхстороннее слияние при обновлении — [dev.to: I wanted Copier in Rust](https://dev.to/bodasooqa/i-wanted-copier-in-rust-so-i-wrote-rootstock-hcj)
- Автор Templator сознательно оставил в своём инструменте только рендеринг и отказался от обновлений — [Medium: Why I Stopped Using Copier](https://medium.com/@dariusmurawski/why-i-stopped-using-copier-and-built-templator-instead-9d2a218d9259)
- Генераторы на Go без подтверждённой функции обновления: gruntwork-io/boilerplate (v0.17.1, 23 ноября 2026, 354 звезды) и hay-kot/scaffold (v0.13.1, 12 марта 2026, 182 звезды; описан как «cookie cutter alternative with in-project scaffolding») — [GitHub API: gruntwork-io/boilerplate](https://api.github.com/repos/gruntwork-io/boilerplate), [GitHub API: hay-kot/scaffold](https://api.github.com/repos/hay-kot/scaffold)

**Yeoman**

- `yo` жив: релиз v8.1.0 от 7 декабря 2026 года — [GitHub API: yeoman/yo](https://api.github.com/repos/yeoman/yo)

### Inferences

- Запланированный `new upgrade` по шагам повторяет `copier update` и `kubebuilder alpha update`. Оригинального в алгоритме нет, и это хорошо: приём проверен двумя независимыми проектами.
- Kubebuilder — ближайший аналог по ситуации: Go-проект, единый бинарник, файл происхождения (`PROJECT` ↔ `.platform.yaml`), слияние средствами git, плановое задание в CI. При этом команда спустя годы остаётся в `alpha`, а для старых проектов потребовался отдельный шаг `alpha generate`. Отсюда урок: штамп версии нужно писать с первого релиза генератора, иначе обновление старых проектов превращается в отдельную задачу.
- Модель миграций (Nx, Angular) принципиально другая: обновление поставляет библиотека, а не шаблон. Она лучше ложится на «логика живёт в библиотеках», но требует писать кодмоды под каждое ломающее изменение.
- В экосистеме Go нет ни одного распространённого генератора сервисов с обновлением. Это либо свободная ниша, либо признак того, что пользователи Go не ждут такой функции от фреймворка. Данных, чтобы выбрать между этими объяснениями, нет.

### Gaps

- Не проверено по первоисточнику в этой сессии (известно по памяти, требует ссылки перед включением в отчёт): cookiecutter сам по себе не умеет обновлять проект; Yeoman при повторном запуске спрашивает о перезаписи каждого файла; projen имеет «escape hatches» для точечных правок синтезированных файлов; create-t3-app не имеет команды обновления; operator-sdk опирается на kubebuilder и его механику обновления.
- Encore и Buf: их CLI не генерируют редактируемый каркас сервиса в том смысле, который здесь обсуждается; официальные страницы не открывались.
- «Atlas of Go starter kits»: источник с таким названием не найден. Если имелся в виду обзор стартовых наборов для Go, это отдельный поиск.
- Точный текст про `packageGroup` и поле `ng-update` в `package.json` на открытой странице Angular отсутствует; требование «по одной мажорной версии» для Angular не подтверждено (для Nx подтверждено).
- Количественных данных о доле конфликтов при `copier update` или `kubebuilder alpha update` найти не удалось; есть только отдельные жалобы.

## 2. Свой CLI `new`/`upgrade` или готовый инструмент

### Takeaway

Свой небольшой CLI на Go оправдан: единственный зрелый готовый вариант — copier — требует Python, а порт на Go незрел. Но писать стоит только тонкую обвязку: рендеринг шаблона и штамп, а слияние отдать git, как это сделал kubebuilder.

### Cited Findings

- copier — зрелый и активно развиваемый проект (v9.19.1, октябрь 2026), но это утилита на Python — [GitHub API: copier-org/copier](https://api.github.com/repos/copier-org/copier)
- copier-go не может служить заменой: v0.1.1, 0 звёзд, неполная совместимость с Jinja2 — [copier-go README](https://github.com/fyltr/copier-go)
- Инструменты для Go ставятся командой `go install pkg@version`; при этом `go.mod` текущего каталога игнорируется, а в `go.mod` устанавливаемого модуля не должно быть директив `replace` и `exclude` — [Go Modules Reference](https://go.dev/ref/mod)
- Примеры привычного способа установки в экосистеме: go-blueprint (`go install github.com/melkeydev/go-blueprint@latest`), kratos и goctl (обновляются через `go install ...@latest`) — [go-blueprint README](https://github.com/Melkeydev/go-blueprint), [go-zero: goctl commands](https://go-zero.dev/reference/goctl/commands)
- Kubebuilder для чистой генерации старой версии использует `cliVersion` из `PROJECT`, чтобы выбрать нужную версию CLI для повторного создания каркаса — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Kubebuilder не пишет собственный алгоритм слияния: он создаёт ветки и вызывает слияние git, включая настройки `merge.renameLimit` и `diff.renameLimit` — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- `gonew` уже умеет «скопировать модуль-образец нужной версии и сменить путь модуля», но остаётся экспериментальным — [pkg.go.dev: gonew](https://pkg.go.dev/golang.org/x/tools/cmd/gonew)

### Inferences

- Сильный довод за свой CLI на Go: шаблон можно встроить в бинарник генератора, и тогда версия шаблона равна версии модуля генератора. Чистая генерация старой версии сводится к запуску генератора нужной версии (`go run <модуль генератора>@vX.Y.Z`), а неизменность старых версий обеспечивают прокси модулей и база контрольных сумм Go. Это снимает риск «старые версии шаблона должны оставаться воспроизводимыми» без собственной инфраструктуры. Для copier то же самое потребовало бы хранить теги шаблона и фиксировать версию самого copier.
- Объём собственного кода небольшой: рендеринг через `text/template`, запись и чтение `.platform.yaml`, вызов git для слияния, вызов `go get` для `go.mod`. Собственный алгоритм трёхстороннего слияния писать не нужно.
- Условие из справочника Go накладывает ограничение на сам генератор: его `go.mod` не должен содержать `replace`, иначе `go run`/`go install` с версией не сработает.
- Чтобы не закрывать дорогу тем, кто не хочет ставить генератор, эталонный сервис в репозитории шаблона стоит держать компилируемым Go-модулем. Тогда вариант по умолчанию создаётся и стандартным `gonew`, а CI шаблона проверяет настоящий код, а не текстовые заготовки.

### Gaps

- Нет опросов или иных данных о том, что именно пользователи Go ожидают от генератора (единый бинарник, `go run`, brew). Вывод сделан по практике популярных проектов.
- Поведение `go run pkg@version` не процитировано: нужный раздел справочника не попал в прочитанную часть страницы. Поведение `go install pkg@version` подтверждено.
- Не проверено, как рендерить шаблон так, чтобы эталонный сервис оставался компилируемым (маркеры в комментариях, отдельные каталоги на возможность). Это вопрос проектирования, а не поиска.

## 3. Какая модель удерживает сервисы от расхождения

### Takeaway

Источники сходятся в одном: чем меньше кода скопировано в сервис, тем меньше расхождение; шаблон должен быть тонким, а изменяемое поведение — жить в версионируемых зависимостях (библиотеки, базовый образ, переиспользуемые CI-конвейеры, общий chart). Строгих сравнительных данных по четырём моделям нет, есть согласованные мнения практиков.

### Cited Findings

- Spotify определяет Golden Path как «the "opinionated and supported" path to "build something"» и оставляет его необязательным: «you can of course leave the Golden Path and do your own thing, but then you will not have the same support». Golden Path у них — это прежде всего пошаговое руководство, которое обновляется вместе с инструментами — [Spotify Engineering: How We Use Golden Paths](https://engineering.atspotify.com/2020/8/how-we-use-golden-paths-to-solve-fragmentation-in-our-software-ecosystem)
- Golden Paths у Spotify сопоставляют с «paved road» у Netflix; они дают стандартный каркас проекта — [InfoQ: Spotify paved paths](https://www.infoq.com/news/2021/03/spotify-paved-paths)
- Белая книга CNCF по платформам: платформа должна быть компонуемой — «A platform should be composable and enable product teams to use only parts of its offerings»; команды должны иметь возможность брать нужное вне платформы; платформы, которые полагаются на «top-down mandates», почти наверняка встретят сопротивление. Golden path описан как связка шаблона и документации — [CNCF TAG App Delivery: Platforms White Paper](https://tag-app-delivery.cncf.io/whitepapers/platforms/)
- Thoughtworks Technology Radar, техника «tailored service templates»: шаблон даёт разумные значения по умолчанию (веб-фреймворк, журналирование, мониторинг, сборка, упаковка, развёртывание) и служит лёгким механизмом управления. Запись не входит в текущий выпуск Radar, последнее обновление — октябрь 2020 года — [Thoughtworks Radar: Tailored service templates](https://www.thoughtworks.com/radar/techniques/tailored-service-templates)
- Мартин Фаулер: разумное значение по умолчанию нужно пересматривать в новом контексте и переопределять, когда обстоятельства изменились — [martinfowler.com: SensibleDefault](https://martinfowler.com/bliki/SensibleDefault.html)
- Статья о расхождении шаблонов (октябрь 2026) различает два вида: «upstream drift» (шаблон улучшился, сервисы остались на старой версии) и «downstream drift» (команды правят сгенерированные файлы). Автор утверждает, что каждая генерация по сути создаёт форк — [AppScale Blog: Template Drift](https://appscale.blog/en/blog/golden-path-template-drift-lifecycle-scaffolded-services-update-propagation-2026)
- Та же статья рекомендует «тонкий шаблон». В шаблоне остаются каркас сервиса и закреплённые версии. В библиотеку платформы уходят журналирование, трассировка, политика повторов и тайм-аутов, обработчики проверки состояния, промежуточные обработчики авторизации. В переиспользуемые CI-конвейеры — сборка, тесты, сканирование, подпись, публикация. В общий chart — форма развёртывания; сервис даёт только значения — [AppScale Blog: Template Drift](https://appscale.blog/en/blog/golden-path-template-drift-lifecycle-scaffolded-services-update-propagation-2026)
- Перечисленные там же антипаттерны: «толстые» шаблоны; отсутствие штампа версии; принудительная перезапись локальных правок; поток PR без уверенности в CI; необязательные PR без политики; удаление старых версий шаблона (ломает сравнение) — [AppScale Blog: Template Drift](https://appscale.blog/en/blog/golden-path-template-drift-lifecycle-scaffolded-services-update-propagation-2026)
- Предложенные там же метрики: распределение версий шаблона по сервисам; время доставки релиза до 90 % сервисов; доля сервисов, правящих конкретный файл (если около трети — файл стоит пересмотреть); доля PR с обновлением, принятых без правок. Числовые цели в статье иллюстративные, примеров реальных компаний нет — [AppScale Blog: Template Drift](https://appscale.blog/en/blog/golden-path-template-drift-lifecycle-scaffolded-services-update-propagation-2026)
- Практическое руководство: каждому значению по умолчанию нужен описанный способ отказа, иначе команды на второй день делают форк шаблона и теряют обновления — [devopsness: Golden Paths in Platform Engineering](https://www.devopsness.com/blog/platform-engineering-golden-paths)
- projen реализует модель (c): файлы генерируются и вручную не редактируются — [projen: Introduction](https://projen.io/docs/introduction/)

### Inferences

- План уже следует главной рекомендации: каркас тонкий, логика в библиотеках. Это модель (b) с обновлением по модели (a) для остатка. Направление верное.
- Следующий шаг в ту же сторону — уменьшить число файлов, которые вообще нужно сливать. Каждый файл каркаса стоит отнести к одному из трёх классов: принадлежит платформе (перезаписывается целиком, правки не ожидаются), принадлежит сервису (после генерации не трогается), сливается. Третий класс должен быть как можно меньше. Опция `--restore-path` у kubebuilder и правило copier про удалённые файлы показывают, что зрелые инструменты приходят к такому же разделению.
- Модель (c) для Go-сервиса плохо применима к `cmd/` и `internal/bootstrap`: это код, который пользователь должен читать и менять. Она применима к конфигурации линтера и CI, если те подключаются ссылкой на общий источник, а не копируются.
- Модель (d) «только библиотеки, пример и документация» — не альтернатива, а обязательный нижний слой для публичного проекта. Белая книга CNCF и Spotify прямо говорят о необязательности и о возможности брать часть платформы.
- Статья AppScale — мнение одного автора без данных компаний. Её стоит использовать как сводку приёмов, а не как доказательство.

### Gaps

- Первичных материалов Netflix о «paved road» в части шаблонов и обновления сервисов найти не удалось; связь подтверждена только пересказом InfoQ.
- Team Topologies: источники не открывались, прямых цитат нет.
- Нет исследований с измерениями, которые сравнивают четыре модели по расхождению сервисов.
- Нет данных о том, как Spotify технически доносит изменения шаблонов до существующих сервисов.

## 4. Возможности шаблона, варианты и заменяемые модули

### Takeaway

Зрелые генераторы избегают условных веток внутри общих файлов: необязательное оформляют как добавляемый плагин или отдельную команду (`kubebuilder create api`, плагины, `ng add`), а не как флаг первичной генерации. Заменяемость модулей и обновление через слияние конфликтуют напрямую: после замены модуля файлы этой возможности перестают совпадать с шаблоном, и генератору нужен явный способ перестать их обновлять.

### Cited Findings

- Kubebuilder: возможности подключаются плагинами при инициализации и позже, через `create api`, `create webhook`, `edit` с флагом `--plugins`; пользователь может включать и отключать отдельные возможности — [Kubebuilder Book: Plugins](https://book.kubebuilder.io/plugins/plugins)
- Kubebuilder: для обновления нужен штамп в `PROJECT`, по которому каркас воспроизводится заново — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- copier: ответы можно изменить при обновлении (`--data`, `--data-file`), а `--vcs-ref=:current:` меняет ответы без смены версии шаблона. Так возможность добавляется в существующий проект — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- copier: удалённые пользователем файлы исключаются из будущих обновлений — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- go-blueprint: шесть фреймворков, шесть драйверов БД и шесть дополнительных возможностей выбираются флагами при создании; добавление возможности позже не описано — [go-blueprint README](https://github.com/Melkeydev/go-blueprint)
- Nx: каждый плагин сам поставляет миграции для своей области, а Nx собирает их со всех установленных плагинов — [Nx: Automate updating dependencies](https://nx.dev/docs/features/automate-updating-dependencies)
- Spring Boot: необязательные возможности выражены зависимостями-стартерами, а не вариантами генерации — [Spring Boot: Build Systems](https://docs.spring.io/spring-boot/reference/using/build-systems.html)
- Документация Spotify Portal советует узкие шаблоны под сценарий вместо одного универсального — [Spotify Portal: scaffolder how-to guides](https://backstage.spotify.com/docs/portal/core-features-and-plugins/scaffolder/how-to-guides.md)

### Inferences

- «CI шаблона проверяет все сочетания возможностей» растёт как 2^n: при десяти независимых возможностях это 1024 сборки. Обычные способы сдержать рост: возможности не пересекаются по файлам (каждая добавляет свои файлы и одну строку подключения в точке сборки приложения); проверяются «ничего», «всё» и каждая по отдельности, а попарные сочетания — выборочно.
- Возможность стоит делать добавляемой: одна команда `add <feature>` и для новой, и для существующей службы. Тогда `new` — это базовый каркас плюс последовательность `add`, а `.platform.yaml` хранит список применённых возможностей. Это путь kubebuilder; copier решает ту же задачу повторным ответом на вопросы.
- Чем больше возможность реализована библиотекой и чем меньше сгенерированным кодом, тем дешевле сочетания. Идеальная возможность — это зависимость и несколько строк подключения, как стартер Spring Boot.
- Для заменяемых модулей нужен явный статус «отсоединено». Пользователь, заменивший транспорт или БД, помечает возможность в `.platform.yaml` как отсоединённую, и `upgrade` перестаёт трогать её файлы. Без этого каждое обновление будет давать конфликты в заменённом коде. Правило copier про удалённые файлы — частный случай того же приёма.
- Замена модуля выражается через интерфейсы библиотек, а не через варианты шаблона. Шаблон генерирует только «золотой путь»; альтернативы описываются документацией и примерами. Поддерживать в шаблоне по варианту на каждую альтернативу — прямой путь к комбинаторному росту, как у go-blueprint (6 × 6 × наборы возможностей).

### Gaps

- Документация `ng add` не открывалась; утверждение о том, что `ng add` добавляет возможность в существующий проект, не подтверждено ссылкой.
- Не найдено описаний того, как kubebuilder тестирует сочетания плагинов.
- Не найдено опубликованного опыта, как генераторы с обновлением ведут себя после замены пользователем целого компонента.

## 5. BOM и «релизный поезд» в Go; библиотеки без шаблона

### Takeaway

В Go нет BOM, и набор версий нельзя навязать: выбор минимальных версий (MVS) берёт наибольшую из запрошенных кем-либо в графе, а `go get -u` поднимает всё до последних версий. Поэтому «проверенный набор» в Go — это нижняя граница и рекомендация, а не замок. Правило «Renovate в сервисах игнорирует библиотеки платформы» для публичного проекта стоит заменить на «обновляет их группой», а библиотеки должны полноценно работать без шаблона и генератора.

### Cited Findings

- MVS: обход графа начинается с главного модуля и запоминает наибольшую требуемую версию каждого модуля; эти версии и составляют список сборки. Версии новее тех, что кто-то требует, не выбираются — [Go Modules Reference](https://go.dev/ref/mod)
- Версии в `go.mod` — «minimum versions and may be increased automatically as new dependencies are added» — [Go Modules Reference](https://go.dev/ref/mod)
- `go get -u` обновляет модули, которые дают пакеты, прямо или косвенно импортируемые указанными пакетами, до последних версий; пример из справочника — `go get -u ./...` — [Go Modules Reference](https://go.dev/ref/mod)
- Директивы `exclude` и `replace` действуют только в `go.mod` главного модуля и игнорируются в остальных — [Go Modules Reference](https://go.dev/ref/mod)
- OpenTelemetry Go решает задачу «набор модулей одной версии» инструментом multimod: файл `versions.yaml` описывает именованные наборы модулей (например, `stable-v1`) с общей версией, `multimod verify` проверяет согласованность, релиз выпускает набор целиком. Обновление ядра обычно требует релиза всех наборов — [pkg.go.dev: go.opentelemetry.io/build-tools/multimod](https://pkg.go.dev/go.opentelemetry.io/build-tools/multimod), [AWS Open Source Blog: Go MultiMod](https://aws.amazon.com/blogs/opensource/simplifying-opentelemetry-collector-and-go-library-releases-with-the-go-multimod-tool)
- Spring Boot: BOM управляет версиями, но переопределение явно разрешено; при обновлении Spring Boot управляемые зависимости обновляются согласованно — [Spring Boot: Build Systems](https://docs.spring.io/spring-boot/reference/using/build-systems.html)
- Renovate, менеджер `gomod`: обновляет `require`, `replace`, `toolchain`, `tool`; косвенные зависимости по умолчанию отключены; `postUpdateOptions` включает `gomodTidy` и `gomodUpdateImportPaths` (правка путей импорта при мажорном обновлении). При мажорных обновлениях Renovate меняет только `go.mod`, код приложения не правит — [Renovate: gomod manager](https://docs.renovatebot.com/modules/manager/gomod/)
- Белая книга CNCF: команды должны иметь возможность использовать только часть платформы — [CNCF TAG App Delivery: Platforms White Paper](https://tag-app-delivery.cncf.io/whitepapers/platforms/)
- Spotify: уйти с Golden Path можно, но поддержки будет меньше — [Spotify Engineering: How We Use Golden Paths](https://engineering.atspotify.com/2020/8/how-we-use-golden-paths-to-solve-fragmentation-in-our-software-ecosystem)

### Inferences

- Закрепить набор версий в сервисе нельзя. Любая сторонняя зависимость, которая требует более новую версию библиотеки платформы, поднимет её через MVS; любой пользователь, выполнивший `go get -u ./...`, получит последние версии всех библиотек платформы. Эталонный `go.mod` шаблона задаёт только нижнюю границу.
- Отсюда требование к библиотекам: каждая соблюдает SemVer и совместима с любой более новой минорной версией соседних библиотек. «Протестированный набор» шаблона — это одна из проверенных точек, а не единственная рабочая.
- Запрет Renovate обновлять библиотеки платформы в сервисах для публичного проекта вреден по трём причинам. Первая: исправления безопасности начинают зависеть от релиза шаблона. Вторая: пользователи без шаблона вообще остаются без канала обновления. Третья: правило расходится с привычкой `go get -u` и всё равно не выполняется технически. Разумная замена: готовый пресет Renovate, который объединяет библиотеки платформы в одну группу (один PR на весь набор); патчи и минорные версии приходят сразу, а обновление шаблона нужно только там, где меняется сам каркас.
- Аналог BOM в Go, если он понадобится: мета-модуль, который требует согласованные версии всех библиотек платформы. Сервис, зависящий от него, получает нижние границы одним `go get`. Это оценка по свойствам MVS; распространённого прецедента такого модуля в ходе исследования не найдено.
- Более простая альтернатива мета-модулю — выпускать библиотеки наборами с общей версией, как OpenTelemetry. Тогда «набор vX.Y» понятен без шаблона и без отдельного модуля. Цена — релиз всех модулей набора разом.
- Пользователи, которые берут только библиотеки, должны получать полноценный продукт: документацию по подключению каждой библиотеки без генератора, пример сборки приложения вручную и отсутствие скрытых требований к структуре каталогов. Для них шаблон — только пример.
- Модель Spring Boot близка к задуманной (набор версий + стартеры), и в ней переопределение версии — штатная операция. Строгий «поезд» жёстче, чем принятый в индустрии образец.

### Gaps

- Kubernetes staging: источники не открывались, в заметках механизм не описан.
- Не найдено опубликованного примера «мета-модуля» как BOM в Go с оценкой опыта.
- Точные имена параметров Renovate для группировки и отключения пакетов (`packageRules`, `groupName`, `enabled`) по документации в этой сессии не проверялись; проверена только страница менеджера `gomod`.
- Поведение Renovate с модулями, которые выпускаются набором из одного репозитория, не проверялось.

## 6. Риски и способы их снизить

### Takeaway

Главные риски плана — задержка исправлений из-за «узкого горла» шаблона и усталость от конфликтов. Оба снимаются одним решением: развязать доставку библиотек и доставку каркаса, а в каркасе оставить как можно меньше сливаемых файлов.

### Cited Findings

- Усталость от конфликтов: при большом отставании конфликтов становится слишком много, и сопровождающие шаблонов советуют обновляться по шагам через промежуточные версии — [python-copier-template: how to update](https://diamondlightsource.github.io/python-copier-template/main/how-to/update-template.html)
- Конфликт двух источников правды: файл, который обновляют и шаблон, и другой инструмент, конфликтует при каждом обновлении — [обсуждение copier-org #1572](https://github.com/orgs/copier-org/discussions/1572)
- Автоматический режим: `kubebuilder alpha update --force` коммитит результат с маркерами конфликтов, чтобы плановое задание всегда создавало ветку; дальше нужна ручная правка — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Защита от случайного коммита конфликтов: pre-commit-хук на маркеры и на файлы `.rej` — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- Воспроизводимость старых версий: kubebuilder хранит `cliVersion` и запускает CLI старой версии; для проектов без штампа понадобился отдельный шаг `alpha generate` — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Хрупкость самого генератора: документация copier предупреждает, что обновление может сломаться из-за недоступных внешних ресурсов или несовместимых расширений; запасной путь — `recopy` с потерей умного слияния — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/)
- Чистое дерево как условие: copier требует чистый `git status`, `ng update` по умолчанию отказывается работать с незакоммиченными изменениями — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/), [angular.dev: ng update](https://angular.dev/cli/update)
- После слияния kubebuilder запускает генерацию и форматирование (`make manifests generate fmt vet lint-fix`), чтобы убрать вторичные расхождения — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Антипаттерны по сводной статье: удаление старых версий шаблона, поток PR без уверенности в CI, принудительная перезапись — [AppScale Blog: Template Drift](https://appscale.blog/en/blog/golden-path-template-drift-lifecycle-scaffolded-services-update-propagation-2026)
- Мажорные обновления зависимостей Renovate сам до конца не доводит: меняется только `go.mod`, код остаётся на человеке — [Renovate: gomod manager](https://docs.renovatebot.com/modules/manager/gomod/)
- Миграции как альтернатива ручной правке при ломающих изменениях: Nx и Angular поставляют их вместе с пакетами — [Nx: Automate updating dependencies](https://nx.dev/docs/features/automate-updating-dependencies), [angular.dev: ng update](https://angular.dev/cli/update)

### Inferences

- Задержка исправлений безопасности. В текущем плане путь такой: релиз библиотеки → MR Renovate в шаблон → CI по всем сочетаниям → релиз шаблона → плановое задание в сервисе → PR → слияние. Каждое звено добавляет время, а в публичном проекте последние звенья автор не контролирует. Снижение риска: библиотеки доходят до сервисов напрямую (Renovate или `go get`), шаблон только подтверждает набор задним числом.
- Шаблон как узкое горло. Если сервис может обновить библиотеку сам, релиз шаблона перестаёт блокировать что-либо, кроме изменений каркаса. Признанная в решении цена почти исчезает.
- Детерминированность генерации. Для трёхстороннего слияния генерация с теми же ответами обязана давать байт-в-байт тот же результат. Нужно исключить из шаблона даты, случайные значения, обращения к сети и «последние версии», а порядок вывода сделать стабильным. Встраивание шаблона в бинарник генератора даёт это почти бесплатно; проверяется тестом «сгенерировать дважды и сравнить».
- `go.mod` и `go.sum` правильно исключены из текстового слияния. Туда же стоит отнести любые сгенерированные файлы (код из protobuf, моки): их надо перегенерировать после слияния, как kubebuilder делает через `make`.
- Форматирование и линтер должны запускаться после слияния автоматически, иначе вторичные расхождения выглядят как конфликты.
- Усталость от PR: плановое задание в каждом сервисе, открывающее PR на каждый релиз шаблона, при частых релизах превратится в шум. Если шаблон выпускается только при изменении каркаса, таких PR будет немного.
- Для ломающих изменений в API библиотек трёхстороннее слияние каркаса не помогает: пользовательский код вне каркаса оно не трогает. Здесь нужны либо руководства по миграции (как у Kratos v2→v3), либо кодмоды (как у Nx и Angular). Для первой версии достаточно руководств.

### Gaps

- Не найдено данных о реальном времени доставки исправлений безопасности в схемах с шаблоном-посредником.
- Не найдено отчётов о том, как часто автоматические PR с обновлением шаблона сливаются без правок в реальных организациях; цифра «выше 70 %» в сводной статье — цель, а не измерение.
- Не найдено разборов инцидентов, вызванных недетерминированной генерацией.

## 7. Рекомендация: что оставить, что изменить, что взять готовым, минимальная версия

### Takeaway

Оставить тонкий каркас, штамп происхождения и трёхстороннее слияние. Изменить роль шаблона: из единственного канала доставки библиотек он должен стать проверенным снимком и источником каркаса. Минимальная версия — компилируемый эталонный сервис, `new` со штампом и документация подключения библиотек вручную; `upgrade` добавляется вторым шагом, когда появится вторая версия шаблона.

### Cited Findings

- Трёхстороннее слияние по штампу версии — рабочий приём двух независимых проектов — [copier: Updating a project](https://copier.readthedocs.io/en/stable/updating/), [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Слияние можно отдать git и не писать самим — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update)
- Плановое задание обновления в CI — готовый образец у kubebuilder (плагин autoupdate) и cruft — [Kubebuilder Book: alpha update](https://book.kubebuilder.io/reference/commands/alpha_update), [cruft на GitHub](https://github.com/cruft/cruft)
- Набор версий в Go нельзя закрепить в сервисе из-за MVS и `go get -u` — [Go Modules Reference](https://go.dev/ref/mod)
- Платформа должна допускать использование по частям — [CNCF TAG App Delivery: Platforms White Paper](https://tag-app-delivery.cncf.io/whitepapers/platforms/)
- Golden Path необязателен и включает руководство, а не только шаблон — [Spotify Engineering: How We Use Golden Paths](https://engineering.atspotify.com/2020/8/how-we-use-golden-paths-to-solve-fragmentation-in-our-software-ecosystem)
- Готового зрелого инструмента на Go с обновлением нет: copier-go — v0.1.1 без пользователей; `gonew` экспериментален и без обновления — [copier-go README](https://github.com/fyltr/copier-go), [pkg.go.dev: gonew](https://pkg.go.dev/golang.org/x/tools/cmd/gonew)
- Наборы модулей с общей версией — практика OpenTelemetry Go — [pkg.go.dev: multimod](https://pkg.go.dev/go.opentelemetry.io/build-tools/multimod)
- Renovate умеет обновлять модули Go и приводить `go.mod` в порядок после обновления — [Renovate: gomod manager](https://docs.renovatebot.com/modules/manager/gomod/)

### Inferences

Всё в этом подразделе — выводы исследователя из приведённых выше фактов.

**Оставить**

- Пункт 1 плана: тонкий редактируемый каркас, логика в библиотеках.
- Пункт 3: штамп в `.platform.yaml` (версия генератора и шаблона, путь модуля, возможности). Писать его с первого релиза.
- Пункт 4: чистая генерация двух версий и трёхстороннее слияние по файлам; `go.mod` обновляется через `go get`, а не слиянием текста.
- SemVer у шаблона и проверка сочетаний возможностей в CI шаблона.

**Изменить**

- Пункт 5: убрать правило «Renovate в сервисах игнорирует библиотеки платформы». Вместо него — пресет Renovate, объединяющий библиотеки платформы в одну группу. Библиотеки приходят в сервис напрямую, шаблон — только при изменении каркаса.
- Пункт 2: назвать эталонный `go.mod` «проверенным минимальным набором», а не BOM. Совместимость обеспечивается SemVer библиотек, а не закреплением версий.
- Библиотеки объявить самостоятельным продуктом: каждая подключается без генератора; в документации есть раздел «сборка сервиса вручную»; шаблон описан как удобный путь, а не как условие.
- Возможности сделать добавляемыми (`add <feature>`), не пересекающимися по файлам. Ввести статус «отсоединено» для возможностей, которые пользователь заменил своей реализацией.
- Разделить файлы каркаса на три класса: принадлежит платформе, принадлежит сервису, сливается. Третий класс держать минимальным.
- Плановое задание обновления сделать необязательной возможностью, а не частью каждого сервиса по умолчанию.
- Версию шаблона привязать к версии модуля генератора, шаблон встроить в бинарник. Тогда старая версия воспроизводится запуском генератора нужной версии.

**Взять готовым**

- Слияние — git (ветки и слияние, как у kubebuilder, либо `git merge-file` по файлам).
- Доставка версий библиотек — Renovate.
- Создание проекта без параметров — совместимость с `gonew` как запасной путь.
- Согласованный выпуск нескольких модулей — подход наборов версий по образцу multimod, если библиотеки живут в одном репозитории.
- copier — как резерв, если свой генератор окажется дороже ожидаемого. Цена — зависимость от Python у каждого пользователя.

**Писать самим**

- Тонкий CLI: рендеринг встроенного шаблона, чтение и запись `.platform.yaml`, вызов git и `go get`. Собственный алгоритм слияния и собственный планировщик обновлений не нужны.

**Минимальная версия**

1. Библиотеки с документацией по ручному подключению и один компилируемый эталонный сервис, который проверяется в CI.
2. `new`: создаёт сервис из встроенного шаблона, пишет `.platform.yaml`. Возможностей одна-две (например, postgres), каждая — отдельные файлы плюс одна точка подключения.
3. Пресет Renovate для группы библиотек платформы.
4. Тест детерминированности: две генерации с одинаковыми ответами дают одинаковый результат.
5. `upgrade` — после выхода второй версии шаблона, по образцу `kubebuilder alpha update`: по умолчанию остановка на конфликте, флаг принудительного коммита с маркерами для CI.
6. Отложить: плановые PR в сервисах, `add <feature>` для существующих сервисов, кодмоды, мета-модуль.

### Gaps

- Рекомендация не проверена на практике: в экосистеме Go нет общеизвестного прецедента фреймворка, который успешно обновляет каркас сервисов через слияние. Kubebuilder — ближайший аналог, но его команда всё ещё в `alpha`.
- Не оценена трудоёмкость собственного CLI в сравнении с принятием copier; оценка «объём небольшой» — суждение, а не расчёт.
- Не исследовано, как решение соотносится с универсальностью CI (GitHub и GitLab): плановое задание обновления придётся описывать для обеих систем. Это предмет соседней ветки исследования.
