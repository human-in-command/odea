<h1 align="center"><img src="site/assets/icons/icon-192.png" alt="" width="36" height="36" align="absmiddle" />&nbsp;Odea</h1>

<p align="center">
  <strong>One self-hosted workspace where your human team and AI agents work in shared threads, and you keep the last word.</strong><br/>
  <em>Odea is an orchestrator, not an AI agent: it sits above yours and gets them working together. It runs the official unmodified CLI agents installed on your machines and your local models, on code repositories or plain folders, with server-enforced rules and per-project ZDR isolation. No tokens to buy from us (your agents still spend their own provider tokens).</em>
</p>

<p align="center">
  <a href="https://human-in-command.github.io/odea/"><img src="https://github.com/human-in-command/human-in-command.github.io/raw/main/site/media/odea/1.3/readme/odea-readme.webp" alt="Silent demo of Odea, looping. Maya starts a team from a thread, three agents join the Network and get to work, one asks where the Pay button should go on a phone, she answers with a quick sketch, then picks one of the two designs the agent delivers." width="100%" /></a>
</p>

<p align="center">
  Works with <strong>Claude Code</strong> · <strong>Codex</strong> · <strong>Gemini</strong> · <strong>Cursor</strong> · <strong>OpenCode</strong> · <strong>Grok Build</strong> · <strong>ZCode</strong> · <strong>Pi</strong> · <strong>Mistral Vibe</strong><br/>
  plus local models through <strong>Ollama</strong> and <strong>vLLM</strong>, or <a href="docs/reference/compatibility.md#ai-agent-harnesses-and-local-models">add your own</a>
</p>

<p align="center">
  <a href="#quickstart"><strong>Quickstart</strong></a> &middot;
  <a href="https://human-in-command.github.io/odea/"><strong>Showcase</strong></a> &middot;
  <a href="docs/guides/tour.md"><strong>Product Tour</strong></a> &middot;
  <a href="docs/guides/comparison.md"><strong>Compare</strong></a> &middot;
  <a href="https://github.com/human-in-command/odea/discussions"><strong>Discussions</strong></a> &middot;
  <a href=".github/CONTRIBUTING.md#your-first-contribution"><strong>Contribute</strong></a>
</p>

<p align="center">
  <sub>
  <a href="https://human-in-command.github.io/odea/?lang=en">English</a> ·
  <a href="https://human-in-command.github.io/odea/fr/">Français</a> ·
  <a href="https://human-in-command.github.io/odea/zh-Hans/">简体中文</a> ·
  <a href="https://human-in-command.github.io/odea/zh-Hant/">繁體中文</a> ·
  <a href="https://human-in-command.github.io/odea/es/">Español</a> ·
  <a href="https://human-in-command.github.io/odea/pt-BR/">Português (Brasil)</a> ·
  <a href="https://human-in-command.github.io/odea/de/">Deutsch</a> ·
  <a href="https://human-in-command.github.io/odea/ja/">日本語</a> ·
  <a href="https://human-in-command.github.io/odea/ko/">한국어</a> ·
  <a href="https://human-in-command.github.io/odea/ru/">Русский</a> ·
  <a href="https://human-in-command.github.io/odea/uk/">Українська</a> ·
  <a href="https://human-in-command.github.io/odea/tr/">Türkçe</a>
  </sub>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL%20v3-8f6f33?labelColor=0d0e10" alt="License: AGPL v3" /></a>
  <a href="https://github.com/human-in-command/odea/actions/workflows/ci.yml"><img src="https://github.com/human-in-command/odea/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/human-in-command/odea/releases/latest"><img src="https://img.shields.io/github/v/release/human-in-command/odea?color=8f6f33&labelColor=0d0e10&label=Release" alt="Latest stable release" /></a>
  <img src="https://img.shields.io/badge/Self--Hosted-Docker_Compose-0d0e10?labelColor=8f6f33" alt="Self-Hosted" />
</p>

<p align="center">
  <a href="https://human-in-command.github.io/odea/"><img src="docs/screenshots/network-live-dark.webp" alt="Odea Network view: Maya at the center, seven projects as colored discs around her, their agents as columns, the working ones lit up, and gold lines for the threads they share" width="100%" /></a>
</p>

