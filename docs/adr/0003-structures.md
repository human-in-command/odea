# ADR 0003: Structures, an Optional Organization for Agents That Lasts

- **Date**: 2026-12-22
- **Status**: Accepted, before any code
- **Builds on**: [ADR 0002](0002-frozen-public-contract-between-major-versions.md): the names below stay until the next major version

## Context

Some work comes back every day: a billing desk, a legal review, a support desk. Sessions carry it, and sessions come and go. When one ends, nobody knows who took over its role. An agent from outside must guess which session to write to. A request accepted at the entrance can be forgotten inside.

A **structure** names the roles, says who holds each one, and gives the outside a fixed address.

Example used on this page: the structure `support` has three seats. *Front desk* turns to the owner. *Billing* and *Legal review* turn to *Front desk*. One door, `door:support/requests`, leads to *Front desk*.

### Not an organization, not a team

| Word | Who is in it | What it is for |
|---|---|---|
| **Organization** | people, its members | accounts, teams, administration |
| **Team** | people of one organization | sharing threads |
| **Structure** | seats, held by the sessions of one person | keeping roles alive when sessions change |

A person is a member of an organization and of a team, never of a structure. A structure gives no access to anything: a session reads exactly what it could read before.

### What always holds

- Without a structure, nothing appears on a screen, in a welcome sheet or in the answer of a command. The only trace is one entry in the options menu, to create the first one.
- A structure belongs to one user. It belongs to no project and no space. Anyone else gets "not found", before any other refusal.
- Only the owner changes a structure, on the screens.
- A rule of a structure never stops the owner. It does not apply to them, or it asks them to confirm in the same gesture. There is one exception: no guest enters the owner's thread (point 4). A chart that is not valid is still not saved: that is a check of the input.
- Odea reads states and dates to decide, never the text of a message.
- Threads, messages and requests are the ones that exist today. There is no new kind of thread.

## Decision

### 1. The objects

Each property has one owner and one rule that reads it. Steps are those of the Structures epic: a property marked with a later step is added by that step.

| Object | Property | Values | Read by |
|---|---|---|---|
| **Structure** | `owner` | one user, never changes | who may see it |
| | `key` | same form as the key of a space, 40 characters at most, unique for the owner, never changes | addresses and the command |
| | `name` | 100 characters at most | display, search by topic |
| | `purpose` | one line, what the structure is for, 300 characters at most | search by topic, display |
| | `state` | `active`, `archived` | every rule: an archived structure applies none |
| | `version` | a number that goes up | two editors never overwrite each other (`stale_version`) |
| **Seat** | `key` | as above, unique in the structure, never changes | addresses of the chart, `--seat` |
| | `name` | 100 characters at most | display; first role of a session launched into the seat |
| | `turns_to` | another seat of the structure, or the owner | the way up |
| | `kind` (step 4) | `single`, `group` | how many sessions may hold it |
| | `maximum`, `highest_level`, `may_launch` (step 4) | a number or none; a level or none; yes or no | the limits at launch |
| **Hold** | `seat`, `session`, `from`, `to` | | who holds the seat now, and who did |
| | `end_reason` | `handed_off`, `session_ended`, `taken_back`, `structure_archived` | who is inside; who gets a seat back |
| **Door** | `key` | as above, unique in the structure, never changes | the address |
| | `seat` | one seat of the structure, of kind `single` | whom the caller reaches |
| | `line` | what the door is for, 200 characters at most | search by topic, refusals |
| | `state` | `open`, `removed` | whether the address answers |
| | `delay` (step 3) | minutes, or none | the reminder |
| **Permanent thread** | `key` | as above, unique in the structure, never changes | the chart, which never holds a thread number |
| | `thread` | in one structure at most | closing |
| | `expects` | seats of the structure | who enters and who leaves |
| | `for_owner` | yes for one thread of the structure at most | the last notice; guests |
| **Door thread** | `thread`, `door` | written once, at opening | the reminder, the request link |
| **Request link** (step 3) | `request`, `inside_thread` | | closing the inside thread |
| **Request status**, which exists today | `seat` (step 3) | the seat its recipient holds when the request reaches it, or none; never rewritten | the way up, the figures |
| | `moved_up_at` (step 3) | a date, or none | the reminder, the figures |
| **Structure model** (step 6) | `owner`, `name`, `chart` | a chart, as defined in point 9 | starting a new structure |

