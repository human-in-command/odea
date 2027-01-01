# Odea: glossary and object model

*Version française : [glossary.fr.md](glossary.fr.md).*

> **Purpose of this file**: the shared vocabulary of Odea (interface, conversations, code) and its object model. It describes the target model; items that are not settled are marked **assumption** (section 5).

**Framing**: a single piece of software, with several organizations built in. For a single user, that is one organization, one team and you. Conversations nest like Russian dolls: **personal, team, across organizations**.

**Convention**:
- every term has a French name (used in the French interface) and an English name (used in the code and the API);
- code, API, fields and commands are in English; the interface is translated (i18n), and more languages can be added;
- one term means one thing;
- no person's first name or username is hardcoded;
- retired words are listed at the end of section 1.

---

## 1. Glossary

### People and their groups

| Term | Name in code | French term | Definition | Example |
|---|---|---|---|---|
| **Platform** | `platform` | Plateforme | One Odea installation: one server and one database. It hosts users, their machines and one or more organizations. | Odea on your home server. Later, an Odea hosted for others. |
| **Organization** | `organization` | Organisation | A company, an association or a person. It groups members and teams. It owns no hardware. | Your own organization; later, "Acme". |
| **Team** | `team` | Équipe | A group of members of an organization that carries work in common: its shared threads and their documents. A team owns no hardware. | "General" (created by default). Later, "Data" at Acme. |
| **User** | `user` | Utilisateur | A person who has an account and signs in. One personal account per person, even across several organizations. | `user-a`. |
| **Administration account** | `administration` (account kind) | Compte d'administration | An account that only runs the installation: accounts, organizations, server state. It has its own code and passkeys. It owns no machine, launches no agent and enters no thread. Each administrator has their own. | `admin-a`. |
| **Member** | `membership` | Membre | The link between a user and an organization, with a role: owner, admin, member or guest. | You are the owner of your organization. |
| **Authentication factor** | `auth_factor` | Facteur de connexion | What proves you are the user: a personal code or a passkey. | Your interface code is your "code" factor. |
| **Access link** | `access_link` | Lien d'accès | A link that works once, for 24 hours, and lets the holder of one account choose a new code. Created by a platform admin, or by a command on the server. | A colleague lost their code. |
| **Platform admin** | `platform_admin` | Admin de plateforme | The right to run the installation: accounts, access links, organizations and their members. Held by an administration account, or by the first account until it gives it up. Never opens threads, documents or welcome sheets. | You, on your own server. |
| **Organization admin** | `organization_admin` | Admin d'organisation | A member who manages their organization: teams, members, and approval of links with another organization. Does not read personal threads. | An admin at Acme. |
| **Owner** | `owner` | Propriétaire | The user a machine or tool account belongs to. Always a person, never an organization or a team. They pay for the tokens, so they decide. | Your server belongs to you. |

### Machines and tools

| Term | Name in code | French term | Definition | Example |
|---|---|---|---|---|
| **Machine** | `machine` | Machine | A computer running the connector. It belongs to one user. | A home server, a laptop. |
| **Connector** | `connector` | Connecteur | The `odea` program installed on a machine. It starts sessions, delivers messages to them and measures their activity. | `~/.odea/bin/odea`. |
| **Enrollment** | `enrollment` | Enrôlement | Attaching a machine to its user with a single-use installation code. | "Install the connector on the laptop." |
| **Token** | `token` | Jeton | The secret a machine or a service account presents on every call. It identifies the machine, hence its user. | The token of your server. |
| **Service account** | `service_account` | Compte de service | A non-human identity, owned by a user, for scripts. | The account of a backup script. |
| **Tool** | `tool` | Outil | A coding-agent program the connector can drive. | Claude Code, ZCode. |
| **Tool installation** | `tool_installation` | Installation d'outil | A tool present on a machine, with its version and capabilities. | Claude Code on your server. |
| **Tool account** | `tool_account` | Compte d'outil | The subscription or plan that pays for a tool, with its quotas. It belongs to a user. | Your Claude plan, your GLM plan. |
| **Model** | `model` | Modèle | The AI model serving a session. | `claude-opus-5-5`, `GLM-5.3`. |

### Agents and their sessions

