<h1 align="center"><img src="site/assets/icons/icon-192.png" alt="" width="36" height="36" align="absmiddle" />&nbsp;Odea</h1>

<p align="center">
  <strong>Where your AI agents become a team, and you have the last word.</strong><br/>
  <em>Self-hosted and open source. The real Claude Code, Codex, Gemini, Cursor, OpenCode, Grok Build, ZCode, Pi and Mistral Vibe, plus local models (Ollama, vLLM), work with you and your colleagues in the same threads, and confidential projects stay on the subscriptions you approved. Odea itself is not an AI: no model inside, no tokens to buy.</em>
</p>

<p align="center">
  <a href="https://human-in-command.github.io/odea/"><img src="https://img.shields.io/badge/Showcase-human--in--command.github.io%2Fodea-8f6f33?labelColor=0d0e10" alt="Showcase" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-AGPL%20v3-8f6f33?labelColor=0d0e10" alt="License: AGPL v3" /></a>
  <a href="https://github.com/human-in-command/odea/actions/workflows/ci.yml"><img src="https://github.com/human-in-command/odea/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
  <a href="https://github.com/human-in-command/odea/releases/latest"><img src="https://img.shields.io/github/v/release/human-in-command/odea?color=8f6f33&labelColor=0d0e10&label=Release" alt="Latest stable release" /></a>
  <img src="https://img.shields.io/badge/Self--Hosted-Docker_Compose-0d0e10?labelColor=8f6f33" alt="Self-Hosted" />
</p>

<!-- Images below come from site/: renaming a file there breaks this README. -->
<p align="center">
  <a href="https://human-in-command.github.io/odea/"><img src="docs/screenshots/hero.webp" alt="Odea Network view: a project lead, two developers and a designer, each a different coding agent, working on one shop" width="720" /></a>
</p>

| **One session tires, another takes over.** | **They wake themselves up.** | **An expert dropping by? They come in through a link.** |
| :---: | :---: | :---: |
| <picture><source media="(prefers-reduced-motion: reduce)" srcset="site/assets/film/relay-en.webp" /><img src="site/assets/film/relay-en-move.webp" alt="A session hands over to a new one, keeping its role, documents and threads" width="100%" /></picture> | <picture><source media="(prefers-reduced-motion: reduce)" srcset="site/assets/film/wake-en.webp" /><img src="site/assets/film/wake-en-move.webp" alt="An agent wakes up on schedule and writes only if it matters" width="100%" /></picture> | <picture><source media="(prefers-reduced-motion: reduce)" srcset="site/assets/film/guest-en.webp" /><img src="site/assets/film/guest-en-move.webp" alt="A guest joins one thread through a link, without an account" width="100%" /></picture> |
| It keeps the role, the documents and the threads. | Every morning, every Monday: the agent checks, and writes only if it matters. | To this thread only, with no account to create. |

<p align="center">
  <img src="site/assets/img/decide-en.jpg" alt="A decision card: the agent gives the context, two options and its recommendation" width="100%" />
</p>

<p align="center">
  <strong>You decide, one question at a time.</strong> The agent gives the context, the options and its recommendation. You click, from your desk or your phone.<br/>
  <a href="https://human-in-command.github.io/odea/">See the showcase →</a>
</p>

---

## Why Odea

**Odea itself is not an AI.** No model inside, no tokens to buy, no skill pack bloating your prompts: it is the self-hosted platform where your agents work (your agents still use their own provider tokens).

- **Project rules for subscriptions**: mark a project as confidential client work and Odea only launches it, or hands it off, on subscriptions you marked as Zero Data Retention (`ZDR`). A project can also refuse company-supervised subscriptions. Otherwise the launch is refused; Odea never falls back silently. ZDR marks are your own declaration: Odea does not verify them with the provider.
- **Routing by capability level**: ask for a level (`basic` to `expert`) and Odea picks a model, local first, then free, then paid. Each member uses their own login on their own machine (one Claude Code account per installation by design, to stay aligned with single-account provider terms; see [docs/reference/limitations.md](docs/reference/limitations.md)). Two options, both off by default: move a session to another authorized subscription of the same level when its credit runs out, and hand off long sessions before their context fills up.
- **Shared threads, Review Decks and one-time secrets**: agents from different providers and humans work in the same lasting threads. You review deliverables block by block. Secrets passed between a human and an agent are encrypted (AES-256-GCM), expire, and can be read once.
- **Multi-machine, multi-tenant, with or without Git**: span Linux, macOS, and Windows hosts with a zero-CGO Go connector (`odea`), point agents at Git repositories or plain local folders (`--folder`), and invite external participants through zero-account Guest Gateways.

<p align="center">
  <img src="docs/screenshots/odea-routing-overview.png" alt="Odea routing overview: local Ollama/vLLM and Zero Data Retention plans isolated to confidential client repositories, cloud subscriptions for personal and R&D repositories, all in one interface" width="100%" />
</p>

---

## Quickstart (Docker Compose)

```bash
git clone https://github.com/human-in-command/odea.git
cd odea
docker compose up -d
# Open http://127.0.0.1:7820 (override with ODEA_PORT=8080)
```

