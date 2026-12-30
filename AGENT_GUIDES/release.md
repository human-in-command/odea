# Release: Versions, Release Notes and Signed Connectors

How changes are recorded, how a version is cut, and how connector binaries reach workstations.

## Versioning

- [Semantic Versioning](https://semver.org/). The public contract breaks only in a major version; a minor version adds, a patch fixes ([ADR 0002](../docs/adr/0002-frozen-public-contract-between-major-versions.md) says what the contract covers).
- No double names: a rename inside the project ships at once with all callers, docs and tests; a rename in the public contract waits for the next major version. The names it will remove are listed in [renamed.md](../docs/reference/renamed.md).
- The server, the image and the connector share one version, carried by the Git tag `v<version>`, placed by the PO on a green `main`.

### Test versions and stable versions

| | Test version `vX.Y.Z-rc.N` | Stable version `vX.Y.Z` |
|---|---|---|
| When | As soon as a batch of work is ready, on a green `main` | After 24 hours of real use of the last test version without a serious problem, and the required trials below |
| Pace | As often as needed | As soon as it is ready |
| Who decides | The PO alone | The human in charge, on a card the PO sends |

- Required trials before a stable version, on the last test version: a fresh installation, an upgrade from the previous stable version, and every new feature the maintainers do not use themselves. A problem that daily use cannot show is only found there.
- A serious bug in a stable version is fixed by `vX.Y.Z+1` without waiting for the 24 hours, with the human's agreement.
- A `-rc` tag is published as a GitHub **Pre-release** and its image gets the Docker tag `rc` (and the exact version); it never moves `latest` nor `X.Y`. Only a stable tag does.
- The notes and `changelog.json` of a stable version cover everything since the **previous stable** version (`-rc` tags are skipped); those of a test version cover what changed since the nearest tag.
- Going from a `-rc` to the stable version needs nothing special: connectors order `X.Y.Z-rc.N` before `X.Y.Z`, with numeric ordering inside the `rc` number (`rc.2` before `rc.10`), and migrations are additive.
- Public installation instructions always lead to the stable version, with one line for those who want to try a test version.

### Milestones: which version carries a fix

- One GitHub milestone per stable version, named `X.Y.Z` (no `v`, no `-rc`). As soon as a pull request is merged, its issue gets the milestone of the version that will contain it; a pull request without an issue carries it itself. If a fix slips, the milestone changes.
- Only where someone outside the project took part (not a bot, not a maintainer), one short message per version and per subject, posted **after** checking that the version is live: for a test version, `This is in the test version [vX.Y.Z-rc.N](link), if you want to try it now. It will be in the stable version X.Y.Z.`; for a stable version, `This is now available in [vX.Y.Z](link). Thank you for your help.` A `-rc.2` only notifies someone it concerns. Every other message to an outside person is reviewed by a human first.
- Definition of done: an issue is done when its milestone is set; a version is done when the people concerned are told and its milestone is closed.

## PR Titles and Release Notes

The GitHub release notes are generated automatically from merged pull requests when a version tag is pushed. [`CHANGELOG.md`](../CHANGELOG.md) is separate and hand-written: a short summary of each stable version, linking to its release notes, added in a pull request just before the tag.

- **PR title convention** (enforced by CI): `<type>[!]: <summary> (#<issue>)`
  - Allowed `<type>`: `feat`, `fix`, `perf`, `refactor`, `docs`, `ci`, `chore`, `test`.
  - Add `!` right after `<type>` (e.g. `feat!:`) for breaking changes. A `!` PR must include a non-empty `## Breaking` section in its description stating what callers or operators must change.
  - `(#<issue>)` is required for `feat`, `fix`, and `perf` (optional for `refactor`, `docs`, `ci`, `chore`, and `test`).
  - Squash merge keeps the PR title as the commit message on `main`.
- **At tag time**: `.github/workflows/release.yml` resolves merged PRs since the previous tag, applies `type:<type>` (and `breaking`) labels so `.github/release.yml` groups them cleanly, creates the GitHub Release with `gh release create --generate-notes` (including the `compare/vA...vB` link), and attaches `changelog.json` (`version`, `date`, `previous_version`, `entries`) as a release asset. Nothing is written back to `main`.
- Never put a private tracker ID, host or person in a PR title or description.

A change that makes an open session act differently is also announced to agents: [agent-texts](agent-texts.md#announcing-a-change-to-agents).

## Cutting a Version (maintainers)

A version is a tag `vX.Y.Z` placed by the PO on a green `main` or on its stabilization branch `release/<X.Y>`. Agents never tag.

- **Stabilization branch (`release/<X.Y>`)**: when a minor release enters final RC freeze (so `main` can move on to the next version), the PO cuts `release/<X.Y>` from the verified RC commit. Stable tags `vX.Y.Z` and patch fixes (`X.Y.Z+1`, cherry-picked from `main`) are cut from `release/<X.Y>`; once the next minor version ships, `release/<X.Y>` is retired.

1. The PO checks that CI is green on the target commit (`main` or `release/<X.Y>`) and the leak gate is clean.
2. The PO tags that commit `v<version>` and pushes the tag.
3. The tag triggers `.github/workflows/release.yml`: it cross-compiles the six connector targets, smoke-tests them natively on Linux, macOS and Windows, generates release notes and `changelog.json` from merged PRs since the previous tag, publishes a GitHub Release with `SHA256SUMS` and `changelog.json`, and pushes a multi-arch image to GHCR after a boot test.
4. Upgrade instances as described in [deployment](../docs/guides/deployment.md#upgrading).

A published tag or release is never moved or rewritten: fix forward with a new patch version.

## Connector Binaries

Workstations download the `odea` connector from their own Odea instance, never from a third party, and verify it before replacing themselves.

- Each instance has its own Ed25519 signing key. On enrollment, the connector pins the instance's public key (trust on first use); every update is checked against the SHA-256 digest and signature, then canary self-tested with automatic rollback. Details: [SECURITY.md](../.github/SECURITY.md#security-architecture).
- The Docker image signs and publishes the bundled binaries into its binaries directory on first boot.
- Outside Docker, publish with `tools/odea-publish` (stdlib Python + `openssl`):

  ```bash
  tools/odea-publish create-key                        # once: private key, mode 0600, outside the repo
  tools/odea-publish publish <version> --from-dir <dir>  # copy, hash, sign, verify, write manifest
  tools/odea-publish verify <version>
  tools/odea-publish serve <version>                  # serve it to every machine
  ```

  Optional `--machines` publishes to a canary subset first; `current <version>` switches back to an earlier published version. A published version is never overwritten.
- The signing key never enters the repository, a log, a message or a container image. Key and binaries locations for a given machine go in `AGENT.local.md`.
