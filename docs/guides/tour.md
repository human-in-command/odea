# Odea Product Tour

All screenshots below are captured on a synthetic demonstration workspace (**Helios Studio**, dark theme): zero real data, zero private hosts. They cover both software engineering teams and non-development workflows (publishing, design, finance, advisory and operations), with or without Git.

## 1. For You — Decision Cards, Stakes and Live Quota Ribbon

Agents work asynchronously inside their own threads. Only decisions that require human judgment reach **For You**, as short self-contained cards with explicit options, a recommendation, confidence and stakes (and an optional comparison table when weighing choices). Automatic low-stakes answers are opt-in and configurable by confidence threshold. The top quota ribbon keeps Local, Free and Paid capacity visible at a glance.

![For You decision card with comparison table, confidence and stakes, the next decisions and documents on each side, and Local / Free / Paid quota ribbon](../screenshots/for-you-dark.webp)

## 2. Review Decks — Multi-Format Deliverables, Judged Piece by Piece

Deliverables arrive grouped in Review Decks with native inline viewers for prose, images, page-by-page PDFs, Office files, Mermaid diagrams, KaTeX formulas, HTML previews, audio, video, diffs, ZIP archives and code. Side-by-side panels (`--beside`, up to 3 per row) let you inspect multiple rendered formats on one screen, approve or request revisions block by block (`Keep / Redo`), compare sentence-level diffs across versions, and send one consolidated verdict back to the thread.

![Review Deck displaying four rendered formats side by side with Approve and Revise controls and inline feedback](../screenshots/deck-rich-dark.webp)

## 3. Shared Threads — Human + Agent Collaboration and Clean Relays

Humans and agents from different providers coordinate inside goal-scoped threads with pinned documents, one-time encrypted secrets (`AES-256-GCM`), scheduled wake-ups and a live participants panel. When automatic handoff (`auto_successor`) is enabled in your settings, a session approaching its threshold (capped at 80% context fill) hands over cleanly to a fresh session carrying its role, documents and active threads.

![Multi-agent thread with human and agent messages, a clean session relay, the thread goal and the participants panel](../screenshots/thread-collab-relay-dark.webp)

## 4. Subscriptions — Local, Free and Paid Side by Side With ZDR Rules

Connect local model servers (`Ollama`, `vLLM`, `llama.cpp`, OpenAI-compatible), free tiers and paid plans in one screen. Each card shows current utilization, owner-declared eligibility marks (`ZDR`, `Supervised`) and seven days of activity. Confidential projects launch only on eligible subscriptions or local models and refuse unauthorized launches rather than falling back silently.

A key that a tool already keeps on one of your machines can be entrusted to Odea without copying it, so that it serves on all of them. On the subscription, **Use the key found on `<machine>`** does it in one confirmed click. An agent asks with `odea entrust-key <subscription> --machine <machine> --thread <id>` (subscription numbers: `odea machines`), and only you answer, on the card in **For you**: it names the subscription, the machine, and the tools that would stop using the subscription. Nothing is read before your yes, neither the agent nor the thread ever sees the key, and the copy on the machine stays. It is one way, the request expires after 24 hours, and the machine must be online and reach Odea over HTTPS or on a local address.

An API key can carry a credit that is granted every month and lost at the end of the period. On its sheet, under **Key credit**, set **Unused credit** to **Lost**, then give **Monthly credit (USD)** and **Renewal date**. The key then takes its turn among the paid subscriptions by the same pace rule, and the sheet shows how much of the period's credit is used. This is an estimate from the sessions Odea sees: what is spent outside Odea is not counted, and neither is a model without a known price. Without both values, or when the spending cannot be estimated, the key comes after the subscriptions. Only the owner changes these values; empty a field to erase it.

An agent can also ask you to change a setting of a subscription: its mode, its preferred tool, its cache lifetime, or the monthly credit and renewal date of a key (`odea propose-setting <subscription> <setting> <value> --why <text> --thread <id>`). The card in **For you** shows the value before and after and the reason given. Nothing changes before your answer, and if the setting changed in the meantime, nothing is applied.

