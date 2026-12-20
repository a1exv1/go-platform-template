#!/bin/sh
# Сквозной сценарий генератора в чистом контейнере — условие выпуска.
#
#   test/e2e/run.sh            генератор собирается из рабочей копии
#   COMMIT=<sha> test/e2e/run.sh
#                              генератор запускается как у пользователя:
#                              go run <модуль>/cmd/go-platform@<sha> (коммит должен быть на GitHub)
#
# Сценарий: new (база) → add http → add postgres → add connect → add otel; результат
# побайтно равен new с полным набором (кроме go.sum). Затем правки автора, подъём
# закрепления общего CI и upgrade на версию-фикстуру — без конфликтов.
set -eu

IMAGE=${E2E_IMAGE:-golang:1.27}
TASK_VERSION=${E2E_TASK_VERSION:-v3.55.0}
root=$(cd "$(dirname "$0")/../.." && pwd)

if [ "${E2E_INSIDE:-}" != 1 ]; then
  exec docker run --rm \
    -e E2E_INSIDE=1 -e COMMIT="${COMMIT:-}" -e TASK_VERSION="$TASK_VERSION" \
    -v "$root":/src:ro \
    "$IMAGE" sh /src/test/e2e/run.sh
fi

MODULE=github.com/a1exv1/go-platform-template
SERVICE=github.com/example/orders
FULL=otel,http,connect,postgres
# Версия-фикстура заведомо выше любой настоящей: сценарий не должен ломаться при выпуске.
FIXTURE=v0.999.0

step() { printf '\n== %s\n' "$*"; }
fail() { printf 'e2e: %s\n' "$*" >&2; exit 1; }

step "инструменты"
go install "github.com/go-task/task/v3/cmd/task@$TASK_VERSION"
git config --global user.name e2e
git config --global user.email e2e@example.com
git config --global init.defaultBranch main
git config --global --add safe.directory '*'

# Исходники — копия: в неё вносится правка версии-фикстуры.
cp -R /src /build
cd /build
rm -rf .scratch .bin .task .ci-out
if [ -n "$COMMIT" ]; then
  git checkout -q --detach "$COMMIT"
  gp() { go run "$MODULE/cmd/go-platform@$COMMIT" "$@"; }
else
  go build -o /usr/local/bin/go-platform ./cmd/go-platform
  gp() { go-platform "$@"; }
fi
VERSION=$(gp version)
step "генератор $VERSION${COMMIT:+ (коммит $COMMIT)}"

commit() { git -C "$1" add -A && git -C "$1" commit -q -m "$2"; }

step "new (база) и add по одной возможности"
mkdir -p "/work/по шагам" /work/full
A="/work/по шагам/orders"
gp new "$A" --module "$SERVICE"
git -C "$A" init -q
commit "$A" "new"
for feature in http postgres connect otel; do
  gp add "$feature" --dir "$A"
  commit "$A" "add $feature"
done
gp check --dir "$A"

step "new с полным набором"
B=/work/full/orders
gp new "$B" --module "$SERVICE" --with "$FULL"

step "сравнение деревьев"
diff -r -x .git -x go.sum -x .bin -x .task -x .ci-out "$A" "$B" || fail "add по шагам не равен new с полным набором"

step "задачи платформы в сервисе"
for t in upgrade add features platform-check; do
  (cd "$A" && task --trusted-hosts github.com --list-all | grep -q "^\* $t:") || fail "нет задачи $t"
done

step "сервис собирается и проходит свои тесты"
(cd "$A" && go build ./... && go vet ./... && go test ./...)

step "правки автора и подъём закрепления общего CI"
PIN=$(sed -n 's/.*go\.yml?ref=\(v[0-9.]*\).*/\1/p' "$A/Taskfile.yml")
RAISED=v99.0.0
sed -i "s/$PIN/$RAISED/g" "$A/Taskfile.yml" "$A/.github/workflows/ci.yml" "$A/renovate.json"
sed -i 's|// addPostgres создаёт пул PostgreSQL|// addPostgres создаёт пул PostgreSQL заказов|' "$A/internal/bootstrap/feature_postgres.go"
sed -i 's|^tasks: {}$|tasks:\n  mine:\n    cmds: [echo mine]|' "$A/Taskfile.yml"
grep -q 'пул PostgreSQL заказов' "$A/internal/bootstrap/feature_postgres.go" || fail "правка feature_postgres.go не применилась"
grep -q 'mine:' "$A/Taskfile.yml" || fail "правка Taskfile.yml не применилась"
commit "$A" "author edits"

step "версия-фикстура $FIXTURE"
mkdir -p /bin-dir
if [ -z "$COMMIT" ]; then
  cp /usr/local/bin/go-platform "/bin-dir/go-platform@$VERSION"
else
  go build -o "/bin-dir/go-platform@$VERSION" ./cmd/go-platform
fi
# Шаблон следующей версии: другая строка в файле merge, новая задача и новая версия модуля.
sed -i 's|in.Add("postgres", db)|in.Add("postgres", db) // порядок остановки: после серверов|' template/features/postgres/files/internal/bootstrap/feature_postgres.go.tmpl
printf '  migrate-status:\n    desc: Состояние миграций\n    cmds:\n      - .bin/platform-ci tool run tern -- status --migrations migrations\n' >>template/features/postgres/parts/Taskfile.yml
go build -ldflags "-X $MODULE/internal/version.Version=$FIXTURE" -o "/bin-dir/go-platform@$FIXTURE" ./cmd/go-platform

step "upgrade $VERSION → $FIXTURE"
export GO_PLATFORM_BIN_DIR=/bin-dir
"/bin-dir/go-platform@$FIXTURE" upgrade --dir "$A" --offline || fail "upgrade завершился с конфликтами или ошибкой"

grep -q "template: $FIXTURE" "$A/.platform.yaml" || fail "штамп не обновлён"
grep -q 'пул PostgreSQL заказов' "$A/internal/bootstrap/feature_postgres.go" || fail "правка автора в feature_postgres.go потеряна"
grep -q 'порядок остановки: после серверов' "$A/internal/bootstrap/feature_postgres.go" || fail "изменение шаблона не дошло до feature_postgres.go"
grep -q 'mine:' "$A/Taskfile.yml" || fail "правка автора в Taskfile.yml потеряна"
grep -q "go.yml?ref=$RAISED" "$A/Taskfile.yml" || fail "закрепление общего CI понижено в Taskfile.yml"
grep -q "@$RAISED" "$A/.github/workflows/ci.yml" || fail "закрепление общего CI понижено в ci.yml"
grep -q 'migrate-status' "$A/Taskfile.platform.yml" || fail "новая задача шаблона не дошла"
if grep -rn -e '^<<<<<<<' -e '^>>>>>>>' --exclude-dir=.git --exclude-dir=.bin "$A"; then
  fail "после upgrade остались маркеры конфликта"
fi
"/bin-dir/go-platform@$FIXTURE" check --dir "$A"
(cd "$A" && go build ./... && go vet ./...)

step "сквозной сценарий пройден"
