# Reference Go project layouts and templates for microservices (state as of Dec 2026)

Method note: repo stats (stars, last push, latest release, `go` directive in go.mod) were pulled via the GitHub API (`gh api repos/...`) on 2026-12-16; trees from `git/trees?recursive=1`. Where a source is "GitHub API", the link points to the repo.

## Q1. What does each tree look like exactly, and how are layers/import directions enforced?

### Takeaway
Every popular reference converges on `cmd/` + `internal/` + (inward-pointing layers: transport -> use case/app -> domain, with storage adapters implementing interfaces). None of them enforces the import direction with tooling inside the template itself: enforcement is by convention/code review, with optional external linters (go-cleanarch, abandoned since 2021; go-arch-lint, active; golangci `depguard`). The only "enforcement" Go gives for free is `internal/`.

### Cited Findings

**1. golang-standards/project-layout** — [repo](https://github.com/golang-standards/project-layout)
- Top-level dirs: `api assets build cmd configs deployments docs examples githooks init internal pkg scripts test third_party tools web website` — [GitHub API tree](https://github.com/golang-standards/project-layout)
- No layering inside `internal/`, no dependency rule; it is a catalogue of top-level folder names, not an architecture. — [repo](https://github.com/golang-standards/project-layout)
- Stats: ~56.8k stars, last push 2026-04-28 (README edits: "add iam project example", Japanese translation, dead-link fix), no releases, go.mod `go 1.19`. — [GitHub API](https://github.com/golang-standards/project-layout)

**2. Official go.dev "Organizing a Go module"** — [go.dev/doc/modules/layout](https://go.dev/doc/modules/layout)
- Server project layout given verbatim:
  ```
  project-root-directory/
    go.mod
    internal/
      auth/ ...
      metrics/ ...
      model/ ...
    cmd/
      api-server/main.go
      metrics-analyzer/main.go
    ... the project's other directories with non-Go code
  ```
  — [go.dev](https://go.dev/doc/modules/layout)
- "Server projects typically won't have packages for export ... it's recommended to keep the Go packages implementing the server's logic in the `internal` directory"; "keep all Go commands together in a `cmd` directory"; packages that later prove reusable should be split "off to separate modules". — [go.dev](https://go.dev/doc/modules/layout)
- "It's recommended to keep packages in `internal` as much as possible." `pkg/` is not mentioned at all. — [go.dev](https://go.dev/doc/modules/layout)
- No layering prescription inside `internal/` (packages named by responsibility: auth, metrics, model). — [go.dev](https://go.dev/doc/modules/layout)

**3. evrone/go-clean-template** — [repo](https://github.com/evrone/go-clean-template)
- Tree (3 levels):
  ```
  cmd/app
  config/
  docs/
  integration-test/
  internal/
    app/            (app.go = composition root, migrate.go)
    controller/     amqp_rpc/ grpc/ nats_rpc/ restapi/  (router.go)
    entity/
    repo/           contracts.go, persistent/, webapi/
    usecase/        contracts.go, task/ translation/ user/, mocks_*_test.go
  migrations/
  nginx/
  pkg/              grpcserver httpserver jwt logger nats/nats_rpc postgres rabbitmq/rmq_rpc tracing
  ```
  — [GitHub API tree](https://github.com/evrone/go-clean-template)
- Dependency rule (README): "The direction of dependencies goes from the outer layer to the inner layer"; inner layer should "Not have package imports from the outer layer"; outer-layer components don't know about each other; "Business logic doesn't know anything about Postgres or a specific web API." — [README](https://github.com/evrone/go-clean-template)
- DI: manual via `New...` constructors; "For a large number of injections, wire can be used." Mocks via go.uber.org/mock (`//go:generate mockgen`). — [README](https://github.com/evrone/go-clean-template)
- Transports: REST (Fiber), gRPC, AMQP RPC (RabbitMQ), NATS RPC; OpenTelemetry tracing with W3C propagation, tracing decorators on use cases and repos; 3 sample domains (user auth, task, translation). — [README](https://github.com/evrone/go-clean-template)
- Actual code deviates from the stated rule: repository interfaces live in `internal/repo/contracts.go` (producer side, the outer-layer package), and `internal/usecase/task/task.go` imports `.../internal/repo` to get `repo.TaskRepo`; use-case interfaces live in `internal/usecase/contracts.go` and `task.New(r repo.TaskRepo) usecase.Task` returns an interface. — [contracts.go](https://github.com/evrone/go-clean-template/blob/master/internal/repo/contracts.go), [task.go](https://github.com/evrone/go-clean-template/blob/master/internal/usecase/task/task.go)
- Enforcement: `.golangci.yml` exists; no depguard/arch rule is documented in README. — [README](https://github.com/evrone/go-clean-template)
- Stats: ~7.7k stars, latest release v1.9.5 (2026-12-05), go.mod `go 1.27`, last push 2026-12-09 (mostly dependabot/security updates). — [GitHub API](https://github.com/evrone/go-clean-template)

**4. ThreeDotsLabs Wild Workouts + "Go with the Domain"** — [repo](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example)
- Tree (per bounded-context service, each its own Go module: `internal/trainer/go.mod`):
  ```
  api/openapi, api/protobuf
  internal/
    common/       auth client/{trainer,trainings,users} decorator errors genproto logs metrics server/httperr tests
    trainer/
      adapters/   hour_firestore_repository.go, hour_mysql_repository.go, hour_memory_repository.go, hour_repository_test.go
      app/        app.go; command/ (cancel_training, schedule_training, make_hours_available...); query/ (available_hours, hour_availability, types.go)
      domain/hour/ hour.go, availability.go, repository.go (+ tests)
      ports/      http.go, grpc.go, openapi_*.gen.go
      service/    application.go (composition root), component_test.go
      main.go
    trainings/   (same shape: adapters app/{command,query} domain/training ports service)
    users/       (left flat - tiny service)
  sql/ terraform/ tools/c4 web/ docker/
  ```
  — [GitHub API tree](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example)
- `app.Application{Commands, Queries}` struct holds one handler per use case (CQRS-lite: separate command and query handlers, same DB). — [app.go](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example/blob/master/internal/trainer/app/app.go)
- Repository interface is defined in the domain package (`domain/hour/repository.go`), with an `UpdateHour(ctx, t, updateFn func(h *Hour) (*Hour, error))` transactional-closure pattern. — [repository.go](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example/blob/master/internal/trainer/domain/hour/repository.go)
- Generic decorators for cross-cutting concerns: `ApplyCommandDecorators[H any](handler CommandHandler[H], logger, metricsClient)` wraps handlers with logging+metrics; `CommandHandler[C any] interface { Handle(ctx, cmd C) error }`. — [decorator/command.go](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example/blob/master/internal/common/decorator/command.go)
- Dependency rule (article, 2020-09-01): Domain knows nothing about other layers; Application imports only Domain and doesn't know if it's called by HTTP/PubSub/CLI; Ports can import inner layers but not Adapters; Adapters import inner layers. Interfaces kept close to where they're used (no separate "ports interfaces" layer, thanks to implicit interfaces). — [threedots.tech: Introducing Clean Architecture](https://threedots.tech/post/introducing-clean-architecture/)
- Enforcement: article recommends Robert Laszczak's `go-cleanarch` linter in CI. — [threedots.tech](https://threedots.tech/post/introducing-clean-architecture/). go-cleanarch: ~1k stars, last commit 2021-11-08 (effectively unmaintained). — [GitHub API](https://github.com/roblaszczak/go-cleanarch). The current trainer `.golangci.yml` (v2 format) enables only generic linters (errcheck, gosec, staticcheck, nestif, gocognit...), no import-rule linter. — [.golangci.yml](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example/blob/master/internal/trainer/.golangci.yml)
- Book: free e-book (newsletter signup), first version 2021, by Miłosz Smółka and Robert Laszczak; DDD, Clean Architecture, CQRS, event-driven; built around refactoring Wild Workouts; 60k+ downloads; authors say some ideas "would be over-engineering in small projects". — [threedots.tech/go-with-the-domain](https://threedots.tech/go-with-the-domain/)
- Stats: ~6.5k stars; last GitHub release v2.7 (2021-04-01) but repo still maintained (commits Aug 2026: dev env, terraform, screenshots; Nov 2025 dependency update); go.mod `go 1.25.0`. Watermill: ~10k stars, v1.5.3 (2026-08-25), active. — [GitHub API WW](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example), [GitHub API Watermill](https://github.com/ThreeDotsLabs/watermill)

**5. go-kratos layout** — [kratos-layout](https://github.com/go-kratos/kratos-layout)
- Tree:
  ```
  api/todo/v1           protobuf APIs + generated bindings
  cmd/server            main.go, wire.go, wire_gen.go
  configs/
  internal/
    biz/                usecases, entities, errors, repository interfaces (biz.go: wire.NewSet(NewTodoUsecase))
    conf/               conf.proto -> conf.pb.go (config is protobuf-typed)
    data/               repository implementations (data.go, todo.go; ent/ generated client)
    server/             grpc.go, http.go, server.go
    service/            transport-facing methods implementing generated proto services (DTO <-> biz)
  third_party/          proto deps
  openapi.yaml
  ```
  — [README + GitHub API tree](https://github.com/go-kratos/kratos-layout)
- README: "protobuf-first APIs, Wire dependency injection, OpenAPI generation"; API conventions follow Google AIP (`google.api.http`, `field_behavior`, `page_token`, `FieldMask`, `go.einride.tech/aip/pagination`). — [README](https://github.com/go-kratos/kratos-layout)
- Dependency direction by convention: service -> biz <- data (data implements interfaces declared in biz, DDD "repository" style). No linter enforcement shipped. — [README](https://github.com/go-kratos/kratos-layout)
- Stats: kratos ~26k stars, v3.0.0 released 2026-06-26 ("break: update kratos modules to v3" #3822), go 1.25.0; kratos-layout ~500 stars, v3.0.0 (2026-08-16), go 1.25.7. — [GitHub API kratos](https://github.com/go-kratos/kratos), [release v3.0.0](https://github.com/go-kratos/kratos/releases/tag/v3.0.0), [GitHub API layout](https://github.com/go-kratos/kratos-layout)
- Risk: layout still depends on `github.com/google/wire`, and google/wire is **archived** (last release v0.7.0, archived 2025-08-22). — [GitHub API google/wire](https://github.com/google/wire), [biz.go](https://github.com/go-kratos/kratos-layout/blob/main/internal/biz/biz.go)

**6. go-kit** — [repo](https://github.com/go-kit/kit)
- Pattern: service (interface + business impl) -> endpoint (`endpoint.Endpoint` = `func(ctx, request) (response, error)`, where middleware lives) -> transport (HTTP/gRPC/etc. encoders/decoders). [Known from go-kit docs; not re-fetched this session — treat as background.]
- Stats: ~27.4k stars; last release v0.13.0 (2023-08-25); last commit 2024-03-13 (README link to code generator), last push 2024-07; go.mod `go 1.17`. — [GitHub API](https://github.com/go-kit/kit)
- Still packaged in Debian (0.13.0-9, Dec 2025), but no official maintenance statement found. — [Debian tracker](https://tracker.debian.org/pkg/golang-github-go-kit-kit)

**7. Uber: style guide + fx/dig** — [uber-go/guide](https://github.com/uber-go/guide), [uber-go/fx](https://github.com/uber-go/fx)
- The Uber guide contains no directory layout guidance; its topics are code-level: verify interface compliance (`var _ I = (*T)(nil)`), handle errors once, error wrapping/naming, avoid mutable globals, avoid `init()`, exit in main / exit once, don't fire-and-forget goroutines, functional options, test tables, package names, import grouping, linting. — [SUMMARY.md](https://github.com/uber-go/guide/blob/master/src/SUMMARY.md)
- fx: "Fx is the backbone of nearly all Go services at Uber"; benefits: eliminate globals / `init()`, Fx-managed singletons, shareable components (fx.Module). v1, strict SemVer. — [fx README](https://github.com/uber-go/fx)
- Stats: guide ~17.8k stars, last push 2026-04; fx ~7.7k stars, v1.24.0 (2025-05-13), last commit 2025-12-27 (docs/modernize), go 1.24; dig ~4.5k stars, v1.19.0 (2025-05-13), last push 2025-05. — [GitHub API](https://github.com/uber-go/fx), [dig](https://github.com/uber-go/dig)

**8. Ardan Labs service** — [repo](https://github.com/ardanlabs/service)
- Current tree (3 levels):
  ```
  api/
    frontends/admin
    services/{auth,metrics,sales}     main.go, build/{all,crud,reporting}.go, tests/<x>api/*_test.go
    tooling/{admin,logfmt}
  app/
    domain/{auditapp,authapp,checkapp,grpcauthapp,homeapp,oauthapp,productapp,rawapp,tranapp,userapp,vproductapp}
    sdk/{apitest,auth,authclient,debug,errs,metrics,mid,mux,query}
  business/
    domain/{auditbus,homebus,productbus,userbus,vproductbus}    userbus/: userbus.go model.go filter.go order.go event.go stores/ extensions/
    sdk/{dbtest,delegate,migrate,order,page,sqldb,unittest}
    types/{domain,home,money,name,password,quantity,role}
  foundation/{docker,keystore,logger,otel,web,worker}
  zarf/{compose,docker,helm,k8s,keys,prompts}
  ```
  — [GitHub API tree](https://github.com/ardanlabs/service)
- Rules (wiki "Project Structure"): "Imports always need to go down into the layers and never up"; same-layer imports allowed but reviewed; "An import between packages is one of the strongest policies that can be established in the project"; foundation packages should not import each other; **foundation does not log** ("If logging is a requirement, then the reusable package must live in the business layer"); app layer: encoding, validating external data, calling business. — [wiki Project Structure](https://github.com/ardanlabs/service/wiki/Project-Structure). Note: the wiki still lists older sub-layers (business core/data/web) that no longer match the current tree (domain/sdk/types) — partly outdated.
- README: agent skills (`.agents/skills`, `AGENTS.md`) codify "primitive-at-edges / strong-types-in-Business layering and the `toBus`/`fromBusResponse`/`toDB` converter pattern" and an `ExtBusiness`/`Extension` decorator pattern for OTEL, logging, metrics, caching, auth. — [README](https://raw.githubusercontent.com/ardanlabs/service/master/README.md)
- Enforcement: makefile `lint` = `go vet` + `staticcheck -checks=all`; no import-rule linter. — [makefile](https://github.com/ardanlabs/service/blob/master/makefile)
- Stats: ~4.1k stars, no releases (training repo), last push 2026-11-16 ("upgrading go"), go.mod `go 1.27.0`. — [GitHub API](https://github.com/ardanlabs/service)

**9. bxcodec/go-clean-arch** — [repo](https://github.com/bxcodec/go-clean-arch)
- Current (v4-era) tree: `app/ article/ (service + mocks) domain/ internal/{repository,rest,workers} misc/make`. — [GitHub API tree](https://github.com/bxcodec/go-clean-arch)
- Stats: ~10.2k stars, last push 2024-04-24, last tagged release v2.0.1 (2019), go 1.20. — [GitHub API](https://github.com/bxcodec/go-clean-arch)

**10. Mat Ryer, "How I write HTTP services in Go after 13 years" (Feb 2024)** — [Grafana blog](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/)
- `main` only calls `run(ctx, args, getenv, stdin, stdout, stderr) error` (testable entrypoint); one big `NewServer(deps...) http.Handler` constructor; a single `routes.go` — "the one place in your service where all routes are listed"; handler "maker" funcs return `http.Handler` (closure for per-handler setup); generic `encode[T]`/`decode[T]`; `Validator` interface `Valid(ctx) map[string]string` + `decodeValid[T]`; middleware as `func(http.Handler) http.Handler`; tests call `run` end-to-end and poll `/healthz`/`/readyz`; `sync.Once` for lazy expensive setup. — [Grafana blog](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/)
- No directory layout or layering prescribed. — [Grafana blog](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/)

**Tooling for enforcement**
- fe3dback/go-arch-lint: ~635 stars, actively maintained (commits 2026-12-15). — [GitHub API](https://github.com/fe3dback/go-arch-lint)

### Inferences
- Import-direction enforcement is the weak point of all templates: they state the rule in README/wiki but don't ship a check. A strict personal template should add one (go-arch-lint config or golangci-lint `depguard` per-path rules) — this would be a genuine improvement over every reference.
- evrone's code contradicts its own README (interfaces in `repo`, use case importing `repo`); worth citing as an example of why automated checks matter.
- Ardan's "foundation does not log" and "imports only go down" are the crispest, most borrowable rules.

### Gaps
- Did not re-verify go-kit's canonical "service/endpoint/transport" text or Peter Bourgon's later commentary in this session.
- Did not fetch Google Go Style Guide (google.github.io/styleguide/go) sections on package size/naming; not covered with citations here.
- Did not verify whether evrone's `.golangci.yml` contains depguard rules (grep for "depguard|arch" returned nothing, suggesting not).
- Kratos v3 migration notes (min Go version, whether wire is to be replaced) not found in release text.

## Q2. What's actively maintained and recommended in 2025–2026 vs. outdated?

### Takeaway
Active in 2026: go.dev layout doc (the only official guidance), evrone template (v1.9.5, Go 1.27), Ardan service (Go 1.27), Kratos v3 + layout v3, Wild Workouts (maintenance commits), Watermill, go-arch-lint. Stale/outdated: go-kit (no release since 2023), bxcodec/go-clean-arch (2024), go-cleanarch linter (2021), google/wire (archived Aug 2025), fx/dig (stable but slow: last release May 2025). golang-standards/project-layout is alive only as README edits and is explicitly disowned by the Go team.

### Cited Findings
- Russ Cox opened issue #117 (2021-04-09) "this is not a standard Go project layout": layout is "just very complex", Go repos "tend to be much simpler", "the vast majority of packages in the Go ecosystem do not put the importable packages in a pkg subdirectory", and it is "unfortunate that this is being put forth as 'golang-standards' when it really is not". ~1429 thumbs-up. — [issue #117](https://github.com/golang-standards/project-layout/issues/117)
- Responses: rakyll agreed it causes confusion; others asked to archive/move the repo; defenders said it suits large apps and stars show demand. Maintainers locked the thread on 2023-08-19 and closed it "completed"; some comments deleted 2023-08-24. — [issue #117](https://github.com/golang-standards/project-layout/issues/117)
- The official go.dev layout page omits `pkg/` and recommends `internal/` + `cmd/` for servers. — [go.dev](https://go.dev/doc/modules/layout)
- Stats summary (GitHub API, 2026-12-16):

  | Repo | Stars | Latest release | Last push | go.mod |
  |---|---|---|---|---|
  | golang-standards/project-layout | 56.8k | none | 2026-04-28 | 1.19 |
  | evrone/go-clean-template | 7.7k | v1.9.5 (2026-12-05) | 2026-12-09 | 1.27 |
  | ThreeDotsLabs/wild-workouts | 6.5k | v2.7 (2021-04) | 2026-08-27 | 1.25.0 |
  | ThreeDotsLabs/watermill | 10.0k | v1.5.3 (2026-08-25) | 2026-11-20 | 1.25.0 |
  | go-kratos/kratos | 26.1k | v3.0.0 (2026-06-26) | 2026-12-01 | 1.25.0 |
  | go-kratos/kratos-layout | 0.5k | v3.0.0 (2026-08-16) | 2026-09-01 | 1.25.7 |
  | go-kit/kit | 27.4k | v0.13.0 (2023-08-25) | 2024-07-19 | 1.17 |
  | uber-go/guide | 17.8k | 2023-05-09 tag | 2026-04-15 | n/a |
  | uber-go/fx | 7.7k | v1.24.0 (2025-05-13) | 2025-12-27 | 1.24 |
  | uber-go/dig | 4.5k | v1.19.0 (2025-05-13) | 2025-05-13 | 1.20 |
  | ardanlabs/service | 4.1k | none | 2026-11-16 | 1.27.0 |
  | bxcodec/go-clean-arch | 10.2k | v2.0.1 (2019) | 2024-04-24 | 1.20 |
  | google/wire | 14.4k | v0.7.0 (2025-08-22) | **archived** | 1.19 |
  | roblaszczak/go-cleanarch | 1.0k | — | 2021-11-08 | — |
  | fe3dback/go-arch-lint | 0.6k | — | 2026-12-15 | — |

  — [GitHub API, each repo URL above](https://github.com)
- Ardan wiki "Project Structure" describes sub-layers (business core/data/web) that do not match the current tree (business/domain, sdk, types) — doc partly outdated vs code. — [wiki](https://github.com/ardanlabs/service/wiki/Project-Structure), [GitHub API tree](https://github.com/ardanlabs/service)
- Wild Workouts article that introduced the layers is from 2020-09-01; code has since moved to generics-based decorators and golangci v2 config. — [threedots.tech](https://threedots.tech/post/introducing-clean-architecture/), [decorator](https://github.com/ThreeDotsLabs/wild-workouts-go-ddd-example/blob/master/internal/common/decorator/command.go)

### Inferences
- go-kit should be treated as historical (concepts like endpoint middleware are still instructive, but don't adopt it in a new 2026 template).
- Kratos layout's dependency on archived google/wire is a red flag for copying its DI approach; manual constructor wiring in a composition root (evrone `internal/app`, WW `service/application.go`, Ryer `NewServer`) is the low-risk default.
- fx is stable and still Uber's backbone, but reflection-based runtime DI is heavier than a small personal template needs.

### Gaps
- No official statement on go-kit maintenance found (only indirect evidence).
- Reddit thread activity/trends in 2026 specifically not found; the most visible critique thread is Dec 2024.

## Q3. Which ideas are worth borrowing for a strict personal microservice template, and which are overengineering?

### Takeaway
Borrow: go.dev `cmd/` + `internal/` (no `pkg/`), a single composition root with manual constructor DI, Ryer's `run(ctx, ...)` + `routes.go` + `NewServer` idioms, WW's domain-owned repository interfaces + `UpdateFn` transaction closure + app/command|query split (only once a service has real logic), Ardan's "imports only go down / foundation doesn't log" rules, typed boundaries with explicit converters, and machine-enforced import rules. Avoid: golang-standards top-level folder zoo, producer-side interfaces for every use case, wire (archived), fx for small services, go-kit, per-entity folder explosion.

### Cited Findings
- r/golang (Dec 2024, "Why Clean Architecture and Over-Engineered Layering Don't Belong in GoLang"): complaints about route/controller/usecase/service/domain/model/ports/repository stacks; many say three layers are enough; tiny projects split into many one-file folders; DI/explicit interfaces seen as Java habits. Counterpoints: criticism is about over-engineering not the pattern; hexagonal ~ three layers; some layering needed to avoid import cycles. — [r/golang thread](https://redlib.hbubli.cc/r/golang/comments/1h7jajk/why_clean_architecture_and_overengineered/m0lke0r), [comment](https://red.127.pp.ua/r/golang/comments/1h7jajk/why_clean_architecture_and_overengineered/m0llh6f/?context=3), [comment](https://red.127.pp.ua/r/golang/comments/1h7jajk/why_clean_architecture_and_overengineered/m0ql2vm/?context=3)
- ThreeDots: apply layers "where it makes sense" — they left the tiny `users` service flat; layering is boilerplate as an "investment in loose coupling"; domain layer is optional. — [threedots.tech](https://threedots.tech/post/introducing-clean-architecture/)
- evrone README: "you should add layers only if really necessary." — [README](https://github.com/evrone/go-clean-template)
- Ardan: "An import between packages is one of the strongest policies"; imports go down only; foundation doesn't log. — [wiki](https://github.com/ardanlabs/service/wiki/Project-Structure)
- Ardan `toBus`/`fromBusResponse`/`toDB` converters with primitive types at edges and strong types in business. — [README](https://raw.githubusercontent.com/ardanlabs/service/master/README.md)
- Ryer: `run()` makes main testable end-to-end; one place for routes. — [Grafana blog](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/)
- Uber guide code-level rules useful as lint/style baseline: interface compliance assertions, handle errors once, no mutable globals, no `init()`, exit only in main, no fire-and-forget goroutines. — [uber-go/guide](https://github.com/uber-go/guide/blob/master/src/SUMMARY.md)
- Kratos: protobuf-first API + Google AIP conventions (pagination tokens, FieldMask) and proto-typed config. — [kratos-layout README](https://github.com/go-kratos/kratos-layout)

### Inferences
- Worth borrowing (concise list for the report):
  1. Layout: `cmd/<svc>/main.go` -> `internal/app` (composition root, manual DI) ; `internal/domain` (entities + repo interfaces, stdlib only) ; `internal/app|usecase` (command/query handlers) ; `internal/adapters` (postgres, http clients, broker) ; `internal/ports` or `transport` (http/grpc handlers). No `pkg/` unless something is genuinely shared — and then a separate module.
  2. Consumer-side interfaces (WW/kratos biz style), not evrone's producer-side `contracts.go` in `repo`.
  3. Enforce with go-arch-lint or depguard in CI (none of the references does; go-cleanarch is dead).
  4. Decorators for logging/metrics/tracing around handlers (WW generics decorators, Ardan Extension, evrone tracing.go) instead of polluting use cases.
  5. Ryer's `run(ctx, getenv, ...)` for testable main and component tests calling the real app.
  6. Transactional closure `Update(ctx, id, func(*T) (*T, error))` for repositories (WW).
- Overengineering for a personal template: full CQRS with separate read models/event sourcing; four transports (evrone ships REST+gRPC+AMQP+NATS); interface for every use case + mocks of everything; runtime DI container (fx/dig); wire (archived); golang-standards' `build/ deployments/ init/ githooks/ website/ assets/` folders; per-domain `xxxapp/xxxbus` dual packages a la Ardan unless the service has many domains; one-module-per-service inside one repo (WW) unless truly needed.

### Gaps
- No quantitative data on adoption of each layout in production; recommendations are qualitative.
- No direct community criticism specific to evrone/go-clean-template or kratos-layout found in this session.