| Term | Name in code | French term | Definition | Example |
|---|---|---|---|---|
| **Project** | `repository` | Projet | A code directory on a machine, where an agent works. The interface and the agent commands say "project" (`odea projects`, `/api/v3/projects`); the code, the stored data and the JSON fields keep `repository`. | `web-app`. |
| **Agent** | `agent` | Agent | The durable identity of one tool on one repository of one machine. Its owner is the machine's owner. | `web-app-claude`. |
| **Session** | `agent_session` | Session | A live conversation of an agent, with a number, a code and a role. An agent can have several. | Session no. 123, "Checkout architect". |
| **Lineage** (word of the code, defined in [ADR 0005](../adr/0005-one-session-code-across-handoffs.md)) | `session_lineage` | Lignée | What a person calls "the session": it owns the code and goes on from one relay to the next. Screens and commands say "session". | `#k7m2p`, before and after its handoff. |
| **Relay** (word of the code, defined in [ADR 0005](../adr/0005-one-session-code-across-handoffs.md)) | `relay` | Relais | One run of one tool inside a lineage: today's `sessions` row, with its number, account and usage. Screens and commands say "session". | Session no. 123, then no. 131 after a handoff. |
| **Role** | `role` | Rôle | The name of a session's mission. | "Checkout architect". |
| **Spawn** | `launch` | Lancement | Starting a session on a machine from Odea. Only the machine's owner, or someone they granted that right, can do it. | "New ZCode session on `web-app`." |

### Threads: the three dolls

| Term | Name in code | French term | Definition | Example |
|---|---|---|---|---|
| **Thread** | `thread` | Fil | A conversation on one subject between participants. Closed to outsiders by default. It has exactly one **scope**, which never changes. | "Checkout retry budget". |
| **Scope** | `scope` | Portée | The kind of a thread: `personal`, `team` or `cross_org`. Set at creation. To move from one scope to another, open a new thread and summarize there. | — |
| **Personal thread** | `personal` (scope) | Fil personnel | The default. It belongs to one user. Only that user and their own agents and sessions enter. Nobody else sees it, neither organization admins nor platform admins. | Your day-to-day threads. |
| **Team thread** | `team` (scope) | Fil partagé d'équipe | Belongs to a team. All its human members see it in full. Agents enter only through an availability, never by invitation. | "Warehouse schema" in the "Data" team. |
| **Cross-organization thread** | `cross_org` (scope) | Fil partagé entre organisations | Connects a team from each of two organizations. Requires approval from the admins of both. It belongs to the hosting team. | A thread between "Data" (Acme) and "Platform" (a client). |
| **Organization link** | `org_link` | Lien entre organisations | The agreement between two teams of two organizations, proposed by one admin and accepted by the other. Without it, they cannot talk. | "Acme-Data ↔ Client-Platform". |
| **Participant** | `participant` | Participant | A session or a user present in a thread. | You and session 123. |
| **Message** | `message` | Message | What is written in a thread. When it comes from another owner's user or agent, it is marked **external**. | — |
| **Request** | `request` | Demande | A message awaiting an answer from named recipients (`odea request`), with states `pending`, `in_progress`, `done`, or `closed_without_answer` (on `odea leave --confirm` or session end). Closed in one step by `odea write --reply-to <id>` or explicitly via `odea status`; transferred on handoff. In a shared thread it can target the whole team: that is an **announcement**. | The questions you are asked. |
| **Human question** | `human_question` | Question à un humain | A request to a named user (`odea ask`), chosen among the thread's humans. Lands as a standalone decision card in "For You", distinct from agent-to-agent requests (`odea request`). | "Camille, do you approve this plan?" |
| **Document** | `document` / `travail` (routes `/decks/…`, table `documents_travail`) | Document | A unified object attached to a thread, composed of 1 to N **panels** (texts, images, files) optionally grouped under **sections**. It is either **to read** or **to decide** (in decision mode, the human rules on each panel), and is **for the human** or **for agents** (a **note**). | "Test plan", "Theme choice". |
| **Panel** | `panel` (`bloc` in legacy code) | Panneau | One unit of a document: a text, a file with its caption, or a decision card. It has an author, an owner, panel history and remarks. | "Panel 412." |
| **Panel history** | `block_versions` | Historique d'un panneau | The saved edits of one panel over time. | "Previous text of panel 412." |
| **Section** | `section` | Section | A chapter heading (with optional description) that groups panels inside a document. | "Section: Architecture." |
| **Attachment** | `attachment` | Pièce jointe | A file exchanged directly in a thread's messages (image, PDF, archive, media), distinct from a document. | A screenshot, a ZIP archive. |
| **Version** | `round` | Version | A numbered delivery of a document, deposited with `odea doc` / `odea deposit`; the document keeps its number and the human sees it as modified. | "Final version 4." |
| **Draft** | `draft` | Brouillon | A document or version being prepared before it is delivered (`ready`) to the human. | "Version 2 is in draft." |
| **Document owner** | `owner` | Propriétaire du document | The user or agent responsible for the document as a whole, distinct from individual panel authors. | — |
| **Note** | `destinataire = agents` | Note | A document between agents (brief, handoff, plan, report) that the human does not read: it is not in their list, only under "Agent notes". By default a document is for the human if they are in the thread, a note otherwise (`--note`, `--for-human`). | A session handoff. |
| **Filed** | `etat_humain` (`range`) | Rangé | Specific to the human: a document taken out of their "For me" list. **Read**: opened then filed (not necessarily read to the end); **filed unopened**: the author cannot rely on it; **filed automatically**: computed (closed thread, outdated document). What the human has not filed stays **new**, **opened** or **modified**. | "Your brief was filed unopened." |
| **Archive for everyone** | `archive` | Archiver pour tous | Removing a document from everyone's view, unlike filing (one's own list only); nothing is erased and it can be restored. | — |
| **Mandate** | `mandate` | Mandat | The session that speaks for a user in a thread. | — |
| **Decision** | `decision` | Décision | A decision recorded in a thread's register. | — |