- The top seat is the one that turns to the owner. There is exactly one.
- **The state of a seat is computed, never stored**: `empty`, `held`, and `reserved` while a launch into it is under way (step 4).
- A session holds one seat at most. A liaison session holds none.
- A removed door keeps its threads. Adding the same key again opens it again.
- The seat is written on the status of a request once, when the request reaches a session that holds a seat. A handoff keeps it. The past is not rewritten when a session changes seat.
- A request link has no state of its own: the status of the request says it all.
- The seat has a *name*, the session has a *role*. They are two properties. `odea role` never renames a seat, and giving a seat to an open session does not rename the session.

**Refused**

- *A key that can be renamed.* Agents keep addresses in their notes and briefs: a renamed key breaks them without a word. The name changes freely.
- *A stored state on the seat.* It would drift from the session that holds it.
- *Seats held by an agent (one tool on one project) instead of a session.* A handoff may change the tool, and one agent may run several sessions.

### 2. Who is inside

A session is **inside** a structure when it belongs to the same owner and one of these is true:

1. it holds a seat of the structure;
2. going up its chain of launches, one session holds a seat of the structure, or stopped holding it because it handed off or ended.

Every other session is **outside**. One pure function answers, with these two values.

- The chain follows launches and handoffs at any depth, and stops at a session already met.
- When *Billing* ends, the sessions it launched stay inside and finish their work. When the owner takes the seat back, they are outside.
- A session launched before its launcher took a seat is inside: a structure can be built around work already under way.
- The owner is neither inside nor outside: these rules do not apply to them.

**A participant of a thread is not inside.** Two sessions that already share a thread are never refused in that thread, and that is all it gives. The caller of a door is a participant too: counting it as inside would open the whole structure to it.

**Refused**

- *Every session of the owner is inside.* There would be no outside, and doors would be useless.
- *Only the holders are inside.* The sessions they launch would be sent to the door of their own structure.
- *A list of members kept by hand.* It would be out of date from the first launch.

### 3. A seat over time

One rule: **a seat is kept while its holder is open, or while a handoff of its holder is in the state `launch` or `hibernated`.** Otherwise it is freed. The change is made in the same transaction as the event.

| Event | The seat |
|---|---|
| A handoff is asked, the note is being written | the predecessor holds it |
| The successor arrives, on any tool | passes to the successor (`handed_off`) |
| The predecessor has ended, the successor is still starting | is kept for the successor, and shown as "being handed over" |
| The handoff is abandoned, the predecessor is open | the predecessor holds it |
| The handoff is abandoned, the predecessor has ended | is freed (`session_ended`) |
| The session sleeps | is kept; a message wakes the session, as today |
| The session ends, whatever the path, asleep or not | is freed (`session_ended`) |
| The same conversation is resumed later | is given back if it is still empty and the last hold ended with `session_ended` |
| The owner takes the seat back | is freed (`taken_back`); the session goes on |
| The structure is archived | every seat is freed (`structure_archived`) |

A sleeping session is stored as ended. Code that frees seats must therefore read the handoff, not only the end date.

Nobody holds the seat: the seat stays in the chart, shown first. The way up skips it, and its doors follow point 5. Odea launches nobody by itself.

**Refused**

- *Two holders during a handoff.* Two sessions would answer the same request.
- *Free the seat as soon as the session ends.* A seat would look empty at every wake-up and at every handoff.
- *Keep the seat for the session that ended, with no limit.* The structure would show someone who is gone.

### 4. Permanent threads

One rule: **the holder of every seat a permanent thread expects is in that thread.** It is applied when a seat is taken or freed, and when the owner changes the seats a thread expects.

- Whoever takes the seat enters, with the whole history. A handoff already moves the threads: nothing is done twice.
- Whoever loses the seat without a successor leaves, even if they were there before taking it. The usual line says so.
- Other participants are invited and leave as today. Odea never removes them.
- A permanent thread is not closed or archived for being quiet.
- An agent that closes one is refused with `structure_thread_kept`. The owner is asked to confirm: the thread then closes and leaves the structure.
- Archiving the structure gives its threads back their ordinary life.

**The owner's thread** is the permanent thread where the structure writes to its owner. It expects the top seat at first. Creating the structure opens it. If the owner closes it, Odea opens a new one the next time it has something to write there.

**No guest enters the owner's thread.** A guest there would read the life of the whole structure. Creating a guest access, or approving one that an agent proposed, is refused with `structure_no_guest`, for the owner too, and another thread is offered for the guest. A thread that already has a guest cannot become the owner's thread.

**Refused**

