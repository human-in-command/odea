# ADR 0003: Structures, an Optional Organization for Agents That Lasts

- **Date**: 2026-12-22
- **Status**: Accepted, before any code
- **Builds on**: [ADR 0002](0002-frozen-public-contract-between-major-versions.md): the public names of Details, point 7, stay until the next major version
- **Details**: the rules of each decision (objects and properties, closed values, steps, refusals of each point) are in the Details section of [issue #393](https://github.com/human-in-command/odea/issues/393). They are numbered there as "Details, point N".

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
- A rule of a structure never stops the owner. It does not apply to them, or it asks them to confirm in the same gesture. There is one exception: no guest enters the owner's thread (Details, point 4). A chart that is not valid is still not saved: that is a check of the input.
- Odea reads states and dates to decide, never the text of a message.
- Threads, messages and requests are the ones that exist today. There is no new kind of thread.

## Decision

- **Objects.** A structure is made of seats, holds, doors and permanent threads. Each property has one owner and one rule that reads it; a key never changes, a name may. (Details, point 1)
- **The top seat.** Exactly one seat turns to the owner. (Details, point 1)
- **Seat state.** It is computed, never stored: empty, held, or reserved while a launch is under way. A session holds one seat at most. (Details, point 1)
- **Inside and outside.** A session is inside a structure when it holds one of its seats or, going up its chain of launches, reaches one; the sessions a holder launched stay inside after a handoff or the end of their launcher. The owner is neither inside nor outside; a participant of a thread is not inside. (Details, point 2)
- **A seat over time.** A seat is kept while its holder is open or while a handoff of that holder is under way; otherwise it is freed in the same transaction as the event. (Details, point 3)
- **Permanent threads.** The holder of each seat a thread expects is in it. Whoever loses the seat without a successor leaves; Odea never removes the other participants, and never closes a permanent thread for being quiet. (Details, point 4)
- **The owner's thread.** It is the permanent thread where the structure writes to its owner, and no guest ever enters it. (Details, point 4)
- **A door in front of an empty seat.** The request goes to the first held seat above; if nobody is held up to the owner, the door says so. Nothing new is invented. (Details, point 5)
- **One reminder rule.** A request received through a door follows the reminder of unanswered requests, with one gesture added: moving the request up to the first held seat above. One reminder per request and per recipient, ever. (Details, point 6)
- **The request link.** It joins a request received through a door to the thread where the work is done; closing that thread before the answer is refused unless the closing is confirmed. (Details, point 6)
- **Public names.** Each name is published by the step that needs it, and each refusal is a `409` with a way out. (Details, point 7)
- **The chart.** A structure has a chart, which can be copied, and a life, which never is. Inside a chart, things point to each other by key, never by number. (Details, point 9)
- **Figures.** They come from gestures made in Odea only, are computed when read, are never stored, and are shown to the owner only. (Details, point 10)
- **Left out for now.** The items of Details, point 8, are not built; each has its reason there.

## Refused alternatives

- *A key that can be renamed.* Agents keep addresses in their notes; a renamed key breaks them without a word. (Details, point 1)
- *A stored state on the seat.* It would drift from the session that holds it. (Details, point 1)
- *Seats held by an agent (one tool on one project) instead of a session.* A handoff may change the tool, and one agent may run several sessions. (Details, point 1)
- *Every session of the owner is inside.* There would be no outside, and doors would be useless. (Details, point 2)
- *Only the holders are inside.* The sessions they launch would be sent to the door of their own structure. (Details, point 2)
- *A list of members kept by hand.* It would be out of date from the first launch. (Details, point 2)
- *Two holders during a handoff.* Two sessions would answer the same request. (Details, point 3)
- *Free the seat as soon as the session ends.* The seat would look empty at every wake-up and at every handoff. (Details, point 3)
- *Keep the seat for the ended session with no limit.* The structure would show someone who is gone. (Details, point 3)
- *Invite by hand at each change of holder.* This is what a structure is for. (Details, point 4)
- *Every holder in every permanent thread.* Each message would wake everyone. (Details, point 4)
- *Leave the former holder in the thread.* It would be woken for a role it no longer has. (Details, point 4)
- *Refuse the caller as soon as the seat is empty.* The caller must come back, and agents forget, while someone could have answered. (Details, point 5)
- *Keep the request for the next holder.* A request waiting for a seat could wait for days while looking accepted; the invitations that already wait for an agent go to its next session, which may not be the next holder. (Details, point 5)
- *A second rule for structures.* Two clocks would remind twice about the same request. (Details, point 6)
- *Tell the seat above without giving it the request.* It could neither read the thread nor settle the request. (Details, point 6)
- *Move the request without a first reminder.* The session that holds it may only have moved on for a moment. (Details, point 6)
- *Write to the owner at once.* Their attention is the last resort. (Details, point 6)
- *`--role` for the seat.* It already names the session. (Details, point 7)
- *`position`, `post`, `gateway`, `seat:<structure>/<seat>`, two commands `odea structures` and `odea structure`, `structure` as an option of `odea spawn`.* Each is a second name for a thing, or an address that would change, or a word that means something else here. (Details, point 7)
- *A seat as a paid licence.* A seat is never a licence: that is a tool account. (Details, point 7)
- *Copy the whole structure, with its threads.* Messages and names would travel to a place where nobody chose to send them. (Details, point 9)
- *One form for versions, another for models.* What one writes, the other could not read. (Details, point 9)
- *Judge the quality of answers by reading them.* Odea would read the messages, and could be wrong without anyone knowing. (Details, point 10)
- *Store totals.* They would drift from the requests they count. (Details, point 10)
- *Put the figures on the Pulse screen.* Pulse follows a project; a structure belongs to no project. (Details, point 10)

## Consequences

- The first code, the types and pure rules, can start. The words of this page are used as they are in code, screens and texts, with the French words of the glossary.
- Every path that ends a session, and every path that abandons a handoff, must free the seat. A test fails when a new path forgets it.
- The rule of the reminder is written once, with the door as one of its facts.
- Adding an option, a property or a value stays possible at any time. Renaming one waits for the next major version.
- Figures start with the requests received after step 3: older ones have no seat written on them.
- An installation without a structure behaves exactly as before.
