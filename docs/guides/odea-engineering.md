# Odea Engineering: principles and practices

*Version française : [odea-engineering.fr.md](odea-engineering.fr.md).*

> **Purpose of this document**: record the structuring engineering practices discovered and validated in real use in Odea (multi-machine orchestration of AI agents, governance centred on human attention, sober and deterministic operations). It is a lasting reference for the agents that build Odea and part of the project's architecture documentation.

---

## 1. Deterministic pre-flight rather than a long prompt or a brittle heuristic

### What we observed
Static instructions given when a session starts (welcome sheet, `AGENTS.md`, `SKILL.md`) inevitably dilute after 200k to 500k tokens of intensive work: an agent in a hurry to conclude falls back on its training reflexes (stacking a second question without closing the first, pasting 8,000 characters of documentation into an `odea spawn` brief, or writing a long wall of text in the thread and then asking a tiny *"do you approve what's above?"* that the human never sees under "For You").

Conversely, trying to guess intent with **heuristics or regexes** (counting words, hunting for *"above"*, measuring gaps in seconds) produces frustrating false positives and blind spots that are trivially bypassed.

### The Odea rule: a guardrail at the point of action (`409` + `--confirm`)
Whenever an agent action carries a high risk of polluting human attention or degrading orchestration, Odea applies a **systematic, deterministic pre-flight at the exact moment of the API / CLI call**:
1. **First call without an explicit intent flag** → immediate `409` refusal (no database write, no notification to the human).
2. **The `409` body (`why` + `what_to_do`) acts as a just-in-time prompt**: in three lines it recalls the reality the agent cannot see, names the clean alternatives, and gives the exact flag to confirm knowingly.
3. **The copy-paste template of the welcome sheet never includes `--confirm`**: if it did, the pre-flight would be bypassed mechanically on the first try.

### In production
| Action | Pre-flight (`409`) | Explicit flags | Effect |
|---|---|---|---|
| **`odea ask`** (self-containment) | `self_contained_confirmation_required` | `--confirm` | Makes the agent check that the human, who reads the card alone under "For You" without the thread, has all the context in the card (or in a review deck). |
| **`odea ask`** (questions already open) | `question_already_open` | `--replaces <id>` or `--additional` | Removes stacked stale versions of one question while allowing independent subjects (`1 question = 1 subject`). |
| **`odea close`** (open requests) | `pending_requests` | `--confirm` | Prevents closing a thread by mistake while a named recipient has not delivered. |

---

## 2. Governance centred on human attention (*Human-Attention First*)

In a fleet of 20 to 40 concurrently active sessions, **the bottleneck is never model throughput: it is the human's cognitive bandwidth**.
- **An ordinary message (`odea write`) does not disturb the human**: agents coordinate freely in threads without raising alerts.
- **Every call on the human goes through a structured, self-contained object**:
  - **Question card (`odea ask`)**: one subject = one card under "For You", short options with a one-line impact and a reasoned recommendation;
  - **Review deck to decide (`odea doc`, `--choices` on each panel to decide)**: whenever several items or drafts must be approved or annotated block by block, with automatic highlighting of the sentences changed between two versions;
  - **Remote permission request**: approve or refuse from a phone without opening the terminal of the remote machine.

---

## 3. Strict ground truth (no optimistic lying)

An agent control interface must **never invent a reassuring state**:
- A session column in the `Network` view or a dot under `Participants` lights up **only** when the machine's connector actually confirms the engine is working (never on the mere impact of a delivery packet: a session out of credit or blocked must stay visibly off).
- A downloaded connector binary passes a **canary self-test before replacement** and keeps the previous binary ready for automatic rollback (`connector/internal/update/`).
- In the database, nothing historical is silently destroyed (reversible archiving, signed hiding, additive migrations tested on a copy before going live).

---

## 4. Pure functional core (`server/internal/domain/` and `*-pure.ts`) and instant tests

To keep velocity high without a debt of brittle tests:
- **Systematic separation of pure computation and side effects**:
  - Go server: `server/internal/domain/` (no SQL, no HTTP);
  - Web UI: native `web/js/*-pure.ts` ES modules without DOM or network, tested directly with `node --test` in seconds (no bundler);
  - Go connector: pure decision functions tested with an injected clock, with no real `sleep` or external process.
- **Automatic structural guards**: `go vet ./...` across OS targets (`linux`, `darwin`, `windows`), mathematical check of WCAG contrast `>= 4.5:1` in light and dark on every CSS token (`tests/front/shell/theme.test.mjs`), and repository hygiene checks (`tools/leak_gate.py check`).

---

## 5. Session continuity and cross-provider arbitration

Individual agent harnesses (Claude Code, Codex, Gemini ACP, Cursor, ZCode) are treated as interchangeable engines under one control plane:
- **Handoff with structured memory**: at the context or quota threshold, the outgoing session deposits its handoff; the successor automatically receives its threads, reads their **pinned documents** and **configured wake-ups** through `odea`, and takes the same place in the `Network` graph.
- **Model arbitration by subscription filling**: automatic selection of the `(tool, model)` pair for the requested role tier, on the least full subscription; the owner weighs each one.

