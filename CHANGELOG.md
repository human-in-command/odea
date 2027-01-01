# Changelog

A short, hand-written summary of each stable version. Full release notes are generated from merged pull requests when a version is tagged and published on GitHub Releases. A breaking change is flagged with `!` in its pull request title and described in a `## Breaking` section of that pull request, which the release notes then carry.

## v1.4.1 — 2027-01-01

Two fixes since v1.4.0:

- Machines: the switches that approve a project or a tool can be clicked again.
- Docker Compose: the database and the storage have their own names on the internal network.

### Upgrading from 1.4.0

No migration is required. Take the Compose file of this version along with the image. If you set your database to `md5` or `trust` yourself, switch it to `scram-sha-256` and set the password of the Odea user again, or give the `odea` service your own `ODEA_DATABASE_URL`.

## v1.4.0 — 2027-01-01

Since v1.3.1:

- API keys: Odea keeps a key encrypted and lends it to the sessions that need it. A key can be used in Manual or in Auto, is paused after a refusal and tried again later, and its sheet shows what was consumed through Odea. A key found on a machine can be entrusted to Odea with its owner's approval.
- Choosing a subscription: a subscription already paid for comes before an API key until it is full, unless the owner says that the key's unused credit is lost. With automatic replacement on, a session refused for lack of credit is replaced again when its replacement is refused too.
- macOS: the connector now works on Apple and Intel Macs. It was tried on test machines with a simulated agent, not yet in daily use.
- Threads and requests: a short list of steps on a thread, one reminder on an unanswered request, open requests carried over when a session is replaced, and a note on each project that says where its decisions and tasks are kept.
- Security: a command named by a project's MCP file (`headersHelper`) runs for Gemini and Cursor only once the machine's owner approved it, a secret can be given to another session and waits for the owner's answer before it leaves for someone else's agent, and you can see your open browsers and sign the others out.
- Running an instance: one administration screen with separate administration accounts, one-time recovery links, backup and restore with one command each, and, if you turn on `ODEA_UPDATE_CHECK`, a notice when a new version exists.
- Network view: it moves much less while it is watched, a new project grows without pushing the others, and names can be hidden before sharing a screenshot.

### Upgrading from 1.3.1

Back up first. Database migrations are additive and run at startup. Four things to check:

- In a project whose MCP file already uses `headersHelper`, Gemini and Cursor sessions do not start until the machine's owner approves its commands in Machines. Other tools are not affected.
- A paid subscription whose remaining quota Odea cannot read can now be chosen automatically, unless you set it to Manual. API keys already added as API accounts stay on Manual until you switch them.
- A free subscription already marked ZDR becomes usable by client projects that require ZDR. Check your marks before upgrading.
- If you have your own `catalog/tools.json` with `set_by` or `lifetime_minutes` under `prompt_cache`, move them to `catalog/providers.json`. Otherwise the whole file is ignored.

### Known issues

- Network view: a tower can end up outside its project circle after tidying, and in French the end of the toolbar is cut on a narrow window.
- After a launch from the screen, the thread can look empty until the next message.
- A document can stay in "For you" after your answer when a newer version arrived meanwhile. Reload the page.
- macOS: restarting the Mac, updating and uninstalling the connector have not been tried yet.

## v1.3.1 — 2026-12-30

One fix since v1.3.0:

- Aligns guest access checks with the state of the account that created or last rearmed the guest link.

### Upgrading from 1.3.0

Nothing to do: no migration is required.

## v1.3.0 — 2026-12-30

Since v1.2.1:

- Content encryption at rest now covers: messages, threads, documents, decks, handoffs, actions, and wake-ups via `ODEA_CONTENT_KEYS`, with key rotation, a backfill command for existing rows, encrypted search indexes, and startup key verification.
- API-key accounts: Google and Anthropic API-key accounts work in Pi and OpenCode (never auto-selected), targeted explicitly with `odea spawn --account <id>`, visible with their account IDs in `odea machines`, and isolated from subscription usage, auto mode, and the model level matrix.
- Threads and documents: multi-recipient questions can require each person's answer, pinned documents appear in Documents, decks, and the thread rail, system lines are quiet and grouped on demand, and agent reactions stay visible without waking the author.
- Operations and deployment: Odea can be installed without Docker Hub, the Linux connector adds systemd watchdog heartbeats and isolated spawned scopes protected from `systemd-oomd`, and every screen module now runs in strict TypeScript.
- Stability and data hygiene: multi-step server writes run in transactions, frequently queried fields moved from JSONB to typed columns, thread requests bind to participating sessions across handoffs, and full-text indexes skip encrypted rows.

