# Production skeleton of a Go microservice template + layer-boundary enforcement (as of Dec 2026)

Note on method: ~20 searches/fetches. Items marked **[PK]** are from prior knowledge (cutoff mid-2026) and were NOT re-verified in this session — treat as "likely, verify before pinning". Everything else has an inline source.

## 0. Current Go version and relevant features

### Takeaway
As of Dec 2026 the current Go release line is **Go 1.27** (Aug 2026); Go 1.26 (Feb 2026) is the previous supported release. Template should target `go 1.26`/`1.27` in go.mod and build images on `golang:1.27`.

### Cited Findings
- Go 1.27 release notes describe it as arriving in August 2026, six months after Go 1.26 — [go.dev/doc/go1.27](https://go.dev/doc/go1.27)
- A Go Dockerfile guide updated Nov 20, 2026 uses `golang:1.27` + distroless static nonroot — [Encore](https://encore.dev/articles/go-dockerfile)
- **Go 1.24**: `go get -tool` adds a `tool` directive to go.mod (plus `require`); `go tool <name>` runs it; acts like a `tools.go` import; remove with `go get -tool pkg@none` — [Go 1.24 notes](https://go.dev/doc/go1.24), [proposal 48429](https://go.googlesource.com/proposal/+/master/design/48429-go-tool-modules.md), [Alex Edwards](https://alexedwards.net/blog/how-to-manage-tool-dependencies-in-go-1.24-plus)
- Criticism: tool deps pollute the main go.mod/dependency graph; workaround is a separate modfile: `go get -tool -modfile=go.tool.mod ...` and `go tool -modfile=go.tool.mod govulncheck` — [rednafi](https://rednafi.com/go/tool-directive/), [Alex Edwards](https://alexedwards.net/blog/how-to-manage-tool-dependencies-in-go-1.24-plus)
- **Go 1.25**:
  - Container-aware GOMAXPROCS on Linux: respects cgroup CPU *limit* (not request), updated periodically; disabled if GOMAXPROCS set manually or `GODEBUG=containermaxprocs=0`/`updatemaxprocs=0`; `runtime.SetDefaultGOMAXPROCS` — [go1.25](https://go.dev/doc/go1.25). → `go.uber.org/automaxprocs` no longer needed.
  - `testing/synctest` GA (`synctest.Test`, `synctest.Wait`, fake clock) — [go1.25](https://go.dev/doc/go1.25)
  - `sync.WaitGroup.Go`; `runtime/trace.FlightRecorder`; experimental `encoding/json/v2` (GOEXPERIMENT=jsonv2); `net/http.CrossOriginProtection` (CSRF via Fetch metadata); go.mod `ignore` directive; vet analyzers `waitgroup`, `hostport`; `slog.GroupAttrs`, `Record.Source`; DWARF5 default — [go1.25](https://go.dev/doc/go1.25)
- **Go 1.26** (Feb 2026):
  - Green Tea GC default (10–40% less GC overhead for GC-heavy programs) — [go1.26](https://go.dev/doc/go1.26)
  - `go fix` rewritten with "modernizers" + `//go:fix inline` — [go1.26](https://go.dev/doc/go1.26)
  - `slog.NewMultiHandler` (fan-out to several handlers) — [go1.26](https://go.dev/doc/go1.26)
  - `signal.NotifyContext` now cancels with a cause naming the received signal (useful for shutdown logs via `context.Cause`) — [go1.26](https://go.dev/doc/go1.26)
  - `errors.AsType[T]` generic; `new(expr)`; `testing.T.ArtifactDir`; experimental goroutine leak profile; `runtime/metrics` `/sched/goroutines`, `/sched/threads:threads`; post-quantum hybrid TLS key exchange default; `go mod init` writes lower go version (1.25.0) — [go1.26](https://go.dev/doc/go1.26)
- **Go 1.27** (Aug 2026):
  - Goroutine leak profile GA: `/debug/pprof/goroutineleak` — [go1.27](https://go.dev/doc/go1.27)
  - `encoding/json` now backed by v2 implementation (v1 API unchanged; faster unmarshal; opt out `GOEXPERIMENT=nojsonv2`) — [go1.27](https://go.dev/doc/go1.27)
  - `go test` runs `stdversion` vet check by default; `go mod tidy` consolidates require blocks; `go tool trace -http` binds to localhost — [go1.27](https://go.dev/doc/go1.27)
  - net/http: `Server.MaxHeaderValueCount`; HTTP/2 RFC 9218 priorities; `Response.Body` close drains unread content — [go1.27](https://go.dev/doc/go1.27)
  - `testing/synctest.Sleep`, `httptest.NewTestServer` (synctest-compatible); tracebacks include pprof goroutine labels — [go1.27](https://go.dev/doc/go1.27)
  - vet `printf` flags `fmt.Errorf("%w", p)` with pointer-to-error — [go1.27](https://go.dev/doc/go1.27)

### Inferences
- Template: drop automaxprocs; expose `goroutineleak` pprof on admin port; use `errors.AsType`, `wg.Go`, `context.Cause(ctx)` after NotifyContext to log which signal triggered shutdown; run `go fix ./...` (modernizers) in a periodic job.
- Go supports the two latest releases, so as of Dec 2026 that's 1.26 and 1.27 [PK policy].

### Gaps
- Exact current patch versions (1.27.x / 1.26.x) not checked — see go.dev/dl.

## 1. Configuration

### Takeaway
For a 12-factor microservice, env-only struct binding (`caarlos0/env/v11`) + explicit validation is the leanest default; koanf if files/flags/multi-source are needed; Viper is widely used but heavy.

### Cited Findings
- `caarlos0/env/v11`: zero dependencies, parses env into structs, generics `env.ParseAs[T]()`, README declares it feature-complete; Debian packages v11.3.1 — [GitHub](https://github.com/caarlos0/env), [pkg.go.dev](https://pkg.go.dev/github.com/caarlos0/env/v11), [Debian README](https://sources.debian.org/src/golang-github-caarlos0-env/11.3.1-2/README.md)
- koanf positions itself as a lighter alternative to Viper with fewer dependencies and better abstractions (providers: JSON, TOML, YAML, env, CLI) — [koanf GitHub](https://github.com/knadh/koanf)
- Viper is the most established (30k+ stars) — [itnext comparison](https://itnext.io/golang-configuration-management-library-viper-vs-koanf-eea60a652a22) (opinion piece)
- GitLab's Go guide: avoid `os.Getenv` deep in code (hides variables); map flags to env vars — [GitLab Go guide](https://docs.gitlab.com/development/go_guide/)

### Inferences / [PK]
- [PK] Viper criticism: huge transitive dependency tree, lowercases keys (case-insensitivity), global singleton, Unmarshal into struct needs mapstructure tags, env binding requires `AutomaticEnv`+`SetEnvKeyReplacer` and doesn't work for unmarshal without BindEnv/defaults — koanf README explicitly lists these.
- [PK] Alternatives: `sethvargo/go-envconfig` (context-aware, `Lookuper` for tests, no deps), `kelseyhightower/envconfig` (de facto unmaintained, last release 2019), `ilyakaznacheev/cleanenv` (env + file, less active).
- Recommended shape: `internal/config` with one `Config` struct, `env:"HTTP_ADDR" envDefault:":8080"`, `required`, `notEmpty`, `envPrefix` for nested structs, `Validate() error` method (or go-playground/validator) called right after parse; fail fast at startup; never log secrets (implement `slog.LogValuer` for redaction).

### Gaps
- No 2025–2026 head-to-head benchmark found.

## 2. Logging with log/slog

### Takeaway
stdlib `log/slog` with `JSONHandler` is the default; inject trace_id/span_id via a wrapping handler reading from ctx (or the official otelslog bridge that sends to OTel Logs). Always use `*Context` methods.

### Cited Findings
- Official bridge `go.opentelemetry.io/contrib/bridges/otelslog`: if ctx passed to `InfoContext` has an active span, trace/span IDs are attached to the OTel log record; `context.Background()` yields none; `otelslog.NewLogger("service")` — [pkg.go.dev otelslog](https://pkg.go.dev/go.opentelemetry.io/contrib/bridges/otelslog), [Uptrace guide](https://uptrace.dev/guides/opentelemetry-slog)
- Third-party wrapping handlers that add trace_id/span_id to stdout logs: `go-slog/otelslog` (`otelslog.NewHandler(h)`), `veqryn/slog-context/otel`, `mocoarow/slogotel` — [go-slog/otelslog](https://github.com/go-slog/otelslog), [slog-context/otel](https://godoc.org/github.com/veqryn/slog-context/otel), [slogotel](https://pkg.go.dev/github.com/mocoarow/slogotel)
- Go 1.26 `slog.NewMultiHandler` fans out to multiple handlers (e.g., stdout JSON + otelslog) — [go1.26](https://go.dev/doc/go1.26)
- Go 1.25 `slog.GroupAttrs`, `Record.Source` — [go1.25](https://go.dev/doc/go1.25)

### Inferences
- Pattern: `slog.New(slog.NewMultiHandler(traceCtxHandler{slog.NewJSONHandler(os.Stdout, opts)}, otelslog.NewHandler(...)))` — stdout JSON for kube log collection + optional OTLP. Pass logger explicitly (DI) to adapters; use `slog.SetDefault` only in main. Request-scoped attrs (request_id, user_id) via a ctx-attrs handler (`slog-context` pattern).
- Level from env (`LOG_LEVEL`) via `slog.LevelVar` for runtime change.

## 3. Graceful shutdown

### Takeaway
`signal.NotifyContext(SIGINT,SIGTERM)` → flip readiness to 503 → wait for endpoint propagation (preStop sleep or in-app delay) → `http.Server.Shutdown(ctx with timeout)` → close consumers/workers → flush telemetry → close DB pools last. Use `errgroup` to run servers.

### Cited Findings
- Endpoint removal and SIGTERM are independent/async; pod may still receive traffic after SIGTERM — [Weaveworks talk notes](https://gist.github.com/jnaulty/10f4914c603e5d6cb23e6407614e6422), [GCP blog](https://cloud.google.com/blog/products/containers-kubernetes/kubernetes-best-practices-terminating-with-grace)
- preStop sleep (e.g., 10s) delays SIGTERM to let kube-proxy/ingress remove the pod; native `sleep` lifecycle action avoids needing a `sleep` binary (important for distroless) — beta-default in 1.30, GA in 1.33 per a tutorial (single source) — [AWS guidance](https://docs.aws.amazon.com/prescriptive-guidance/latest/ha-resiliency-amazon-eks-apps/lifecycle-hooks.html), [iximiuz lesson](https://labs.iximiuz.com/courses/kubelings-dbd840c8/module-04/incident-graceful-shutdown)
- Readiness flag pattern: atomic shuttingDown → readiness returns 503 while liveness stays 200 — [Criteo/dev.to](https://dev.to/criteo_tech_community/importance-of-graceful-shutdown-in-kubernetes-2ikb)
- `terminationGracePeriodSeconds` must cover preStop + drain, e.g. 40 = preStop 10 + drain 25 + 5 overhead — [freeCodeCamp](https://www.freecodecamp.org/news/graceful-shutdowns-k8s-go/)
- Go 1.26: NotifyContext cancel cause names the signal — [go1.26](https://go.dev/doc/go1.26)

### Inferences / [PK]
- [PK] `http.Server.Shutdown` stops listeners, closes idle conns, waits for active; does NOT wait for hijacked/websocket conns (use `RegisterOnShutdown`). Set `BaseContext` so handlers see a context that isn't cancelled at SIGTERM (otherwise in-flight requests abort).
- [PK] `golang.org/x/sync/errgroup` (`g, ctx := errgroup.WithContext(ctx)`) is the common runner; `oklog/run` (actor groups with execute/interrupt) is an older alternative, still fine but less idiomatic now.
- Ordering: stop accepting (readiness off) → HTTP/gRPC `Shutdown`/`GracefulStop` → stop message consumers → wait background workers → `TracerProvider/MeterProvider/LoggerProvider.Shutdown` (flush) → close DB/Redis pools. Second signal → immediate exit.
- Distroless has no shell, so preStop `exec: sleep` fails — use `lifecycle.preStop.sleep.seconds` (K8s ≥1.30) or in-app delay after readiness flip.

### Gaps
- Official K8s docs not fetched for the sleep action GA version; verify.

## 4. Observability (OpenTelemetry Go)

### Takeaway
Traces and metrics are stable; Logs API/SDK went RC in v1.47.0-rc.1 and very likely became stable in v1.47.0 (conflicting sources). Log exporters remain experimental.

### Cited Findings
- Logs API (`otel/log`) and SDK (`otel/sdk/log`) moved from v0.22.0 (beta) to v1.47.0-rc.1; root `otel` package gains `GetLoggerProvider/SetLoggerProvider` (log/global deprecated); log exporters and `logtest` remain experimental — [OTel blog](https://opentelemetry.io/blog/2026/go-logs-api-sdk-rc/)
- A Renovate PR quoting v1.47.0 release notes: "first stable release of the OpenTelemetry Go Logs API and SDK" (also marked [security]) — [Codeberg PR](https://codeberg.org/capercode/yado/pulls/167); OTel Go docs page lists Traces/Metrics/Logs all "Stable" — [opentelemetry.io/docs/languages/go](https://opentelemetry.io/docs/languages/go/). Conflicts with older status tables showing Beta/RC.
- Go 1.27 GA goroutine leak profile; Go 1.25 FlightRecorder — [go1.27](https://go.dev/doc/go1.27), [go1.25](https://go.dev/doc/go1.25)

### Inferences / [PK]
- [PK] Instrumentation: `go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp`, `.../google.golang.org/grpc/otelgrpc` (use `grpc.StatsHandler(otelgrpc.NewServerHandler())`, interceptors deprecated), `github.com/exaring/otelpgx` for pgx v5 (`cfg.ConnConfig.Tracer = otelpgx.NewTracer()`), `github.com/XSAM/otelsql` for database/sql.
- [PK] `go.opentelemetry.io/contrib/exporters/autoexport` picks exporter from `OTEL_TRACES_EXPORTER`/`OTEL_METRICS_EXPORTER` (otlp, prometheus, console, none) — good fit for 12-factor; standard env `OTEL_SERVICE_NAME`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_RESOURCE_ATTRIBUTES`.
- [PK] Metrics: Prometheus scraping (`prometheus/client_golang` or OTel prometheus exporter) still the norm in K8s; OTLP push to Collector increasingly common; pick one path via autoexport. Semconv: HTTP semconv stable (v1.2x); pin `go.opentelemetry.io/otel/semconv/vX.Y.Z` matching SDK.
- pprof: mount `net/http/pprof` on a separate admin port (not public), not on default mux.

## 5. Health checks

### Takeaway
Liveness = process alive (no external deps); readiness = can serve now (critical deps reachable, not shutting down); startup = slow init (migrations, warm-up).

### Cited Findings
- Readiness 503 on shutdown while liveness stays 200 — [Criteo/dev.to](https://dev.to/criteo_tech_community/importance-of-graceful-shutdown-in-kubernetes-2ikb)

### Inferences / [PK]
- [PK] Kubernetes docs: failing liveness restarts container; failing readiness removes from Service endpoints; startupProbe disables other probes until success. Checking DB in liveness causes cascading restarts — anti-pattern.
- [PK] Libraries: `hellofresh/health-go`, `alexliesenfeld/health` (caching, per-check timeouts), `heptiolabs/healthcheck` (archived). gRPC: `google.golang.org/grpc/health` (standard grpc.health.v1, K8s native gRPC probes). Many templates just hand-roll `/livez` `/readyz` (K8s naming).

## 6. Dockerfile

### Takeaway
Multi-stage `golang:1.27` builder with BuildKit cache mounts → `gcr.io/distroless/static-debian12:nonroot` (or scratch); `CGO_ENABLED=0 -trimpath -ldflags "-s -w -X ...version"`.

### Cited Findings
- distroless static nonroot ~2MB, for static binaries; nonroot UID 65532; `base-debian12` if glibc needed — [DigitalOcean](https://www.digitalocean.com/community/tutorials/distroless-containers-buildkit), [dev.to](https://dev.to/young_gao/docker-multi-stage-builds-for-go-from-1gb-to-12mb-production-images-2p1h)
- Cache mounts: `--mount=type=cache,target=/go/pkg/mod` and `/root/.cache/go-build`; `-trimpath`, `-ldflags="-s -w -X main.version=..."` — [Encore](https://encore.dev/articles/go-dockerfile), [WarpBuild](https://docs.warpbuild.com/docker-builders/golden-dockerfiles/go/go-modules)

Config shape:
```dockerfile
# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
WORKDIR /src
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=bind,source=go.mod,target=go.mod \
    --mount=type=bind,source=go.sum,target=go.sum \
    go mod download
ARG TARGETOS TARGETARCH VERSION=dev COMMIT=none
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=bind,target=. \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
      -o /out/app ./cmd/app
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
USER nonroot:nonroot
ENTRYPOINT ["/app"]
```

### Inferences / [PK]
- [PK] Go embeds VCS info (`debug.ReadBuildInfo`, `-buildvcs`) — but `.git` is usually absent in Docker context, so `-X` ldflags remain needed. `ko` (ko-build/ko, CNCF sandbox) builds OCI images without Dockerfile, defaults to distroless/static base, SBOM built-in — good alternative when no CGO. Distroless "debian13" tags may exist by late 2026 — verify.
- No HEALTHCHECK needed for K8s; no shell in distroless → probes must be HTTP/gRPC.

## 7. CI (GitLab CI) and tooling

### Takeaway
golangci-lint v2 (latest seen v2.12.x, May 2026) with `version: "2"` config, code-climate report → GitLab Code Quality; `go test -race` + gotestsum JUnit + Cobertura coverage; govulncheck job; Renovate (native on GitLab).

### Cited Findings
- golangci-lint releases: v2.7.0 (2025-12-03), v2.8.0 (2026-01-07), v2.9.0 (2026-02-10, go1.26 support), v2.10.x (2026-02-17), v2.11.x (Mar 2026), v2.12.0 (2026-05-01), v2.12.2 (2026-05-06); later releases not found — [changelog](https://golangci-lint.run/docs/product/changelog/)
- v2 config: `version: "2"`; `linters.default: standard|all|none|fast` (default `standard`); `linters.enable/disable`; `linters.settings.<linter>` (v1 `linters-settings` moved) — [reference yml](https://raw.githubusercontent.com/golangci/golangci-lint/main/.golangci.reference.yml)
- GitLab Go guide job: image `golangci/golangci-lint:$VERSION`, outputs code-climate JSON registered as `artifacts.reports.codequality`; old GitLab-built image deprecated; guide still pins v1.56.2 and v1 flag `--out-format` (OUTDATED — v2 uses `--output.code-climate.path=gl-code-quality-report.json`) — [GitLab Go guide](https://docs.gitlab.com/development/go_guide/)
- GitLab client-go CI: gotestsum → JUnit, `gocover-cobertura` → Cobertura, race + atomic coverage, coverage regex from `go tool cover`; pin gotestsum & gocover-cobertura together — [Debian copy of .gitlab-ci.yml](https://sources.debian.org/src/golang-gitlab-gitlab-org-api-client-go/0.123.0-2/.gitlab-ci.yml)
- CI/CD Catalog Go component with govulncheck job (`GO_VULNCHECK_ARGS=./...`), golangci-lint, SBOM, Cobertura — [Tecnalia component](https://git.code.tecnalia.com/explore/catalog/smartdatalab/public/ci-cd-components/golang)
- GitLab recommends Dependency Scanning on all projects and SAST/gosec — [GitLab Go guide](https://docs.gitlab.com/development/go_guide/)

Config shape `.gitlab-ci.yml`:
```yaml
variables:
  GO_VERSION: "1.27"
  GOLANGCI_LINT_VERSION: "v2.12.2"   # verify latest
  GOPATH: $CI_PROJECT_DIR/.go
  GOCACHE: $CI_PROJECT_DIR/.cache/go-build
default:
  image: golang:${GO_VERSION}
  cache: { key: { files: [go.sum] }, paths: [.go/pkg/mod, .cache/go-build] }
stages: [lint, test, build]
lint:
  stage: lint
  image: golangci/golangci-lint:${GOLANGCI_LINT_VERSION}
  script:
    - golangci-lint run --output.text.path=stdout --output.code-climate.path=gl-code-quality-report.json
  artifacts: { when: always, reports: { codequality: gl-code-quality-report.json } }
vuln:
  stage: lint
  script: [go run golang.org/x/vuln/cmd/govulncheck@latest ./...]   # or `go tool govulncheck`
test:
  stage: test
  script:
    - go tool gotestsum --junitfile report.xml -- -race -covermode=atomic -coverprofile=coverage.out ./...
    - go tool cover -func=coverage.out | tail -1
    - go tool gocover-cobertura < coverage.out > coverage.xml
  coverage: '/total:\s+\(statements\)\s+(\d+.\d+)%/'
  artifacts:
    when: always
    reports:
      junit: report.xml
      coverage_report: { coverage_format: cobertura, path: coverage.xml }
```
`-race` needs CGO (gcc) — golang (Debian) image has it; Alpine doesn't [PK].

### Inferences / [PK]
- [PK] golangci-lint authors recommend installing the binary (not `go tool`/`go install`) because building from source with your deps can yield different results; for go tool directive, keep tools like gotestsum, govulncheck, mockery, sqlc in `go.tool.mod` (rednafi pattern). Not found via search — verify golangci-lint install docs.
- [PK] Recommended v2 linter set beyond `standard` (errcheck, govet, ineffassign, staticcheck, unused — gosimple/stylecheck merged into staticcheck in v2): bodyclose, contextcheck, depguard, errorlint, errname, exhaustive, gocritic, gosec, nilerr, noctx, rowserrcheck, sqlclosecheck, sloglint, revive, unconvert, unparam, usestdlibvars, wrapcheck (optional), testifylint, paralleltest(optional), copyloopvar, intrange, perfsprint. Formatters section (v2): `formatters.enable: [gofumpt, goimports/gci]`.
- [PK] v2 exclusions: `linters.exclusions.generated: lax`, `presets: [comments, std-error-handling, common-false-positives]`, `rules: [{path: _test\.go, linters: [...]}]`.
- Makefile vs Taskfile: Makefile is ubiquitous/zero-install; Taskfile (go-task) nicer YAML, cross-platform. Either fine; with `go tool` directive Makefile targets become thin.
- Renovate is the natural choice on GitLab (Dependabot is GitHub-native); use `gomodTidy` postUpdateOption and group otel modules.

## 8. Layer-boundary enforcement

### Takeaway
Combine three layers: (1) Go `internal/` for module-level privacy, (2) **depguard rules per file glob** in golangci-lint (zero extra tooling, CI-integrated), (3) **go-arch-lint** (v1.14.x, config `version: 3`) for full component dependency graph. arch-go is an alternative with test-style rules.

### Cited Findings
- depguard (in golangci-lint): rules under `linters.settings.depguard.rules.<name>`; keys `list-mode` (original|strict|lax), `files` (globs, default `$all`; `$test`, `!$test`; relative paths resolve from run dir; `${base-path}`, `${config-path}` supported), `allow` (list, `$gostd`), `deny` (list of `{pkg, desc}`); entries are prefix matches, trailing `$` = exact; with no custom rules only `$gostd` allowed — [golangci-lint linters configuration](https://golangci-lint.run/docs/linters/configuration/), [depguard v2](https://github.com/OpenPeeDeeP/depguard)
- deny must be a list with pkg/desc, else possible panic — [depguard pkg.go.dev](https://pkg.go.dev/github.com/OpenPeeDeeP/depguard/v2)
- go-arch-lint (fe3dback, MIT): config `version: 3`, `workdir`, `components` with `in:` globs, `commonComponents`, `deps.<comp>.mayDependOn`, `canUse` (vendor), `allow.depOnAnyVendor`; v3 can't escape workdir with `../`; pin version (v1.14.0) in CI; run `go-arch-lint check --project-path .` — [pkg.go.dev](https://pkg.go.dev/github.com/fe3dback/go-arch-lint), [dev.to](https://dev.to/gabrielanhaia/the-dependency-rule-written-as-a-ci-check-in-go-51co), [Habr](https://habr.com/en/articles/751174); also Homebrew formula & Docker image — [brew](https://formulae.brew.sh/formula/go-arch-lint), [Docker Hub](https://hub.docker.com/r/fe3dback/go-arch-lint)
- arch-go (fdaines): architecture checks for Go projects — [GitHub](https://www.github.com/fdaines/arch-go)
- Minimal fallback: shell script with `go list -deps` + grep of forbidden import patterns — [dev.to](https://dev.to/gabrielanhaia/the-dependency-rule-written-as-a-ci-check-in-go-51co)

depguard config shape (module `gitlab.com/acme/svc`):
```yaml
version: "2"
linters:
  enable: [depguard]
  settings:
    depguard:
      rules:
        domain:
          list-mode: lax
          files: ["**/internal/domain/**/*.go"]
          deny:
            - pkg: "gitlab.com/acme/svc/internal/adapter"
              desc: "domain must not depend on adapters"
            - pkg: "gitlab.com/acme/svc/internal/app"
              desc: "domain must not depend on application layer"
            - pkg: "github.com/jackc/pgx"
              desc: "no infrastructure in domain"
            - pkg: "net/http"
              desc: "no transport in domain"
        app:
          list-mode: lax
          files: ["**/internal/app/**/*.go"]
          deny:
            - pkg: "gitlab.com/acme/svc/internal/adapter"
              desc: "use ports (interfaces) instead"
```
(Strict alternative for domain: `list-mode: strict`, `allow: [$gostd, gitlab.com/acme/svc/internal/domain, github.com/google/uuid]`.)

go-arch-lint shape (`.go-arch-lint.yml`):
```yaml
version: 3
workdir: internal
allow: { depOnAnyVendor: false }
components:
  domain:  { in: domain/** }
  app:     { in: app/** }
  adapter: { in: adapter/** }
  port:    { in: port/** }
commonComponents: [port]
vendors:
  pgx: { in: github.com/jackc/pgx/v5/** }
deps:
  domain:  { }
  app:     { mayDependOn: [domain] }
  adapter: { mayDependOn: [domain, app], canUse: [pgx] }
```

### Inferences / [PK]
- [PK] go-arch-lint last notable activity 2024–2025; works but single-maintainer — pin version; it also can render dependency graph (`go-arch-lint graph`). arch-go: YAML (`arch-go.yml`) with `dependenciesRules` (`shouldOnlyDependsOn`/`shouldNotDependsOn`), plus function/naming/content rules and compliance threshold; runnable as CLI or Go test. go-cleanarch (roblaszczak/Three Dots Labs) — old, convention-based (domain/application/interfaces/infrastructure dirs), effectively unmaintained.
- depguard glob caveat: `files` globs matched against absolute/relative file paths; prefix with `**/` to be robust. depguard checks only imports in files (not transitive).
- Custom analyzer route: `golang.org/x/tools/go/analysis` + golangci-lint module plugin system (`.custom-gcl.yml`, `golangci-lint custom`) [PK].
- Recommended: depguard as the always-on guard (fast feedback in IDE via golangci-lint), go-arch-lint in CI for whole-graph rules; `internal/` for public API surface.

### Gaps
- Maintenance status/last release of go-arch-lint, arch-go, go-cleanarch not verified in this session.
- golangci-lint releases after v2.12.2 (May 2026) not found.
