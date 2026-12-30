# Provider terms and team use

Odea drives the agent harnesses you already use, with the accounts you already have. Each member connects their own subscriptions, free tiers, API keys or local models on their own machine. Odea never pools credentials: no token of yours is stored on another member's machine, resold, or relayed through our infrastructure — there is no such infrastructure between you and your providers.

## What this means for a team

- Every member keeps their own accounts and their own usage. Nothing is shared between members, and Odea adds no intermediary service.
- Odea reads what the harnesses expose (remaining quota, usage) to keep consumption visible on each machine. It does not send your credentials anywhere except to the provider you configured, from your own machine.
- Before rolling Odea out across an organization, read the terms of service of each provider you plan to use, especially their rules on shared use of an account or a subscription.

## What Odea reads from stored logins

- **Claude Code**: the connector reads, on the machine, the login Claude Code stored there, to ask Anthropic for the model list and the quota; the quota address is not documented by Anthropic; nothing is sent elsewhere. Remote re-login passes the typed code through the user's own Odea server, for a few minutes at most. Set `"claude_stored_login_quota": false` in `~/.odea/config.json` on a machine to disable all stored-login calls (both quota and model list): Odea then reads Claude quota only from Claude Code's `statusLine` `rate_limits` (`odea shim claude statusline`) and uses the static or configured model list. When the user already has their own `statusLine` in `~/.claude/settings.json`, Odea keeps it untouched, so with `"claude_stored_login_quota": false` no Claude quota is reported unless that command forwards `rate_limits` to `odea shim claude statusline`.
- **ZCode**: the connector reads ZCode's vault (`~/.zcode/v2/credentials.json`) to check login state (plan key or OAuth token) and exchanges the OAuth token with Z.ai for session tokens. Remote re-login runs `zcode login --no-browser --json` and sends only the sign-in URL to the user's own Odea server while the CLI polls `zcode.z.ai` directly.
- **Gemini (Antigravity CLI)**: the connector never reads Gemini's stored login; it only runs `agy login --status` and keeps the exit code (the output can carry the account address and is discarded). Remote re-login runs `agy login --no-browser` and sends only the Google sign-in URL (`accounts.google.com`) to the user's own Odea server; the authorization code the user pastes goes straight to the CLI's standard input and is never logged or stored.
- **Pi**: the connector reads only the provider keys of `~/.pi/agent/auth.json` (and `models.json` `providers`) to know which providers have credentials; no token or key value is ever read.
- **Grok Build**: the connector only stats `$GROK_HOME/auth.json` (presence, size, and modification time) to invalidate its model catalog cache; the file's contents are never read.

## Addresses read to know whether a tool is up to date

For the two tools whose update Odea supports, the connector reads the published version at most once a day, only for a tool that is installed, confirmed and not excluded. The request carries no login and no data about you.

- **Claude Code**: `https://registry.npmjs.org/@anthropic-ai/claude-code/<channel>` for an npm installation, `https://downloads.claude.ai/claude-code-releases/<channel>` for the official installer. `<channel>` is `latest`, or `stable` when `autoUpdatesChannel` says so in the tool's `settings.json`.
- **OpenCode**: `https://registry.npmjs.org/opencode-ai/latest`, and `https://registry.npmjs.org/@opencode/cli/latest` to learn that OpenCode 2 is published under that other package. Odea only links to it and never switches packages.

An update of an npm installation runs `npm install` with the registry configured for npm on the machine.

## Provider terms

The links below point to each provider's own terms pages. Odea cannot certify compliance: terms change, and what is acceptable depends on your plan and your jurisdiction. When in doubt, ask the provider or your legal contact.

- [Anthropic — usage policy and terms](https://www.anthropic.com/legal)
- [OpenAI — terms of use](https://openai.com/policies/terms-of-use/)
- [Google — Gemini terms of service](https://developers.generativeai.google/terms)
- [Cursor — terms of service](https://cursor.com/terms-of-service)
- [Z.ai — terms of service](https://z.ai/terms)
- [xAI / Grok — terms of service](https://x.ai/legal/terms-of-service)
- [OpenRouter — terms of service](https://openrouter.ai/terms)

## Recommended for organizational use

For use inside an organization, the calm path is one of these:

- **Business or team offerings** of each provider, which explicitly cover shared organizational use;
- **Official API keys**, billed to the organization and auditable;
- **Local models** (Ollama, vLLM, llama.cpp or any OpenAI-compatible endpoint), which run entirely on your own machines.

English version of this file only, for now; the French mirror will follow the same content.