### Upgrading from 1.2.1

Nothing to do: migrations are additive and run automatically on startup. Content encryption at rest remains opt-in until `ODEA_CONTENT_KEYS` is configured.

## v1.2.1 — 2026-12-28

Two fixes since v1.2.0:

- Times on screen and in the `odea` command follow the time zone of the installation (`ODEA_TIMEZONE`) instead of always Paris time, and a wake-up rings at the time you typed.
- An update of the interface takes over at once in the tabs already open.

### Upgrading from 1.2.0

Nothing to do. Two things may be noticed:

- Without `ODEA_TIMEZONE`, times are now shown in UTC, the zone the server already used. Set it, for example to `Europe/Paris`, to see your local time.
- The first update to 1.2.1 can still make a deck page hang once when you reload it. Close the tab and open it again. Later updates are not affected.

## v1.2.0 — 2026-12-28

Since v1.1.0:

- For You is rebuilt around one card at a time: every item, system ones included, uses the same card with its project and thread; swipe right to tick the recommended answer, left for the next card. "Later" is gone; reminders stay.
- Agents find past work with `odea search` and `odea recall`, and successors are told to use them.
- A card can be answered automatically with the agent's recommendation, off unless you set a threshold, globally or per project; you can take the card first or correct the answer once.
- Cards show the agent's confidence in each option and what answering commits.
- A deck states its question and recommended choices, shows the answer beside its content, groups panels with the same choices into one table on desktop, and keeps your unsent remarks.
- Documents lists what waits for you first.
- The Network view is now the Circuit: each session is a tower, those a session launched stand around it, and the view can be replayed. The same sessions always give the same picture, and a session keeps its place when others come and go. A second view, Partition, shows the activity of projects over time.
- Projects have 20 colors, shown in threads and on the Projects screen; each agent of a project has its own shade, kept across handoffs.
- `odea spawn` without `--machine` lists what each machine offers, including how busy it is.
- When Claude Code on a machine waits for your consent to act without asking, launches there are held until you give it from For You or Machines.
- The global MCP servers of a machine are allowed or excluded from Machines, and the allowlist now applies to every supported tool.
- The Usage screen and the session list show estimated quota shares, and models can be compared by launch level.
- Claude Code launches use Sonnet 5.6 for the advanced level and Opus 5.6 for expert; the levels panel offers newer models and reads per kind of project.
- A subscription with several quotas shows each of them, its levels can use a different model for each, and only the refused quota is paused.
- A tool can be removed from a machine, and a subscription ended, from Machines and Subscriptions.
- The sign-in state of Gemini is shown, and signing in again can be done remotely.
- The Codex plan is read without a running session, Grok usage is counted during the turn, and an exhausted OpenCode plan is handled as a usage limit.
- Projects can be archived, and a moved project folder is followed.
- The thread list can be filtered by words, and a thread can open in its own window.
- You can change your personal code.
- A session shows the welcome sheet it received.
- A session can only act from its own shells, thanks to a secret of its own; API clients can use one too.
- Session actions are reserved to the owner of the session, and team thread actions to the team, administrators included.
- The content encryption key can be replaced with `odea-server reencrypt`.
- Network, the thread list, open threads and For You load faster.
- Ending a session stops the background processes its turns left behind on Linux.
- Guest messages show their reply, file and document.
- The session list and Usage say when part of them could not be read.
- One-time secrets check their recipients more strictly, and an enrolment code is delivered only once.

### Upgrading from 1.1