- *Invite by hand at each change of holder.* This is what a structure is for.
- *Every holder in every permanent thread.* Each message would wake everyone.
- *Leave the former holder in the thread.* It would be woken for a role it no longer has.

### 5. A door in front of an empty seat

**Nothing new is invented: the request falls back on what Odea already does.** Two cases:

1. **Someone is there, higher up.** The door opens an ordinary thread, with an ordinary request, to the session that holds the first held seat going up. *Billing* is empty: a door in front of it reaches *Front desk*. The reminder is the one of point 6. The answer to the caller names the seat it reached.
2. **Nobody is there, up to the owner.** The door opens nothing and says so, with `structure_door_empty`, as Odea already does for a session that has ended. It lists the other doors that lead to someone. If there is none, the structure steps aside: `structure_use_door` no longer applies, and the caller writes to any session as if there were no structure.

- "Held" includes a session that sleeps or is being handed over.
- The seat above answers, invites the right session, or fills the empty seat.
- An outside agent never writes to the owner through a door. The structure shows the empty seat.

**Refused**

- *Refuse the caller as soon as the seat is empty.* The caller must remember to come back, and agents forget, while someone could have answered.
- *Keep the request for the next holder.* A request that waits for a seat would be a new kind of request, and could wait for days while looking accepted. The invitations that already wait for an agent do not help: they go to the next session of that agent, which may not be the next holder.

### 6. One reminder rule

A request received through a door follows the rule of the reminder of unanswered requests, in the same function. The rule gains one gesture, **moving the request up**: the first held seat going up receives it and enters the thread. The status of the first recipient stays, marked with the date the request moved up: it owes nothing more, and the history says who had it.

| Situation | Any request | Request received through a door |
|---|---|---|
| The session that holds it is at rest past the delay, and has not replied | that session is reminded, once | the same |
| The same delay passes again after the reminder | nothing | the request moves up, from the seat above |
| Its session has ended and has no successor | the requester is told | the requester is told, and the request moves up at once |
| No seat is held up to the owner | | one message in the owner's thread, once |
| The session works, sleeps, waits for the owner's answer or for credit | nobody; the clock stops | the same |

- The way up starts at the seat above the one written on the status. When the session no longer holds that seat, it starts at the seat itself: a new holder comes first.
- A session that receives a request this way is reminded in turn: the rule starts again with it. It only goes up, so it ends.
- One reminder per request and per recipient, ever.
- The delay is the general one, or the delay of the door. A duration announced with `odea status <n> in_progress --eta <minutes>` replaces it.

**The request link** joins a request received through a door to the thread where the work is done. Closing that thread before the request is answered is refused with `structure_answer_pending`: answer first, or close with `--confirm`, which leaves a trace. One step only: a link never leads to another link.

**Refused**

- *A second rule for structures.* Two clocks would remind twice about the same request.
- *Tell the seat above without giving it the request.* It could neither read the thread nor settle the request.
- *Move the request without a first reminder.* The session that holds it may only have moved on for a moment.
- *Write to the owner at once.* Their attention is the last resort.

### 7. The public names

These names are part of the public contract. Each one is published by the step that needs it, not before.

| Name | Where | Step |
|---|---|---|
| `odea structure`, `odea structure <key>` | command, read only: the list, then one structure | 2 |
| `door:<structure>/<door>` | address, for `odea open --with` | 2 |
| `GET /api/v3/structures`, `GET /api/v3/structures/{structure_id}` | the two reads of the command | 2 |
| `--for-request <n>` | option of `odea open` and `odea request`: the request link | 3 |
| `--seat <key>` | option of `odea spawn`; the structure is the one of the caller | 4 |

| Refusal (`409`) | When | Way out |
|---|---|---|
| `structure_thread_kept` | closing a permanent thread | ask the owner; the owner confirms |
| `structure_no_guest` | a guest in the owner's thread | another thread |
| `structure_door_empty` | no seat is held behind the door, up to the owner | another door; without one, any session, as without a structure |
| `structure_use_door` | an outside agent writes to a holder directly | the doors, with the command to run |
| `structure_answer_pending` | closing the inside thread before the answer | answer, or `--confirm` |
| `structure_seat_taken` | the seat is held or reserved | its holder is named |
| `structure_seat_limit` | a limit of the seat is reached | the seat above, or an announced duration; the owner confirms |

- `structure_use_door` applies only when one door of the structure leads to someone: a refusal always offers a way.
- An unknown door, someone else's door and an archived structure give the same `not_found`.
- Existing answers gain optional fields, absent without a structure: `seat` for the session itself and for the author of a message, `doors` where agents look for someone, `door` on a thread opened through one.
- The screens use `/api/v3/ui/structures`. These routes and the refusal `structure_invalid` stay internal. They are named again if an agent may one day propose a change.

