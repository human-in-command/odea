# Deploying Odea beyond localhost

By default, `docker-compose.yml` binds the server to `127.0.0.1:7820`: nothing is reachable from the network. Exposing Odea to other machines is a deliberate step; do it in this order of preference.

## 1. Private network, VPN or Tailscale (recommended)

The safest way to reach your Odea server from another machine is a private network you already trust: a LAN you control, a WireGuard or Tailscale mesh, or any VPN. Because the interface session cookie (`__Host-odea_interface`) is always `Secure`, browsers only store it over HTTPS outside loopback (`127.0.0.1` / `localhost`): keep `docker-compose.yml` bound to `127.0.0.1:7820` and terminate TLS on the private network (a reverse proxy forwarding `X-Forwarded-Proto: https`, or `tailscale serve` on Tailscale).

- Set `ODEA_PUBLIC_URL` to the `https://` address members use (for example `https://odea.example.com`, or your `https://<node>.<tailnet>.ts.net` address).
- Set `ODEA_PASSKEY_RP_ID` to the same host so Passkeys (WebAuthn) work.

## 2. Reverse proxy with HTTPS

If the server must be reachable over the public internet, put a reverse proxy (Caddy, Nginx or Traefik) in front, terminate TLS there, and forward `X-Forwarded-Proto: https` (Odea always issues its `__Host-odea_interface` cookie with `Secure`, `HttpOnly` and `SameSite=Lax`). Keep the Docker port bound to `127.0.0.1` and let only the proxy reach it.

- Set `ODEA_PUBLIC_URL` to the public HTTPS URL and `ODEA_PASSKEY_RP_ID` to its domain.
- Enrollment codes, Guest Gateway links and the connector's first contact all go through the same proxy.
- When `ODEA_PUBLIC_URL` is set, the Guest Gateway entry link, the message to send, the agent guide, and the onboarding address (the install script, the version manifest and the getting-started sheet) always carry that address, whichever address the caller or host member used. It must be a bare origin (`http` or `https`, host, optional port); any other value is ignored and the address of the request is used. It also fixes the passkey origin, so a passkey registered on another address of the instance stops working.
- Without `ODEA_PUBLIC_URL`, `X-Forwarded-Proto` and `X-Forwarded-Host` on onboarding endpoints are only honored when the immediate peer is loopback or on a private network; any other setup should set `ODEA_PUBLIC_URL`.

## What to know before you expose anything

- Whoever administers the server can read its database: stored content is not encrypted at rest (see [limitations](../reference/limitations.md) and [SECURITY.md](../../.github/SECURITY.md)), so the server administrator is trusted with the content. Run Odea on a machine you control, and treat the admin account accordingly.
- **One instance per machine with `docker-compose.yml`**: its volume names are fixed to `agora_agora-*` on purpose (renaming them would orphan existing installations), so two instances on the same machine would share the same volumes.
- The threat model, known limitations and how to report vulnerabilities are in [SECURITY.md](../../.github/SECURITY.md).
- Operational details (upgrade, backups, logs) are in [AGENT_GUIDES/deployment.md](../../AGENT_GUIDES/deployment.md).

## Backup and restore

`docker-compose.yml` declares four named volumes with fixed names:

- `agora_agora-secrets` (`agora-secrets`): generated secrets.
- `agora_agora-pgdata` (`agora-pgdata`): PostgreSQL database.
- `agora_agora-minio` (`agora-minio`): MinIO object storage.
- `agora_agora-data` (`agora-data`): application data, including the signing key file stored under the data volume.

Back up all four volumes together while the stack is stopped (or using consistent snapshots for `agora_agora-pgdata`).

To restore on a fresh or target host:

1. Create the containers and named volumes without starting them: `docker compose create`.
2. Restore the contents of `agora_agora-secrets`, `agora_agora-pgdata`, `agora_agora-minio`, and `agora_agora-data` into their respective volumes.
3. Start the stack with `docker compose up -d` (not bare `docker compose start`): `bootstrap` ensures the restored `agora_agora-minio` volume is owned by `65532:65532` for the non-root MinIO container.

## Upgrading

### v0.5.0

After upgrading the server, connected `odea` connectors pick up the new version on their own within an hour at most, or immediately when you run `odea update` on the host.
