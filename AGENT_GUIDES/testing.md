# Testing: What to Test and What CI Runs

Which test to write, and which commands CI runs for each area. Do not run test suites locally ([development-workflow](development-workflow.md)).

## Which Test to Write

- **A pure function gets a unit test in milliseconds.** Inject clocks and fixtures instead of sleeping.
- **A fixed bug comes with a fast unit test** that fails before the fix, not an integration test ([axiom 14](axioms.md#trust)).
- **A migration gets an upgrade test** on a populated PostgreSQL database ([database](database.md#migrations)).
- **A change in a sensitive area** gets a test for the refusal path too ([security](security.md#code-that-needs-extra-care)).

## What CI Runs, by Area Touched

Do not run test suites locally; CI runs them on the pull request ([development-workflow](development-workflow.md)). Run `python3 tools/leak_gate.py check` before pushing. The pre-push hook also runs some of these command lines on the changed files (`tools/prepush_checks.py`): a command changed in `ci.yml` is changed there too.

| Area touched | Command |
|---|---|
| `server/`, `shared/` | `cd server && go vet ./... && go test -short -count=1 ./...` |
| Go architecture gate (`server/`, `connector/`, `shared/`) | `cd server && go test -count=1 ./internal` (`server/internal/architecture_test.go`, no PostgreSQL needed) |
| SQL, migrations, `adapters/postgres/` | `cd server && go test -count=1 ./...` (needs PostgreSQL 17) |
| `connector/` | `cd connector && go vet ./... && go test -count=1 ./...` |
| `connector/` OS-specific code | `cd connector && GOOS=darwin GOARCH=arm64 go vet ./... && GOOS=windows GOARCH=amd64 go vet ./...` |
| `web/`, `tests/front/` | `node --test 'tests/front/**/*.test.*'` (Node 22, no install) |
| a Go response type of `/api/v3` | `cd server && go run ./cmd/odea-webcontract`, then commit `tests/front/types/api.generated.d.ts` (CI checks it; see [web-engineering](api-contract.md#generated-screen-types)) |
| a route or a response field of `/api/v3` | `cd server && go run ./cmd/odea-webcontract -openapi api/openapi.v3.yaml -write-openapi`, add a hand-written `summary` for any newly inserted route, and commit `server/api/openapi.v3.yaml` (CI checks `go run ./cmd/odea-webcontract -openapi api/openapi.v3.yaml`; see [api-contract](api-contract.md)) |
| the public contract: `server/api/openapi.v3.yaml`, `connector/grammar/`, the `ODEA_*` settings of `odea-server`, or the check itself | `python3 tools/contract_break.py` and `python3 -m unittest tools/contract_break_test.py` (needs PyYAML; see [ADR 0002](../docs/adr/0002-frozen-public-contract-between-major-versions.md)) |
| comments in any code file (`.go`, `.js`, `.mjs`, `.ts`, `.css`, `.py`), `tools/comment_*` | `python3 -m unittest tools/comment_guard_test.py tools/comment_proof_test.py` and `python3 tools/comment_guard.py check`; a cleanup also shows `python3 tools/comment_proof.py check --base origin/main` (Go and Node needed, not run in CI) |
| anything, before a push | `python3 tools/leak_gate.py check` |

The end-to-end scenario (`tests/contract/run-e2e-recette.sh`: database, file store, server, connector and a fake coding tool) does not run on pull requests: `nightly.yml` runs it, and `release.yml` requires it before publishing a candidate tag.

## Server Test Pyramid

| Layer | Tools | Speed | Scope |
|---|---|---|---|
| **1. Domain unit tests** | `testing`, injected `Clock` | < 100 ms | Pure state machines, pre-flight rules, validation, pagination, crypto envelopes |
| **2. Adapter & SQL tests** | `server/internal/testpg` (PostgreSQL 17 template database cloning) | 2–10 s | Real migrations, repository queries, FK/CHECK/unique constraints, `LISTEN/NOTIFY`, `UNLOGGED` TTL, S3 round-trips |
| **3. HTTP integration tests** | `httptest.NewServer` + `server/internal/testpg`, shared harnesses in `server/internal/testserver` | 2–10 s | Full middleware chain, auth, `409` pre-flight contracts, SSE delivery, `-race` + `goleak` |
| **4. Black-box conformance harness** | Contract test suite (shared against reference server & Go server) | 10–30 s | Wire-level parity against OpenAPI spec: status codes, JSON shapes, error codes, edge cases |

The HTTP tests are in `adapters/httpapi/<domain>/` (UI: `ui/uiapitest/`); their shared helpers are in `server/internal/testhttp`, and in `server/internal/testserver` for those that start the router. Keep one subject per file: a new test joins the file of its subject, and a file that starts covering a second subject is split.

### Testing rules
- **No mocks of SQL**: Test `adapters/postgres` against PostgreSQL 17 through `server/internal/testpg`, which clones a template database for isolated test data.
- **Deterministic time**: Never call `time.Sleep` in tests to synchronize goroutines or wait for expirations; inject `ports.Clock` and synchronize via channels or polling helpers with bounded timeouts.
- **In-memory fakes for fast `app/` tests**: `app/` unit tests may use lightweight in-memory fakes for `EventBus`, `EphemeralStore`, and `ObjectStore`, while integration tests verify the real adapters.
