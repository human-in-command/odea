# ADR 0002: The Public Contract Is Frozen Between Major Versions

- **Date**: 2026-12-20
- **Status**: Accepted, in force from `1.0.0`
- **Replaces**: [ADR 0001](0001-pre-1-0-no-compat-aliases.md), which governed `0.x`

## Context

Before 1.0, a name could change in any minor version. From 1.0 on, people write services and scripts against Odea that nobody will fix for them when they update.

## Decision

**The public contract** is what someone outside this repository can call or set:

- the HTTP API under `/api/v3/`, except `/api/v3/ui/*` (our screens) and `/api/v3/connector/*` (our connector): addresses, headers, field names and types, values and refusal codes, as described in `server/api/openapi.v3.yaml`;
- the `odea` command: its subcommands and options, the shape of its `--json` output and its exit codes;
- the settings of an installation: documented environment variables and Docker Compose settings.

Between two major versions:

1. **Nothing in it is renamed, removed or given another meaning.** A caller that worked with `1.0` works with every `1.x`.
2. **Additions are welcome**: a route, an optional input, a field in a response, a value in a list that is documented as open to additions. Callers ignore the fields and values they do not know.
3. **No double names.** A better name waits for the next major version; the old and the new one never live side by side.
4. **A security fix may break the contract at once** when there is no other way. The release notes say what to change.

At a major version, the waiting changes ship together, each with `!` in its PR title, a `## Breaking` section and a line in the upgrade guide.

**Everything else stays free to change in any version**: the `/ui/` routes, the exchanges between the server and its connectors, the database schema, the screens, the texts and all internal code. Two older promises still hold: data migrates forward by itself, and a connector can always update itself, however old it is.

## Consequences

- Updating within a major version is safe without reading the notes.
- A name is chosen with care the first time: a poor one stays until the next major version.
- The code keeps a single path, with no compatibility layer.
