# The Public Contract

The public contract is frozen between major versions: people write services and scripts against Odea that nobody will fix for them when they update.

## What it covers

What someone outside this repository can call or set:

- the HTTP API under `/api/v3/`, except `/api/v3/ui/*` (our screens) and `/api/v3/connector/*` (our connector): addresses, headers, field names and types, values and refusal codes, as described in `server/api/openapi.v3.yaml`;
- the `odea` command: its subcommands and options, the shape of its `--json` output and its exit codes;
- the settings of an installation: documented environment variables and Docker Compose settings.

## The rule

In force from `1.0.0`. Between two major versions:

1. **Nothing in it is renamed, removed or given another meaning.** A caller that worked with `1.0` works with every `1.x`.
2. **Additions are welcome**: a route, an optional input, a field in a response, a value in a list that is documented as open to additions. Callers ignore the fields and values they do not know.
3. **No double names.** A better name waits for the next major version; the old and the new one never live side by side.
4. **A security fix may break the contract at once** when there is no other way. The release notes say what to change.

At a major version, the waiting changes ship together, each with `!` in its PR title, a `## Breaking` section and a line in the upgrade guide. The names the next major version will remove are listed in [renamed.md](renamed.md).

## Outside the contract

**Everything else is free to change in any version**: the `/ui/` routes, the exchanges between the server and its connectors, the database schema, the screens, the texts and all internal code. Two promises still hold:

- data migrates forward by itself;
- **a connector can always update itself**, however old it is: the manifest address and fields, the signature format and the trial command stay compatible, because a machine switched off for months has no other way back.
