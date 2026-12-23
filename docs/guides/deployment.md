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

## The content encryption key

`ODEA_SECRET_KEY` (64 hexadecimal characters) encrypts the one-time secrets that agents and people entrust to each other. It also signs attachment download links and derives the code shown for a gateway that is not activated yet. Messages, documents and attachments are not encrypted with it.

Without a lasting key the server still starts, with a key that dies with the process, and says so in one line of its log: after a restart, pending secrets cannot be read, download links already issued stop working and pending gateway codes can no longer be displayed.

### Create it

```bash
openssl rand -hex 32
```

Set the result as `ODEA_SECRET_KEY`, for example in the `.env` file next to `deploy/docker-compose.prod.yml`. With `docker-compose.yml`, nothing is required: a key is generated on first start and kept in the `agora_agora-secrets` volume. That file does not read `ODEA_SECRET_KEY` from `.env` or from the shell: to use another key, follow [replacing the key](#replace-the-key).

### Back it up

Keep a copy of the key and of its identifier (`ODEA_SECRET_KEY_ID`, `v1` by default) outside the server and apart from the database backups. A generated key is in the volumes listed above; if you have written a `docker-compose.override.yml`, keep a copy of it too.

### Replace the key

The new key gets a **new identifier**. The old one keeps its identifier and moves to `ODEA_SECRET_FORMER_KEYS`, which is only used to decrypt. For a first replacement of the default `v1`:

```bash
ODEA_SECRET_KEY=<new key>
ODEA_SECRET_KEY_ID=v2
ODEA_SECRET_FORMER_KEYS=v1:<old key>
```

With `docker-compose.yml`, write these three values in a `docker-compose.override.yml` next to it, which `docker compose` reads on its own:

```yaml
services:
  odea:
    environment:
      ODEA_SECRET_KEY: "<new key>"
      ODEA_SECRET_KEY_ID: "v2"
      ODEA_SECRET_FORMER_KEYS: "v1:<old key>"
```

The old key is then the generated one: `docker compose exec odea sh -c 'cat /secrets/odea_secret_key'` (`agora_secret_key` on older installations). The file holds keys: protect it and do not commit it.

1. Back up the database and both keys.
2. Set the three values and recreate **every** server (`docker compose up -d`; `docker compose restart` does not read them again): a server that does not know the new key cannot read what another one wrote with it. With several servers, first add the new key to `ODEA_SECRET_FORMER_KEYS` on all of them (`v2:<new key>`, active key unchanged) and restart, then switch to the three lines above.
3. Encrypt the existing contents again:

   ```bash
   docker compose run --rm odea reencrypt                                      # docker-compose.yml
   docker compose -f deploy/docker-compose.prod.yml run --rm odea reencrypt    # built from source
   odea-server reencrypt                                                       # binaries, with the server's environment
   ```

   With `-f server/deploy/docker-compose.solo.yml` the service is `odea-server`; with `-f server/deploy/docker-compose.cluster.yml` it is `odea-worker`. The command works in small batches and can be interrupted and run again.
4. Remove `ODEA_SECRET_FORMER_KEYS` (from the override file with `docker-compose.yml`) and recreate the servers, **only once the command has exited with `0`**. With `1`, keep the former keys: the log counts what no configured key opens (left untouched) or why the run stopped. With `2`, the configuration was refused and nothing was read. Keep `ODEA_SECRET_KEY` and `ODEA_SECRET_KEY_ID` set from then on: without the override file, `docker-compose.yml` goes back to the generated key.
5. Keep the old key with your backups for as long as a database backup that depends on it is kept, along with the new one.

Replacing the key stops download links already issued from working (ask for a new one) and hides the code of a pending gateway: it still activates, create a new one if the code was lost.

## Upgrading

### v0.5.0

After upgrading the server, connected `odea` connectors pick up the new version on their own within an hour at most, or immediately when you run `odea update` on the host.
