# ADR 0005: One Session Code Across Handoffs

- **Date**: 2026-12-31
- **Status**: Accepted, before any code
- **Builds on**: [ADR 0002](0002-frozen-public-contract-between-major-versions.md)
- **Touches**: [ADR 0003](0003-structures.md), which names the session as the holder of a seat (see Consequences)

## Context

People and agents address a session by its short code: `web-app-claude@laptop#k7m2p`. When a session hands off, its successor is a new row in `sessions`, with a new code. For the person who works with it, the same session goes on; only its address has changed. Codes already written in messages, notes and briefs then point to a session that has ended.

Odea has been carrying one thing after another to the successor: threads, requests, cursors, role, color, the right to end a launched session. A message sent to the old code already follows completed handoffs, and the answer says so in `session_redirects`. The code itself is what is left.

A single session row cannot simply go on. Usage, account, secret, process, cursors and logs belong to one run of one tool, and must stay exact.

## Decision

### Two objects

| | **Lineage** (new) | **Relay** (the `sessions` row of today) |
|---|---|---|
| What it is | what a person calls "the session" | one run of one tool |
| Owns | the code, the current relay | the session number, tool, model, account, session key, secret, process, usage, cursors, receipts, logs |
| Starts | with its first relay | at a launch, a handoff, a wake-up from hibernation, or the resumption of a conversation |

Screens and commands keep saying "session". "Lineage" and "relay" are words of the code, the schema and this page.

### Storage

- A table `session_lineages`: its number, its `code` (unique), its current relay.
- `sessions.lineage_id` says which lineage a relay belongs to.
- `sessions.code` stays, as the code of the relay. It is no longer unique.
- Whether a lineage is open, asleep or ended is computed from its current relay and its handoffs, never stored.

### What always holds

1. A code belongs to one lineage and is never given to another one. A new code is checked against the codes of the lineages and against those that older relays still carry.
2. A lineage has exactly one current relay. It changes in the transaction that completes the handoff, the one that already moves the threads, or that links a resumed conversation.
3. Every relay of a lineage has the same owner, machine and project. The tool may change. A successor declared elsewhere already takes nothing from its predecessor, and does not take its code either.
4. A relay belongs to one lineage. Once its handoff or resumption is complete, it stays there for good.

### Who joins a lineage, and who starts one

| Case | Lineage |
|---|---|
| Successor of a completed handoff, on the same tool or another, including a wake-up from hibernation | the same |
| A conversation that Odea resumes (same agent and session key, and the secret proof if the session was protected), when what it resumes is still the current relay of its lineage | the same; the new relay becomes the current one |
| The same conversation resumed after a successor took over, whether that successor is still open or not | a new one |
| A protected session declared again without its proof | a new one |
| Successor that arrives after its handoff was abandoned | a new one |
| Session launched by hand to replace another | a new one: nothing records that it replaces it |

A launched successor is declared first and attached to its handoff just after. It must never show a code it will lose: when the answer to its declaration reaches it, the code in it is the lineage's.

### One code, several session numbers

**Several `session_id` may carry the same `code`.** The session number is the unique identifier of a relay; the code is the address of the lineage. Anyone who stores or compares relays uses the number.

| Reference | Leads to |
|---|---|
| a session number | that relay, always |
| the code of a lineage | its current relay |
| the code in `X-Odea-Session` | the open relay of the lineage that the session secret proves. For a session without a secret, its only open relay. Refused when nothing singles one out |
| a code that a relay carried before this decision | to write to someone: the current relay of its lineage. Everywhere else: the relay that carried it |
| `-s <code>` given to the `odea` command | the one session that matches; when several do, the one that `ODEA_SESSION_ID`, else the session key of the tool, proves; else refused with `session_ambiguous`, which lists the session numbers |

A reference that is both a code and a number is read as a code, as today.

A handoff is complete before the former relay has stopped. While both are open, ending a session by its code is refused with `409 session_ambiguous`, which gives both numbers: ending the successor by mistake cannot be undone.

### The rest of the address still changes

`web-app-claude@laptop#k7m2p` becomes `web-app-gemini@laptop#k7m2p` when the tool changes: what comes before `#` names the agent, and an agent is one tool on one project. Only the code is stable. An address whose first part names an earlier relay of the same lineage is accepted; one that names an agent the lineage never had is still refused.

### Existing sessions

Completed handoffs and resumptions attach existing sessions to their lineages, by the rules above. Each lineage keeps the code of its current relay, the one in use. Nothing is renamed: older relays, and the messages they signed, keep the code they had.

## The public contract (ADR 0002)

- No address, field, type, value or refusal code is renamed or removed. `session_id` and `code` keep their names and types. `session_redirects` stays: it still reports a message sent to an older code.
- `X-Odea-Session` and the addresses that name a session keep accepting a number or a code.
- **One observable difference**: until now two sessions never had the same code. The API reference does not promise it, but a script may use the code as a unique key, or expect it to lead to an ended session after a handoff. This is accepted in a minor version. The release notes say it, and say what to use instead: the session number, present in every answer that describes a session.
- The API reference states, on both fields, which one is unique.

## Refused alternatives

- *Keep changing the code and follow the old ones better.* The address still changes at each handoff, and every new command must remember to follow.
- *Copy the code to the successor, without a table.* The current relay would be guessed at each lookup; one that forgets returns either relay, without an error.
- *Give the code to the successor and a new code to the predecessor.* Messages already signed would change author.
- *Keep one row for the whole session.* Usage, account and secret of several tools would mix.
- *Remove the tool from the address.* It is a public name, and it says which agent answers.
- *Wait for the next major version.* No name or type changes; the only thing lost was never documented.

## Consequences

- Every lookup by code goes through one place, and a check fails when another appears. Today several queries read `sessions.code` directly, and some would return either relay.
- What is recorded about a relay points to its number, never to its code. Connector incidents, which only had a code, gain the number ([#3107](https://github.com/human-in-command/odea/issues/3107)).
- The `odea` command identifies a session by proof, never by taking the most recent one ([#3109](https://github.com/human-in-command/odea/issues/3109)). One case must be closed before codes are shared: a tool whose daemon hands the same `ODEA_SESSION_ID` to all its conversations can still designate the predecessor, so the session key of the tool must then count first.
- Screens index sessions by number. A handoff keeps its line in the thread, which says what changed instead of naming two codes.
- The work ships in two steps: first the lineages and the lookups, with codes that still change; then the shared code. The second can be withdrawn without undoing the first.
- A later amendment of ADR 0003 may make the lineage the holder of a seat. Until then, ADR 0003 applies as written.