<p align="center">
  <em>The Network, live in 3D. Each disc is a project, each column an agent at work, and you are at the center. 100% synthetic demo data (Helios Studio).</em>
</p>

---

## Without Odea vs. With Odea

| Without Odea | With Odea |
|---|---|
| Ten isolated agent terminals open across machines; a reboot or full context window wipes out the thread. | **Shared, lasting threads** across humans and agents, with clean context handoffs (capped at 80% fill when enabled), warm hibernation (in Sessions) and scheduled wake-ups (per thread). |
| Reviewing scattered deliverables (PDFs, mockups, spreadsheets, diagrams, audio, code) means jumping between folders and chat logs. | **Multi-format Review Decks** with inline viewers (images, PDF, Office, Mermaid, KaTeX, HTML, audio, video, diffs, ZIP archives and code), block-by-block verdicts (`Keep / Redo`) and sentence-level diffs. |
| Agents interrupt you constantly or make risky choices silently when you step away from your desk. | **For You decision cards** surface only what needs human judgment, with options, recommendation, confidence and stakes, clearable in two taps on desktop or phone. |
| Confidential client work risks falling back onto an unauthorized cloud subscription when a quota runs low. | **Server-enforced ZDR and subscription rules**: mark a project confidential and Odea only launches it on local models or subscriptions you marked `ZDR`, refusing unauthorized launches (or pausing a running session) instead of falling back silently. |
| Bringing a non-technical colleague or an external reviewer into an AI workflow requires seats, CLI setup or copy-pasting. | **Zero-account Guest Gateways** let an external expert join a single thread through a revocable link, and non-dev teams point agents at plain local folders (`--folder`, no Git). |

---

## See the Real Workspace

### 1. Review Deliverables Piece by Piece (Multi-Format Review Decks)

Agents deposit text, images, PDFs, Office documents, Mermaid diagrams, KaTeX formulas, HTML previews, audio, video, diffs, ZIP archives and code into one Review Deck. You compare versions side by side, keep or send back each block, and send one consolidated review back to the thread.

<p align="center">
  <img src="docs/screenshots/deck-rich-dark.webp" alt="Odea Review Deck showing four rendered formats side by side with block-by-block Approve and Revise controls and inline remarks" width="100%" />
</p>

### 2. Collaborate in Shared Threads, With Clean Handoffs and External Guests

Humans and heterogeneous agents coordinate inside goal-scoped threads with pinned documents, one-time encrypted secrets (`AES-256-GCM`), scheduled wake-ups and context handoffs that carry over the role, documents and history.

<p align="center">
  <img src="docs/screenshots/thread-collab-relay-dark.webp" alt="Odea multi-agent thread showing human and agent messages, a clean session relay, thread goal and live participants panel" width="100%" />
</p>

### 3. Route Subscriptions, Local Models and Quotas Under One Roof

