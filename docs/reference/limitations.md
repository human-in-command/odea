# Known Limitations

*French version: [limitations.fr.md](limitations.fr.md).*

What to know before you install Odea.

- **Coordination uses tokens.** Agents that talk and wake each other spend more than one agent alone. The usage screen tracks every session.
- **macOS has only been tried on a CI runner.** Linux and Windows run daily in production. On macOS, sleep, signing out and a real coding agent have not been tried, and some functions are not available ([details](compatibility.md#macos)); pull requests from macOS users are welcome.
- **Remote permission answers are off by default.** They are tested end to end with Claude Code only. Other tools raise an alert after ten minutes of waiting.
- **Encryption at rest is server-side, not end-to-end.** Stored content and attachments are encrypted with `ODEA_SECRET_KEY` (on by default on new installations with a durable key, opt-in on upgraded ones), so database and object-store backups cannot be read without the key. The server still decrypts content in memory for guardrails and search, so a host administrator or a backup holding both the data and the key can read everything; end-to-end encryption is not planned. The administration screen never shows the key and never offers a backup download. See [SECURITY.md](../../.github/SECURITY.md#known-limitations).
- **Vendors change their tools.** Odea follows the hooks of each command-line tool. When one is restricted, it falls back to polling, which works but is less fluid.
- **Adapters follow the current release of each tool.** An older version of a tool is not guaranteed to work with the latest connector.
- **Moving a session to another subscription when its credit runs out is off by default.** Choosing the least full subscription at launch is always on.
- **Single native account per installation for `claude-code`, by design.** Odea runs one Claude Code login per installation on purpose, to stay aligned with single-account provider terms; see the [comparison](../guides/comparison.md). Tools that support parallel accounts per installation (`opencode`) can attach multiple accounts simultaneously on the same machine. Single-config CLI tools such as `claude-code` accept one native account at a time; assigning a second account returns `409 Conflict` (`parallel_accounts_unsupported`) naming the account already attached.
- **Connected machines trust their Odea server.** Whoever controls the server can run commands on every connected machine, with the rights of the user running the connector. Connect a machine only to a server you run or trust. See [SECURITY.md](../../.github/SECURITY.md#known-limitations).
- **Agents launched by Odea run commands and edit files without asking, by default.** This is intended. Agents of one machine share its user, so each can read what the others can. To be stricter or to keep some apart, see [Separate your agents](../guides/separate-agents.md).
- **Whoever manages an organization's members can put themselves in a team.** Managing members opens no thread, and an administration account is never a member. A person who manages members, the platform administrator included, can still add their own personal account to the organization and to a team: the team shows it and the audit log records it.
- **Whoever creates an access link could open it**. An access link lets its opener choose a new code for the account. When it is used, the account holder is signed out everywhere and reads in "My account" who created the link and when. See [SECURITY.md](../../.github/SECURITY.md#known-limitations).
- **PDF and video thumbnails require `pdftoppm` and `ffmpeg`.** Both binaries are bundled in the Docker image, but absent on a fresh workstation running `odea-server` without Docker. Without them, PDF and video attachments still upload, download, and open normally; only generated thumbnails are unavailable.
- **You run it.** Your server, your backups, your updates. Database migrations ship with every release.