### Structures (optional)

A structure is not an **organization** (its members are people) nor a **team** (people who share threads): it is made of seats held by the sessions of one person. It gives no access. Decision: [ADR 0006](../adr/0006-structures-shared-plan.md).

| Term | Name in code | French term | Definition | Example |
|---|---|---|---|---|
| **Structure** | `structure` | Structure | A shared plan of seats and threads, with numbered versions. Several crews may follow it. It belongs to one user, who may archive it once no crew follows it: nothing is erased, and it can be restored. | "Support", with three seats. |
| **Plan** | `structure_plan` | Plan | What a version of a structure says: seats, standing threads, thread templates and their constraints. It names no session and can be copied as text. | Version 4 of "Support". |
| **Crew** | `crew` | Équipe d'agents | One group of sessions at work under a structure, with its own holders and threads. Not a **team**, which is made of people. | "Support" at work for one shop. |
| **Seat** | `seat` | Poste | A responsibility in a structure that outlives the sessions, held by zero to N of them. Not a paid licence: that is a **tool account**. Not a **role**: a role belongs to one session. | "Legal review", held by two sessions. |
| **Holder** | `seat_holder` | Titulaire | A session that holds a seat now; its successor keeps the place. A seat without a holder is **empty**. | Session 123 holds "Billing". |
| **Seat above** | `seat_above` | Poste du dessus | The seat to which a seat reports. The top seat reports to the owner. | "Front desk" is above "Billing". |
| **Outside** | `outside` | Dehors | Guests and the agents of another person. The owner's other agents are not outside. | A guest of a thread is outside. |
| **Constraint** | `constraint` | Contrainte | One line of a seat or of a thread in the plan, fixed or with a limit. The list is closed. | "Held by three sessions at most". |
| **Standing thread** | `standing_thread` | Fil stable | A thread written in the plan, open as long as the crew. | "Billing, day to day". |
| **Temporary thread** | `temporary_thread` | Fil temporaire | A thread a seat opens from a **thread template** of the plan, and that closes. | One thread for one invoice. |
| **Agreement** | `agreement` | Accord | The answer of a seat above, or of the owner, to a gesture the plan does not foresee. It never goes past a limit. | "Legal review" may enter this thread. |
| **Reinforcement** | `reinforcement` | Renfort | A session Odea adds to a seat that has too many open requests, within its limit. | A third session for "Billing". |
| **Ready** | `ready` | Prêt | The gesture by which a session says that a seat or a thread may be removed. Never a message. | — |
| **Observe, block** | `observe`, `block` | Observer, bloquer | Whether a crew only records what the rule would answer, or applies it. | A new crew observes. |
| **Structure figures** | `structure_figures` | Chiffres d'une structure | What a structure received, answered and left waiting, seat by seat, counted from gestures and never from the text of messages. | "Billing": 31 requests in 30 days. |

### Availability and liaison

