# Cross-cutting implementation concerns for layered/clean Go microservices (state as of Dec 2026)

## 1. Transactions spanning multiple repositories (UoW, ctx-transactor, WithTx closure, UpdateFn, outbox)

### Takeaway
The community default is to keep transaction mechanics out of business logic. Model consistency boundaries as aggregates with one repository each, and use the ThreeDotsLabs "UpdateFn" pattern (`repo.Update(ctx, id, func(*Agg) error)`) as the go-to tactic. When several repositories really must share a transaction, use a closure-based transaction provider: either `Transact(ctx, func(Adapters) error)` or a context-carried transactor like avito-tech/go-transaction-manager's `Manager.Do(ctx, fn)`. Cross-service consistency is handled with an outbox table written in the same local transaction, never with distributed transactions.

### Cited Findings
- ThreeDotsLabs, "Database transactions in Go with layered architecture" (Miłosz Smółka, 5 Sep 2024), compares four patterns — [threedots.tech](https://threedots.tech/post/database-transactions-in-go/):
  - **Tx in the logic layer:** a `runInTx(db, func(tx *sql.Tx) error)` wraps the handler and `tx` is passed to every repository method. The author calls it an anti-pattern: persistence leaks into business logic, there's an awkward `tx` parameter, and unit tests turn into integration tests.
  - **Tx inside a repository method per use case** (e.g. `UsePointsForDiscount`): the transaction is hidden, but business rules leak into the repository and the interface grows with each use case.
  - **UpdateFn (the author's default):** `UpdateByID(ctx, id, updateFn func(u *User) (bool, error))`. The repository loads the aggregate, calls the closure, and saves everything in one transaction (with `SELECT ... FOR UPDATE`). The domain keeps unexported fields and methods like `UsePointsAsDiscount`. Upside: logic stays in the domain and handler and unit-tests easily. Downsides: verbose repository code, and it rewrites all fields.
  - **Transaction provider (edge cases only):** `Transact(func(adapters Adapters) error)`, where `Adapters` bundles repositories that share one tx (e.g. an audit log). The author calls it "risky / easy to overuse". With `FOR UPDATE`, every SELECT in the tx must lock consistently, which is hard to keep under control on fast-moving teams.
  - Further advice: group data that must be consistent into one aggregate and one repository; load-test; consider `REPEATABLE READ` instead of `FOR UPDATE`. This article doesn't cover the outbox; it points to a separate post on distributed transactions.
- avito-tech/go-transaction-manager — [GitHub](https://github.com/avito-tech/go-transaction-manager):
  - API: `trManager := manager.Must(factory)`, then `trManager.Do(ctx, func(ctx context.Context) error {...})`.
  - Repositories call `getter.DefaultTrOrDB(ctx, db)` and get the tx from the context, or the plain DB when there is none. The same repository code therefore works inside and outside a transaction.
  - Nested `Do` calls are supported. `ChainedMW` handles different managers or databases, `WithCtxKey` handles several databases, and `ErrSkip`/`Skippable` marks an error that should not roll back.
  - Drivers: database/sql, sqlx, gorm, mongo, go-redis, pgx v4/v5. Each driver is a separate module; the core is `trm/v2`.
  - Caveats: pgx transactions are not safe for concurrent use. Cancelling the context doesn't trigger rollback in the background; rollback happens after fn returns. Supports the two latest Go versions.
  - Size: about 428 stars, 138 commits. A niche but well-known library, especially in the Russian-speaking community.
- Outbox:
  - Watermill v1.2 added a Forwarder component: messages are published inside the DB transaction, and the forwarder then moves them to the Pub/Sub. watermill-sql v4 supports pgx and ORMs, not just database/sql — [Three Dots Academy](https://academy.threedots.tech/knowledge/outbox/).
  - Other pgx-native libraries: `nikolayk812/pgx-outbox`, where the writer takes `pgx.Tx` ([pkg.go.dev](https://pkg.go.dev/github.com/nikolayk812/pgx-outbox)); `oagudo/outbox` ([pkg.go.dev](https://pkg.go.dev/github.com/oagudo/outbox)). The libraries describe at-least-once delivery, so consumers must deduplicate (via search-result summaries; not checked in depth).
  - `pgx.BeginFunc` commits when the callback returns nil and rolls back otherwise. It's the basic building block for the closure pattern — [Encore](https://encore.dev/articles/transactional-outbox-pattern).

### Inferences
- **Recommended order of options:**
  1. Aggregate plus `Update(ctx, id, fn)` inside the repository.
  2. If cross-aggregate atomicity is needed, a `TxManager`/`Transactor` port in the application layer with signature `Do(ctx, func(ctx) error)`. Implement it in the adapter, either with avito trm or a ~30-line hand-written helper on `pgx.BeginFunc` that puts the tx in the context; repositories pull the tx through a "getter".
  3. Write domain events to an outbox in the same transaction, and have a separate relay publish them to Kafka or NATS.
- **The context-carried transactor vs. the explicit `Transact(func(Repos) error)` trade-off.** The context variant gives repository signatures that don't change, and it's easy to wrap existing code. Its downside is an implicit contract: you can't tell from the signature whether a call is inside a tx, and a goroutine inside `Do` can break pgx. The explicit variant is more type-safe and visible, but requires a factory of repositories bound to the tx.
- **Pitfalls:**
  - `*sql.Tx` or `pgx.Tx` in usecase or domain signatures.
  - Business validation inside the repository.
  - Long transactions holding network calls (HTTP or Kafka inside the tx). Use the outbox instead.
  - Publishing events after commit without an outbox, which loses events on a crash.
  - Overusing the transaction provider: "everything in one tx" hides aggregate boundaries.
  - Using the tx concurrently from goroutines.

### Gaps
- No reliable quantitative data on community preference between avito trm and hand-written transactors; only qualitative judgments.
- Current avito trm release tag and Watermill Forwarder version are not confirmed (releases pages weren't checked).

## 2. DI: manual wiring vs google/wire vs uber-go/fx/dig vs samber/do

### Takeaway
As of 2025–2026 the dominant community recommendation is manual constructor injection, wired explicitly in `main` or an `internal/app` package. google/wire is archived (25 Aug 2025) and should not be chosen for new projects. fx/dig is justified in large organizations with a shared platform (Uber-style). samber/do v2 is a generics-based alternative with lifecycle and health checks, but it is a niche choice.

### Cited Findings
- google/wire: "This repository was archived by the owner on Aug 25, 2025. It is now read-only." The README says "This project is no longer maintained. If you wish to update or extend wire, please do so in a fork." Wire was described as feature-complete since v0.3.0 — [GitHub google/wire](https://github.com/google/wire).
- Community forks of wire exist, such as `avianlabs/wire` with a new import path — [pkg.go.dev](https://pkg.go.dev/github.com/avianlabs/wire).
- rednafi, "You probably don't need a DI framework" (24 May 2025) — [rednafi.com](https://rednafi.com/go/di-frameworks-bleh/):
  - Against dig: a missing dependency only fails at runtime, with a deep stack trace, and the graph is hidden in a reflection container.
  - Against wire: an extra codegen step, a DSL (`wire.NewSet`), and debugging through generated glue.
  - Recommends manual wiring in `main()`, where the call order is the graph and the compiler catches errors. When main grows, split it into ordinary functions like `buildInfra` and `buildService`.
  - A framework is justified at Uber-scale with the right observability, or in legacy code that already uses it successfully.
- Fx is built on dig (reflection) and adds lifecycle (OnStart/OnStop hooks) and logging. It's often recommended for large services with complex lifecycles — [Leapcell](https://www.leapcell.io/blog/go-dependency-injection-approaches-wire-vs-fx-and-manual-best-practices).
- samber/do v2:
  - Generics, with no reflection or codegen. Scope-based architecture, transient services, circular dependency detection — [Golang Bridge forum](https://forum.golangbridge.org/t/do-dependency-injection-for-go-v2-is-out/40993).
  - Health checks, dependency-aware parallel shutdown, lifecycle hooks, debug Web UI — [do.samber.dev FAQ](https://do.samber.dev/docs/faq).
  - Module `github.com/samber/do/v2` — [pkg.go.dev](https://pkg.go.dev/github.com/samber/do/v2). Some aggregators list beta tags; I didn't confirm whether a stable release is out.

### Inferences
- **Recommendation for a template:**
  - `cmd/<svc>/main.go` stays minimal (config, `app.Run(ctx)`).
  - `internal/app` holds explicit wiring: `newInfra(cfg)` → `newRepos(db)` → `newUsecases(repos, ...)` → `newTransport(usecases)`.
  - Graceful shutdown uses `signal.NotifyContext`, `errgroup` and closer functions.
  - That gives compile-time checking, no magic, and easy reading for newcomers.
- **Pitfalls:**
  - A service locator: passing a container into usecases.
  - Global singletons.
  - Interfaces "for DI" on the provider side instead of the consumer side.
  - A god `App` struct with dozens of fields. Split it into infra, repos and services groups.
- Using wire in a new template in 2026 is technical debt: the repository is read-only and forks are fragmented.

### Gaps
- I found no fresh quantitative r/golang survey on DI; the "manual DI dominates" picture comes from blogs and opinions.
- Current uber-go/fx version and activity were not checked directly.

## 3. Code generation: sqlc & alternatives, oapi-codegen / ogen, buf + connect-go / grpc-go / grpc-gateway

### Takeaway
- **Data access:** sqlc + pgx/v5 is the de facto standard for "SQL-first" teams. Bob is a fast-growing alternative (it can now do both query builder and SQL→code). ent/GORM suit schema-first or ORM preferences.
- **HTTP:** oapi-codegen (strict server plus `std-http-server` on the Go 1.22+ ServeMux) is the most popular spec-first option. ogen is a stricter and faster alternative, with no reflection and with Optional/sum types.
- **RPC:** buf for generation and lint/breaking checks, connect-go as the default server (compatible with gRPC). grpc-go is for pure-gRPC environments, and vanguard-go or grpc-gateway handle REST transcoding.
- **Location:** generated code lives in adapter/infra packages (`internal/adapter/postgres/sqlc`, `internal/transport/http/gen`, `pkg/api/...` or `gen/`) and is always mapped to domain types at the boundary.

### Cited Findings
- **sqlc config** — [docs.sqlc.dev](https://docs.sqlc.dev/en/latest/reference/config.html):
  - `sql_package: pgx/v5`.
  - `emit_interface` generates a `Querier` interface.
  - `emit_methods_with_db_argument` passes DBTX into each method, which is convenient for transactions.
  - `emit_pointers_for_null_types` (pgx/SQLite) produces `*string` instead of `pgtype`/`sql.Null*`.
  - `overrides`/`go_type` maps DB types to your own types.
  - `query_parameter_limit` controls when to switch to a params struct.
  - `emit_json_tags` is off by default.
- **sqlc positioning:** not an ORM; it generates code from SQL, takes no part in migrations, and is paired with goose, golang-migrate or Atlas. No independent controlled benchmark of GORM vs sqlc vs ent exists — [tech-insider 2026](https://tech-insider.org/gorm-vs-sqlc-vs-ent-2026/).
- **Bob v0.35.0:** generates code for SQL queries (sqlc-style) for PostgreSQL, MySQL and SQLite, plus a query builder and test factories (the maintainer's claim on r/golang) — [r/golang mirror](https://axebps-redlib.hf.space/r/golang/comments/1kw3sgp/bob_can_now_replace_both_gorm_and_sqlc). Jet is a type-safe builder, not an ORM, and doesn't do SQL→code — [same thread/search summary](https://redlib.hbubli.cc/r/golang/comments/1kw3sgp/bob_can_now_replace_both_gorm_and_sqlc/mug0vkm).
- **GitHub stars (2026 snapshot):** GORM about 40k, sqlc about 18.3k, ent about 17.2k — [tech-insider](https://tech-insider.org/gorm-vs-sqlc-vs-ent-2026/).
- **oapi-codegen** — [GitHub](https://github.com/oapi-codegen/oapi-codegen):
  - Servers: chi, echo (v4/v5), fiber (v2/v3), gin, gorilla/mux, iris, and `std-http-server` (net/http). The net/http mode registers routes with method patterns `"GET /pets"` on `http.ServeMux` (the Go 1.22+ syntax).
  - Strict server: `StrictServerInterface` with `(ctx, RequestObject) (ResponseObject, error)`, multiple status codes and media types, multipart and form support. It is generated on top of a base server (e.g. `std-http-server`/`chi-server`). Validation is not included; it comes from separate middleware (`nethttp-middleware`).
  - Supports OpenAPI 3.0/3.1 (webhooks, `type: [T,"null"]`) and parts of 3.2; does not support Swagger 2.0.
  - The repository moved from deepmap to the `oapi-codegen` org in May 2024 (import path changed from v2.3.0).
  - The README states that generated code requires Go 1.26+ and pins v2.9.0 in its examples.
  - About 8.7k stars, roughly 200 open issues, and "no defined release cadence".
- **ogen** — [GitHub](https://github.com/ogen-go/ogen):
  - Codegen without reflection or `interface{}`; JSON via go-faster/jx.
  - Validation generated from the spec.
  - `Opt*`/`Nil*`/`OptNil*` wrappers instead of pointers; `oneOf` becomes sum types with discriminator inference.
  - Built-in OpenTelemetry, a static radix router, SSE.
  - The README doesn't confirm OpenAPI 3.1 support explicitly.
- **Connect, vanguard and grpc-gateway:**
  - connect-go is compatible with grpc-go clients and servers (gRPC, gRPC-Web and Connect protocols on top of net/http).
  - For REST transcoding the Connect FAQ offers vanguard-go or grpc-gateway — [connectrpc.com FAQ](https://connectrpc.com/docs/faq/).
  - Vanguard is a net/http handler that transcodes REST↔gRPC/Connect. It can sit in front of an existing grpc-go server, and is called a near drop-in replacement for grpc-gateway — [pkg.go.dev vanguard](https://pkg.go.dev/connectrpc.com/vanguard); [DEV](https://dev.to/stevenacoffman/browser-client-to-grpc-server-routing-options-connect-grpc-web-grpc-gateway-and-more-52cm).
- **Go 1.24 `tool` directive in go.mod:** `go get -tool`, `go tool <name>`; it replaces `tools.go`. Useful for pinning sqlc/oapi-codegen/mockery versions as tool dependencies with `//go:generate go tool ...` — [Go 1.24 release notes](https://go.dev/doc/go1.24).

### Inferences
- **Layout and leakage protection:**
  - **sqlc:** output in `internal/adapter/postgres/sqlcgen` (or `.../db`). The repository implements the domain port and maps `sqlcgen.User` ↔ `domain.User`. Domain and usecase don't import the sqlc package. `emit_methods_with_db_argument: true` (or `DBTX` from the tx-getter) integrates easily with the transactor from section 1.
  - **oapi-codegen:** a `gen` package in `internal/transport/http/gen` (or `api/openapi/gen`). The handler implements `StrictServerInterface` and calls a usecase with domain DTOs. Generated `RequestObject`/`ResponseObject` types don't go below the transport layer.
  - **proto:** `.proto` files in `api/proto`. `buf generate` outputs to `pkg/api/...` (if clients are shared) or `internal/gen/...`. Protobuf messages don't go into the domain, because proto types carry `protoimpl` state and copylocks issues.
  - Generated code is committed to the repo (common practice, simplifies review and builds without tools). CI checks `go generate && git diff --exit-code`.
- **Choosing a spec-first HTTP generator:**
  - oapi-codegen: larger community, net/http + strict, less "magic".
  - ogen: strict typing and validation, best performance, but its own router and Opt-type style, and harder integration with arbitrary middleware.
- **Pitfalls:**
  - Using sqlc/proto/OpenAPI structs as domain models; JSON tags and `pgtype` end up in the domain.
  - Hand-edited generated files.
  - Generator versions not pinned (now solved with the `tool` directive).
  - A single `gen` package shared by all layers.

### Gaps
- Current exact versions of sqlc, ogen, connect-go and buf CLI were not confirmed.
- I found no 2025–2026 survey data on the sqlc vs bob vs ent split; official buf docs (`buf.gen.yaml` v2 managed mode) were not fetched.
- Current grpc-gateway v2 maintenance status was not checked.

## 4. Testing per layer

### Takeaway
- **Domain:** table-driven tests without mocks.
- **Usecase:** tested with hand-written fakes or simple mocks (moq style), keeping strict call-expectation mocks to a minimum.
- **Adapters:** integration tests against real Postgres/Kafka via testcontainers-go, with snapshot/restore for speed.
- **Service:** component tests run it as a black box through its real ports, with external dependencies mocked.
- **E2E:** few such tests, checking only wiring.
- **Async code:** tested with `testing/synctest` (GA in Go 1.25).
- **Mock generators:** uber-go/mock (fork of the dead golang/mock) or mockery v3, which absorbed moq.

### Cited Findings
- **ThreeDotsLabs, "Microservices test architecture"** — [threedots.tech](https://threedots.tech/post/microservices-test-architecture/):
  - Domain: black-box `_test` package and table-driven tests; no mocks needed.
  - Application layer: hand-written mocks (a struct with one method) are usually enough. Don't test pure glue code, because that only tests the mocks.
  - Integration tests: real dependencies in docker with production-pinned versions, `t.Parallel()`. Don't assert global state (e.g. table row counts); isolate data with unique IDs. Never hide flakiness with retries or sleeps.
  - Component tests: the service started in a goroutine from `TestMain` with mocked external adapters, waiting for the port rather than sleeping, mainly happy paths.
  - E2E: few, only checking that services connect.
  - "Don't write tests whose only effect is checking mocks."
- **uber-go/mock:** Google no longer maintains golang/mock, so Uber maintains the fork `go.uber.org/mock`. Modes: source, package, archive (`-archive`). Has `-typed` for type-safe `Return/Do/DoAndReturn`. About 3.4k stars and active — [GitHub](https://github.com/uber-go/mock).
- **mockery v3:**
  - The matryer/moq project has been subsumed into mockery: moq-style mocks are generated natively through templates (`testify`, `matryer`).
  - Configuration driven by `.mockery.yml`, `mockery migrate` to move from v2 configs, function-type mocks removed — [mockery v3 docs](https://vektra.github.io/mockery/v3.0/v3); [templates](https://vektra.github.io/mockery/v3/template).
  - The latest release I found was v3.9.2 (23 Nov, year not shown, likely 2025 or 2026), not marked pre-release — [GitHub releases](https://github.com/vektra/mockery/releases).
- **testcontainers-go postgres module** — [golang.testcontainers.org](https://golang.testcontainers.org/modules/postgres/):
  - `postgres.Run(ctx, "postgres:16-alpine", WithDatabase/WithUsername/WithPassword/WithInitScripts/WithOrderedInitScripts, BasicWaitStrategies())`. `RunContainer` has been deprecated since v0.32.0.
  - The module sets no default wait strategy. Waiting on the port is needed on macOS/Windows.
  - Speed pattern: one container per package, run migrations, `ctr.Snapshot(ctx)`, then `t.Cleanup(func(){ ctr.Restore(ctx) })` in each test. Needs `WithSQLDriver("pgx")`, otherwise it falls back to slow `docker exec`. Don't use the `postgres` system database as the container's database name.
  - Cleanup via `testcontainers.CleanupContainer(t, ctr)`.
- **testing/synctest** — [Go blog](https://go.dev/blog/testing-time):
  - Experimental in 1.24 (`GOEXPERIMENT=synctest`), GA in Go 1.25.
  - `synctest.Test(t, func(t *testing.T){...})` creates a "bubble" with a fake clock (starting 2000-01-01 UTC). Time advances only when all goroutines in the bubble are durably blocked. `synctest.Wait()` waits until they are.
  - Durable blocking: `time.Sleep`, channels created inside the bubble, `WaitGroup`, `Cond`, `select`. Not durable: mutexes, I/O, network (even loopback), syscalls.
  - So it isn't for tests with a real network or DB; it suits timeouts, retries/backoff, tickers, TTL caches, and context deadlines.
  - The 1.24→1.25 rename was `Run` → `Test`.
- **Go 1.24 testing additions** — [Go 1.24 release notes](https://go.dev/doc/go1.24):
  - `T.Context()`/`B.Context()` return a context cancelled before cleanup functions run.
  - `B.Loop()` replaces `for i := 0; i < b.N; i++`. Later docs say new benchmarks should use B.Loop — [go.dev blog](https://go.dev/blog/testing-b-loop).
  - Since Go 1.22, loop variables are per-iteration, so copying `tc := tc` in parallel table-driven tests is no longer needed (ThreeDots notes the gotcha only for <1.22) — [threedots.tech](https://threedots.tech/post/microservices-test-architecture/).

### Inferences
- **Recommended test matrix for the template:**

| Layer | Tool | Doubles | Tags/run |
|---|---|---|---|
| domain | table-driven, `_test` package | none | `go test ./...` (fast) |
| usecase/app | fakes (in-memory repository on a map) + moq-style mocks for "did we call it?" checks | mockery v3 (matryer template) or uber-go/mock `-typed` | fast |
| adapter (postgres/kafka) | testcontainers-go + snapshot/restore, `t.Parallel()` | real infra | `//go:build integration` or `testing.Short()`/env-var |
| transport | `httptest` + strict handlers, golden files for JSON (`-update` flag, `testdata/`) | usecase fakes | fast |
| component | service started from `TestMain` (via `app.New(cfg)`), real DB in a container, external HTTP/gRPC as fakes | | `integration`/`component` tag |
| async logic | `testing/synctest` | | fast |

- **Fakes vs mocks:**
  - The community trend (ThreeDots, rednafi and the "accept interfaces, small interfaces" spirit) favors hand-written fakes and small consumer-side interfaces.
  - Strict-expectation mocks (gomock `EXPECT()`) make tests fragile to refactoring.
  - A good compromise is moq-style generated structs with `XxxFunc` fields: no DSL, assertions through plain code.
  - An in-memory repository fake can be verified with the same contract test suite as the real Postgres repository (shared table-driven tests run against both implementations).
- **Build tags vs `testing.Short()`:**
  - Tags (`//go:build integration`) fully exclude Docker-dependent tests from compilation and from the default `go test ./...` run. They require `-tags=integration` in CI and in gopls settings.
  - An env-var/`-short` check is simpler, but the code still compiles.
  - Both are widely used; tags are more common for testcontainers tests.
- **Pitfalls:**
  - Overusing mocks: tests become a mirror of the implementation.
  - Mocking your own repository in usecase tests instead of using a fake.
  - Mocking the sqlc `Querier` in repository tests. Pointless: test the SQL against a real DB.
  - Shared DB state between parallel tests.
  - `time.Sleep` in tests (replace with synctest or polling with `require.Eventually`).
  - A testcontainers container per test (slow); use one per package plus snapshot/restore, or a separate schema/DB per test.
  - Golden files without an `-update` flag and without normalizing nondeterministic fields (time, UUID).

### Gaps
- I couldn't confirm the year of the mockery v3.9.2 release or whether matryer/moq is formally deprecated.
- Testing changes in Go 1.26/1.27 (e.g. new `testing` APIs) were not checked against release notes. pkg.go.dev shows testing@go1.27.x, so Go 1.27 is already out. Go 1.25 additions such as `T.Attr`/`T.Output` are from memory and not verified here, so they aren't included.
- minimock (Gojuno) was not researched; no fresh data on its popularity.
- I found no fresh public engineering-blog posts from Ozon/Avito/Uber/Cloudflare specifically on test architecture in 2025–2026.