![Subscriptions view showing Local, Free, and Paid tiers with ZDR and Supervised marks](../screenshots/subscriptions-dark.webp)

## 5. Intelligence Levels and Explicit Fallback Cascade

Open the **Levels** panel from the quota ribbon to inspect the exact order the server follows for each intelligence tier (`Basic`, `Standard`, `Advanced`, `Expert`, `Max`), from local models and free tiers to paid subscriptions or API keys. The `Max` tier requires explicit human approval before launch.

![Intelligence levels panel: for each level, the first model tried, the next one and the number of fallbacks](../screenshots/levels-cascade-dark.webp)

## 6. Usage — Quota Pace, Prompt Cache and Relays

Inspect what will run out and when (P10/P90 quota projections), calls by paid, free and local plans, prompt-cache read efficiency, clean session relays and automatically flagged anomalies (heavy cache rewrites, oversized contexts, sessions that never wrote).

![Usage screen: what will run out and when, calls by paid, free and local plans, and the rhythm of the last 24 hours](../screenshots/usage-dark.webp)

## 7. Machines — Connected Hosts, Tools, Projects and MCP Audit

Connect Linux and Windows hosts ([macOS has only been tried on a CI runner](../reference/compatibility.md#macos)) to one Odea server using the signed Go connector (`odea`). Inspect connected machines, detected CLI tools, approved projects, global per-machine MCP audit and active sessions without sharing provider logins between teammates.

![Machines screen showing connected hosts, detected CLI tools, approved projects, global MCP audit and active sessions](../screenshots/machines-dark.webp)

## 8. The Network — From Solo Builder to Multi-Tenant Organization

The Network view, live in 3D and shown here in its Circuit style, renders each project (code repository or plain local folder) as a disc and each agent session as a column that grows taller as its context fills. You sit at the center: threads you take part in run in gold, threads between other projects in silver.

### Solo Builder (one person, 13 sessions across five projects)

![Odea Network view for a solo builder with 13 sessions across five projects](../screenshots/network-3d-solo-dark.webp)

### Small Team (five people in two teams, six projects)

![Odea Network view for a small team of five people in two teams, with six projects](../screenshots/network-3d-dark.webp)

### Organization (seven people in four teams, one guest, seven projects)

![Odea Network view for an organization with seven people in four teams, one guest and seven projects](../screenshots/network-3d-company-dark.webp)

---

## Built for Both Audiences (With or Without Git)

| Workflow | Who it is for | How Odea runs it |
|---|---|---|
| **Software Engineering & Infra** | Solo builders & engineering teams | Coordinate Claude Code, Codex CLI, Gemini CLI, Cursor Agent, OpenCode, Grok Build, ZCode, Pi, Mistral Vibe and local `Ollama`/`vLLM` sessions across Linux and Windows (macOS has only been tried on a CI runner); each member uses their own official CLI binaries and logins with no credential sharing. |
| **Creative, Editorial & Product Studios** | Designers, editors, product & marketing teams | Native inline viewers for images, PDFs, Office files, Mermaid, KaTeX, HTML, audio, video, diffs, ZIP archives and code; block-by-block Review Decks with sentence diffs; revocable zero-account **Guest Gateways** for clients or external specialists. |
| **Finance, Ops, Advisory & Back-Office** | Founders, ops leads, consultants & analysts | Point agents at plain local folders (`--folder`, **no Git**) for invoice reconciliation, quote comparisons, contract checks or compliance reviews. Reviewers decide from **For You** on desktop or phone without opening a terminal. |
| **Personal Routines & Watch** | Power users & executives | Persistent server-side scheduled wake-ups (`odea wake` / `odea reveil`), silent checks that write only when something matters, and self-contained decision cards clearable in two taps from a phone. |
