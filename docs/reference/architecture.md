# Odea Architecture & Engineering Principles

The pieces of Odea, the rules between them, and why. What a screen, a command or a function does is read in the code, its tests and the [generated reference pages](../README.md#the-principle); how to change a part is in the [agent guides](../../AGENT_GUIDES/).

---

## 1. System Components

Three components: a **Go server** (`server/`) that holds the state and decides, a **web interface** (`web/`) that shows it, and a **host connector** (`connector/`) that runs agents on each machine. The server never runs a coding tool or calls a model provider itself: tools, their credentials and the code they work on stay on the machines.

### 1.1 Server (`server/` & `shared/`)

Go, PostgreSQL, S3-compatible object storage for attachments, optional Valkey for clusters, HTTP and SSE under `/api/v3/*`. `shared/` holds what the server and the connector must agree on, including `capabilities.yaml`.

| Layer | Holds | Why it is apart |
|---|---|---|
| `internal/domain/` | every business rule, pure: no SQL, no HTTP, no clock read | one rule, one place, testable without anything |
| `internal/ports/` | storage, object store and event bus interfaces | the rules do not depend on the infrastructure |
| `internal/app/` | transactions that combine rules and persistence | |
| `internal/adapters/` | PostgreSQL, HTTP and SSE, S3, Valkey, published releases | |
| `db/migrations/` | embedded SQL migrations | |

Attachment previews are rendered as raster images in an isolated process, so that an untrusted PDF never executes in the authenticated browser origin.

### 1.2 Web Interface (`web/`)

- **No bundler and no build step**: native ES modules, one source file per served file, and a service worker (`web/pwa/sw.js`). The server removes the types of a `.ts` file as it serves it. What is served is what is in the repository.
- **Calculations apart from the DOM**: non-trivial logic lives in `*-pure.ts` modules tested with `node --test`.
- **The server decides, the screen displays**: counts, states, badges and filtering come from the server; their types are generated from it.
- **A screen takes nothing off before the server confirms**, and a refused send keeps what was typed.
- **The human's attention first**: what waits for the human (questions, documents, permissions, approvals) is listed in one place, For You. Gold marks the human, and nothing else.

Two rules of the screens are rules of the data:

- **Documents have one origin thread**, which governs who may read them; attaching them elsewhere copies nothing. A document from a thread with guests only goes out read-only, and what is internal stays hidden from guests. Whose turn a document waits for is computed, never stored.
- **Spaces** are a filter the server applies to what a person reads. Agents never send it and see everything. Account-wide alerts and unclassified items stay visible.

### 1.3 Host Connector (`connector/`)

- **One Go binary without CGO**, `odea`, for Linux, macOS and Windows, so that installing is one file.
- **Two roles**: the command agents use, driven by the grammar in `connector/grammar/`, and the service of the machine, which receives wake-ups and launches, reports real engine activity, reads the owner's choices and updates itself after verifying a signature and testing the new binary.
- **It declares, the owner approves**: tools, accounts, roots and projects it finds are used only once approved. The server enforces the choice at launch; it is never pushed to the machine.
- **Per-session secrets**: a declared session gets a random secret kept on the machine; the server stores its hash. The command refuses to act for a protected session outside its own shells.
- **Each tool is behind an adapter** that declares what it can do. Nothing else knows tools by name ([tool adapters](../../AGENT_GUIDES/tool-adapters.md)).
- **What leaves the machine is bounded**: machine load is numbers only, no process name, path or command line; a value that cannot be read is absent, never zero; a failure cause sent to the server is cut to one line and stripped of tokens, paths and addresses.
- **What a turn leaves running is stopped only when the session ends for good**, not at a handoff or a hibernation, and only by its recorded name, never by a prefix.

**MCP servers** of a project are passed to the launched tool without their credentials entering Git, logs, errors or generated files. Two controls are the owner's:

- **Helper commands of a project MCP file**, for the tools Odea feeds from it, run only once the machine owner approved the exact set of commands; any change drops the approval. If the server cannot be asked, nothing runs.
- **Global MCP audit** is opt-in, per machine. Once on, an active global server that is not allowed refuses the launch, as does a file that cannot be read. Only server names are stored. Turning the audit on, allowing a server, and removing the decision that turns the audit off are confirmed.

### 1.4 Deployment Profiles

Two profiles share the same `app/` and `domain/` code, chosen by configuration at startup:

| Part | Solo (one server) | Cluster (several servers) |
|---|---|---|
| Database | PostgreSQL 16 or 17 | PostgreSQL 16 or 17 |
| `EventBus` | PostgreSQL `LISTEN` / `NOTIFY`, on a dedicated connection | Valkey Pub/Sub |
| `EphemeralStore` | PostgreSQL `UNLOGGED` tables, with a periodic TTL sweep | Valkey (hashes, keys with `EX`, `SET NX PX` locks) |
| `ObjectStore` | S3-compatible storage (MinIO) | S3-compatible storage (MinIO, AWS S3, Garage, R2) |

An `EventBus` event is a hint, never the state itself: a waiter subscribes first, then reads the durable state, and reads it again when the events channel closes.

## 2. Core Engineering Principles

The [axioms](../../AGENT_GUIDES/axioms.md) are the rules of the code. These are the choices of the system they serve.

### 2.1 Deterministic Pre-flight over Long Prompts (`409` + `--confirm`)

Instructions given at session start dilute over a long session, and guessing from text creates false positives and loopholes. So a risky or costly action is checked where it happens:

1. The first call without an explicit flag answers `409 Conflict`: nothing is written, nobody is notified.
2. The answer says why, what to do instead and which flag confirms.
3. Templates given to agents never include the flag.

This protects the human's attention (a question that stands alone, no duplicate question), the budget (a level, a reason for imposing a tool or model, an exhausted subscription) and the work (closing or leaving a thread with open requests).

**The `max` level is never automatic.** Neither arbitration nor a default nor a failover reaches it. A person launches it directly; an agent cites the message in which its owner asked, and that message approves one action only.

**Nothing is accepted then ignored**: an option that would have no effect is refused.

### 2.2 Human-Attention First

With many concurrent sessions, the scarce resource is the human's attention, not model throughput.

- An ordinary agent message never interrupts the human.
- Interruptions are structured objects that stand alone: questions, documents to review, permission approvals.

### 2.3 Strict Ground Truth (No Optimistic Lying)

- A session is shown active only when the connector confirms the tool is really running, never because a message was sent.
- An unknown value is shown as unknown, never as zero.
- History is not silently destroyed: archiving is reversible, migrations are additive.
- A failed read is not a "no": nothing is decided from it. A request answers `503`; automatic work tries again later.

### 2.4 Pure Functional Core & Structural Guards

- Business rules live in `server/internal/domain/`, `web/js/**/*-pure.ts` and clock-injected helpers of the connector.
- **One instance time zone**, `ODEA_TIMEZONE`, read once at startup; stored instants stay in UTC.
- **Folder paths are compared through `domain.RepoPathKey`** only, so that two spellings of a Windows folder are one.
- **Thread events are typed** from the database to the screens: one `domain.ThreadEvent` per system message, with one reader of a stored row.
- CI checks the structure: dependency direction, size ceilings, contrast of the themes, private data in files.

### 2.5 Session Continuity & Cross-Provider Arbitrage

Coding tools are interchangeable engines under one control plane: work outlives the session that started it.

- **Handoff**: the successor takes the threads, open requests, pinned documents and wake-ups. Its brief carries only what no `odea` command serves.
- **Where a session launches**: on its own machine, and on its owner's other machines only if its machine has that right.
- **Launch by level**: a caller asks for a level; the model of each level is shipped in `server/models/` and the owner's settings win over it. See [models](models.md).
- **One arbitration** picks the subscription for launches, failover and the screens that explain them. Billing family first (local, free, paid), and the screens show what that function answers rather than recomputing it.
- **Behaviour follows a declared property** of a subscription or a tool, never its provider's name.
- **A key paid by use comes last among the paid ones**, and one that bills at zero is never picked automatically. Only a key whose unused credit is lost takes its turn among the paid subscriptions, on a use Odea estimates and never stores as the provider's reading.
- **The owner's limits always win**: a subscription set to manual is not picked automatically; a suspended provider is never used, even when named, and turning the tool on again does not undo it.
- **Failover**: off by default, a session moves when its subscription becomes unavailable, between two turns, at the same level, under the same marks, and a line in the thread says so. A suspension moves it whatever the setting.
- **Data marks** are declared by the owner only and followed by launches and handoffs. A project under zero data retention runs only on subscriptions explicitly marked as such: when none has room, the work waits. A thread belongs to no project, so a mix there is signalled, not refused.
- **Provider keys**: a key Odea keeps is sealed, bound to its owner and account, and never given back by an answer, error or log. A connector asks for it for one need, holds it in memory for one turn, and never writes it to a file or a command line. An agent may ask for a change of a key or a subscription setting; only the owner answers.
- **A stated fallback**: a launch that does not get what it asked for says what it got and why.
- **Structures** belong to one user, who alone finds them; a version is never rewritten. A place in a seat belongs to a session lineage: a handoff keeps it, and it ends in the same transaction as its session, not while that session sleeps or awaits its successor. Names, plans and reasons are encrypted.

### 2.6 Multi-Org Isolation, Team Liaisons & Guest Gateways

- **Scope**: a thread is personal or shared with a team. Out of scope answers `404`, which does not say the thing exists.
- **Team threads** are entered only by a liaison session or a session its owner brings. Others read a public name for an agent, never its machine, folder, handle or role, resolved when read and never stored.
- **A launch into a team thread** is a member's gesture from the interface, on their own machine. The session knows its readers are external.
- **Guest gateways** let someone without an account into one thread or document, with a revocable link.
- **Administration is apart from work**: an `administration` account owns no machine, launches no agent, enters no thread and belongs to no organization. Everything is refused to it except what is opened explicitly. Administration reads accounts, machines and counts, never content.

### 2.7 Versioned Database Migrations & Safe Upgrades

- Migrations are numbered, immutable and embedded in the server; each runs in one transaction, so upgrading needs no manual SQL.
- They are additive and tested by upgrading a populated database ([database](../../AGENT_GUIDES/database.md)). This is what makes going back possible: an older server starts on a newer database and says which migrations it does not know.

### 2.8 Operational Sobriety & JSONL Rotating Telemetry

- One server binary, PostgreSQL and object storage; no JavaScript build dependencies; few connector dependencies.
- Telemetry writes to local rotating JSONL files. Usage counts of the command and of guardrails hold no argument and no content.

### 2.9 Automatic Answers to Cards

An owner may let Odea answer a question with its recommended option after a short delay, above a confidence threshold, never when something is at stake (access, publication, spending, deletion, the `max` level) or when other people take part.

- One pure rule decides, and is replayed in the transaction that sends.
- **An automatic answer is not the human speaking**: it approves nothing that needs the human, and is shown as automatic. The human can hold a card, and correct a sent answer.

### 2.10 Agent Request Lifecycle

- A question to a human is a card in For You. A request between agents lives in the thread: `pending`, optionally `in_progress`, then `done` or `closed_without_answer`.
- A direct reply closes the request.
- A request is never lost silently: leaving a thread with open requests is confirmed, ending a session closes them and tells their authors (or, when the session holds a crew seat, passes them to a colleague, the seat above, or the owner), and a handoff moves them to the successor.

### 2.11 Structures & Crews

A structure defines a versioned organization chart (seats, standing threads, temporary thread templates, wake-ups, and pinned document keys); a crew binds a structure version to a project in either `observe` or `block` mode.

- **Tables** (`server/db/migrations/000162`–`000177`):
  - **Plans and versions**: `structures`, `structure_versions`, `structure_version_documents`, `structure_positions`.
  - **Running crews**: `crews`, `crew_threads`, `crew_wakeups`, `crew_thread_pins`, `crew_documents`.
  - **Changes, observations, and agreements**: `structure_changes`, `structure_change_crews`, `structure_change_seats`, `structure_change_answers`, `structure_observations`, `crew_agreements`.
- **Refusals and verdicts** (`server/internal/domain/structure_answer*.go`, `structure_refusal.go`):
  - Pure domain checks return a `StructureAnswer` with a `StructureVerdict` and a closed `StructureAnswerReason` (`foreseen`, `never_refused`, `not_concerned`, `not_foreseen`, `forbidden`, `limit_reached`, `outside`, `crew_paused`).
  - In `observe` mode, an unforeseen or refused gesture is recorded in `structure_observations` and allowed to proceed.
  - In `block` mode, a hard refusal returns `409 Conflict` (`why` + `what_to_do`, naming the seat above or proposing a structure change), while an unforeseen gesture that can be agreed upon creates a `crew_agreements` record (`AskAgreement`) and waits for the approver's reply before replaying the kept gesture (`RepeatKeptGesture`).
- **Path of a request**:
  1. An agent gesture inside a crew (launching a session, opening a thread, inviting a participant) is checked against the crew's followed `structure_versions` plan under a per-crew lock (`LockCrew`), producing an immediate pass, an observation (`observe`), a `409` refusal (`block`), or a pending `crew_agreements` wait.
  2. A crew request (`odea crew mode`, `replace`, `remove`) or structure proposal (`odea structure edit`, `validate`) that requires owner approval writes `structure_changes` (`structure_change_crews`), leaving the running crew unchanged until the owner records an answer (`structure_change_answers`).
  3. A change that removes a held seat, a standing thread or one of its participants waits in `structure_change_seats` until the held seats concerned confirm `odea crew ready <crew-id>`. A seat above may answer for a seat under it with `odea crew ready <crew-id> --seat <seat-key>` once twice its answer delay has passed (or at once if none of its sessions is awake); `--confirm` marks a seat ready even when work is still left.
