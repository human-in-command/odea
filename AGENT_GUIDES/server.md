# Server: Layers, HTTP, Errors and Concurrency

Conventions for the Go server (`server/`), applying the [axioms](axioms.md). SQL and migrations are in [database.md](database.md), the response contract in [api-contract.md](api-contract.md), logs and metrics in [observability.md](observability.md), tests in [testing.md](testing.md). The layers and their roles are described in [architecture](../docs/reference/architecture.md).

## Layers: Pragmatic Hexagonal and Lightweight CQRS

### Dependency rules
- **`domain/`**: standard library only. No `context.Context`, no `pgx`, no `net/http`, no `time.Now()` (receive `time.Time` as an argument). Every state transition and pre-flight guardrail lives here as a pure function.
- **`ports/`**: interfaces only, plus small value types shared across adapters. No implementation imports.
- **`app/`**: depends only on `domain/` and `ports/`. Never imports `adapters/*` or `pgx`. Organize cohesive structs by capability and repositories by aggregate. Keep files at or below 600 lines, functions at or below 120 lines, and interfaces at or below 6 methods. New `httpapi/` handlers contain no SQL, and new `app/` code contains no `.(ports.` type assertion. Existing code above those limits is capped and must only go down.
- **`adapters/`**: implement `ports/` and translate external protocols (HTTP, SQL, Valkey, S3) into `domain/` types. `httpx/` never imports `app/`.
- **`cmd/odea-server/`**: the only place that wires concrete adapters to `app/` services.

### Types
- **No `any` and no `map[string]any`**, except a named and justified exception such as JSON that is free by nature (`json.RawMessage`). A closed list of values is a named type of `domain/`.

## HTTP Layer (`net/http`, Standard Library)

No web framework (no Gin, Echo, Fiber or Chi). The standard library's enhanced routing (`METHOD /path/{param}`) is used with explicit method and path registration, so that `http.ServeMux` answers 404 and 405 itself.

- **Thin handlers**: a handler parses and validates path params and the JSON body, extracts the authenticated principal from `r.Context()`, calls one `app` command or query, and encodes the response. Zero SQL and zero business rules in handlers.
- **Middleware order is fixed**: `Recover` -> `RequestID` -> `AccessLog` -> `Metrics` -> `Auth` -> `RateLimit` -> handler. Plain `func(http.Handler) http.Handler` only.
- **Strict JSON decoding**: `http.MaxBytesReader` on every request body, `json.NewDecoder`, and a check for trailing tokens. Errors use the envelope of the OpenAPI contract, including `409 Conflict` pre-flight payloads with `code`, `why` and `what_to_do`.
- **Timeouts**: always set `ReadHeaderTimeout` and `IdleTimeout`, and a write deadline per route. Long-lived SSE and long-poll endpoints are exempted with `http.ResponseController`.

## Error Handling: Each Error Is Handled Once

Every error is handled **exactly once**: either logged or recorded at the boundary, or wrapped and returned to the caller. **Never both.**

1. **Domain sentinel errors** are defined in `domain/errors.go`.
2. **Wrapping with context**: intermediate layers (`app/`, `adapters/postgres`) wrap with `%w` and a short description of the operation, so that `errors.Is` and `errors.As` work at the boundary. Never `slog.Error` and return the same error.
3. **Boundary translation**: `adapters/httpapi` maps domain errors to HTTP status codes and logs once. A `4xx` is logged at `Info` or `Warn`, never `Error`, with no stack trace. A `5xx` is logged at `Error` with the request ID, route, actor and wrapped cause, and the client gets a generic message that leaks no internals.
4. **No silent drops**: `_ = ...` is forbidden, except on a best-effort `Close()` of a read-only body, with a short comment saying why.

## Context, Concurrency and Zero Orphan Goroutines

- **`context.Context` first**: every I/O method takes `ctx` as its first parameter. Never store a `context.Context` in a struct.
- **Structured concurrency**: every goroutine has a clear owner and a bounded lifetime, tied to a cancellable `ctx` or to an `errgroup.Group` or `sync.WaitGroup`. A fire-and-forget `go func()` with no shutdown join path is forbidden.
- **Graceful shutdown**: `cmd/odea-server` listens for `SIGINT` and `SIGTERM`, cancels the root context, drains the HTTP servers with a bounded timeout, stops the background workers and subscribers, and closes the pools in reverse dependency order.
- **Race and leak gates**: the merge queue runs the tests with `go test -race` (a pull request run to `main` does not). A package that spawns goroutines has a `goleak.VerifyTestMain(m)` in its tests, so that a leaked goroutine fails CI.

## Definition of Done for Any Server Change

While iterating, run `go vet` and `go test` only on the changed packages, with `GOMAXPROCS=2` exported and without `-race` ([testing](testing.md#local-execution--guardrails)). Before opening a review or merging a batch (on shared multi-agent machines, offload heavy PostgreSQL 17 or full suites to CI):
1. `go vet ./...` passes with zero warnings (repo-wide: CI, or a single pre-pull-request check).
2. `go test -race` passes on the changed packages, goleak checks included; the full `go test -race ./...` runs in CI.
3. `golangci-lint` passes on the diff.
4. The Go architecture gate passes: `cd server && go test -count=1 ./internal` (`server/internal/architecture_test.go`).
5. `python3 tools/leak_gate.py check` passes.
6. Any new HTTP route or payload change is reflected in `server/api/openapi.v3.yaml` and covered by the conformance harness.
