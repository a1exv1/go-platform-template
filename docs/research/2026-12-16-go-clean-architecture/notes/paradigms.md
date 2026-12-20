# Architectural paradigms for Go microservices: Clean / Hexagonal / Onion / DDD / Vertical Slice, and how the Go community applies and criticizes them

Research date: 2026-12-16. Most primary sources are from 2016–2025. I found nothing authoritative from 2026 except one .NET-oriented post dated Feb 2026. Sources were fetched unless marked otherwise.

## Q1. How does each paradigm translate to Go packages and the import graph? What does the dependency rule look like in practice?

### Takeaway
In Go, Clean, Hexagonal and Onion all come down to one rule: the Go import graph must point inward, from transport and DB packages to app and domain packages. `main` (or `cmd/`) is the only place that wires concrete types together. The compiler bans import cycles, so a wrong-way import tends to fail the build. The paradigms differ mostly in vocabulary, not in the Go layout you end up with. Vertical Slice and "package by domain" (Ben Johnson, Ardan Labs, rednafi) change the primary axis of the tree to business capability, with layers only inside each slice.

### Cited Findings
**Clean / Hexagonal / Onion: one family**
- ThreeDotsLabs say Clean, Onion, Hexagonal and Ports & Adapters are "closely related variants of the same idea" — [threedots: How to implement Clean Architecture in Go](https://threedots.tech/post/introducing-clean-architecture/)
- ThreeDots' Go layout for one service (Wild Workouts, `trainings`): `adapters/` (firestore.go, i.e. DB access and gRPC clients), `app/` (use cases), `ports/` (http.go, plus OpenAPI-generated files) and an optional `domain/`. Larger projects get subdirectories, e.g. `adapters/hour/mysql_repository.go` and `ports/http/hour_handler.go` — [threedots](https://threedots.tech/post/introducing-clean-architecture/)
  - Note: ThreeDots' "ports" means **driving / inbound entry points** (HTTP, gRPC, Pub/Sub handlers). That differs from the classic Cockburn/Graça meaning, where a port is an interface. This naming confusion is worth flagging.
- ThreeDots' dependency rule: "outer layers (implementation details) can refer to inner layers (abstractions), but not the other way around". Domain depends on nothing. App "has no idea whether it's being called by an HTTP request, a Pub/Sub handler, or a CLI command". Ports may not import Adapters directly. — [threedots](https://threedots.tech/post/introducing-clean-architecture/)
- Herberto Graça's "Explicit Architecture" (2017) combines Ports & Adapters with Onion and DDD layers:
  - Primary (driving) adapters such as controllers and CLI "translate whatever comes from a delivery mechanism into a method call in the Application Core".
  - Secondary (driven) adapters implement ports and are injected into the core.
  - The application layer holds use cases, command/query handlers, and ports for persistence and messaging.
  - The domain layer holds entities, value objects and domain services, and depends on nothing.
  - [Graça, Explicit Architecture 01](https://herbertograca.com/2017/11/16/explicit-architecture-01-ddd-hexagonal-onion-clean-cqrs-how-i-put-it-all-together/)

**Dependency inversion as import-graph shape**
- Dave Cheney (SOLID Go Design, 2016) reads DIP in Go as a question of import-graph shape. Push specifics "as high as possible up the import graph", toward `main` or the top-level handler. The graph "must be acyclic" and should be "wide, and relatively flat" rather than tall and narrow — [Cheney, SOLID Go Design](https://dave.cheney.net/2016/08/20/solid-go-design)
- Ardan Labs (Bill Kennedy, packaging philosophy, 2017): "Two packages can't cross-import each other". "Imports are a one way street". A cross-import means the packages should be merged or decoupled. — [Ardan Labs: Design Philosophy On Packaging](https://www.ardanlabs.com/blog/2017/02/design-philosophy-on-packaging.html)

**Package by domain (Ben Johnson / rednafi)**
- Ben Johnson's "Standard Package Layout" (2016, Medium, fetch blocked; summary from search results):
  - The root package holds domain types and interfaces and has no external dependencies.
  - Subpackages are grouped by dependency (e.g. `postgres/`, `http/`) and act as adapters between domain and implementation. Even `net/http` gets its own subpackage.
  - `main` wires everything.
  - Reference implementation: `benbjohnson/wtf`.
  - [Ben Johnson, Standard Package Layout](https://medium.com/@benbjohnson/standard-package-layout-7cdbc8391fc1) (content via search summary, not direct fetch)
- rednafi, "Let the domain guide your application structure" (Sep 2025):
  - Top-level domain packages (`order/`, `user/`) own business logic and never import technology packages (`http`, `postgres`).
  - Technology packages import the domain. `cmd/` wires everything.
  - The ban on import cycles "enforces" the direction.
  - Quote: "Let the domain guide the structure, not technology or the current language specific zeitgeist".
  - [rednafi](https://rednafi.com/go/app-structure/)

**Ardan Labs `service`**
- Described as "Domain Driven, Data Oriented Architecture" with 4 code layers: App, Business, Foundation, Vendoring. It says: "This project should not be considered a web framework". It separates "api protocols and app/business layer logic", and its tooling "generates code for each layer when adding a new domain". — [ardanlabs/service wiki](https://github.com/ardanlabs/service/wiki)
- A secondary summary says code is organized around business domains (users, products, homes), with `business/domain` separating bounded contexts — [DeepWiki summary via search](https://deepwiki.com/ardanlabs/service) (secondary)

**Vertical Slice**
- Jimmy Bogard (2018) organizes code around "distinct requests, encapsulating and grouping all concerns from front-end to back": "Minimize coupling between slices, and maximize coupling in a slice." — [Bogard, Vertical Slice Architecture](https://www.jimmybogard.com/vertical-slice-architecture/)
- Go VSA is mostly community templates (e.g. mehdihadeli go-ecommerce-microservices: VSA + feature folders + CQRS). There is no canonical Go layout. — [mehdihadeli/go-ecommerce-microservices](https://github.com/mehdihadeli/go-ecommerce-microservices)

**Official layout guidance**
- golang-standards/project-layout is NOT official. Official guidance is go.dev "Organizing a Go module": `cmd/`, `internal/`, module layout. — [go.dev/doc/modules/layout](https://go.dev/doc/modules/layout); [golang-standards/project-layout](https://github.com/golang-standards/project-layout)
- Alex Edwards (Jan 2025):
  - Code under `internal` "can only be imported by code inside the parent of the internal directory".
  - Packages can serve as "lightweight decoupled 'layers'".
  - Don't create directories just to organize files, because a directory is a package.
  - [Alex Edwards, 11 tips for structuring Go projects](https://www.alexedwards.net/blog/11-tips-for-structuring-your-go-projects)

### Inferences
- Typical Go mapping (synthesized):
  - **Clean/Hexagonal per service**: `internal/<ctx>/{domain,app,adapters,ports}` or `internal/{domain,app,transport,storage}`, plus `cmd/<svc>/main.go` for wiring.
  - **Ben Johnson style**: root `<module>` (domain), plus `postgres/`, `http/`, `mock/` and `cmd/`.
  - **Ardan style**: `api/` (transport, per domain), `app/`, `business/` (per-domain core + storage), `foundation/` (reusable, stdlib-like, no business imports).
  - **VSA**: `internal/<feature>/{create_order.go, get_order.go, …}`, each file holding handler + logic + query.
- **Onion** in Go is hard to tell apart from Clean. The distinguishing "domain services" ring usually collapses into `domain` or `app`. Go practitioners rarely use the term "Onion".
- Practical enforcement: the compiler (no cycles), `internal/`, and optionally linters such as depguard or go-arch-lint. I did not verify these linters in this round, so treat that as a gap.

### Gaps
- Could not fetch Ben Johnson's article directly (403) or Ardan's wiki "Project Structure" / "Design Guidelines" subpages (only the wiki index). From training knowledge (unverified this session), Ardan's current `service` uses:
  - `api/` (`domain/http/<x>api`)
  - `app/` (`sdk`, `domain/<x>app`)
  - `business/domain/<x>bus` with `stores/<x>db`
  - `foundation/`
  - Rules like "layers import down only" and "domain packages at the same level must not import each other".
  - Verify before quoting.

## Q2. Where do interfaces (ports) live in idiomatic Go — consumer side vs. domain package?

### Takeaway
The official Go guidance is consumer-side: define the interface in the package that *uses* it, return concrete types, and don't create interfaces "for mocking" or before they're needed. In Hexagonal terms, the driven port is declared in `app` (the use-case consumer), not in a separate `ports` package. Respected Go-DDD material (ThreeDots DDD-Lite, Ben Johnson) does put repository interfaces in the domain package. That is still "consumer side" when the domain/app is the only consumer. The actual anti-pattern is an interface next to its single implementation, or an `interfaces`/`ports` package full of everything.

### Cited Findings
- Go Code Review Comments:
  - "Go interfaces generally belong in the package that uses values of the interface type, not the package that implements those values. The implementing package should return concrete (usually pointer or struct) types".
  - "Do not define interfaces on the implementor side of an API 'for mocking'". "Do not define interfaces before they are used".
  - "Avoid meaningless package names like util, common, misc, api, types, and interfaces."
  - [go.dev/wiki/CodeReviewComments](https://go.dev/wiki/CodeReviewComments)
- Go Proverbs (Rob Pike): "The bigger the interface, the weaker the abstraction"; "A little copying is better than a little dependency"; "Clear is better than clever"; "Reflection is never clear"; "Design the architecture, name the components, document the details." — [go-proverbs.github.io](https://go-proverbs.github.io/)
- Cheney: "accept interfaces, return structs" (attributed to Jack Lindamood) is a "useful but nuanced" rule of thumb. "The prevailing idiom is an interface contains only a single method." — [Cheney, SOLID Go Design](https://dave.cheney.net/2016/08/20/solid-go-design)
- ThreeDots (Clean Architecture post):
  - Interfaces live next to the code that uses them. Thanks to implicit interfaces "we see no value in keeping a dedicated layer for them".
  - The app service declares the `trainingRepository`, `userService` and `trainerService` interfaces itself.
  - Keep interfaces "small enough to write dedicated mocks by hand".
  - [threedots](https://threedots.tech/post/introducing-clean-architecture/)
- ThreeDots DDD-Lite (2020) contrasts with this: the repository interface is in the domain package (`internal/trainer/domain/hour/repository.go`, methods `GetOrCreateHour` and `UpdateHour`) — [threedots DDD Lite intro](https://threedots.tech/post/ddd-lite-in-go-introduction/)
- Graça: ports belong in the application core and "are created to fit the Application Core needs and not simply mimic the tools APIs" — [Graça](https://herbertograca.com/2017/11/16/explicit-architecture-01-ddd-hexagonal-onion-clean-cqrs-how-i-put-it-all-together/)
- Ardan Labs packaging guideline: don't export interfaces just for mocking. Consumers can declare the interfaces they need. — [Ardan Labs packaging](https://www.ardanlabs.com/blog/2017/02/design-philosophy-on-packaging.html)
- Mat Ryer (Feb 2024): "Single method interfaces are so easy to implement"; "If a handler function wants a dependency, it can bloody well ask for it as an argument." — [Mat Ryer, How I write HTTP services in Go after 13 years](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/)

### Inferences
- Hexagonal's "port = interface inside the core" and Go's "interface at the consumer" agree for **driven ports** (DB, queues, external APIs), since the core is the consumer.
- They differ for **driving ports**. In Go these usually aren't interfaces at all: HTTP/gRPC handlers call a concrete `*app.Service`. An inbound "UseCase interface" exists mainly for mocking the app in handler tests, and Go Code Review Comments discourages that kind of interface.
- "Just enough": declare small interfaces, containing only the methods actually called, in `app` (or `domain` for a repository). Return concrete structs from adapters. Avoid `ports/` or `interfaces/` packages and `IUserRepository` naming.

### Gaps
- No direct quote fetched from Peter Bourgon ("Go best practices, six years in", 2016; [bourgon.org](https://bourgon.org/go-best-practices-2016)) on explicit dependencies / no globals. It is commonly cited but was not verified this session.

## Q3. What do prominent Go voices say?

### Takeaway
There are two camps that agree more than the arguments suggest. Minimalists (Go team style guidance, Pike proverbs, Cheney, Mat Ryer, Alex Edwards) want flat structure, small packages named for what they provide, explicit deps in `main`, and no premature interfaces. Structured pragmatists (ThreeDots, Ben Johnson, Ardan Labs) want domain-first packages and inward dependencies, but explicitly warn against applying it everywhere. Both reject Java-style generic layers and `util`/`common`/`models` buckets.

### Cited Findings
- **Rob Pike / Go proverbs**: see Q2 — [go-proverbs](https://go-proverbs.github.io/)
- **Dave Cheney**:
  - "Catch all packages like these become a dumping ground for miscellany".
  - Package name should describe its purpose.
  - Each package is one unit of change.
  - Wide, flat import graph.
  - [Cheney](https://dave.cheney.net/2016/08/20/solid-go-design)
- **Bill Kennedy / Ardan Labs**:
  - Packages must *provide*, not *contain*: "If you are struggling to name a package, that's a big smell".
  - "Packages must not become a dumping ground of disparate concerns".
  - Names `util`, `common` and `helpers` as anti-examples.
  - "Packages must not become a single point of dependency".
  - [Ardan Labs](https://www.ardanlabs.com/blog/2017/02/design-philosophy-on-packaging.html)
- **Ben Johnson**: domain in the root package, dependency-grouped subpackages as adapters, `main` wires — [Medium](https://medium.com/@benbjohnson/standard-package-layout-7cdbc8391fc1) (via search summary)
- **Mat Ryer**:
  - One `NewServer`, all routes in `routes.go`.
  - `main` calls `run(ctx, args, getenv, stdin, stdout, stderr) error`.
  - Handlers are maker funcs returning `http.Handler` via closures.
  - Request/response types are defined inside the handler, which "keeps your global space clear".
  - "I optimize for reading code, not writing it."
  - [Grafana blog 2024](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/)
- **Alex Edwards (Jan 2025)**: start flat (`go.mod` + `main.go`), let code guide structure, create packages only for demonstrable need, and "too many small packages" is a common mistake — [alexedwards.net](https://www.alexedwards.net/blog/11-tips-for-structuring-your-go-projects)
- **ThreeDotsLabs**:
  - Early Go community skepticism: "Don't do Java in Golang!" — [threedots DDD Lite](https://threedots.tech/post/ddd-lite-in-go-introduction/)
  - "Apply Clean Architecture where it makes sense". The tiny `users` service was left unlayered. Don't add a domain layer too early. — [threedots](https://threedots.tech/post/introducing-clean-architecture/)
  - Anti-patterns (Aug 2021): "Don't start the project by separating directories"; "Don't split your application into microservices before you know the boundaries"; "Don't design your application around the idea of four CRUD operations"; "Don't base your models on the database schema"; "Don't give a single model more than one responsibility". — [threedots anti-patterns](https://threedots.tech/post/common-anti-patterns-in-go-web-applications/)
- **r/golang**: thread "Why Clean Architecture and Over-Engineered Layering Don't Belong in GoLang" (Dec 2024). Search-snippet summary only; direct fetch of the mirror failed:
  - One commenter: "There's no application size or complexity that justifies having more than three layers."
  - A consultant reports Go hexagonal/clean projects with "8 to 10 layers" for "a microservice with 10 endpoints".
  - Defenders: hexagonal "doesn't have to be more than 3 layers"; tedious "but makes it really easy to find things".
  - [r/golang thread (mirror)](https://redlib.hbubli.cc/r/golang/comments/1h7jajk/why_clean_architecture_and_overengineered/m0mheis) — anecdotal
- DEV article (community opinion): Kubernetes is a huge Go project that doesn't use Clean Architecture, and CA's DI/mocking heaviness fits Java better than Go — [dev.to](https://dev.to/lucasdeataides/why-clean-architecture-struggles-in-golang-and-what-works-better-m4g) (low-authority)

### Inferences
- The ThreeDots and Ardan Labs material is used to *justify* layering in Go, but both scope it explicitly. ThreeDots skips layers for trivial services. Ardan uses layers per domain, not global horizontal layers.
- "Java-style" in Go criticism usually means:
  - `controllers/services/repositories/models` top-level folders
  - an interface for every struct
  - `I`-prefixed names
  - DI containers
  - getters/setters
  - more than 3–4 hops per request

### Gaps
- No fetched content from Peter Bourgon or relevant GopherCon talks, e.g. Kat Zień "How do you structure your Go apps?" (GopherCon UK 2018) and Bourgon "Ways to do things". They are known to exist but were not verified here.
- No go.dev blog post endorses any of these paradigms. The Go team stays silent on application architecture beyond module layout and style guidance.

## Q4. Best practice for Go microservices as of 2025–2026 and the trend

### Takeaway
There is no official standard. In practitioner writing, the recommendation has settled on four points:
1. **Package by domain / feature (vertical) at the top level.**
2. **Light hexagonal inside**: transport → app/service → storage, with consumer-side interfaces and at most about 3 layers.
3. **Domain types rich only where the domain is complex.**
4. **Wiring in `main`/`run`.**

Microservice-per-bounded-context, or a modular monolith split by bounded context, is the macro structure. Vertical slices and hexagonal layers are micro choices inside a module.

### Cited Findings
- rednafi (Sep 2025): domain-first top-level packages, technology packages import the domain, `cmd` wires — [rednafi](https://rednafi.com/go/app-structure/)
- Alex Edwards (Jan 2025): start flat, grow structure from need — [alexedwards](https://www.alexedwards.net/blog/11-tips-for-structuring-your-go-projects)
- ThreeDots: loosely coupled modules first. Whether you deploy as a modular monolith or as microservices is an implementation detail. — [threedots anti-patterns](https://threedots.tech/post/common-anti-patterns-in-go-web-applications/)
- Milan Jovanović (Feb 2026, .NET-centric but paradigm-generic): a modular monolith is the macro decision (modules) and vertical slices are the micro decision (inside a module). The module's public API provides the protection that layers would otherwise give. — [milanjovanovic.tech](https://www.milanjovanovic.tech/blog/where-vertical-slices-fit-inside-the-modular-monolith-architecture)
- Graça: "package by component" (bounded contexts) cutting across layers. Components should not reference each other's code, *not even interfaces*. Use events, a shared kernel or eventual consistency. Keep the shared kernel minimal. — [Graça](https://herbertograca.com/2017/11/16/explicit-architecture-01-ddd-hexagonal-onion-clean-cqrs-how-i-put-it-all-together/)
- Bogard: start each slice as a Transaction Script and refactor toward richer domain patterns when smells appear. This requires a team skilled at refactoring. — [Bogard](https://www.jimmybogard.com/vertical-slice-architecture/)
- ThreeDots Wild Workouts combines per-service bounded contexts (`internal/trainer`, `internal/trainings`, `internal/users`) with Clean layers inside, applied selectively — [threedots](https://threedots.tech/post/introducing-clean-architecture/); [DDD Lite](https://threedots.tech/post/ddd-lite-in-go-introduction/)

### Inferences
- **Trend (qualitative)**:
  - Away from global horizontal layers (`/handlers`, `/services`, `/repositories`, `/models`).
  - Toward feature/domain packages with thin internal layering.
  - Rising use of code generation at the edges (sqlc, oapi-codegen, protobuf/connect), which makes "adapters" largely generated.
  - ThreeDots explicitly endorses generating the repetitive parts (OpenAPI, SQL, Protobuf) over reflection/tag magic — [threedots anti-patterns](https://threedots.tech/post/common-anti-patterns-in-go-web-applications/)
- **Combination patterns** for a Go microservice:
  - (a) One service = one bounded context. Inside it: `internal/<feature>/` (VSA) with `app` + `adapters` only when a feature has real logic.
  - (b) Modular monolith: `internal/<context>/{domain,app,adapters,ports}`, with communication between contexts via app-level public API or events, never by importing another context's adapters.
  - (c) Ardan-like per-domain triples: `api/<x>api`, `app/<x>app`, `business/<x>bus` + `<x>db`.

### Gaps
- No quantitative survey of Go architecture adoption was found. The Go Developer Survey does not ask about this, as far as I could see in this round. Trend claims are qualitative.
- Little Go-specific VSA writing from respected voices. Go VSA examples are mostly community templates, some importing .NET habits (MediatR clones, DI containers), which the Go community itself would criticize.

## Q5. Where people overdo it, and the "just enough" version

### Takeaway
Typical overengineering:
- too many layers (8–10 for 10 endpoints)
- an interface per struct, defined at the implementor side for mocking
- a separate `ports`/`interfaces` package
- generic top-level `models`/`util`/`common`
- triple DTO↔entity↔DB mapping when the shapes are identical and there is no logic
- a repository per table with CRUD methods instead of per aggregate/use-case
- an anemic domain with getters/setters dressed up as DDD
- DI containers
- microservices split before the boundaries are known

"Just enough": up to 3 layers, consumer-side small interfaces, domain packages, and separate models only where they actually differ. Add a domain layer only when the logic exists.

### Cited Findings
- Layer explosion, per r/golang: ">3 layers" is never justified; "8 to 10 layers" for 10 endpoints — [r/golang](https://redlib.hbubli.cc/r/golang/comments/1h7jajk/why_clean_architecture_and_overengineered/m0mheis) (anecdotal)
- Bogard on layered/clean: mock-heavy, with rigid rules such as "a controller must call a service that must use a repository" that create abstractions that shouldn't exist — [Bogard](https://www.jimmybogard.com/vertical-slice-architecture/)
- Interface pollution: no implementor-side interfaces "for mocking", no interfaces before use — [CodeReviewComments](https://go.dev/wiki/CodeReviewComments). "The bigger the interface, the weaker the abstraction" — [proverbs](https://go-proverbs.github.io/). The GolangBridge forum has a thread titled "Hexagonal architecture and interface pollution" (content not fetched) — [forum.golangbridge.org](https://forum.golangbridge.org/t/hexagonal-architecture-and-interface-pollution/29329)
- Package granularity: "too many small packages" is a common mistake, and directories should not be created just to organize files — [Alex Edwards](https://www.alexedwards.net/blog/11-tips-for-structuring-your-go-projects)
- Generic buckets:
  - `util/common/misc/api/types/interfaces` banned by name — [CodeReviewComments](https://go.dev/wiki/CodeReviewComments)
  - `models/` across domains "tie them together" and hide which domain owns a type — [rednafi](https://rednafi.com/go/app-structure/)
- Mapping debate:
  - ThreeDots *defends* separate HTTP, DB and app models: "Writing the boilerplate takes less time and effort than debugging mapping edge cases"; "You're not doing this separation because you expect to change the database". Duplication is cheap to undo: merge structs back if they stay identical. — [threedots anti-patterns](https://threedots.tech/post/common-anti-patterns-in-go-web-applications/)
  - ThreeDots admits the refactor "did grow in lines of code", calling it "an investment in loose coupling" — [threedots](https://threedots.tech/post/introducing-clean-architecture/)
- CRUD/schema-first and anemic models:
  - "Don't base your models on the database schema"; "Don't design your application around the idea of four CRUD operations"; storage methods should follow product behavior with transactions hidden inside — [threedots anti-patterns](https://threedots.tech/post/common-anti-patterns-in-go-web-applications/). This argues against repository-per-table.
  - DDD-Lite: private fields, validating constructors (`NewAvailableHour`), behavior methods (`Hour.ScheduleTraining()`), "No dumb getters and setters!", domain "database agnostic" — [threedots DDD Lite](https://threedots.tech/post/ddd-lite-in-go-introduction/)
- Premature microservices: "Don't split your application into microservices before you know the boundaries" — [threedots anti-patterns](https://threedots.tech/post/common-anti-patterns-in-go-web-applications/)
- DI: "the simplest way to inject dependencies" is plain `main`, with `wire` optional later — [threedots](https://threedots.tech/post/introducing-clean-architecture/). Mat Ryer prefers explicit argument lists for type safety — [Ryer](https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/)
- Overusing reflection and tag magic to avoid verbosity is an anti-pattern. Generate instead. — [threedots anti-patterns](https://threedots.tech/post/common-anti-patterns-in-go-web-applications/); "Reflection is never clear" — [proverbs](https://go-proverbs.github.io/)

### Inferences
- **Per-paradigm pros and cons**:
  - **Clean**:
    - Pro: testable core, explicit boundaries, transport-agnostic use cases (handy when one service exposes HTTP, gRPC and consumers).
    - Con: ceremony; the 4-ring diagram tempts people into 4+ packages and a mapping at every hop.
  - **Hexagonal**:
    - Pro: the clearest vocabulary (driving/driven) and maps naturally to Go consumer-side interfaces.
    - Con: name clash ("ports" means handlers at ThreeDots but interfaces in classic usage), and the temptation to create a `ports` package.
  - **Onion**: essentially Clean. It adds little in Go beyond "domain at the center".
  - **Tactical DDD**:
    - Pro: invariants enforced by unexported fields + constructors, which fits Go well.
    - Con: aggregates, repositories and domain events are overkill for CRUD services. Anemic "DDD" adds cost without benefit.
  - **VSA**:
    - Pro: features change in one place, few abstractions, and it matches Go's "package = unit of change".
    - Con: duplication across slices, and a risk of transaction-script sprawl without refactoring discipline. Go templates often import .NET MediatR/DI baggage.
- **"Just enough" Go microservice (synthesis)**:
  - `cmd/<svc>/main.go` holds `run()` and the wiring.
  - Code lives in `internal/<domain-or-feature>/`:
    - `service.go`: the use cases. It declares the small interfaces it needs and returns structs.
    - `postgres.go` or `store.go`: implements those interfaces, often over sqlc-generated code.
    - `http.go` / `grpc.go`: handlers with request/response types local to the handler.
    - Domain types with validating constructors only where invariants exist.
  - Promote to `internal/<ctx>/{domain,app,adapters,ports}` only when a context grows real business rules or multiple entry points.
  - No `util`/`common`/`models`. Shared infra goes in purpose-named packages (e.g. `internal/platform/postgres`, `internal/platform/otel`), similar in spirit to Ardan's `foundation`.

### Gaps
- No primary-source numbers on how much code mapping adds. Only qualitative claims.
- Repository-per-table vs. per-aggregate: no Go-specific primary source fetched beyond the ThreeDots "behavior-driven storage methods" advice. ThreeDots also has a dedicated "Repository pattern in Go" post (not fetched).