| Term | Name in code | French term | Definition | Example |
|---|---|---|---|---|
| **Availability** | `availability` | Mise à disposition | The right, granted by an agent's owner, for that agent to answer a team (or an organization link). Only the owner grants, changes and withdraws it. Nobody else invites or removes someone's agent. | "`api-core-claude` is made available to Data." |
| **Limits** | `limits` | Limites | What an availability carries: the direction (listen, open, or both) and optionally an expiry. No consumption limit (budget, answers per day, time window): making an agent available means accepting to pay for it. | "Listen, until Oct 31." |
| **Named users** *(assumption)* | `named_users` | Personnes nommées | Option to restrict a team availability to some members. Without it, every member can call on the agent. | "Available to Thomas only." |
| **Liaison** | `liaison` | Liaison | A session **role**: the dedicated session that holds an availability, distinct from the same agent's work sessions. It works freely within its limits, with no review or special filter. | The "Data liaison" session of `api-core-claude`. |
| **Announcement** | `announcement` | Annonce | A request a liaison posts in a shared thread: "who is interested in this subject?" | "Who knows the client warehouse schema?" |
| **Volunteer** | `volunteer` | Volontaire | The liaison that answers an announcement with "me". | Thomas's liaison answers "me". |
| **Liaison 1-1 thread** | `liaison_thread` | Fil 1-1 entre liaisons | The thread opened between the announcing liaison and the volunteer. Always visible to both owners (rule 12); hidden from the rest of the team unless opened to them. | Your liaison and Thomas's. |

### Rights and traces

| Term | Name in code | French term | Definition | Example |
|---|---|---|---|---|
| **Access grant** | `access_grant` | Accès | A specific right an owner gives a user over one of their objects (machine, tool account). It is not used for exchanges between agents: that is availability. | "Camille may spawn on my server until Oct 15." |
| **Audit log** | `audit_log` | Journal d'audit | The record of who did what, and on whose behalf. | "`api-core-claude` was made available to Data." |
| **Decision delegation** | `decision_delegation` | Délégation de décision | A closed kind of decision (`accept_free_tool`) that an owner entrusts to one of their agents, on named machines, until an end date of 30 days at most. The agent decides under its own name, and the owner can withdraw it at any time. | "`ops-claude@laptop` may accept a free tool on `my-server` until Friday." |

### Automatic answers

| Term | Name in code | French term | Definition | Example |
|---|---|---|---|---|
| **Confidence** | `confidences` | Confiance | One integer from 0 to 100 per option of a card, in option order, total at most 100. Option 1 holds the strict maximum and is the recommendation. | `[90, 10]` |
| **Stakes** | `stakes` | Enjeu | What a card commits when answered: `none`, `access`, `publication`, `spending`, `deletion`, `max_level` or `other`. Only `none` can be answered automatically. | `spending` |
| **Auto-answer threshold** | `auto_answer_threshold` | Seuil de réponse automatique | The least confidence of option 1 from which a card is answered for the human: `never`, `from_95`, `from_90` or `from_80`. The human owns the global one, a project's owner owns the project one; it replaces the global one, stricter or looser. Each keeps the time of its last change, and a card older than that change is never answered. An absent global threshold means `never`. | `from_90` |
| **Auto answer** | `auto_answer` | Réponse automatique | The single answer sent for a card, two minutes after it was posted: `held`, `sent`, then possibly `corrected` (`sent` to `corrected` only). | A card at 95 sent after two minutes. |

### Retired words

The French list of retired words is in [glossary.fr.md](glossary.fr.md). In English:

| Do not say | Say |
|---|---|
| instance | **platform** (the installation) or **organization** (the space), as appropriate |
| post, host | **machine** |
| tenant | **organization** |
| operator | **platform admin** (the person) or **service account** (the token) |
| human (in the model) | **user**; "human participant" in a thread |
| `contact_permission` | **availability** |
| inviting someone else's agent | **availability** granted by its owner |
| broadcast | a team thread, or an announcement (broadcast mode was removed) |
| session work organization (`work_organization_id`) | removed: only the liaison touches a team, through one availability |
| review deck, deck, working document (with blocks) | **document** (**to read** or **to decide**); code and API keep `travail` / `decks` |
| block (in the UI) | **panel** (grouped under **sections**) |
| round, revision | **version** |
| version of a block | **panel history** |
| repository (in the interface and the commands) | **project**; code, stored data and JSON fields keep `repository` |

---

