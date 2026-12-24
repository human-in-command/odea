# Deployment: What an Agent May Do on an Instance

How to run, configure and upgrade an instance is in [docs/guides/deployment.md](../docs/guides/deployment.md). This guide holds what an agent may do on an instance, and the main chain to check after an upgrade. Where *your* instance runs (host, paths, compose project, reverse proxy) belongs in `AGENT.local.md`, never here.

## The Main Chain

> **Warning: Odea is built with Odea.** The agents who change this code, and the person who leads them, talk through a running instance of it. When the main chain breaks, the person can no longer reach an agent, and no agent can repair it for them.

Five things must work after every upgrade, whatever else is broken:

| Step | Code that carries it |
|---|---|
| 1. The person opens Odea and signs in | `web/index.html`, `web/pwa/sw.js`, `web/js/shell/app-auth.js`; `server/internal/app/auth/`, `passkeys.go` |
| 2. They write in a thread, the agent receives it, and its answer is displayed | 2. They write in a thread, the agent receives it, and its answer is displayed | `server/internal/app/messaging/`, `server/internal/adapters/httpapi/httpx/sse.go`, `handleUIEvents` in `server/internal/adapters/httpapi/ui/ui_event_publish.go`; `connector/internal/delivery/`, `connector/internal/tools/*/delivery.go`; `web/js/threads/thread*.js` |
| 3. An agent asks a question, the person answers, the agent receives the choice | the same, plus `server/internal/adapters/httpapi/for_you_*.go` and `web/js/for-you/` |
| 4. A session starts in a repository at the requested level, reads its brief and answers | `server/internal/app/orchestration/`, `connector/internal/connector/`, `connector/internal/tools/*/launch.go` |
| 5. An idle session wakes up, and a handoff keeps its threads | `server/internal/app/handoff_*.go`, `server/internal/app/messaging/messaging_wakeups.go`; `connector/internal/delivery/wakeup.go` |

- **Changing this code**: say in the pull request which step it touches and how the step was checked. CI does not see everything here: a build can be green and the chain broken.
- **No second path "just in case"**: no duplicate code, flag or A/B variant to protect the chain. One path, tried for real.
- **After an upgrade**: try steps 2 and 4 for real before anything else, with a throwaway thread and a basic-level session, then wait for one real answer from the person. A healthy `/healthz` is not enough. Check that the connected machines report the expected version, on the Machines screen.
- **If a step fails**: go back to the previous version first, look for the cause afterwards. Arm the way back before the upgrade, so that it runs by itself when nobody confirms: the person must never need a terminal.

## Rules for Agents

- Deploy only what is merged into `main`, and only where `AGENT.local.md` or the human says to. Never deploy to an instance you were not asked to touch.
- Never print, commit or paste secrets from `.env`, volumes or `/secrets`.
- Never delete a volume or a database to "fix" an upgrade: restore from the backup and report.
- For a throwaway test instance, use a separate compose project name (`docker compose -p odea-test ...`) **and** override the four fixed volume names of `docker-compose.yml` (`agora_agora-secrets`, `agora_agora-pgdata`, `agora_agora-minio`, `agora_agora-data`) through an override file, so that it does not touch the live volumes. Remove it afterwards.
- **Rule for code**: high-churn ephemeral state (sub-second heartbeats, live activity indicators, UI login rate-limit counters, short-lived locks) never writes to WAL-logged PostgreSQL tables. The deployment profiles are in [architecture](../docs/reference/architecture.md#14-deployment-profiles).
