# Переносимость CI-инструментария между GitHub Actions и GitLab CI

Состояние на 2026-12-18. Локальный репозиторий называется `ci`; владелец и имя репозитория в адресах заменены на `<owner>/<ci-repo>`.

Пометки в тексте:

- «(не проверено в этой сессии)» — утверждение взято из общих знаний о документации, первичный источник в этой сессии не открывался. Такие пункты вынесены в «Пробелы» или «Выводы», а не в «Факты».
- Оценки долей — мои оценки по подсчёту строк и шагов, а не измерение.

## 0. Аудит репозитория `ci`: что переносимо, что привязано к GitHub

### Takeaway

Команды проверок (lint, test, vuln, tidy, generate, arch-lint, buf, сборка образа) уже лежат в переносимом Taskfile, и перенос на GitLab их почти не трогает. Привязано к GitHub всё остальное: оркестрация, вычисление версий и имён образа, публикация, весь выпуск версии и способ доставки скриптов. По объёму это около половины репозитория, так что опасение владельца («половина CI на переписывание») подтверждается.

### Cited Findings

Источник всех пунктов этого раздела — файлы локального репозитория `ci` (пути относительно его корня).

**Объём по слоям (строки, без тестов и документов):**

| Слой | Файлы | Строк | Переносимость |
|---|---|---|---|
| Reusable workflows для потребителей | `.github/workflows/go-library.yml` (340), `go-service.yml` (337), `release.yml` (223), `platform-upgrade.yml` (100) | 1000 | 0 % — формат GitHub Actions |
| Собственный CI репозитория | `.github/workflows/ci.yml` (156), `release-ci.yml` (28) | 184 | 0 % |
| Taskfile-модули | `taskfiles/go.yml` (193), `taskfiles/service.yml` (118) | 311 | высокая, с оговорками ниже |
| Скрипты | `scripts/*.sh` (5 файлов) | 444 | частичная |
| Конфиги | `golangci/base.yml` (91), `renovate/*.json` (110) | 201 | частичная |
| Тесты скриптов и фикстур | `scripts/test/*` | около 1030 | тесты скриптов переносимы; `workflows_test.sh` проверяет файлы workflow GitHub |

**Задачи `go-library.yml`:**

| Задача | В переносимом слое | В YAML GitHub |
|---|---|---|
| `setup` | ничего | 25 строк bash и `jq`: разбор входа `go-versions`, значения по умолчанию `GO_OLDSTABLE`/`GO_STABLE`, запись в `$GITHUB_OUTPUT`, сообщения `::error`. Комментарий в файле объясняет причину: `env` недоступен в `strategy.matrix` |
| `version-check` | `scripts/version-check.sh` | второй `actions/checkout` репозитория workflow по `job.workflow_repository` и `job.workflow_sha`; пять аргументов скрипта берутся из контекстов `job.workflow_ref`, `job.workflow_sha`, `job.workflow_repository`, `github.repository` |
| `lint` | `task lint-install`, `task lint` | `actions/cache` для кеша golangci-lint, передача `LINT_ARGS` с `--output.sarif.path`, загрузка SARIF через `github/codeql-action/upload-sarif`, право `security-events: write`, условие «не PR из форка» |
| `tidy` | `task tidy-check` | только каркас (checkout, setup-go, setup-task) |
| `generate` | `task generate-check` | только каркас |
| `test` | `task test` (пишет `report.xml` и `coverage.out`) | `strategy.matrix` из выхода `setup`, сводка в `$GITHUB_STEP_SUMMARY` (15 строк bash: разбор `report.xml` и покрытия), `actions/upload-artifact` |
| `integration` | `task has-integration`, `task test-integration` | условные шаги по выходу шага |
| `vuln` | `task vuln` | условие «по расписанию выполняется только vuln» записано через `github.event_name != 'schedule'` в каждой задаче |

**Задачи `go-service.yml`:**

| Задача | В переносимом слое | В YAML GitHub |
|---|---|---|
| `library` | — | вызов `go-library.yml` как вложенного reusable workflow |
| `setup` | ничего | около 40 строк bash: версия сборки, имя образа `ghcr.io/$owner/$name`, решение «публиковать или нет» по событию и ref |
| `arch-lint` | `task arch-lint` | каркас |
| `proto` | `task proto-lint`, `task proto-breaking` | вычисление `BUF_AGAINST` из контекста pull request, `fetch-depth: 0` только для PR |
| `image` | `task image PUSH=false` | каркас |
| `image-publish` | `task image PUSH=true` | `docker/login-action` в `ghcr.io` с `secrets.GITHUB_TOKEN`, право `packages: write`, сборка аргументов ko (`--tags`, метки `org.opencontainers.image.*`) в bash внутри YAML, разбор digest из вывода, выход задачи |

**`release.yml`:**

| Шаг | В переносимом слое | В YAML GitHub |
|---|---|---|
| Запуск только на `main`, `main` не ушёл вперёд | ничего | `gh api repos/.../git/ref/heads/main` |
| Проверка CHANGELOG и тегов | `scripts/release-check.sh`, `scripts/release-notes.sh` | список тегов через `gh api --paginate .../matching-refs/tags/v` |
| «CI на коммите зелёный» | ничего | `gh run list --workflow ... --commit ... --event push`, разбор JSON |
| Тег и релиз | `release-notes.sh` даёт текст | `gh release create --target $SHA` (создаёт и тег), проверка, что тег указывает на проверенный коммит, через `gh api` |
| Запуск CI на теге | ничего | `gh workflow run ... --ref $VERSION`. Комментарий в файле объясняет причину: события от `GITHUB_TOKEN` не создают новых запусков, кроме `workflow_dispatch` |
| Защита | ничего | `environment: release` с правилом «только main», `concurrency`, права `contents: write` и `actions: write` |

**`platform-upgrade.yml`:** сравнение версий — в `scripts/platform-upgrade.sh`; последний релиз шаблона берётся через `gh release view --repo`, вход `token-source` принимает только `github-token`, результат пишется в `$GITHUB_STEP_SUMMARY`.

**Привязки к GitHub внутри «переносимого» слоя:**

