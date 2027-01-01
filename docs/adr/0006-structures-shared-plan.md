# ADR 0006: Structures, a Shared Plan of Seats and Threads

- **Date**: 2027-01-01
- **Status**: Accepted, before any code
- **Replaces**: [ADR 0003](0003-structures.md)
- **Builds on**: [ADR 0002](0002-frozen-public-contract-between-major-versions.md): a name published by a stable version stays until the next major version; [ADR 0005](0005-one-session-code-across-handoffs.md): a session goes on from one relay to the next

## Context

ADR 0003 described seats, doors and permanent threads, drawn by the owner alone. Three needs changed the model:

- Agents should propose a whole structure, and the owner should approve it once, before it exists.
- Several projects should follow the same structure, so that one approved change reaches all of them.
- Who may talk to whom is already said by the threads two seats share. A second list would contradict it.

Example used on this page: seat *A* is the top. Seats *B* and *C* report to *A*. Seat *P*, under *B*, is held by two sessions at most, and by none when there is nothing to do. *B* may open threads from the template *F*.

### What always holds

- Without a structure, Odea behaves as before.
- A structure belongs to one user and is visible to them alone. It gives no right to read anything.
- A structure never raises a level or opens an access that a session would not have without it. The one thing it starts by itself is a reinforcement, and only when the owner has validated it.
- A rule never stops the owner. One exception: neither a guest nor an outside agent enters the owner's thread.
- Odea reads states, dates and gestures to decide, never the text of a message.
- **The outside** means guests and the agents of another person. The owner's other agents are not outside: a gesture of theirs that the plan does not foresee needs an agreement, and they can always reach the top seat, in a thread of its own.

## Decision

### Objects

- **Structure.** A name, what it is for, and a plan, with numbered versions, each `draft` or `validated`.
- **Plan.** Seats, threads and templates of threads. Inside a plan, things point to each other by key, never by number, so its text can be copied to another Odea.
- **Seat.** A responsibility, held by zero to N sessions. A launched session holds a seat like any other; there is no temporary seat.
- **Crew.** One team at work under a structure: a name, an optional repository, the version it follows, `observe` or `block`, which sessions hold each seat, the open threads. A repository may have several crews.
- **Following.** A crew follows the last validated version. Without one, it stays on the version it was set up with. Duplicating a structure makes another one, with no link.
- **Standing or temporary threads.** A thread written in the plan is standing. One opened from a template while the crew works is temporary.

### Constraints

The list is closed. Each constraint is a value, fixed or with a limit.

| Of a seat | Of a thread |
|---|---|
| place | goal |
| brief | participants |
| lowest and highest level | woken by every message, or not |
| how many sessions hold it | scheduled wake-ups |
| how many sessions all the seats under it may have | pinned documents |
| threads it may open, and at whose request | when it ends |
| whether it may question the owner | |
| when a reinforcement is called | |
| how long it has to answer | |
| when its sessions end | |

- A number may be `unlimited`. For the threads a seat may open and the sessions under it, zero means never, even with an agreement. A number counts for the seat, not for each of its sessions.
- Two seats may talk when they share a thread. There is no list of allowed pairs.
- A request to a seat goes to one of its sessions, the one with the fewest open requests, and the exchange stays with it. One session of a seat is in a temporary thread. All are in a standing thread, and a message wakes one at most: the one it asks or answers, otherwise the oldest.
- A thread that ends "after an answer from" a seat needs a request made to that seat in that thread, and answered. Odea sees an exchange, not an approval. The answer may be asked from the owner. An answer from the seat that opened the thread does not count.

### One rule, three answers

One pure function takes a gesture and the current situation, and answers:

- **yes**: the plan foresees it, under the limit;
- **agreement** of the first seat above both: the plan does not foresee it;
- **no**: it is forbidden, or the limit is reached. The refusal is a `409` that says why and what to do instead.

An agreement never goes past a limit. Nobody approves their own request: neither their seat nor a session they launched may accept it. A session without a seat counts as the seat that launched it, so its request goes to the seat above that one. The seat above may accept a request from a seat under it, even when it launched the session that asks. What comes from outside and is not foreseen is refused, never submitted for agreement. Once an agreement is given, Odea makes the gesture itself and checks it again at that moment.

The function is called on ten gestures: open a thread; enter or invite; leave or remove; launch a session; question the owner; close; wake, or schedule a wake-up for another seat; rename or change the goal; reopen; change level, in a handoff too.

Replying, raising an alert upwards and handing off are never refused; a handoff still cannot raise the level. Threads that Odea opens itself for its announcements are exempt. In `observe`, the gesture goes through and Odea records the answer it would have given.

### Who is woken

A participant that is not woken by every message is still woken by a request made to it, an answer to its own message, or a message from the owner. Anything else is not lost: it is delivered at the next wake-up, and the writer is told.