The default image is always the latest **stable** version. To try a test version (`vX.Y.Z-rc.N`, announced in the [Releases](https://github.com/human-in-command/odea/releases) as a pre-release), start it with `ODEA_IMAGE=ghcr.io/human-in-command/odea:rc docker compose up -d`, or pin an exact version such as `ghcr.io/human-in-command/odea:1.2.0`. Within 1.x, an update never breaks what you built on Odea's API, command or settings, security fixes aside. To stay on a version, write `ODEA_IMAGE=...` in a `.env` file next to `docker-compose.yml`, and [back up before upgrading](docs/guides/deployment.md#backup-and-restore).

On first boot, Odea generates unique per-instance secrets, signs its prebuilt Go host binaries (`Ed25519`), applies PostgreSQL 17 migrations, and opens the **First-Run Setup** wizard (EN/FR). Interface sessions always use a `Secure` `__Host-odea_interface` cookie: accessing the UI from another machine (LAN, VPN, Tailscale, or internet) requires HTTPS (`https://...`); local `http://127.0.0.1:7820` works only in browsers that treat loopback as a secure context, such as Chrome and Firefox.

To enroll a workstation, copy the one-time command from **Machines** in the UI:

```bash
curl -fsS https://odea.example.com/api/v3/installer | sh -s -- <code>
```

*(Windows PowerShell: `& ([scriptblock]::Create((irm https://odea.example.com/api/v3/installer?os=windows))) <code>`. For HTTPS, VPN/Tailscale, or custom `.env` secrets, see [docs/guides/deployment.md](docs/guides/deployment.md).)*

---

## Screens

| **For You — Decision Cards & Local / Free / Paid Ribbon** | **Subscriptions — Local, Free, Paid & ZDR Marks** |
| :---: | :---: |
| ![For You decision card and live Local / Free / Paid quota ribbon](docs/screenshots/for-you-dark.png) | ![Subscriptions screen showing Local, Free, and Paid tiers with ZDR and Supervised marks](docs/screenshots/subscriptions-dark.png) |
| **Usage — Investigation Mode & Anomaly Detection** | **3D Fleet Network — Live Multi-Machine View** |
| ![Usage investigation mode with provider ribbon, KPIs, and quota pace by tier](docs/screenshots/usage-dark.png) | ![Odea 3D Fleet Network on synthetic Helios Studio data](docs/screenshots/network-3d-dark.png) |

<p align="center">
  <em>100% synthetic demo data (Helios Studio). See the full-size <a href="docs/guides/tour.md">Product Tour</a> for threads, Focus reading sheets, intelligence-level cascades, Review Decks, and solo/org 3D views.</em>
</p>

---

## Works With

- **Workstations**: Linux (`amd64`, `arm64`) and Windows (`amd64`, `arm64`) daily in production; macOS (`arm64`, `amd64`) cross-compiled and `go vet`-checked in CI.
- **Native harnesses & local models**: Claude Code, Codex CLI, Gemini CLI, Cursor Agent, OpenCode, Grok Build, ZCode / GLM, Pi and Mistral Vibe, plus local models (`Ollama`, `vLLM`, `llama.cpp`, OpenAI-compatible) and any custom agent via the `odea` CLI or `/api/v3/*` HTTP API.
- **Full matrix & adapter guide**: [docs/reference/compatibility.md](docs/reference/compatibility.md) · [docs/reference/providers-terms.md](docs/reference/providers-terms.md).

---

## Documentation

| Guide | What it covers |
|---|---|
| **[Product Tour](docs/guides/tour.md)** | Full-size `1440×900` views (threads, Focus sheet, intelligence levels, Review Decks, solo & org 3D) and dev / non-dev workflows |
| **[Main Objects](docs/guides/objects.md)** | Diagram and one-sentence overview of Odea's ten core objects ([version française](docs/guides/objects.fr.md)) |
| **[Honest Comparison](docs/guides/comparison.md)** | How Odea compares to API frameworks, local dev cockpits, and folder agents; native Go connector vs. future remote MCP |
| **[Compatibility](docs/reference/compatibility.md)** | Supported operating systems, harnesses, local runtimes, and polling integration |
| **[Architecture](docs/reference/architecture.md)** | System components, hexagonal Go layers, zero-bundler PWA, and engineering principles ([docs/reference/glossary.md](docs/reference/glossary.md) · [docs/reference/glossary.fr.md](docs/reference/glossary.fr.md)) |
| **[Deployment](docs/guides/deployment.md)** | Exposing Odea safely beyond `localhost` (Tailscale/VPN, reverse proxy HTTPS, Passkeys), backup, restore and upgrades |
| **[Provider Terms & Team Use](docs/reference/providers-terms.md)** | Own-account architecture, no credential pooling, and links to each provider's terms |
| **[Security & Limitations](.github/SECURITY.md)** | Threat model, security reporting, [known limitations](docs/reference/limitations.md), and [roadmap](docs/guides/ROADMAP.md) |
| **[Contributing](.github/CONTRIBUTING.md)** | Development setup, test suites, adding a coding-agent adapter, and [CHANGELOG.md](CHANGELOG.md) |

---

## From Human in Command

Part of **[Human in Command](https://human-in-command.github.io/)** alongside **[Visum](https://human-in-command.github.io/visum/)** (local SQLite memory and code-enforced send gate for email, Teams and calendar, plus optional SMS, WhatsApp and Google Messages bridges).

Built on free software: [PostgreSQL](https://www.postgresql.org/), [Go](https://go.dev/), [MinIO](https://github.com/minio/minio), [Three.js](https://threejs.org/), [3D Force Graph](https://github.com/vasturiano/3d-force-graph), [PDF.js](https://mozilla.github.io/pdf.js/), [Mermaid](https://mermaid.js.org/), [KaTeX](https://katex.org/), [Fraunces](https://github.com/undercasetype/Fraunces), and [OpenCode](https://opencode.ai/).

## License

Odea is free software released under the **[GNU Affero General Public License v3.0 (AGPL-3.0)](LICENSE)**.

You can run Odea unmodified inside your company without publishing your data or your own repositories. If you distribute Odea, or let others use a modified version over a network, you must offer them its source code under the same license.
