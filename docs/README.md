# Documentation: Where Each Kind of Information Goes

Each place answers one question. Put a piece of information where its question is asked, and keep it up to date as the last column says.

| Place | Answers | Kept up to date? |
|---|---|---|
| `README.md` | What Odea is, how to start | At each stable version |
| `docs/guides/` | How I use it | With the change |
| `docs/reference/` | What is true today | With the change |
| `docs/screenshots/` (images) | What it looks like | Before each stable version |
| French pages (`*.fr.md`) | The same as the English page | With the English page |
| `CHANGELOG.md` | What changed | We add, we do not rewrite |
| `.github/` | How to contribute, how to report a vulnerability | With the process it describes |
| `AGENT_GUIDES/` | How we work here | When a rule changes |
| `AGENTS.md` | The rules that always apply, and which guide to open | With the maintainer's agreement |

## The Principle

- The code says what happens, and the tests check it.
- The documentation keeps what the code does not say: why, how to use it, how to work.
- Lists, such as commands, models, tested tool versions, design tokens, and error codes, come from the code (`python3 tools/gen_ref_docs.py write`, checked in CI). They are never written by hand.

## Rules for Agents

- **One place per information**: this file says where each kind of document goes. An agent guide states rules and where to look. It names code only inside a rule or a step, never to describe it.
- There are no decision records: what we chose is in the code, its documentation and the tickets.

## Refusals

[what-odea-is-not.md](reference/what-odea-is-not.md) keeps what was refused. Read it before proposing a feature. When the maintainer refuses something lasting (not a postponement, not a detail of one batch), add one short entry: what Odea does not do, why, and what would change it when known.