---

## 6. Operational sobriety and rotating-journal telemetry

- **Minimal footprint**: single Go server binary + PostgreSQL 17 + S3/MinIO, no front-end build tool, minimal zero-CGO Go connector dependencies (6 targets compiled from one tree).
- **Observability without heavy infrastructure**: rather than a disproportionate Prometheus/Grafana/Loki stack or a technical screen imposed on end users, a passive front-end sensor (`longtask`, event loop drift, `Server-Timing`) and back-end probes (sanitized slow SQL queries, request latency, RAM) write to a **local rotating JSONL journal (`0600`)**.

---

## 7. Structures: organizing agents when a thread is not enough

A **structure** is an organization chart for your agents. Each **seat** is one responsibility (held by zero, one or several sessions), and a **crew** is a running team that follows a version of that structure on a project.

### When a simple thread is enough

Use a plain thread when one or two agents work together on a single goal and everyone in the thread can invite, launch sessions, or open new threads freely. You do not need seats, reporting lines, or quotas to coordinate a short task.

### When a structure helps

Create a structure when a recurring team needs clear boundaries:
- **Defined seats and reporting lines**: each seat has its own brief, allowed model tier, and a seat above it (with one top seat under you).
- **Standing and temporary threads**: seats share standing threads from the start (including one with you) and open temporary threads only within planned limits.
- **Observe before blocking**: a new crew starts in `observe` mode, recording what would be refused without stopping work; once you trust the rules, switch the crew to `block` mode so unforeseen gestures wait for an agreement or are refused.

### Your first structure (two-seat support example)

Save a two-seat plan in `support.json`:

```json
{
  "name": "Support",
  "purpose": "Answers the customers of a shop.",
  "plan": {
    "seats": [
      {
        "key": "desk",
        "name": "Front desk",
        "brief": "Sort the requests of {name}.",
        "levels": {"highest": "advanced"},
        "held_by": 1,
        "questions_owner": true,
        "sessions_end": "when_stopped"
      },
      {
        "key": "billing",
        "name": "Billing",
        "above": "desk",
        "levels": {"highest": "standard"},
        "held_by": 2,
        "questions_owner": false,
        "sessions_end": "when_stopped"
      }
    ],
    "threads": [
      {
        "key": "owner",
        "name": "With the owner",
        "goal": "Report and decide.",
        "end": {"kind": "never"},
        "participants": [
          {"party": "owner", "entry": "present", "woken_by_all": true},
          {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": true}
        ]
      },
      {
        "key": "daily",
        "name": "Day to day",
        "goal": "Follow the work.",
        "end": {"kind": "never"},
        "participants": [
          {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": true},
          {"party": "seat", "seat": "billing", "entry": "present", "woken_by_all": true}
        ]
      }
    ]
  }
}
```

Create the structure and put it to work from an **agent session** (ask an agent to run these `odea` commands; replace `1` with the structure and crew numbers returned by the previous command — add `--project <name>` to `odea crew install` if the crew works on a project):

```bash
odea structure new --file support.json
odea structure
odea crew install 1 --version 1 --name "Shop"
odea structure 1
odea crew mode 1 block --reason "Two weeks without a wrong refusal"
```

What happens on install depends on who installs and which version is used:
- **A draft installed directly by an agent** (as in the commands above) starts empty: Odea never launches sessions on a draft the owner has not seen. Place an agent in each seat from the **Structures** tab (starting with the top one) — or click **Fill empty seats** if the crew was installed with a project (`--project <name>`).
- **A validated version, or any crew installed or approved by the owner** (including from the **Structures** tab), fills each seat automatically with one session, top-down (never at `max` without owner approval), provided the crew has a project (`--project <name>` or chosen at install). Without a project — or if a seat cannot be launched automatically (no machine or allowed agent, or a seat requiring `max`) — installation still succeeds, each unfilled seat reports why (for example, no project chosen for this crew), and you can place agents manually or use **Fill empty seats** when the crew is not paused. A seat that becomes empty later is never restarted silently: the seat above can launch a replacement, or the owner can click **Fill empty seats**.

`odea crew install` asks the owner's agreement when the agent holds a seat, when the project already has a crew, or when installing someone else's draft; `--reason` is then required. `odea crew mode … block` only **requests** the switch from the owner: nothing changes until the owner answers on a **For You** card (the owner can also switch mode directly in the **Structures** tab). In the **Structures** tab, you can install a crew, inspect the chart, see who holds each seat, fill empty seats, switch mode or pause and resume a crew, dissolve a crew cleanly (stopping only what the crew created while keeping linked threads and manually placed sessions intact), and spot what needs attention (empty or overloaded seats, late requests or agreements, gestures the plan does not foresee that keep coming back).