- `taskfiles/go.yml`, задача `lint-config`: функция `golangci_base_url` (около 65 строк sh) выводит адрес `golangci/base.yml` из адреса подключения Taskfile. Она принимает только `https://github.com/...`, `git@github.com...` и `https://raw.githubusercontent.com/...` и всегда строит адрес `https://raw.githubusercontent.com/<repo>/<ref>/...`. Для другого хоста она завершается с кодом 2 и сообщением «ожидается github.com или raw.githubusercontent.com».
- Та же функция продублирована в `scripts/golangci-base-url.sh`; комментарий объясняет: «удалённый Taskfile не может вызвать файл из ci». Совпадение копий проверяет отдельный тест.
- `taskfiles/go.yml`, задача `lint-install`: скрипт установки скачивается с `raw.githubusercontent.com/golangci/golangci-lint/<версия>/install.sh`. Это адрес апстрима, а не платформы, но раннеру GitLab нужен выход на GitHub.
- `taskfiles/service.yml`, задача `image`: значение `BUILDINFO_PACKAGE` по умолчанию — путь пакета `buildinfo` модуля `core` на `github.com`; подсказка в сообщении об ошибке называет `ghcr.io`.
- `scripts/version-check.sh`: разбирает только адреса `github.com` (четыре формы), сверяет include с `job.workflow_repository`, для разыменования ref вызывает `git ls-remote https://github.com/<repo>.git`.
- `scripts/release-check.sh`: ссылка на первую версию должна иметь вид `.../releases/tag/vX.Y.Z` — это форма адреса GitHub; подсказки в сообщениях содержат `https://github.com/<owner>/<repo>/...`.
- `golangci/base.yml`: `goimports.local-prefixes` содержит префикс модулей платформы на `github.com`; правила `depguard` запрещают конкретные библиотеки (viper, zap, gRPC, DI-контейнеры) — это привязка не к GitHub, а к решениям платформы.
- `renovate/default.json`: `managerFilePatterns` покрывает `taskfiles/`, `.github/workflows/` и `Taskfile.yml`, но не `.gitlab-ci.yml` и не `templates/`; регулярное выражение версии `ci` в include жёстко содержит `https://github\.com/<owner>/<ci-repo>`; регулярное выражение тега пресета ищет `(?:github|local)>`; используются `datasourceTemplate: github-tags` и правило для `golangci/golangci-lint-action`.
- `renovate/service.json`: правило по `matchPackageNames` с префиксом модулей платформы на `github.com`.
- Все вызовы в workflow идут с `task --trusted-hosts github.com`.
- Доставка скриптов: `version-check`, `release` и `platform-upgrade` получают `scripts/` вторым `actions/checkout` в каталог `.platform-ci`. Механизм опирается на контексты `job.workflow_*`.

**Что в документах репозитория сказано о GitLab:**

- Спецификация `docs/superpowers/specs/2026-12-18-ci-design.md` прямо исключает поддержку GitLab: «Выводы о нём сохранены в ADR 0001 на случай возврата, но кода под GitLab нет».
- `docs/adr/0001-verified-stack.md` фиксирует причину переезда на GitHub: квота CI на gitlab.com Free (400 минут в месяц, публичные проекты тоже тратят минуты) и то, что Renovate на GitLab требует своего раннера.
- Тот же ADR (раздел 9, проверено 2026-12-17 на GitLab 19.8): CI/CD Components и Catalog — GA и доступны на Free; теги `vX.Y.Z` принимаются как версии; частичные версии работают только после публикации в каталоге; `rules:exists` в задаче компонента ищет файлы у потребителя; Code Quality, JUnit и Cobertura доступны на Free; токены группы и проекта на gitlab.com требуют Premium.
- Риск 1 того же ADR: путь модуля привязан к GitHub и к личному аккаунту, vanity-путь отклонён сознательно.

### Inferences

- **Оценка доли на переписывание.** Для GitLab нужно написать заново все 1000 строк workflow потребителей: формат не переносится. Из них около 280–300 строк — это bash с настоящей логикой внутри YAML (два `setup`, сводка тестов, `BUF_AGAINST`, аргументы ko и разбор digest, весь `release.yml`, `platform-upgrade.yml`). Этот объём сравним со всем слоем Taskfile (311 строк). Переносимо без правок примерно 12 команд проверок.
- **По областям:** проверки кода переносимы примерно на 90 % (нужно добавить выходные форматы для GitLab); сборка и публикация образа — примерно на 60 % (ko переносим, имя реестра, вход и метки — нет); выпуск версии — примерно на 30 % (переносимы только два скрипта работы с CHANGELOG); оркестрация — 0 %.
- **Главная скрытая привязка — не команды, а доставка.** Скрипты попадают в задачу через checkout репозитория workflow, эталон линтера — через адрес, выведенный из адреса Taskfile. Оба механизма работают только с GitHub. Именно они заставили дублировать 65 строк sh в Taskfile и в скрипте.
- Логика в `setup` обеих workflow, сводка тестов и аргументы ko — кандидаты на вынос в переносимый слой: они не зависят от GitHub по существу, только по способу записи результата (`$GITHUB_OUTPUT`, `$GITHUB_STEP_SUMMARY`, `::error`).
- Три вызова `gh api` (SHA ветки `main`, список тегов, SHA тега) заменяются на `git ls-remote` и работают на любом хостинге. По-настоящему зависят от API только «статус CI на коммите», «создать релиз» и «запустить workflow».
- Проверка «CI на коммите зелёный» и запуск CI на теге через `workflow_dispatch` — обход особенностей GitHub (отдельные workflow, запрет запусков от `GITHUB_TOKEN`). На GitLab выпуск может быть ручной задачей в том же пайплайне после всех стадий, и обе проверки не нужны. Их не надо абстрагировать.

### Gaps

- Файлы `scripts/test/fixtures.sh`, `workflows_test.sh`, `renovate.sh` и README целиком не читались; оценка переносимости тестов сделана по именам и размеру.
- Используют ли интеграционные тесты потребителей Docker (testcontainers), по `ci` не видно. Если да, на GitLab понадобится `docker:dind` или раннер с доступом к Docker; ADR 0001 упоминает, что в `core` такая задача уже была.

## 1. Механизмы переиспользования: GitHub reusable workflows против GitLab CI/CD components

### Takeaway

Оба механизма дают одно и то же: версионируемый шаблон пайплайна с типизированными входами. Но они несовместимы по формату и, главное, по распространению: компонент GitLab можно подключить только с того же экземпляра GitLab. Поэтому адаптер для GitLab должен физически лежать на GitLab.

### Cited Findings