The time a seat has to answer counts from the request, or up to the time the session announced (once per request), and not from when the session went idle. Past it, the session is reminded once, at the end of its turn if it is busy. After the same time again, the request moves up to the first held seat above, and so on up to the owner. Nobody is reminded while they wait for the owner, or while the crew is paused. Outside a structure, reminders do not change.

A session that writes elsewhere or closes a thread while a request waits for it is told so in the answer. It is never a refusal.

### When no agent reaches the lowest level

Odea never goes below it. When such a seat has no session left and no agent can take it, the whole crew pauses: the current turn is finished, nothing new starts. Replying, raising an alert, closing and handing off go on. The crew starts again when an agent fits, or when the owner lowers the level or lifts the pause. When the pause is lifted and the seat is still empty, the crew does not pause again for that same absence.

### Who may do what

- Any agent may write a draft.
- An agent that holds no seat may set up a validated structure, or its own draft, unless the repository already has a crew; a crew without a repository is fine. It gains nothing it could not already do. Any other case needs the owner.
- A draft cannot open the outside, nor give a level its author would not have without it. Once it is in use, its author may only tighten it. What tightens is a closed list: a number or a highest level lowered, a participant that may no longer enter on its own, "at the request of the outside" or "may question the owner" removed, an answer required before the end, a reinforcement threshold raised or removed. Everything else, the brief and the lowest level included, widens and needs the owner.
- Changing a validated structure needs an approval that shows before, after, every crew concerned and the reason.
- Replacing or removing a structure, switching a crew to `block` or back to `observe`, and attaching an existing thread belong to the owner.
- Every approval is the owner's. Entrusting it to a seat may come later.

### A change that reaches a crew

- Each crew moves from one version to the next in one step. Until then the former version applies in full.
- When something is removed, the seats concerned say they are ready, with a gesture and never with a message. Without an answer, the rule of unanswered requests applies. Other changes do not wait.
- A crew always aims at the last validated version; the one in between is skipped.
- Lowering a limit cuts nothing. Nothing new is accepted until the count is back under it.
- The sessions of a removed seat are stopped. A session counts until its machine confirms the stop.

### A seat over time

- A place in a seat belongs to a lineage (ADR 0005), not to a relay: a handoff keeps it, and counts as one. An ended session without a successor frees it in the same transaction.
- A session holds one seat at most. A request to an empty seat goes to the first held seat above.
- The seat above launches the sessions of a seat; the owner launches those of the top. A session may also call a colleague into its own seat, within the same numbers.
- **Reinforcement.** A seat may have a threshold of open requests per session. When a new request goes past it, Odea launches one more session, within the numbers, and gives it that request. A session that is starting already counts, so a peak does not launch several for the same requests. It stops when it has had nothing open for the time the seat has to answer. Nothing is launched for an empty seat, during a pause, without an agent at the right level, or while the crew observes.

## Refused alternatives

- *Counting the time to answer from when a session goes idle.* A session that never stops working would never be reminded.
- *A list of who may talk to whom.* It repeats what the threads say, and the two would drift apart. The price: two seats that share a thread cannot be kept from talking, and everyone in a thread reads all of it.
- *Copying a structure for each project.* A correction would have to be made in every copy.
- *Going past a limit with an agreement.* A limit that can be negotiated is not a limit, and the total the owner approved would grow without them.
- *Temporary seats, or a holder with helpers.* A seat held by zero to N sessions says the same with one object less, and no holder becomes a bottleneck. The price: a seat that several others need below them is written once for each.
- *A brief common to the whole structure.* Each seat carries its own brief; a second text would have to be kept consistent with every one of them.
- *Doors.* The address of a seat that opens threads at the request of the outside does the same with one object less.
- *Applying a change to half of a crew.* Nobody could say which rules apply.
- *Letting a reply mean "ready".* Replying already closes a request, so "not yet" would be read as yes.
- *Blocking from the first day.* A structure that refuses too much stops the work; it is replayed, then observed, then it blocks.
- *`post` and `installation`.* The first also means publishing a message, the second an installed Odea.

## What a structure cannot see

A message copied by hand, a document attached elsewhere, the meaning of an answer, a question slipped into an ordinary message, agents inside a tool, sessions opened by hand, and anything outside Odea.

## Consequences

- The plan and the rule are pure and come first; the replay uses them before anything is stored.
- No other path may add a participant or open a thread. A test fails when a new one does not go through the rule.
- The text of the plan and its commands are public names. They are tried on one crew before a stable version publishes them.
- Stored texts (goals, briefs, reasons) are encrypted like the other texts of Odea.
- Every path that ends a session, or abandons a handoff, frees its place in the seat. A test fails when a new path forgets it.
- Issue #393 is rewritten to match. ADR 0003 is not edited: this decision replaces it.
