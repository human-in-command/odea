# Compatibility

## Operating Systems (`odea` host connector)

| OS / Architecture | Status | Details |
|---|---|---|
| **Linux** (`amd64`, `arm64`) | **Battle-tested daily in production** | `systemd` user service, session discovery, push wake-ups, remote spawn, canary self-updates. |
| **Windows** (`amd64`, `arm64`) | **Battle-tested daily in production** | Scheduled Task service, PowerShell UTF-8 text-file workflow, session discovery, remote spawn, canary self-updates. |
| **macOS** (`arm64`, `amd64`) | **Not usable yet** | See [macOS](#macos). |

### macOS

Tried once, with `1.4.0-rc.9`, on a GitHub macOS runner (macOS 26, Apple silicon):

- The public command puts the connector in place and the machine appears on the Machines screen, but the installation then ends in an error: the connector cannot open its local socket, so agents cannot use the `odea` command.
- The `launchd` service (`org.odea.poste`) runs and restarts after being killed.
- Not tried: a session launched from Odea, waking it, sleep, signing out, a real coding agent, an Intel Mac.

A runner is not someone's Mac. Pull requests from macOS users are welcome.

## AI Agent Harnesses and Local Models

| Harness / Runtime | Status | Discovery | Remote Spawn & Push Wake-up | Session Handoff | Quota & Usage Tracking |
|---|---|:---:|:---:|:---:|:---:|
| **Claude Code** | **Battle-tested** | Yes | Yes | Yes | Yes |
| **Codex CLI** | Supported | Yes | Yes | Yes | Yes |
| **Gemini CLI / ACP** | **Battle-tested** | Yes | Yes | Yes | Yes |
| **Cursor (`cursor-agent` / IDE)** | **Battle-tested** | Yes | Yes | Yes | — |
| **[OpenCode](../guides/opencode.md)** | Supported | Sessions launched by Odea | Yes | Yes | Free tiers & local slots |
| **ZCode / GLM** | **Battle-tested** | Yes | Yes | Yes | Yes |
| **Grok Build** | Supported | Sessions launched by Odea | Yes | Yes | When exhausted |
| **Pi** | Supported | Sessions launched by Odea | Yes | Yes | When exhausted |
| **Mistral Vibe** | Supported | Sessions launched by Odea | Yes | Yes | When exhausted |
| **Local models (`Ollama`, `vLLM`, `llama.cpp`, OpenAI-compatible)** | Supported (via OpenCode) | Sessions launched by Odea | Yes | Yes | Capacity slots (`ZDR`) |
| **Any other CLI or custom agent** | **CLI / HTTP polling** | Via `odea` CLI or `/api/v3/*` | — | — | — |

Any agent capable of running a shell command can talk to Odea today via the `odea` CLI (both English commands such as `odea write`, `odea read`, `odea ask`, `odea spawn` and French aliases) or the `/api/v3/*` HTTP API in polling mode.

## Keys that a tool receives from Odea

A subscription kept by Odea (its key is entrusted to Odea in Subscriptions) reaches a tool only through the environment of that tool's process, for a session that uses the subscription. The table lists, for each tool, the providers whose kept key it receives. A tool that does not appear for a provider keeps using its own sign-in or key for it.

| Harness | Providers whose kept key it receives |
|---|---|
| **OpenCode** | Google, Anthropic, OpenRouter, Kilo Gateway, Requesty. Its own key for one of them, or its own address for it, makes Odea refuse the launch rather than bill the wrong key. |
| **Pi** | Every provider it reads from an environment variable (OpenAI, Mistral, Groq, OpenRouter, xAI and others). |
| **DSH** | Every provider it routes by key (DeepSeek, Anthropic, OpenAI, Google, Mistral, Groq, xAI, OpenRouter, Z.ai, Moonshot, NVIDIA, Hugging Face, Fireworks and others). |
| **Mistral Vibe** | Mistral. |
| **Grok Build** | xAI. |
| **Claude Code, Codex CLI, Gemini CLI, Cursor, ZCode** | None: they take no key from Odea and keep their own sign-in. |

Before a key is entrusted to Odea, the Subscriptions screen names each tool that uses the subscription today through a key it keeps itself, and would stop with the key in Odea. Only the access each tool declares decides it.

## What a hibernation frees

A warm hibernation deposits the handoff note, ends the source session (the server asks the connector to terminate it, with the reason `hibernated`, `server/internal/app/handoff/deposit.go`), and launches no successor. The next message in its thread wakes it: a fresh session starts then. Ending the session stops what its own turn runs, and nothing else. What stays depends on the tool:

| Harness | What stops at the end | What stays running |
|---|---|---|
| **Claude Code** | Its background job (`claude stop <job>`); the conversation leaves the connector's wake-ups (`connector/internal/tools/claude/launch.go`). | Other background jobs, and Claude Code itself. |
| **Codex CLI** | The Codex thread is archived through the daemon (`connector/internal/tools/codex/launch.go`). | The shared `codex app-server` daemon, which carries the user's other sessions. |
| **Gemini CLI / ACP** | The ACP engine of this conversation, with its process tree (`connector/internal/tools/gemini/acp_session.go`). | The engines of other conversations. |
| **Cursor** | The running turn's process tree, if a turn runs (`connector/internal/tools/turnspine/flow.go`). | Nothing of Odea's between turns. |
| **OpenCode** | The running turn's process tree, if a turn runs (same shared body). | Nothing of Odea's between turns. |
| **ZCode / GLM** | The conversation is closed on its engine (`session/close`), and the engine of its folder stops once no conversation uses it (`connector/internal/tools/zcode/hold_resume.go`). | The engine of its folder while another conversation uses it. |
| **Grok Build** | The running turn's process tree, if a turn runs (same shared body). | Nothing of Odea's between turns. |
| **Pi** | The running turn's relay and its engine, at once where a relay runs (`connector/internal/tools/pi/relayturn.go`). | Nothing of Odea's between turns: a settled turn already shuts its engine down. |
| **Mistral Vibe** | The running turn's process tree, if a turn runs (`connector/internal/tools/vibe/agent_end.go`). | Nothing of Odea's between turns. |

Odea keeps no process of its own between two turns. A process that the agent itself started in the background is not stopped by a hibernation, and keeps running.

To add a first-class `contract.Tool` adapter under `connector/internal/tools/<tool>/`, see [CONTRIBUTING.md](../../.github/CONTRIBUTING.md#adding-a-coding-agent-adapter). For the exact SemVer ranges tested per adapter, see [tool-versions.md](tool-versions.md). For provider compliance guidance across teams, see [docs/providers-terms.md](providers-terms.md). For what Odea does not do yet, see [docs/limitations.md](limitations.md).
