# Testing: What to Test and What CI Runs

Which test to write, and which commands CI runs for each area. Do not run test suites locally ([development-workflow](development-workflow.md)).

## Which Test to Write

- **A pure function gets a unit test**, fast, with injected clocks and fixtures.
- **A fixed bug comes with a fast unit test** that fails before the fix, not an integration test ([axiom 14](axioms.md#trust)).
- **A migration gets an upgrade test** on a populated PostgreSQL database ([database](database.md#migrations)).
- **A change in a sensitive area** gets a test for the refusal path too ([security](security.md#code-that-needs-extra-care)).

## What CI Runs, by Area Touched

CI runs these on the pull request ([development-workflow](development-workflow.md)). Run `python3 tools/leak_gate.py check` before pushing. The pre-push hook also runs some of these command lines on the changed files (`tools/prepush_checks.py`): a command changed in `ci.yml` is changed there too.

| Area touched | Command |
|---|---|
| `server/`, `shared/` | `cd server && go vet ./... && go test -short -count=1 ./...` |
| Go architecture gate (`server/`, `connector/`, `shared/`) | `cd server && go test -count=1 ./internal` (no PostgreSQL needed) |
| SQL, migrations, `adapters/postgres/` | `cd server && go test -count=1 ./...` (needs PostgreSQL 17) |
| `connector/` | `cd connector && go vet ./... && go test -count=1 ./...` |
| `connector/` OS-specific code | `cd connector && GOOS=darwin GOARCH=arm64 go vet ./... && GOOS=windows GOARCH=amd64 go vet ./...` |
| `web/`, `tests/front/` | `python3 tools/front_tests.py` (Node 22.18 or later, no install; one Node process per folder — `tests/front/network/` sharded up to 4 balanced processes when large — and one per file listed in `ISOLATED` of that script, each with its reason, run side by side as many at a time as there are CPUs and printed in deterministic order; `--reverse` runs each folder's files in reverse order. In `tests/front/network/`, `tests/front/setup-worlds.mjs` gives each file its own modules and the globals it set while loading; a `beforeEach` at the top level of a file would run for every file, so wrap `test` instead) |
| a Go response type of `/api/v3` | `cd server && go run ./cmd/odea-webcontract`, then commit `tests/front/types/api.generated.d.ts` (see [api-contract](api-contract.md#generated-screen-types)) |
| a route or a response field of `/api/v3` | `cd server && go run ./cmd/odea-webcontract -openapi api/openapi.v3.yaml -write-openapi`, add a hand-written `summary` for any newly inserted route, and commit `server/api/openapi.v3.yaml` (see [api-contract](api-contract.md)) |
| the public contract: `server/api/openapi.v3.yaml`, `connector/grammar/`, the `ODEA_*` settings of `odea-server`, or the check itself | `python3 tools/contract_break.py` and `python3 -m unittest tools/contract_break_test.py` (needs PyYAML; see [public contract](../docs/reference/public-contract.md)) |
| `AGENTS.md`, `AGENT_GUIDES/`, `docs/`, `.github/` | `python3 -m unittest tools/docs_paths_test.py` (every path a guide names exists; every link reaches its target) |
| comments in any code file (`.go`, `.js`, `.mjs`, `.ts`, `.css`, `.py`), `tools/comment_*` | `python3 -m unittest tools/comment_guard_test.py tools/comment_proof_test.py` and `python3 tools/comment_guard.py check`; a cleanup also shows `python3 tools/comment_proof.py check --base origin/main` (Go and Node needed, not run in CI) |
| anything, before a push | `python3 tools/leak_gate.py check` |

The server test shards run without `-race` on a pull request to `main`, and with `-race` in the merge queue, on a push and on a pull request to a release branch: a data race is caught in the queue.

A change under `connector/` or to `.github/workflows/ci.yml` also runs the tests of the ported packages (`internal/machine`, `internal/reaper`, `internal/tools/turnspine`) on a macOS runner.

The end-to-end scenario (`tests/contract/run-e2e-recette.sh`) does not run on pull requests: the nightly workflow runs it, and the release workflow requires it before publishing a candidate tag.

## Local Execution & Guardrails

- **Go parallelism cap**: on shared multi-agent machines, always `export GOMAXPROCS=2` before any Go command. It caps the Go compiler's own worker threads, which `go test -p 2` alone does not. Keep one shared `GOCACHE` across worktrees so that builds are reused, and offload heavy PostgreSQL 17 or full suites to CI.
- **Targeted local loops**: iterate on the packages you changed, never on every package of the whole repository. For example, `cd server && GOMAXPROCS=2 go vet ./internal/app/... && GOMAXPROCS=2 go test -count=1 ./internal/app/...`. Run `go vet` only on modified packages locally.
- **Repo-wide checks stay in CI**: `deadcode -test ./...` and a repo-wide `go vet ./...` are reserved for CI, or for a single pre-pull-request check. Do not run them inside a local edit-test loop.
- **No `-race` while iterating**: run `go test -race` only for the final targeted verification of the packages you changed, or leave it to CI.
- **Native `node --test` TypeScript guardrail**: keep native `node --test` with Node 22 type stripping (`erasableSyntaxOnly: true` in `tests/front/tsconfig*.json`). Do not introduce Vitest or Jest.

## Testing Rules

- **No mocks of SQL**: test `adapters/postgres` against PostgreSQL 17 through `testpg`, which clones a template database for isolated test data.
- **Deterministic time**: never `time.Sleep` in a test to wait for goroutines or expirations. Inject `ports.Clock` and synchronize through channels or polling helpers with a bounded timeout.
- **In-memory fakes for fast `app/` tests** are allowed for the bus, the ephemeral store and the object store. Integration tests use the real adapters.
- **One subject per test file**: a new test joins the file of its subject; a file that starts covering a second subject is split.