- Компоненты GitLab лежат в каталоге `templates/` верхнего уровня: файл `templates/<имя>.yml` или каталог с `template.yml`. Потребителю передаётся только `template.yml`: «Only the `template.yml` file is used by other projects using the component». — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- Подключение: `include: - component: $CI_SERVER_FQDN/<project-path>/<component-name>@<version>` с необязательным `inputs`. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- «You can only reference components in the same GitLab instance as your project». Чтобы использовать компонент с GitLab.com на своём экземпляре, проект нужно зеркалировать, заново задать описание, отметить как проект каталога и выпустить релиз пайплайном по тегу. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- Версия компонента по приоритету: SHA коммита, тег, ветка, затем `~latest` или частичная версия (`1.2`, `1`). Частичные версии и `~latest` работают только для опубликованных в каталоге компонентов и не берут предрелизы. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- Публикация в CI/CD Catalog: включить переключатель «CI/CD Catalog project», иметь описание проекта, `README.md` и хотя бы один компонент, добавить задачу с ключом `release` для пайплайнов по тегу, создать тег в формате semver. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- Лимиты: до 100 компонентов на проект (до GitLab 18.5 — 30); раздел `spec` не больше 256 KiB (GitLab 19.7). Компоненты GA с GitLab 17.0. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- Входы объявляются в `spec:inputs` и подставляются как `$[[ inputs.name ]]`; заголовок `spec:component` даёт `name`, `sha`, `version`, `reference` через `$[[ component.<поле> ]]`. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- Отчёты GitLab: `junit` (JUnit XML, панель тестов в merge request и вкладка Tests), `coverage_report` (Cobertura или JaCoCo, построчные пометки в diff; процент покрытия задаётся отдельным ключом `coverage`), `codequality` (отчёт и пометки в diff merge request). — [GitLab Docs: artifacts reports](https://docs.gitlab.com/ci/yaml/artifacts_reports/)
- `artifacts:reports:sarif` принимает SARIF 2.1.0, но только на тарифе Ultimate; появился в 18.11 под флагом, GA в 19.2. `dependency_scanning` и `cyclonedx` — тоже Ultimate. — [GitLab Docs: artifacts reports](https://docs.gitlab.com/ci/yaml/artifacts_reports/)
- golangci-lint v2 пишет форматы `text`, `json`, `tab`, `html`, `checkstyle`, `code-climate`, `junit-xml`, `teamcity`, `sarif`, у каждого свой `path`; пример в документации задаёт несколько форматов сразу. — [golangci-lint: configuration file](https://golangci-lint.run/docs/configuration/file/)
- `cache:key:files` в GitLab принимает до 10 путей или шаблонов и строит ключ по содержимому файлов; `workflow:rules` решает, создавать ли пайплайн. — [GitLab Docs: CI/CD YAML reference](https://docs.gitlab.com/ci/yaml/)
- В `ci` проверено на GitLab 19.8: компоненты и каталог доступны на Free, Code Quality, JUnit и Cobertura доступны на Free. — локальный `ci`, `docs/adr/0001-verified-stack.md`, раздел 9

**Соответствие возможностей** (столбец GitHub — по файлам `ci`; столбец GitLab — по источникам выше, если нет пометки):

| Возможность | GitHub Actions (как в `ci`) | GitLab CI |
|---|---|---|
| Шаблон с входами | `on: workflow_call` + `inputs` | компонент, `spec:inputs` |
| Версия шаблона | `uses: ...@vX.Y.Z` или SHA | `@vX.Y.Z`, SHA, `~latest` |
| Версия самого шаблона внутри задачи | `job.workflow_ref`, `job.workflow_sha` | `$[[ component.version ]]`, `$[[ component.sha ]]` |
| Файлы рядом с шаблоном | второй checkout репозитория workflow | недоступны: потребитель получает только `template.yml` |
| Матрица | `strategy.matrix` из выхода задачи | `parallel:matrix` (не проверено в этой сессии) |
| Кеш | `actions/cache`, кеш `setup-go` | `cache:key:files` |
| Права | `permissions` на задачу | модель другая: права `CI_JOB_TOKEN`, защищённые ветки и переменные (не проверено в этой сессии) |
| OIDC | `id-token: write` | `id_tokens` (ключ существует; подробности не проверены) |
| Результаты линтера | SARIF в code scanning | `codequality` (формат code-climate) на Free; SARIF только Ultimate |
| Результаты тестов | артефакт и сводка, встроенного отчёта нет (ADR 0001 `ci`) | `reports:junit`, встроенный отчёт |
| Покрытие | нет встроенного | `coverage` + `coverage_report` (Cobertura) |
| Реестр образов | `ghcr.io`, `packages: write`, `GITHUB_TOKEN` | встроенный реестр, `$CI_REGISTRY_IMAGE`, `$CI_JOB_TOKEN` (не проверено в этой сессии) |
| Релиз | `gh release create` | ключ `release` в задаче |
| Расписание | `on: schedule`, условие по `github.event_name` | расписание пайплайна в настройках проекта, `rules` по `$CI_PIPELINE_SOURCE` (не проверено в этой сессии) |
| Защита выпуска | `environment` с правилом ветки, rulesets | защищённые теги и окружения (не проверено в этой сессии) |

### Inferences

- Один и тот же линтер должен за один запуск писать оба формата: SARIF для GitHub и code-climate для GitLab. golangci-lint это умеет, значит выбор формата можно убрать из адаптера в Taskfile.
- Раз компонент GitLab не несёт с собой файлов, скрипты и эталонные конфиги нельзя доставлять «рядом с шаблоном» ни на одном из двух CI одинаково. Нужен третий канал: бинарник, образ или `go run <модуль>@<версия>`.
- Сверка версий «workflow против Taskfile» (`version-check`) переносится на GitLab через `$[[ component.version ]]`, но сам скрипт надо обобщить: сейчас он разбирает только адреса `github.com`.
- Для GitLab на Free результат линтера надо отдавать как `codequality`, а не SARIF: иначе функция будет работать только на Ultimate.

### Gaps

- Документация GitHub по reusable workflows и composite actions в этой сессии не открывалась. Лимиты вложенности и числа вызовов на декабрь 2026 не проверены.
- `include: remote` и `include: project` в GitLab не проверялись по первичному источнику. По общим знаниям, `include: remote` принимает публичный URL и поддерживает `spec:inputs`, что позволило бы потребителю на GitLab подключить шаблон прямо с GitHub по тегу. Перед решением это нужно проверить по [docs.gitlab.com/ci/yaml/includes](https://docs.gitlab.com/ci/yaml/includes/).
- Подробности ключей `release`, `id_tokens`, `parallel:matrix`, `environment` не извлечены: страница справочника слишком велика, нужный фрагмент не был прочитан.

## 2. Варианты переносимого слоя и их состояние на конец 2026 года

### Takeaway

Taskfile — разумный выбор и остаётся им: удалённые Taskfile стали стабильными в августе 2026 года и работают с любым git-хостингом. Dagger всё ещё не выпустил стабильную 1.0 и требует контейнерного движка в CI; Earthly прекратил развитие. Слабое место Taskfile — логика на shell и невозможность взять файл рядом с удалённым Taskfile; его закрывает небольшой Go CLI, а не смена инструмента.

### Cited Findings

- Удалённые Taskfile стали общедоступными в Task v3.53.0 (2026-08-18) после трёх лет в статусе эксперимента и включены по умолчанию. — [Task changelog](https://taskfile.dev/changelog/), [блог Task: Remote Taskfiles](https://next.taskfile.dev/blog/remote-taskfiles)
- Виды источников: прямой HTTP/HTTPS URL; Git по HTTP (`https://<host>/<org>/<repo>.git//<путь>?ref=<ref>`); Git по SSH. — [Task: Remote Taskfiles](https://taskfile.dev/docs/remote-taskfiles)
- Доверие: при первом запуске Task спрашивает подтверждение, отказ даёт код 104; `--yes` отвечает на все вопросы; `--trusted-hosts` и `remote.trusted-hosts` в конфиге доверяют конкретным хостам. Документация советует закреплять версию (например, хеш коммита) перед включением автоматического доверия. — [Task: Remote Taskfiles](https://taskfile.dev/docs/remote-taskfiles)
- В include можно задать `checksum: '<sha256>'`; при несовпадении Task завершается с ошибкой. — [Task: Remote Taskfiles](https://taskfile.dev/docs/remote-taskfiles)
- Кеш: по умолчанию истекает сразу; `--expiry`, `--offline` (`TASK_REMOTE_OFFLINE`), `--download`, `--clear-cache`, `--remote-cache-dir`; таймаут загрузки по умолчанию 10 секунд. Незакешированный удалённый файл офлайн не запускается. — [Task: Remote Taskfiles](https://taskfile.dev/docs/remote-taskfiles)
- Для удалённых файлов `TASKFILE_DIR` и `ROOT_DIR` пусты. — [Task: Remote Taskfiles](https://taskfile.dev/docs/remote-taskfiles)
- Поддерживаются свой CA (`--cacert`), mTLS (`--cert`, `--cert-key`) и заголовки авторизации (`remote.headers`). — [Task: Remote Taskfiles](https://taskfile.dev/docs/remote-taskfiles)
- Dagger: последняя запись — v1.0 beta (v1.0.0-beta.20, 2026-10-22); последняя стабильная — v0.21.10 (2026-09-30). Стабильной 1.0 в журнале нет. — [Dagger changelog](https://dagger.io/changelog/)
- `dagger check` появился в v0.19.7 (2025-11-20) как единая команда проверок локально и в CI. Собственный язык сценариев Dang появился в v0.20.3 (2026-03-19); в 1.0 beta на нём работают официальные модули и среды SDK. — [Dagger changelog](https://dagger.io/changelog/)
- Dagger заявляет интеграции «Dagger for GitLab» (проверки merge request без задачи и раннера GitLab CI) и «Dagger for GitHub» (без GitHub Actions) на управляемых движках; Cloud Engines оплачиваются по потреблению. — [Dagger changelog](https://dagger.io/changelog/)
- Dagger работает с Docker, Podman, nerdctl, Finch и Apple `container`. — [Dagger changelog](https://dagger.io/changelog/)
- Earthly прекратил активную разработку и поддержку открытого проекта, предложил сообществу сделать форк (с другим названием и командой CLI) и путь миграции на Dagger. — [Earthly: A message about Earthly](https://earthly.dev/blog/shutting-down-earthfiles-cloud/)
- mise: релиз v2026.12.10 добавил шардирование задач по задачам CI (`mise run --shard K/N`, эксперимент); v2026.8.1 — удалённый кеш задач. — [mise v2026.12.10](https://newreleases.io/project/github/jdx/mise/release/v2026.12.10), [mise v2026.8.1](https://newreleases.io/project/github/jdx/mise/release/v2026.8.1)
- mise умеет определять CI по переменным `CI`, `GITHUB_ACTIONS`, `GITLAB_CI` и генерировать workflow GitHub командой `mise generate github-action`. — [mise: continuous integration](https://mise.jdx.dev/continuous-integration.html), [mise generate github-action](https://mise.jdx.dev/cli/generate/github-action.html)
- Инфраструктурная команда GitLab ведёт общий репозиторий задач CI `common-ci-tasks`, и в нём обновляется зависимость `jdx/mise`. — [gitlab-com/gl-infra/common-ci-tasks, MR 956](https://gitlab.com/gitlab-com/gl-infra/common-ci-tasks/-/merge_requests/956)
- В `ci` инструменты уже запускаются как `go run <пакет>@<версия>` (gotestsum, govulncheck, yq, buf, ko, go-arch-lint), а версии обновляет Renovate. — локальный `ci`, `taskfiles/go.yml`, `taskfiles/service.yml`

### Inferences

**Сравнение для небольшой команды:**

| Вариант | Состояние | За | Против |
|---|---|---|---|
| Taskfile (go-task) | стабилен, удалённые include GA | уже используется; «CI = локальная команда»; подключение по git-адресу работает с любым хостингом; закрепление по тегу и checksum | логика на shell; удалённый Taskfile не видит соседних файлов; по умолчанию запрашивает доверие |
| Go CLI платформы (`... ci lint`) | надо написать | типизированная логика и тесты на Go вместо 444 строк sh и 1000 строк их тестов; конфиги встраиваются через `go:embed`; доставка `go run <модуль>@<версия>` с проверкой по базе контрольных сумм Go; одинаково на обоих CI | ещё один продукт на поддержке; соблазн переписать в него всё |
| Dagger | 1.0 beta, стабильной нет | настоящая изоляция и кеш; Go SDK | нужен контейнерный движок в каждой задаче (на общих раннерах GitLab — привилегированный режим или управляемый движок); высокая цена входа для потребителей; до 1.0 менялась модель (Dang) |
| mise (инструменты + задачи) | активно развивается | закрывает и версии инструментов, и задачи; есть пример у команды GitLab | версии по календарю, много экспериментальных функций; для Go-проекта дублирует `go run pkg@version` |
| just, Make | стабильны | просты, везде есть | нет удалённого подключения модулей с версией — общий набор задач пришлось бы копировать или вендорить |
| Earthly | разработка прекращена | — | не рассматривать |
| Bazel-подобные, devbox/nix | — | воспроизводимость | несоразмерны задаче для Go-микросервисов |
| Голые скрипты | — | ноль зависимостей | то, что есть сейчас в `scripts/`; уже упёрлось в доставку и в дублирование |

- Пустой `TASKFILE_DIR` у удалённых Taskfile объясняет хак с `golangci_base_url` в `ci`: Taskfile не может найти `golangci/base.yml` рядом с собой и вынужден выводить адрес из `{{.TASKFILE}}`. Это ограничение инструмента, а не ошибка проекта.
- Удалённый include по git-адресу уже нейтрален к хостингу: потребитель на GitLab может подключить `https://github.com/<owner>/<ci-repo>.git//taskfiles/go.yml?ref=vX.Y.Z` с `--trusted-hosts github.com`, если у раннера есть выход в интернет. Слой Taskfile переносить не нужно.
- Самая дешёвая и точная мера — оставить Taskfile как единственную точку входа для человека и CI, а логику, которая сейчас написана на sh и в YAML, собрать в один Go-бинарник, вызываемый из Taskfile.

### Gaps

- Что используют проекты, живущие на двух хостингах сразу, систематически не выяснено: найден один пример (mise у команды GitLab). Выборки open-source проектов с двумя равноправными CI в этой сессии нет.
- Требования Dagger к раннерам GitLab.com (dind, привилегированный режим) по документации [docs.dagger.io/ci/integrations/gitlab](https://docs.dagger.io/ci/integrations/gitlab) не прочитаны; утверждение о привилегированном режиме — из общих знаний.
- Статус и цены Dagger Cloud не проверены.
- just и Make не проверялись по первичным источникам: их стабильность — общеизвестный факт, но версии на декабрь 2026 не уточнялись.
- Существует ли живой форк Earthly, не найдено.

## 3. Шаблон «тонкий адаптер»: что остаётся у каждого CI, а что общее

### Takeaway

Общим должно быть всё, что отвечает на вопрос «что проверить и что считать результатом»: команды, версии инструментов, конфиги, имена и форматы выходных файлов, правила выпуска. У каждого CI остаётся только «когда запускать, с какими правами и куда положить результат».

### Cited Findings

- Renovate — один код с модулями платформ; для GitLab задаётся `platform=gitlab`, токен с областью `api`, роль не ниже Developer. — [Renovate: GitLab platform](https://docs.renovatebot.com/modules/platform/gitlab/)
- GoReleaser публикует релизы в GitLab по `GITLAB_TOKEN` (область `api`), поддерживает `CI_JOB_TOKEN` через `use_job_token: true`, свой экземпляр через `gitlab_urls` и загрузку в Generic Package Registry (`use_package_registry: true`). Вложения на gitlab.com ограничены 10 МБ. — [GoReleaser: GitLab](https://goreleaser.com/scm/gitlab/)
- to-be-continuous — набор модульных шаблонов GitLab CI, которые подключаются в `.gitlab-ci.yml`. — [to-be-continuous](https://to-be-continuous.gitlab.io/doc/)
- golangci-lint отдаёт результат в формате нужного CI сам, через набор выходных форматов (`sarif`, `code-climate`, `junit-xml`). — [golangci-lint: configuration file](https://golangci-lint.run/docs/configuration/file/)
- В `ci` тонкими уже являются задачи `tidy`, `generate`, `vuln`, `arch-lint`: в них один вызов `task <имя>` и каркас. — локальный `ci`, `.github/workflows/go-library.yml`, `go-service.yml`

### Inferences

**Что неизбежно остаётся у каждого CI:**

- события запуска (push, PR или MR, тег, расписание, ручной запуск) и условия на них;
- модель прав и токенов (`permissions` против `CI_JOB_TOKEN` и защищённых переменных);
- кеш (ключи и пути);
- матрица и параллельность, отмена устаревших запусков;
- установка Go и Task (actions против образа контейнера);
- загрузка отчётов: SARIF в code scanning против `artifacts:reports`;
- вход в реестр образов;
- создание объекта релиза и защита выпуска (окружения, защищённые теги);
- обходы особенностей хостинга (на GitHub — запуск CI на теге через `workflow_dispatch`).

**Что должно быть общим:**

- все команды проверок и версии инструментов;
- контракт выходных файлов. Например, каталог `.ci-out/` с `junit.xml`, `coverage.out`, `cobertura.xml`, `lint.sarif`, `lint.codeclimate.json`, `image.ref`, `summary.md`. Адаптер только загружает файлы и ничего не вычисляет;
- вычисляемые значения: версии Go для матрицы, версия сборки, имя и теги образа, метки OCI, база для `buf breaking`. Команда печатает их в нейтральном виде (`KEY=value`), адаптер перекладывает в `$GITHUB_OUTPUT` или в `dotenv`-артефакт;
- нормализация окружения: одна функция читает `GITHUB_*` или `CI_*` и отдаёт SHA, ref, признак PR/MR, целевую ветку, адрес репозитория, реестр по умолчанию;
- правила выпуска: проверка CHANGELOG, текст релиза, проверка роста версии.

**Критерий тонкости адаптера:** в YAML нет `if`/`case`/`jq`/`sed` — только вызовы `task <имя>` и ключи самого CI. По этому критерию в `ci` сейчас не проходят `setup` (обе workflow), `test` (сводка), `proto` (база сравнения), `image-publish`, `release`, `platform-upgrade`.

- Общий приём у инструментов, работающих с несколькими CI: ядро — CLI с несколькими выходными форматами, а интеграция с CI — отдельный маленький файл (action или шаблон), который только ставит CLI и загружает результат. Так устроен golangci-lint (подтверждено по форматам вывода); о Trivy, Semgrep и MegaLinter см. «Пробелы».

### Gaps

- Устройство интеграций Trivy, Semgrep, MegaLinter, pre-commit и модулей Dagger по первичным источникам не проверялось. По общим знаниям они следуют тому же приёму (CLI + тонкий action + шаблон GitLab), но ссылок в этой сессии нет.
- Как именно GoReleaser выбирает хостинг для релиза, на прочитанной странице не сказано. По общим знаниям — по тому, какой токен задан (`GITHUB_TOKEN`, `GITLAB_TOKEN`, `GITEA_TOKEN`); не проверено.
- Способ доставки to-be-continuous (компоненты или `include: project`), состав его шаблона для Go и инструмент синхронизации на свои экземпляры на прочитанной странице не описаны.

## 4. Переносимость выпуска версии

### Takeaway

Правила выпуска (проверка CHANGELOG, текст релиза, рост версии) уже переносимы и должны остаться своими: они короче и строже, чем настройка стороннего инструмента. Нейтральным к хостингу надо сделать только три действия — «какие теги есть», «создать тег» и «создать релиз»; первые два решает git, третье — одна команда с двумя реализациями.

### Cited Findings

- В `ci` выпуск идёт по кнопке: проверки, затем `gh release create --target $SHA` создаёт тег и релиз, затем `gh workflow run` запускает CI на теге для публикации образа. Обоснование в файле: тег, попавший в `proxy.golang.org`, заменить нельзя. — локальный `ci`, `.github/workflows/release.yml`
- `scripts/release-check.sh` и `scripts/release-notes.sh` не обращаются к API: на вход получают версию, путь к CHANGELOG, дату и файл со списком тегов. — локальный `ci`, `scripts/`
- GitLab: задача с ключом `release` «Instructs the runner to generate a release object». — [GitLab Docs: CI/CD YAML reference](https://docs.gitlab.com/ci/yaml/)
- Релиз компонента GitLab создаётся задачей с `release` в пайплайне по тегу. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- GoReleaser умеет создавать релизы и на GitLab, включая свой экземпляр. — [GoReleaser: GitLab](https://goreleaser.com/scm/gitlab/)
- Сборка образа в `ci` уже нейтральна: `task image` вызывает ko с `KO_DOCKER_REPO=$IMAGE_REPO`, последняя строка вывода — ссылка на образ. — локальный `ci`, `taskfiles/service.yml`

### Inferences

- **Два способа сделать выпуск нейтральным:**
  1. *От тега.* Человек или задача создаёт тег; пайплайн по тегу проверяет CHANGELOG, создаёт релиз и публикует образ. Запуск по тегу есть в обоих CI и не требует API. Минус: тег становится публичным до проверок, а для Go-модулей это необратимо — именно от этого `ci` сейчас защищается.
  2. *От кнопки, с командой-абстракцией.* Проверки идут до создания тега, тег и релиз создаёт команда вида `release publish`, внутри которой две реализации (REST API GitHub и GitLab или вызовы `gh` и `glab`). Сохраняет текущую гарантию.
- Для Go-библиотек подходит второй способ: он сохраняет требование «тег только после проверок». Запуск (кнопка `workflow_dispatch` на GitHub, ручная задача `when: manual` в пайплайне `main` на GitLab) остаётся в адаптере.
- Список тегов и SHA ветки стоит получать через `git ls-remote`, а не через API: это убирает три из шести обращений к `gh` в `release.yml` без какой-либо абстракции.
- `release-check.sh` нужно ослабить в одном месте: принимать ссылку на первую версию не только вида `.../releases/tag/vX.Y.Z`, но и формы GitLab; подсказки с `https://github.com/...` строить по адресу репозитория.
- Имя образа — параметр адаптера: `ghcr.io/<owner>/<repo>` на GitHub и значение встроенного реестра на GitLab. Метки OCI и теги вычисляет общий слой.
- GoReleaser, release-please и semantic-release решают другую задачу — выводят версию и CHANGELOG из коммитов. В `ci` принят ручной CHANGELOG (Keep a Changelog) и явная версия; менять это ради переносимости не нужно. GoReleaser понадобится, только если платформа начнёт выпускать бинарники (например, свой CLI) — тогда он закрывает оба хостинга.

### Gaps

- release-please, semantic-release, git-cliff и svu по первичным источникам не проверялись: поддержка GitLab у release-please и статус проектов на декабрь 2026 не подтверждены.
- Не проверено, запускает ли тег, созданный задачей GitLab с `CI_JOB_TOKEN` или ключом `release`, новый пайплайн по тегу, и какой инструмент исполняет `release` (`release-cli` или `glab`) в GitLab 19.x.
- Как ko входит во встроенный реестр GitLab (через `docker login` или `ko login` с `CI_JOB_TOKEN`), не проверено.

## 5. Пресеты Renovate на двух платформах

### Takeaway

Один репозиторий пресетов может обслуживать потребителей на обоих хостингах: префикс `github>` всегда указывает на github.com независимо от того, где работает Renovate. Править придётся содержимое пресета — шаблоны файлов и регулярные выражения, которые сейчас знают только про GitHub.

### Cited Findings

- Префиксы `github>`, `gitlab>`, `gitea>`, `forgejo>` указывают на публичные хосты github.com, gitlab.com, gitea.com и codeberg.org; `local>owner/repo` или запись без префикса разрешается на той платформе, где работает Renovate. — [Renovate: Shareable Config Presets](https://docs.renovatebot.com/config-presets/)
- Пресет можно подключить и по HTTP(S) URL сырого JSON-файла. — [Renovate: Shareable Config Presets](https://docs.renovatebot.com/config-presets/)
- Версия закрепляется через `#тег`: `github>abc/foo#1.2.3`; без тега берётся основная ветка. Подкаталог задаётся как `//path/xyz`. — [Renovate: Shareable Config Presets](https://docs.renovatebot.com/config-presets/)
- Относительные `extends` (`./x`, `../x`, `/x`) работают только внутри пресетов, наследуют тег подключившего пресета и поддерживаются для `github`, `gitlab`, `gitea`, `forgejo`, `local`, но не для HTTP. — [Renovate: Shareable Config Presets](https://docs.renovatebot.com/config-presets/)
- Документация советует `local>` для своих экземпляров и отмечает, что это делает пресеты переносимее между платформами. — [Renovate: Shareable Config Presets](https://docs.renovatebot.com/config-presets/)
- На GitLab.com Renovate можно получить как приложение Mend (документация называет это самым простым путём) или запускать самому; для своего запуска нужен токен с областью `api`. Project Access Token документация не рекомендует. — [Renovate: GitLab platform](https://docs.renovatebot.com/modules/platform/gitlab/)
- Ограничения платформы GitLab в Renovate: `automergeStrategy` не реализован; несколько исполнителей — только Premium и выше. — [Renovate: GitLab platform](https://docs.renovatebot.com/modules/platform/gitlab/)
- В `ci` пресеты `library.json`, `service.json`, `template.json` расширяют `./default` относительной ссылкой. — локальный `ci`, `renovate/`
- По ADR 0001 `ci`: токены группы и проекта на gitlab.com требуют Premium, а Renovate на GitLab требует своего раннера и тратит минуты CI. — локальный `ci`, `docs/adr/0001-verified-stack.md`

### Inferences

- Потребитель на GitLab может писать `extends: ["github><owner>/<ci-repo>//renovate/service#vX.Y.Z"]` — пресеты остаются в одном месте. Относительные `./default` при этом продолжают работать, потому что поддерживаются для `github`.
- В `renovate/default.json` нужно поправить три места: добавить в `managerFilePatterns` файлы GitLab (`.gitlab-ci.yml`, каталог шаблонов); обобщить регулярное выражение адреса include; добавить правило для ссылок на компонент GitLab (`component: .../<имя>@vX.Y.Z`).
- Правило «всё, что относится к `ci`, обновляется одной группой» сохраняет смысл на обоих хостингах, но на GitLab в группу входят уже три вида ссылок: версия компонента, `?ref=` в Taskfile и тег пресета.
- Запись в ADR 0001 («Renovate на GitLab требует своего раннера») расходится с документацией Renovate, где для GitLab.com названо приложение Mend. Возможно, приложение появилось или стало доступно позже проверки; условия нужно перепроверить.

### Gaps

- Документация не говорит прямо, что репозиторий на GitLab может расширять `github>`-пресет, и не называет нужных токенов. По общим знаниям это работает, а для обращений к github.com (пресеты, `github-tags`, тексты релизов) своему Renovate нужен токен GitHub во избежание лимитов; первичный источник в этой сессии не открыт.
- Условия и доступность приложения Mend для gitlab.com (тарифы, ограничения для личных пространств) не проверены.
- Как `gitlab>` ведёт себя со своим экземпляром GitLab, документация не описывает.

## 6. Распространение общих частей между хостингами

### Takeaway

У каждой части свой канал, и только один из них привязан к хостингу: шаблон пайплайна. Taskfile, конфиги, CLI и пресеты Renovate потребитель на GitLab может брать прямо с GitHub; компонент GitLab — нет, его надо публиковать на GitLab.

### Cited Findings

- Компонент GitLab подключается только с того же экземпляра; для своего экземпляра проект зеркалируют и выпускают релиз заново. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- Удалённый Taskfile подключается по HTTPS или git-адресу любого хоста; есть `checksum` и `--trusted-hosts`. — [Task: Remote Taskfiles](https://taskfile.dev/docs/remote-taskfiles)
- Пресет Renovate с `github>` всегда берётся с github.com. — [Renovate: Shareable Config Presets](https://docs.renovatebot.com/config-presets/)
- GitLab рекомендует закреплять компоненты на релизе каталога, а не на `~latest` или ссылке git. — [GitLab Docs: CI/CD components (17.3)](https://docs.gitlab.com/17.3/ee/ci/components)

### Inferences

| Часть | Канал | Закрепление | Зависит от хостинга |
|---|---|---|---|
| Taskfile-модули | удалённый include по git-адресу | тег в `?ref=`, по желанию `checksum` | нет |
| Логика (CLI) | `go run <модуль>/cmd/<имя>@vX.Y.Z`; позже бинарники в релизах | версия модуля, проверка по базе контрольных сумм Go | нет |
| Эталон golangci-lint | встроен в CLI (`go:embed`) | версия CLI | нет |
| Пресеты Renovate | `github>...#vX.Y.Z` | тег | нет |
| Адаптер GitHub | reusable workflow в основном репозитории | тег или SHA | да |
| Адаптер GitLab | компонент в проекте на gitlab.com (зеркало основного репозитория), опубликован в каталоге | тег semver или SHA | да |
| Образ со всеми инструментами | необязателен | digest | нет |

- **Зеркало на GitLab неизбежно**, если нужна настоящая равноправность: компоненту нужны `templates/` в проекте на GitLab. Самый простой вариант — один исходный репозиторий с каталогом `templates/` в корне и зеркалирование его целиком на gitlab.com при каждом теге; структура, которую требует GitLab, не мешает GitHub.
- **Одна версия на всё.** Тег `vX.Y.Z` в исходном репозитории должен означать одну и ту же версию адаптера, Taskfile, CLI и пресета. Это сохраняет текущий принцип `ci` («версия workflow = `?ref=` в Taskfile») и делает его проверяемым на обоих CI.
- **Путь модуля Go — ещё одна привязка к хостингу.** Если CLI и библиотеки распространяются как `github.com/<owner>/...`, потребители на GitLab всё равно зависят от GitHub по имени. Это решается только vanity-путём; ADR 0001 `ci` это решение уже отклонил, и при цели «для всех, на двух хостингах» его стоит пересмотреть.
- **Образ с инструментами.** На GitLab задачи идут в контейнерах, и образ с закреплёнными Go, Task и линтером ускорил бы запуск. Но это второй источник версий рядом с Taskfile и расхождение с локальным запуском. Достаточно официального образа `golang:<версия>` и установки Task; свой образ — оптимизация на потом.
- **Цепочка поставок.** Удалённый Taskfile исполняет произвольные команды, поэтому потребителю нужно закрепление по тегу плюс защита тегов в исходном репозитории (в `ci` она уже предусмотрена: ruleset тегов и неизменяемые релизы). `go run <модуль>@<версия>` добавляет проверку содержимого по публичной базе контрольных сумм. Зеркало на GitLab — отдельная точка доверия: теги там должны создаваться только зеркалированием.

### Gaps

- Способы зеркалирования GitHub → GitLab (push из задачи GitHub Actions, pull mirroring на стороне GitLab) и их доступность на тарифе Free не проверены; по общим знаниям pull mirroring на gitlab.com платный, а push из CI работает на любом тарифе.
- Можно ли подключать шаблон GitLab прямо с GitHub через `include: remote` с входами — не проверено (см. раздел 1). Если да, зеркало нужно только для каталога и для закрытых экземпляров.
- Нет данных, как к внешним удалённым Taskfile и `go run` относятся закрытые корпоративные экземпляры GitLab без выхода в интернет; для них понадобится зеркало и `GOPROXY`.

## 7. Как тестировать сам инструментарий на двух CI

### Takeaway

Основной объём тестов должен идти без CI вообще — как обычные тесты CLI и запуск задач на фикстурах. На каждом CI остаётся короткая проверка адаптера: шаблон подключается на том же коммите и проходит на фикстурах.

### Cited Findings

- GitLab описывает тест компонента так: корневой `.gitlab-ci.yml` подключает локальный компонент по `$CI_COMMIT_SHA`, задачи проверяют результат (например, наличие задачи через API или прогон на образцах из проекта); задача релиза идёт только после тестов. — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/)
- В `ci` уже есть три уровня: `task test-scripts` (тесты sh-скриптов на данных из `scripts/test/testdata`), `task test-fixtures` (задачи Taskfile на `tests/go-library` и `tests/go-service`), и вызовы собственных reusable workflow на фикстурах из `ci.yml` через `uses: ./.github/workflows/...`. — локальный `ci`, `.github/workflows/ci.yml`, `Taskfile.yml`
- У workflow есть служебные входы для самопроверки: `working-directory`, `schedule-only`, `artifact-prefix`. — локальный `ci`, `.github/workflows/go-library.yml`
- gitlab.com Free даёт 400 минут CI в месяц, и публичные проекты их тоже тратят; скидка есть в программе GitLab for Open Source. — локальный `ci`, `docs/adr/0001-verified-stack.md`

### Inferences

- **Уровень 1, без CI:** тесты CLI на Go (правила выпуска, разбор адресов, нормализация окружения с подставными `GITHUB_*` и `CI_*`) и `task test-fixtures`. Запускается локально и на обоих CI одной командой.
- **Уровень 2, адаптер GitHub:** как сейчас — `ci.yml` вызывает reusable workflow на фикстурах.
- **Уровень 3, адаптер GitLab:** в зеркале на gitlab.com `.gitlab-ci.yml` подключает компоненты по `$CI_COMMIT_SHA` и гоняет те же фикстуры. Фикстуры общие, служебные входы те же.
- **Уровень 4, контракт:** один тест сверяет, что оба адаптера вызывают один и тот же набор задач `task` и загружают одни и те же файлы из `.ci-out/`. Это защищает от расхождения адаптеров — главного риска схемы с двумя CI.
- Лимит 400 минут на gitlab.com Free делает уровень 3 чувствительным к частоте запусков: гонять его стоит на изменениях адаптера и перед релизом, а не на каждом коммите.
- Зелёный пайплайн в зеркале GitLab должен быть условием выпуска тега; иначе версия для GitLab выйдет непроверенной. Проще всего проверять статус пайплайна зеркала вручную по чек-листу выпуска, пока поток небольшой.

### Gaps

- Инструменты локальной проверки (`gitlab-ci-local`, `glab ci lint`, `act` для GitHub) и их состояние на декабрь 2026 не проверены.
- Не проверено, может ли пайплайн GitLab запускаться прямо для репозитория на GitHub («CI/CD for external repositories») на тарифе Free; по общим знаниям это платная функция.
- Условия программы GitLab for Open Source для личного пространства не проверены.

## 8. Итоговая рекомендация: архитектура, шаги перехода и что не абстрагировать

### Takeaway

Направление в `ci` верное в главном — проверки живут в Taskfile, а не в YAML. Чтобы GitHub и GitLab стали равноправны, нужно не менять инструмент, а довести принцип до конца: вынести из YAML оставшуюся логику в общий слой (Taskfile плюс небольшой Go CLI), решить доставку файлов без привязки к адресам GitHub и добавить второй тонкий адаптер. Dagger и собственный образ сейчас не нужны.

### Cited Findings

Рекомендация опирается на факты из разделов 0–7; новых источников здесь нет. Ключевые:

- около 300 строк логики на bash внутри YAML GitHub и 65 строк дублированного sh для вывода адреса эталона — локальный `ci`, разделы аудита выше;
- удалённые Taskfile стабильны и нейтральны к хостингу, но не видят соседних файлов — [Task: Remote Taskfiles](https://taskfile.dev/docs/remote-taskfiles);
- компонент GitLab несёт только `template.yml` и подключается только со своего экземпляра — [GitLab Docs: CI/CD components](https://docs.gitlab.com/ci/components/);
- SARIF на GitLab — только Ultimate, `codequality`, JUnit и Cobertura — на Free — [GitLab Docs: artifacts reports](https://docs.gitlab.com/ci/yaml/artifacts_reports/), локальный `ci` ADR 0001;
- Dagger без стабильной 1.0, Earthly остановлен — [Dagger changelog](https://dagger.io/changelog/), [Earthly](https://earthly.dev/blog/shutting-down-earthfiles-cloud/).

### Inferences

**Целевая схема слоёв:**

1. **Конфиги и версии** — эталон golangci-lint, пресеты Renovate, версии инструментов. Один источник.
2. **Задачи (Taskfile)** — единственная точка входа для человека и для CI: `task lint`, `task test`, `task image`, `task release-check`. Каждая задача пишет результат в `.ci-out/` в оговорённых форматах.
3. **CLI на Go** — вся логика, которая сейчас на sh и в YAML: сборка конфига линтера (эталон встроен), сверка версий, правила выпуска, текст релиза, вычисление версии и имени образа, нормализация окружения CI, создание релиза на GitHub или GitLab. Вызывается из Taskfile как `go run <модуль>/cmd/<имя>@<версия>`.
4. **Адаптеры** — reusable workflows GitHub и компоненты GitLab. Только события, права, кеш, матрица, загрузка файлов из `.ci-out/`, вход в реестр.

**Целевая раскладка репозитория:**

```
taskfiles/            go.yml, service.yml — общие задачи
cmd/<cli>/            точка входа CLI
internal/             логика CLI: release, lintconfig, forge (github, gitlab), env
golangci/base.yml     эталон, встраивается в CLI
renovate/             пресеты
.github/workflows/    адаптер GitHub (место задаёт GitHub)
templates/            адаптер GitLab: go-library.yml, go-service.yml, release.yml (место задаёт GitLab)
tests/                общие фикстуры
docs/
```

Отдельные каталоги `adapters/github` и `adapters/gitlab` сделать нельзя: оба CI ищут шаблоны по фиксированным путям (`.github/workflows/` и `templates/`). Один репозиторий с обоими каталогами зеркалируется на gitlab.com целиком.

**Шаги перехода от текущего состояния (по возрастанию цены):**

1. *Убрать привязки из общего слоя без новых сущностей.* Заменить `gh api` на `git ls-remote` там, где нужны теги и SHA. Ослабить регулярные выражения ссылок в `release-check.sh`. В `task lint` писать сразу SARIF и code-climate в `.ci-out/`. Добавить в `task test` выпуск Cobertura. Сделать значение `BUILDINFO_PACKAGE` и префикс `goimports` параметрами.
2. *Вынести логику из YAML в задачи.* Новые задачи: вычисление матрицы Go, версии и имени образа, базы для `buf breaking`, сводки тестов в `summary.md`. После этого шага в YAML GitHub не остаётся `jq`, `sed` и `case`.
3. *Заменить sh-скрипты на CLI.* Перенести `release-check`, `release-notes`, `version-check`, `platform-upgrade`, `lint-config`. Эталон линтера встраивается — функция `golangci_base_url` и её копия удаляются. Второй checkout репозитория workflow становится не нужен.
4. *Добавить слой `forge` в CLI.* Две реализации трёх операций: статус CI на коммите, создание релиза, последний релиз другого репозитория. Определение хостинга — по переменным окружения.
5. *Написать адаптер GitLab.* Компоненты `go-library`, `go-service`, `release`; зеркало на gitlab.com; публикация в каталоге; `.gitlab-ci.yml` с самопроверкой на фикстурах.
6. *Обобщить пресеты Renovate.* Шаблоны файлов GitLab, ссылки на компонент, обобщённый адрес include.
7. *Добавить контрактный тест адаптеров* и проверку зеркала в порядок выпуска.

Шаги 1–2 полезны и без GitLab: они делают локальный запуск ближе к CI. По ним можно судить, окупится ли остальное.

**Ожидаемый результат по объёму (оценка):** адаптер GitHub сокращается с 1000 до примерно 400–500 строк за счёт выноса логики; адаптер GitLab — 200–300 строк. Добавление третьего CI после этого — задача на те же 200–300 строк YAML без изменения логики.

**Что явно не абстрагировать:**

- *Синтаксис пайплайна.* Не генерировать YAML обоих CI из общего описания: генератор окажется сложнее двух адаптеров, а отладка — хуже.
- *Модель прав и токенов.* `permissions` и `CI_JOB_TOKEN` слишком разные; каждое описывается на языке своего CI.
- *Кеш и матрицу.* Это оптимизации конкретного CI.
- *Запуск выпуска и защиту.* Кнопка и окружение на GitHub, ручная задача и защищённые теги на GitLab. Обход с `workflow_dispatch` на теге — только в адаптере GitHub.
- *Показ результатов.* Code scanning и отчёты merge request — разные продукты; общий только файл.
- *Renovate.* Не оборачивать: один пресет с `github>` подходит обоим.
- *Локальный запуск.* Не добавлять в адаптер то, чего нельзя запустить командой `task`.

**Чего не делать сейчас:** не переходить на Dagger (нет стабильной версии, нужен движок в каждой задаче, дорогой вход для потребителей); не собирать собственный образ с инструментами (второй источник версий); не поддерживать третий CI, пока не появится потребитель.

**Открытые решения для владельца:**

- Пересмотреть отказ от vanity-пути модулей: при двух равноправных хостингах путь `github.com/<owner>/...` остаётся единственной неустранимой привязкой.
- Где живёт CLI: в `ci` или в будущем генераторе сервисов (в `platform-upgrade.yml` уже упомянут нереализованный `new upgrade`). Один бинарник на обе роли уменьшает число продуктов.
- Готов ли проект платить минутами GitLab и поддержкой зеркала за равноправность уже сейчас, или достаточно выполнить шаги 1–4 (общий слой готов к GitLab) и отложить адаптер до первого потребителя на GitLab.

### Gaps

- Оценки объёма адаптеров после перехода — прогноз, а не измерение; проверяются шагами 1–2.
- Не проверено, что `go run <модуль>@<версия>` приемлем по времени холодного запуска в задаче GitLab без кеша модулей; при заметной задержке нужны готовые бинарники в релизах.
- Перед шагом 5 нужно закрыть пробелы разделов 1, 4 и 6: `include: remote` с входами, поведение ключа `release` и токенов, способ зеркалирования на тарифе Free.