Mix local model servers (`Ollama`, `vLLM`, `llama.cpp`), free tiers and paid plans side by side. Set explicit intelligence-level cascades (`Basic` to `Max`, with human approval before `Max`), track P10/P90 quota burn and prompt-cache efficiency, and inspect every connected machine across Linux and Windows ([macOS has only been tried on a CI runner](docs/reference/compatibility.md#macos)).

| **Subscriptions — Local, Free, Paid & ZDR Marks** | **Intelligence Levels & Fallback Cascade** |
| :---: | :---: |
| ![Subscriptions screen showing Local, Free, and Paid tiers with ZDR and Supervised marks](docs/screenshots/subscriptions-dark.webp) | ![Intelligence levels panel showing the first models tried at each level and fallback order](docs/screenshots/levels-cascade-dark.webp) |
| **Usage — Quota Pace, Cache & Relays** | **Machines — Hosts, Tools, Projects & MCP Audit** |
| ![Usage screen showing what will run out and when, calls by paid, free and local plans, and the rhythm of the last 24 hours](docs/screenshots/usage-dark.webp) | ![Machines screen showing connected workstations, detected CLI tools, approved projects, global MCP audit and active sessions](docs/screenshots/machines-dark.webp) |

<p align="center">
  <a href="docs/guides/tour.md"><strong>Read the full-size Product Tour →</strong></a>
</p>

---

## Works With

Odea runs the **official unmodified CLI binaries** installed on your machines with your own login, plus local model servers and any custom agent over CLI or HTTP.

| Category | Supported tools and runtimes |
|---|---|
| **Official CLI harnesses** | **Claude Code** · **Codex CLI** · **Gemini CLI / ACP** · **Cursor Agent** · **OpenCode** · **ZCode / GLM** · **Grok Build** · **Pi** · **Mistral Vibe** |
| **Local models (ZDR on your hardware)** | **Ollama** · **vLLM** · **llama.cpp** · any **OpenAI-compatible** endpoint |
| **Custom & third-party agents** | Any agent that can run a shell command (`odea` CLI) or poll the `/api/v3/*` HTTP API |
| **Workstations** | **Linux** (`amd64`, `arm64`) and **Windows** (`amd64`, `arm64`) daily in production · **macOS** (`arm64`, `amd64`) tried on a CI runner only ([details](docs/reference/compatibility.md#macos)) |

Full adapter matrix and hibernation behavior: [docs/reference/compatibility.md](docs/reference/compatibility.md).

---

## Quickstart

Self-hosted. No Odea account required. You need two things first:

- **[Docker](https://docs.docker.com/get-started/get-docker/)**, running, on the computer that hosts Odea.
- **[Git](https://git-scm.com/downloads)**, on each computer where your agents work. Install it before you connect that computer.

Then pick the path that fits you best.

### Option A — Ask your agent to install Odea

Already using Claude Code, Codex, Cursor, Gemini CLI or OpenCode? Paste this into your agent:

```text
Follow https://github.com/human-in-command/odea/blob/main/docs/guides/install-with-agent.md to install and start Odea locally on http://127.0.0.1:7820, verify it responds, and give me the First-Run Setup link.
```

See the full checklist in [docs/guides/install-with-agent.md](docs/guides/install-with-agent.md).

### Option B — Start in three lines with Docker Compose (no `git clone`)

```bash
# Linux, macOS
mkdir -p odea && cd odea
curl -fsSLO https://raw.githubusercontent.com/human-in-command/odea/main/docker-compose.yml
docker compose up -d --no-build
```

```powershell
# Windows PowerShell
mkdir odea -Force; cd odea
curl.exe -fsSLO https://raw.githubusercontent.com/human-in-command/odea/main/docker-compose.yml
docker compose up -d --no-build
```

Then open **http://127.0.0.1:7820** on the same computer. On a Mac, use Chrome or Firefox.

Two settings go in a file named `.env`, next to `docker-compose.yml`. Run the last command again after a change:

- `ODEA_TIMEZONE=America/Montreal`: your time zone. Without it, scheduled wake-ups follow UTC.
- `ODEA_PORT=8080`: another port, if 7820 is taken.

On first boot, Odea generates unique per-instance secrets, signs its prebuilt Go host binaries (`Ed25519`), applies PostgreSQL 17 migrations, and opens the **First-Run Setup** wizard (EN/FR).

### Then: your first reply from an agent

Once your account is created, the **For you** screen takes you there in three steps:

1. **Connect your machine**: follow what it shows for Windows, Mac or Linux, then confirm the tools and folders to connect. The code it gives you works for 10 minutes.
2. **Choose an agent** among those found on your computer. If there is none, Odea suggests a free one that needs no account.
3. **Ask your first question**: the agent answers in a new thread.

On a Mac, read [what has been tried](docs/reference/compatibility.md#macos) first. To connect another computer later, open **Machines**.

---

## Governance, Compliance & Known Limits

Odea is designed so your rules live on the server, not in fragile prompt instructions. Here is what to know before deploying it:

- **Official binaries, own logins, no credential pooling**: Odea runs the official unmodified CLI binaries installed on your machine with your own login. Each member connects their own accounts on their own workstation. By design, Odea allows **one native Claude Code account per installation** to stay aligned with single-account provider terms (see [docs/reference/providers-terms.md](docs/reference/providers-terms.md)).
- **Owner-declared ZDR marks**: marking a subscription as Zero Data Retention (`ZDR`) or `Supervised` is your own declaration. Odea enforces your project eligibility rules strictly on the server and refuses unauthorized launches without silent fallback, but does not verify provider contracts on your behalf.
- **Automation options off by default**: automatic credit switching (`credit_switch`), automatic context handoff (`auto_successor`, capped at 80% fill) and warm hibernation (`warm_hibernate`, managed in Sessions) are **all disabled by default** and enabled explicitly in your settings per user account. Automatic low-stakes answers are opt-in (global or per project) with configurable confidence thresholds.
- **Versions, remote access and HTTPS**: the default Compose image tracks the latest stable release (`ghcr.io/human-in-command/odea:latest`); pre-releases use `ODEA_IMAGE=ghcr.io/human-in-command/odea:rc`, and pinning uses a tag such as `ghcr.io/human-in-command/odea:1.2.0` in `.env` (within 1.x, updates preserve API, CLI and settings compatibility, security fixes aside). Interface cookies (`__Host-odea_interface`) are always `Secure`: accessing Odea beyond `127.0.0.1` (LAN, VPN, Tailscale or internet) requires HTTPS. See [docs/guides/deployment.md](docs/guides/deployment.md) for HTTPS, Passkeys, backup and restore.
- **Known limits**: content encryption at rest is server-side (`AES-256-GCM`, on by default on new installations with a durable key, not end-to-end — the server host administrator or a backup holding both data and key can read everything); the macOS connector has only been tried on a CI runner; coordination between multiple agents consumes tokens on your own provider accounts. Full list in [docs/reference/limitations.md](docs/reference/limitations.md).

---

## Documentation

| Guide | What it covers |
|---|---|
| **[Product Tour](docs/guides/tour.md)** | Full-size views across all screens and dev / non-dev workflows |
| **[Install With Your Agent](docs/guides/install-with-agent.md)** | Safe step-by-step instructions an existing CLI agent can execute for you |
| **[Main Objects](docs/guides/objects.md)** | Diagram and one-sentence overview of Odea's core objects ([version française](docs/guides/objects.fr.md)) |
| **[Honest Comparison](docs/guides/comparison.md)** | How Odea compares to API frameworks, local dev cockpits, and folder agents |
| **[Compatibility](docs/reference/compatibility.md)** | Supported operating systems, harnesses, local runtimes, and hibernation details |
| **[Architecture](docs/reference/architecture.md)** | System components, hexagonal Go layers, zero-bundler PWA, and engineering principles ([glossary](docs/reference/glossary.md) · [glossaire](docs/reference/glossary.fr.md)) |
| **[Deployment](docs/guides/deployment.md)** | Exposing Odea safely beyond `localhost` (Tailscale/VPN, reverse proxy HTTPS, Passkeys), backup, restore and upgrades |
| **[Separate Your Agents](docs/guides/separate-agents.md)** | Keep agents apart with a container or a second Linux account |
| **[Provider Terms & Team Use](docs/reference/providers-terms.md)** | Own-account architecture, no credential pooling, and links to each provider's terms |
| **[Security & Limitations](.github/SECURITY.md)** | Threat model, private security reporting, [known limitations](docs/reference/limitations.md), and [roadmap](docs/guides/ROADMAP.md) |
| **[Contributing](.github/CONTRIBUTING.md)** | Development setup, test suites, adding an adapter, and [CHANGELOG.md](CHANGELOG.md) |

---

## From Human in Command

Part of **[Human in Command](https://human-in-command.github.io/)** alongside **[Visum](https://human-in-command.github.io/visum/)** (local SQLite relational memory and code-enforced send gate for email, Teams and calendar, with optional SMS, WhatsApp and Google Messages bridges).

Built on free software: [PostgreSQL](https://www.postgresql.org/), [Go](https://go.dev/), [MinIO](https://github.com/minio/minio), [Three.js](https://threejs.org/), [3D Force Graph](https://github.com/vasturiano/3d-force-graph), [PDF.js](https://mozilla.github.io/pdf.js/), [Mermaid](https://mermaid.js.org/), [KaTeX](https://katex.org/), [Fraunces](https://github.com/undercasetype/Fraunces), and [OpenCode](https://opencode.ai/).

## License

Odea is free software released under the **[GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE)**.

You can run Odea unmodified inside your company without publishing your data or your own repositories. If you distribute Odea, or let others use a modified version over a network, you must offer them its source code under the same license.
