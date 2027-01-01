# Security Policy

## Supported Versions

Security fixes are maintained on the latest stable release and on `main`. Update to the latest stable version before reporting an issue.

## Reporting a Vulnerability

**Please do not open a public GitHub issue for security vulnerabilities.**

Instead, report security issues privately using **GitHub Private Vulnerability Reporting** (*Security → Advisories → Report a vulnerability*) on `human-in-command/odea`.

Please include:
- A clear description of the vulnerability and affected component (`server/`, `connector/`, `shared/`, `web/`, or Docker packaging).
- Steps to reproduce or a minimal proof of concept.
- Potential impact and any suggested remediation.

We aim to acknowledge reports within 72 hours and coordinate a fix before public disclosure.

---

## Security Architecture

Odea is designed as a self-hosted control plane for AI coding agents running across personal and team workstations:

- **Default local binding**: `docker-compose.yml` binds to `127.0.0.1:7820` by default. Expose Odea externally only over HTTPS via a reverse proxy (Caddy, Nginx, Traefik) forwarding `X-Forwarded-Proto: https`; interface sessions always use the `__Host-odea_interface` cookie with `Secure`, `HttpOnly`, and `SameSite=Lax`.
- **First-Run Setup lock**: `POST /api/v3/ui/setup` is strictly available only while the `users` table is empty (`users == 0`), protected by an explicit CSRF header (`X-Odea-Interface: 1`) and rate limiting, and permanently returns `409 setup_already_done` once the initial admin exists.
- **Host authentication & token rotation**: Enrolled workstations authenticate with per-machine bearer tokens stored hashed (SHA-256) on the server, with automatic rotation and revocation support.
- **Signed Go connector updates (Ed25519 TOFU)**: Each Odea instance generates its own Ed25519 signing key pair. On enrollment, the `odea` host binary pins the instance's public key in `~/.odea/config.json` (Trust On First Use) and verifies signatures + SHA-256 digests before applying any self-update, running a canary self-test with automatic rollback.
- **Human authentication**: Personal access codes with progressive lockout + optional WebAuthn **Passkeys** configured via `ODEA_PASSKEY_RP_ID` and `ODEA_PUBLIC_URL`.
- **Strict scope isolation**: Personal threads, machines, and accounts are strictly scoped to their owner; out-of-scope identifiers return `404`. Team threads mask external agents' machine names, repositories, and handles.
- **Content encryption at rest (`AES-256-GCM`)**: Stored thread content, documents, decks, notes, attachments, and one-time secrets can be encrypted at rest under `ODEA_SECRET_KEY` (enabled by default on new installations when a durable key is configured; opt-in on upgraded ones via `ODEA_CONTENT_ENCRYPTION=on`), with resumable backfill, key rotation (`odea-server reencrypt`), and keyed search marks.
- **Sandboxed attachment previews**: Untrusted attachments are served with `X-Content-Type-Options: nosniff` and `Content-Security-Policy: default-src 'none'; sandbox`. PDF and image thumbnails are rendered as raster images in an isolated process so raw PDFs are never rendered inside the authenticated browser origin.

---

## Known Limitations

All four limitations below apply today. Each one is stated with its mitigation.

### 1. Encryption at rest is server-side, not end-to-end
Thread messages, documents, decks, notes, attachments, and one-time secrets are encrypted at rest inside PostgreSQL and the S3/MinIO object store with `AES-256-GCM` under `ODEA_SECRET_KEY` (enabled by default on new installations when a durable key is set; existing installations stay in plain text until `ODEA_CONTENT_ENCRYPTION=on` is configured).

**Security boundary impact**:
- Encryption at rest protects database dumps, object-store snapshots, and detached storage **only when `ODEA_SECRET_KEY` is stored separately**: a backup without the key is unreadable, whereas **a backup or host holding both the data and the key protects nothing** against someone who has both.
- Across Odea users, strict application-level isolation (`server/internal/domain/messaging.go` + `identity.go`) prevents any other user — including an Odea platform admin via the UI — from reading someone else's personal threads.
- **However, the server holds `ODEA_SECRET_KEY` in memory** to enforce guardrails, object links, and search. Anyone with OS/root access to the running Odea host can still read the key and decrypt stored content. The administration screen never shows the key and never offers a backup download.

**Status**: by design. End-to-end encryption is not planned: the server reads message content for its guardrails, links between objects, and search.

**Mitigations**:
- Self-host on infrastructure you trust, and treat the server host administrator as trusted with the content.
- Keep `ODEA_SECRET_KEY` (and any former keys kept for older backups) separate from database and object-store backups.
- Use full-disk encryption, restrict OS access to the host and its secret storage, and follow the key management and rotation steps in [docs/guides/deployment.md](../docs/guides/deployment.md#the-content-encryption-key).

### 2. Local OS-user boundary between sessions on the same machine
Through the HTTP API and the `odea` command, a session can no longer act as another session of the same machine: the host connector binds each declared session to a per-session secret and refuses `odea` calls made outside that session's own shells.

**Security boundary impact**:
- Across different users or machines, isolation is enforced strictly by the server (`server/internal/domain/messaging.go` + `identity.go`).
- **On the same machine under the same OS user**, Odea does not isolate processes from one another: a process that can read all files of that OS user (including `~/.odea/config.json` and `~/.odea/state/session_secrets.json`) can still read credentials stored on disk. Isolating sessions from local file access requires a separate OS user.

**Mitigations**:
- Keep team liaison sessions on a dedicated OS user or isolated workstation if you expose agents to untrusted external teams.
- Restrict local filesystem permissions on `~/.odea/` (`0700` / `0600`).

### 3. Connected machines trust their Odea server
Whoever controls the Odea server can run commands on every connected machine, with the rights of the OS user running the connector: the server sends the launches, and it signs the connector updates it serves.

**Status**: by design.

**Mitigations**:
- Connect a machine only to a server you run or trust.
- Agents launched by Odea run commands and edit files without asking, by default. Use one machine per level of trust: [Separate your agents](../docs/guides/separate-agents.md) gives the steps. Threads with free access still cross: any agent of the account can join one and read its messages, documents and attachments. The first machine connected may launch sessions on the others, the next ones may not, until you change it in **Machines**. `tools.<tool>.permission` counts only once the service has restarted (`systemctl --user restart odea` on Linux, or restart the container).
- Run the connector under a dedicated OS user that can read only what the agents need.
- Do not count on `tools.<tool>.permission` for every tool. Claude Code follows it. ZCode follows `build`, `edit`, `plan` and `yolo`, and refuses to launch on an unknown value. For Codex, a value other than a bypass or full-access one limits writes to the project folder and the temporary folders, but Codex never asks and keeps network access. Cursor, Grok, Vibe, OpenCode, Gemini and Pi ignore it and run without asking. dsh ignores it too, and always limits writes to the project folder. The connector says at start which configured values a tool does not follow. What holds for every tool is a separate machine (OS user, container or virtual machine). The setting does not protect against an update signed by a compromised server.

### 4. Whoever creates an access link could open it
An `access_link`, which comes with the administration account, lets its opener choose a new code for the target account. Whoever creates an access link — a platform administrator, or an operator running `odea-server recover` on the server — could open it themselves before handing it over.

**Security boundary impact**:
- Using an access link replaces the account's code and immediately signs the account holder out of all active sessions everywhere.
- The account holder can see in **My account** who created the access link and when it was used.

**Mitigations**:
- Hand over access links through a trusted private channel and keep server access (`odea-server recover`) restricted to trusted host operators.
- Review **My account** for unexpected access links or sign-outs.