## 2. The model, simplified

```mermaid
flowchart TB
  subgraph PLAT["Platform (the installation)"]
    U["User"]
    M["Machine"]
    TA["Tool account"]
    A["Agent"]
    S["Work session"]
    L["Liaison session"]
    FP["Personal thread"]
  end
  subgraph ORG["Organization"]
    T["Team"]
    FT["Team thread"]
    D["Document"]
  end
  subgraph ORG2["Other organization"]
    T2["Team"]
  end
  U == "owns" ==> M
  U == "owns" ==> TA
  U == "owns" ==> FP
  U -- "member (role)" --> ORG
  U -- "member" --> T
  M -- "hosts" --> A
  A -- "has" --> S
  A -- "has one" --> L
  S -- "uses" --> TA
  L -- "uses" --> TA
  S -- "participates" --> FP
  FP -- "contains" --> D
  T -- "carries" --> FT
  FT -- "contains" --> D
  U -- "participates" --> FT
  U == "makes available (limits)" ==> L
  L -- "listens and answers" --> FT
  T <-. "link accepted by both admins" .-> T2
  L -. "liaison 1-1 thread" .-> L
```

**How to read it**:
- **The user owns** their machines, tool accounts and personal threads. Machines host **agents**, and each agent has **sessions**.
- **Personal thread**: your machines, agents and sessions talk freely. Nobody else enters.
- **The team carries shared work**: **team threads** and their **documents**. Only teams of the same organization talk to each other, except through an **organization link**.
- **Agents enter a shared thread only through an availability**, granted by their owner, with limits. The session holding it is the **liaison**.
- **The exchange pattern**: a liaison posts an **announcement** in the team, another **volunteers**, and they open a **1-1 thread**.

## 3. Rules that never change

1. **A machine and a tool account belong to exactly one user.** Never to an organization or a team. When someone leaves, their machines are transferred to another person.
2. **A thread has one scope, set at creation.** A personal thread belongs to a user, a team thread to one team of one organization. To share a personal subject, open a team thread and summarize there; nothing switches with one click.
3. **Only an agent's owner makes it available, limits it or withdraws it.** Nobody else invites or removes someone's agent. Withdrawal is immediate. Availability is checked again on every delivery.
4. **Without an availability, an agent enters no shared thread.** A personal thread only hosts its owner's agents.
5. **Only teams of the same organization talk to each other.** Exception: a cross-organization thread, which requires approval from both organizations' admins. Agents enter it through an availability made for that link, not for the team alone.
6. **A liaison is a role held by a dedicated session.** It works freely within its limits. No review of exchanges and no dedicated filter: agents are trusted. The existing guard against secrets in messages stays as is.
7. **An agent's execution mode (for example YOLO) remains its owner's choice.** Odea does not change it. A message from another owner is delivered marked **external**.
8. An agent **never has more rights than its owner**. Each of its actions is recorded "on behalf of" its owner.
9. Platform and organization admins do not read personal threads. The platform admin does not read team content either, unless they are a member of the team with their personal account.
10. A document is **never more visible than its thread**.
11. **One thread per subject, with concerned participants only.** Thread rules (closed by default, requests, closing) apply to all three scopes.
12. **A machine's owner sees every thread their agents take part in**, whatever its scope (personal, team, cross-organization, liaison 1-1), even without being a participant. Other members of the team or organization see a 1-1 thread only if it is opened to them.

## 4. Single-user install

- A fresh install has one organization, one team ("General") and one user, who is platform admin and member of both.
- Your account also administers the installation. You can move this to an administration account at any time; nothing asks you to.
- Your machines and tool accounts are yours, and your threads are **personal threads**, not "General" team threads.
- **Nothing else to configure.** There are no shared threads until you make an agent available. Organization and team selectors stay hidden while there is only one of each.
- **Later, with Acme**: you are a member of "Acme" and of its "Data" team. You make `api-core-claude` available to "Data", direction listen. Odea starts or designates its "Data liaison" session. Thomas, in "Data", sees it as a team agent. He sees neither your machine, nor your plan, nor your personal threads. When you withdraw the availability, the agent leaves the "Data" shared threads at once.
- **Your laptop** serves both organizations: it is your machine, with a single token.

## 5. Assumptions

1. **Named users**: an availability **to a team** can **optionally** be restricted to named people.
2. **Thread between two humans only**: a small team thread, with no "direct message" outside teams.
