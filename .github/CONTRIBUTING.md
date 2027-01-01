# Contributing to Odea

Thank you for your interest in contributing to **Odea**.

## Your First Contribution

1. **Pick an issue.** [`good first issue`](https://github.com/human-in-command/odea/labels/good%20first%20issue) is well defined, with a clear way to check it. [`help wanted`](https://github.com/human-in-command/odea/labels/help%20wanted) is bigger or less settled: tell us your approach in the issue before you open a pull request. Some of these need no code, such as trying the connector on a real Mac.
2. **Say you want it** in a comment. We assign it to you for 3 days.
3. **Open a pull request**, as a draft if you like. A title that passes the check looks like this: `fix: keep the hint inside the screen on phones (#2902)`.
4. **Wait for the checks to start.** On a first contribution, GitHub holds them until a maintainer approves the run. Nothing is wrong on your side.

We aim to answer within 24 hours.

**Our own agents wait.** Odea is built with agents that work fast. When we open an issue to contributors, they leave it alone for 14 days. The one exception is a defect that becomes serious: we then take it back and say so on the issue.

**AI is welcome.** Written by hand, with an agent or by an agent, a pull request is judged on its quality, tests and usefulness: see the [AI policy](https://github.com/human-in-command/.github/blob/main/AI_POLICY.md).

Not sure where to start? Tell us what you know in [Discussions](https://github.com/human-in-command/odea/discussions).

For repository layout, architecture boundaries, and coding rules (shared by human and AI contributors alike), read **[../docs/reference/architecture.md](../docs/reference/architecture.md)** and [../docs/adr/0002-frozen-public-contract-between-major-versions.md](../docs/adr/0002-frozen-public-contract-between-major-versions.md). AI coding agents instead read [../AGENTS.md](../AGENTS.md), their entry point holding the rules that always apply and the topic guides routing each task.

## Development Setup

### Prerequisites
- **Go 1.27+** (for `server/`, `connector/`, and `shared/`)
- **Node.js 22.18 or later** (for frontend pure-logic & WCAG tests, which import `.ts` files — no `npm install` or bundler needed)
- **Docker & Docker Compose** (for running PostgreSQL 17, MinIO, and the full local stack)

### Run Odea locally with Docker Compose

```bash
git clone https://github.com/human-in-command/odea.git
cd odea
docker compose up -d
```

Open `http://127.0.0.1:7820` to complete the First-Run Setup wizard and enroll a local workstation.

---

## Running the Test Suites

CI runs every suite on your pull request and is the gate; you do not need to run them locally. If you want faster feedback, these are the commands CI runs:

```bash
# 1. Fast Go server unit tests (no Docker / PostgreSQL required)
cd server && go vet ./... && go test -short -count=1 ./...

# 2. Full Go server test suite (requires PostgreSQL 17)
cd server && go test -count=1 ./...

# 3. Go host connector vet (all OS targets) & tests
cd connector
go vet ./...
GOOS=darwin GOARCH=arm64 go vet ./...
GOOS=windows GOARCH=amd64 go vet ./...
go test -count=1 ./...

# 4. Frontend pure-logic, i18n & WCAG contrast tests
python3 tools/front_tests.py

# 5. Repository leak & hygiene gate
python3 tools/leak_gate.py check
```

---

## Adding a Coding Agent Adapter

Any agent can already interact with Odea out of the box via the `odea` CLI or `/api/v3/*` HTTP API in polling mode.

To give a coding agent first-class integration (automatic session discovery, push wake-ups, remote spawning, live activity/permission forwarding, context/quota telemetry), implement a Go adapter under `connector/internal/tools/<tool>/`:

1. **Implement the mandatory `contract.Tool` interface** (`connector/internal/contract/tools.go`):
   - `Name()`, `ShortName()`, `Label()`
   - `DetectInstallation()`
   - `LocalSession(ref)`
   - `Version(s)`
2. **Opt in to optional capability interfaces** in `connector/internal/contract/tools.go` as the tool supports them:
   - `contract.Delivers` — push wake-up / message delivery (`odea/session.wake.push`)
   - `contract.ReadsActivity` / `contract.ReadsTurnState` — ground-truth execution & permission-wait reporting
   - `contract.ReadsContext` / `contract.ReadsModel` — live context window & active model
   - `contract.ReportsExhaustedPlan` — real-time 429 / quota exhaustion reporting
3. **Register the adapter** in `connector/internal/tools/tools.go` and add unit tests with injected clocks/fixtures.
4. **Add its line to the compatibility list**, `shared/toolcompat/compatibility.json`: the version range you tested, and what is not available below a given version. The adapter's `TestedRange()` returns `toolcompat.Tested(<name>)`, and no version number is written anywhere else. Then run `python3 tools/gen_ref_docs.py write`.
5. **Give its models a level**, so that Odea can pick the tool by itself: [../docs/reference/models.md](../docs/reference/models.md).

> **A word of honesty on connector quality**: scaffolding a new `contract.Tool` adapter is quick, but making it rock-solid takes real daily iterations on tricky edge cases (session resume, nested sub-shells, hooks, process trees, quota parsing). The ideal contributor is someone who uses that tool (or **macOS**, where the connector has been [tried on test machines only](../docs/reference/compatibility.md#macos), not yet in daily use) in their daily workflow. If there is strong demand for a specific Linux/Windows coding tool (Kilo Code, Roo, Cline, Aider, OpenCode, Windsurf, Copilot CLI, etc.), open an issue — we are glad to collaborate and test it together.

---

## Pull Request Process

1. Fork the repository and create a short, focused branch from `main`. `main` is protected: nothing is pushed to it directly.
2. Follow the coding rules and the [public contract rule](../docs/adr/0002-frozen-public-contract-between-major-versions.md) in **[../docs/reference/architecture.md](../docs/reference/architecture.md)** and **[../docs/adr/0002-frozen-public-contract-between-major-versions.md](../docs/adr/0002-frozen-public-contract-between-major-versions.md)**.
3. Add or update unit tests covering your changes (and a PostgreSQL migration test for any schema change under `server/db/migrations/`).
4. Run `python3 tools/leak_gate.py check`, push your branch and open a pull request titled `<type>[!]: <summary> (#<issue>)` (`type` in `feat`, `fix`, `perf`, `refactor`, `docs`, `ci`, `chore`, `test`; issue required for `feat`, `fix`, `perf`), filling the template (including `## Breaking` when using `!`) and linking the issue with `Fixes #N`.
5. Keep commits clear and concise, describing *why*. Release notes are generated automatically from merged PR titles when a version is tagged.
6. CI must be green. If a check fails, read its log (`gh pr checks`, `gh run view --log-failed`, or the Checks tab), fix and push again. If a check says that a count is now below its limit (fewer long functions or old patterns, for example), your change improved the code: lower that limit to the new number in the file the message names, in the same pull request.
7. A maintainer reviews and squash-merges on GitHub once everything is green, then the branch is deleted. Versions are tagged by a maintainer from a green `main`.
8. By submitting a contribution, you agree that your work will be licensed under the project's **AGPL-3.0** license.

**Want to take an issue?** Check first that nobody is assigned to it: we assign ourselves to the issues we work on. Then comment on it, and we will assign it to you for 3 days. Tell us if you need more time; otherwise we free it for someone else.

You can also open a pull request directly on an issue nobody is assigned to. In that case, you take the risk that someone else is working on it at the same time, and the person assigned goes first.

**Draft or ready?** Open your pull request as a draft while you are still working on it: we may comment, but we will not merge it. When it is finished, click "Ready for review". Only you decide that, never a maintainer. We then review it, and merge it or tell you what is missing.
