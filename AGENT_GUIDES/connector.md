# Connector: The Program Installed on Machines

Conventions for `connector/`: one Go binary, `odea`, that is both the command agents use and the service that runs on each machine. Adding or changing a coding tool is in [tool-adapters.md](tool-adapters.md). Description: [architecture §1.3](../docs/reference/architecture.md).

## Where Things Are

| Path | What it holds |
|---|---|
| `cmd/odea/` | Entry point of the command and of the service |
| `grammar/` | Every command, its arguments and their limits, one JSON file per family (`read`, `write`, `requests`, `threads`, `documents`, `my-session`, `others`, `machines`, `help`) and `shared.json` for what every command uses; `odea help` is written from it |
| `internal/operations/` | What each command does |
| `internal/connector/` | The service: declaring sessions, running actions, activity, usage |
| `internal/contract/` | The interfaces a tool implements, and the states they exchange |
| `internal/tools/<tool>/` | One package per coding tool |
| `internal/update/` | Signed update, canary test and rollback |
| `shared/` (repository root) | Codes, limits and capabilities shared with the server |

## Rules

- **No CGO, few dependencies**: the binary is cross-compiled for Linux, macOS and Windows, on `amd64` and `arm64`.
- **Targeted local loop**: export `GOMAXPROCS=2`, then vet and test only the packages you changed, for example `cd connector && GOMAXPROCS=2 go vet ./internal/operations/... && GOMAXPROCS=2 go test -count=1 ./internal/operations/...`. The cross-OS `go vet` and the full run over every package stays in CI ([testing](testing.md#local-execution--guardrails)).
- **Code for one system goes in its own file** with a build tag (`_unix.go`, `_windows.go`), and all three systems are vetted by CI.
- **Clock and files are injected**, so that a helper is tested without waiting or touching the machine.
- **Declare only what is confirmed**: a session is active when the tool really runs, never because it was asked to ([axiom 7](axioms.md#the-architecture)).
- **A command is declared in its family file under `grammar/`** before it is coded; a new file goes in the order list of `grammar/grammar.go`, and a command declared twice fails the load. The welcome sheet has its own short list of main commands, `WelcomeMainCommands` in `server/internal/domain/welcome_sheet.go`: update it too when one of them changes.
- **Self-update never breaks**: manifest address and fields, signature format and trial command stay compatible, because a machine switched off for months has no other way back ([public contract](../docs/reference/public-contract.md#outside-the-contract)).
- **A code shared with the server lives in `shared/`**, never copied on both sides.
- **Per-machine Claude stored-login quota setting**: `"claude_stored_login_quota"` in `~/.odea/config.json` defaults to `true` (unchanged). Setting it to `false` disables all Anthropic API calls using `~/.claude/.credentials.json` (both quota and model list); Odea then reads Claude quota from Claude Code's `statusLine` `rate_limits` (`odea shim claude statusline`) and uses the static/configured model list.