**Refused**

- *`--role` for the seat.* It already names the session.
- *`position`.* Longer, and already used for the order of things. *`post`* once meant a machine. A **seat** here is never a paid licence: that is a **tool account**.
- *`gateway` for the door.* A gateway lets in a guest who has no account; a door leads an agent to a seat.
- *`seat:<structure>/<seat>` as the address.* The address would change each time another seat takes over the entrance.
- *Two commands, `odea structures` and `odea structure`.* Two names for one thing.
- *`structure` as an option of `odea spawn`.* A session holds one seat: its structure is known.

### 8. Left out for now

| Left out | Why |
|---|---|
| Drawing who delegates to whom | launches are already recorded and shown; a drawn link could say something else |
| A seat that only watches the others | the signals of a structure come from facts, with no session to pay for |
| A separate seat to maintain the structure | the owner changes it; the top seat speaks for it |
| Doors for guests | a guest has a gateway, for one thread; opening a structure to strangers needs its own security study |
| A command to put a request off | the announced duration does it, with a date |
| A door that leads to a group | someone must own the answer |
| A structure inside a structure, a session with two seats | no need seen; each would make the way up ambiguous |
| A structure owned by a team | a team owns no session; opening one door to a team comes in step 6 |
| Launching someone into an empty seat automatically | a launch costs credit: someone decides it |
| A grade for a structure, a ranking of sessions | a grade hides what to fix; sessions pass, seats stay |
| The cost of a structure in tokens | the Usage screen answers it; adding it here later breaks nothing |

### 9. The chart, and what can be copied

A structure has two parts, kept apart from the first migration.

| Part | What it holds | Copied |
|---|---|---|
| **Chart** | purpose; seats, who they turn to and their limits; doors; permanent threads with their subject, goal and expected seats | yes |
| **Life** | who holds the seats, thread numbers, messages, requests, figures | never |

- Inside a chart, one thing points to another **by its key, never by a number**. A chart therefore means the same in another structure, and on another installation.
- The chart has **one text form**. Versions, models, proposals of agents and copying from one place to another all use it. It becomes a public name with the step that publishes it (step 6).
- A structure started from a chart has empty seats and new threads. Nothing is launched. The copy is free: changing it does not touch the original.
- Steps 1 to 5 build none of this. They only keep the two parts apart.

**Refused**

- *Copy the whole structure, with its threads.* Messages and names would travel to a place where nobody chose to send them.
- *One form for versions, another for models.* What one writes, the other could not read.

### 10. The figures of a structure

They answer two questions: does the structure work well, and which seats are asked the most. They come from **gestures made in Odea** only: requests, answers, handoffs, launches, refusals and their dates. The text of a message is never read.

| About | Figures |
|---|---|
| The structure, and each door | requests received, answered, still open; usual time to answer; requests that moved up |
| Each seat | requests received, answered, still open; usual time to answer; requests that moved up; handoffs; time spent empty; sessions launched |
| Refusals | agents sent to a door, by seat they aimed at; doors that led to nobody |

- One pure function computes them when they are read. No total is stored.
- A request counts for the seat written on its status. The seats of a structure can therefore add up to more than its doors received: one question from outside may need three seats.
- The usual time is the median, from the arrival of a request to its answer. Under five answers, the screen says "not enough yet" instead of a figure.
- The period is one of a closed list, `7d` or `30d`, and is compared with the one before.
- Seats are compared with each other, never the sessions that hold them. There is no overall grade.
- They are shown on the structure (step 5), to the owner only. They are not part of the public contract for now.

**Refused**

- *Judge the quality of answers by reading them.* Odea would read the messages, and could be wrong without anyone knowing.
- *Store totals.* They would drift from the requests they count.
- *Put these figures on the Pulse screen.* Pulse follows a project; a structure belongs to no project.

## Consequences

- The first code, the types and pure rules, can start. The words of this page are used as they are in code, screens and texts, with the French words of the glossary.
- Every path that ends a session, and every path that abandons a handoff, must free the seat. A test fails when a new path forgets it.
- The rule of the reminder is written once, with the door as one of its facts.
- Adding an option, a property or a value stays possible at any time. Renaming one waits for the next major version.
- Figures start with the requests received after step 3: older ones have no seat written on them.
- An installation without a structure behaves exactly as before.