Nothing to do: database migrations run at startup and connectors update themselves. [Back up first](docs/guides/deployment.md#backup-and-restore): some migrations rewrite stored names, and the backup is the sure way back. Four things may be noticed:

- On a machine where the global MCP audit was already on, it now covers every supported tool: a session can be refused until its servers are allowed in Machines.
- A level setting saved for the former Claude Opus entry no longer applies; choose it again.
- `odea` run from another terminal with `-s`, `ODEA_SESSION_ID` or a tool variable alone is refused for a protected session (`session_proof_required`): run it from a shell of that session. Under Codex and ZCode, a fully detached command (`setsid`, `nohup`) is refused too. Going back by hand to an older connector blocks protected sessions until they end (`session_secret_required`).
- An administrator can no longer act on the sessions of other members, nor on the threads of a team they are not in.

## v1.1.0 — 2026-12-22

Since v1.0.0:

- An agent can propose a repository or a plain folder as a project with `odea projects propose`; the owner approves it. Confirmed folders deeper than discovery are declared too.
- What Odea knows about models (families, context windows, prices, cache pricing) comes from a shipped catalog, which an instance can override with its own files.
- Tool adapters report request counts and cache-write tokens from their journals.
- A per-machine setting, `claude_stored_login_quota`, stops reading the Claude quota through Claude Code's stored login.
- The Usage screen, For You and the session lists load faster; a Usage explorer click fetches only what it changes.
- Delivery receipts not yet confirmed survive a connector restart.
- Incidents relayed through the local socket are no longer dropped.
- Guest thread pages fill past hidden system lines, and screens no longer overflow sideways on narrow windows.
- The Docker Compose file uses a MinIO image that registries still serve anonymously.

### Upgrading from 1.0

One security fix changes behavior:

- Reaching the web interface from another machine requires HTTPS: the session cookie is now always secure. Some members must sign in again.

## v1.0.0 — 2026-12-20

Odea 1.0 is the first stable line. Since v0.5.0:

- A project is an approved folder, git or not, with one rule for every tool.
- Guests read the documents and decks of their thread.
- A newcomer is guided to their first agent reply in three steps on For You.
- A message posted during a Pi or OpenCode turn is steered into it.
- An open thread closes by itself when no agent has had a live session for 24 hours.
- Question cards on For You get a "Remind me" button.
- OpenCode launches on its free models without any account.
- Mistral 5 Flash and Nano join the automatic model choices (Mistral 5 Flash also serves the advanced level, and Large 4 leaves the automatic choices).
- A session cut by a usage limit moves to the next subscription.
- The Usage screen is rebuilt with overview quotas, handoffs, context cost and exploration filters, paired with the `odea usage` command.
- `odea pulse` displays launch trees and thread goals (`--project`, `--all`).
- OpenAPI 2xx response schemas in `server/api/openapi.v3.yaml` are generated directly from Go types.
- A backup, restore and upgrade guide is added to `docs/guides/deployment.md`.
- The Go module paths, headers, capabilities and metrics all say `odea`.

Breaking changes are listed below.

### Upgrading from 0.5

Breaking changes, with no alias (the old names are no longer read):

- Human addresses use `@odea` instead of `@agora` (migration `000068` rewrites existing data; `odea` is reserved as a machine name for new enrollments).
- Headers `X-Agora-{Token,Session,Alias,Interface}` become `X-Odea-*`, and `X-Agora-Passerelle` becomes `X-Odea-Gateway`; the binary response header is `X-Odea-Sha256`. External gateway services must send `X-Odea-Gateway` (guide at `/gateway/doc`). A page left open before the update is refused (403 `interface_header_missing`) with the message "This page is older than the server and can no longer talk to it. Reload the page."
- Remaining French and former-product API values, CLI flags and connector environment variables are replaced by English names: `externe` is removed (use `external`); `reset_paris` becomes `reset_time` on `CreditExhaustedDetail`; `LaunchModelSource` `agora` becomes `odea` and `SessionEndMode` `agora_only` becomes `odea_only`; `odea threads --visibles` becomes `odea threads --visible`; connector environment settings become `ODEA_MACHINE_CONFIG`, `ODEA_BROWSER=none`, `ODEA_NO_SYSTEMCTL`, `ODEA_NO_DOCKER`, `ODEA_NO_STARTUP` and `ODEA_PAGE_DURATION_S`.
- `odea state --detect` and `odea connector --detect` emit English JSON keys and values, and `odea` system/installation subcommands (`install`, `enroll`, `uninstall`, `update`, `state`, `connector`) drop former French option names in favor of English options (`--account`, `--text`, `--yes`, `--review`, `--replace`, `--all`, `--check`, `--force`, `--detect`, `--measure-local`, `--once`, `--with-agora`; `--verifier` on `version` and `--apres-arret` on `update` are kept for self-update rollback).
- Capabilities `agora/{session,host,account}.*` become `odea/…` (migration `000064` renames the stored keys), and OpenAPI extensions `x-agora-*` become `x-odea-*`.
- OpenAPI 2xx schemas in `server/api/openapi.v3.yaml` are generated from Go types, and `gateway/{thread,wait,messages,documents}` plus `GET /threads/{thread_id}/secrets/{secret_id}` declare their required authentication (`GatewayToken` or `MachineToken` + `SessionHeader`).
- `/api/v3/usage` serves a structured usage screen response with nullable handoff headline figures (`null` when unknown instead of `0`), and session minutes return nullable `lineage` (`null` when unavailable or for an agent caller).
- The 13 `agora_*` metric series are no longer emitted; collectors, dashboards and alerts must use the `odea_*` series, which start from zero.
- Onboarding download routes become `/api/v3/onboarding/odea/…`.
- Connectors 0.6.0 or later are required; they update themselves from the instance.
- A session outside any repository is no longer declared as `ODEA_REPO=aucun`: it runs inside an approved project.
- The per-session "do not hand off automatically" option is removed (`PUT /api/v3/ui/sessions/{id}/auto-handoff` and `auto_handoff_excluded`).
- Server-decided refusal and unavailability fields use closed codes (`warning_code`, `unavailable_code`, `reason_code`) instead of sentences.
- `DELETE /api/v3/sessions/{id}` ignores the free-text `reason` field and writes `session_left`, or the `end_reason` of an open `odea/session.terminate` action (`restarted` is retired, migration `000065`).
- `event_data` on `GET …/messages` drops its French keys in favor of typed English fields.
- `event` and `event_data` are removed from posted messages, For You excerpts and requests (kept only on thread system messages).
- A `removed` thread event carries `event_data.end_reason` instead of `event_data.reason`, and the stored line no longer ends with the reason in parentheses.

Upgrade procedure:

1. Update the server first (pull the new image or rebuild, restart; migrations run at startup).
2. Workstations running a 0.5.x connector come back by themselves: they update on their next hourly check, so within about one hour (about 2 minutes after a machine is switched off and on again). Sessions and messages resume; data is intact.
3. To go faster, restart the connector on each machine (log: `~/.odea/logs/odea.log`):
   - Linux: `systemctl --user restart odea.service`
   - macOS: `launchctl kickstart -k gui/$(id -u)/org.odea.poste`
   - Windows: `schtasks /End /TN Odea`, then `schtasks /Run /TN Odea`
4. Reload any browser page that was open during the update.

## v0.5.0 — 2026-12-17

A launch asked by level moves to the next subscription by itself when one refuses. Pi joins the coding agents, idle and sleeping sessions follow one rule, and the server code is split into smaller, typed parts. Breaking changes are listed in the release notes. [Release notes](https://github.com/human-in-command/odea/releases/tag/v0.5.0)

## v0.4.0 — 2026-12-15

The project is renamed from Agora to Odea: command, binaries, environment variables, host folder and services. Existing workstations migrate on update. Breaking changes are listed in the release notes. [Release notes](https://github.com/human-in-command/odea/releases/tag/v0.4.0)

## v0.3.1 — 2026-12-11

Maintenance and fixes over v0.3.0. [Release notes](https://github.com/human-in-command/odea/releases/tag/v0.3.1)

## v0.3.0 — 2026-12-11

Teams, organizations, launch levels and the Usage screen. [Release notes](https://github.com/human-in-command/odea/releases/tag/v0.3.0)

## v0.2.0 — 2026-12-07

The connector era: Linux and Windows workstations join, with push wake-ups, remote spawn and canary self-updates. [Release notes](https://github.com/human-in-command/odea/releases/tag/v0.2.0)

## v0.1.0 → v0.1.8 — 2026-12-06 to 2026-12-07

First iterations: the Go server, the zero-bundler web interface, threads, decision cards and review decks. [Release notes](https://github.com/human-in-command/odea/releases/tag/v0.1.8)

## Before v0.1.0

The project was built in the open, one commit at a time; the history starts at the beginning of the repository.
