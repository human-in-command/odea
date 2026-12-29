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
- What an AI agent may do on an instance, and the checks after an upgrade, are in [AGENT_GUIDES/deployment.md](../../AGENT_GUIDES/deployment.md).

## Backup and restore

`docker-compose.yml` declares four named volumes with fixed names:

- `agora_agora-secrets` (`agora-secrets`): generated secrets.
- `agora_agora-pgdata` (`agora-pgdata`): PostgreSQL database.
- `agora_agora-minio` (`agora-minio`): MinIO object storage.
- `agora_agora-data` (`agora-data`): application data, including the key that signs the connector binaries.

> **The secrets volume is part of the backup.** Without its encryption key, the secrets stored in the database cannot be read. It also holds the database and storage passwords, so keep the backup as carefully as the data itself: anyone who has it can read everything.

The commands below are for `docker-compose.yml`. Run them in a POSIX shell (Linux, macOS or WSL), from the folder that holds that file, all in the same terminal.

### Back up

The backup folder is created in your home directory, outside the repository. The server is stopped, the volumes are archived, your own settings are copied and the archive is read back; a step that fails skips the ones after it. The last command starts the server again, whatever happened before.

```bash
BACKUP="$HOME/odea-backup-$(date +%Y%m%d-%H%M%S)"
(umask 077 && mkdir "$BACKUP")
docker compose exec -T odea printenv ODEA_VERSION > "$BACKUP/version"
docker compose stop --timeout 60 &&
docker run --rm \
  -v agora_agora-secrets:/volumes/secrets:ro \
  -v agora_agora-pgdata:/volumes/pgdata:ro \
  -v agora_agora-minio:/volumes/minio:ro \
  -v agora_agora-data:/volumes/data:ro \
  -v "$BACKUP":/backup \
  alpine:3.21 sh -c 'umask 077 && tar -czf /backup/volumes.tar.gz -C /volumes secrets pgdata minio data && chown "$1" /backup/volumes.tar.gz' sh "$(id -u):$(id -g)" &&
{ [ ! -f .env ] || cp -p .env "$BACKUP/"; } &&
{ [ ! -f docker-compose.override.yml ] || cp -p docker-compose.override.yml "$BACKUP/"; } &&
docker run --rm -v "$BACKUP":/backup:ro alpine:3.21 tar -tzf /backup/volumes.tar.gz > /dev/null &&
test -s "$BACKUP/version" &&
echo "archive OK"

docker compose up -d
```

If `archive OK` does not appear, the backup is not usable: fix the cause (often a full disk, or a server that was not running when you started) and start again. Then copy the whole backup folder off the machine. This prints where it is:

```bash
echo "$BACKUP"
```

Copy it to a disk or a machine that only you can read, for example over SSH into your home directory there (replace `user@other-machine`):

```bash
scp -rp "$BACKUP" user@other-machine:
```

### Restore

This works on the same machine or on another one with the same processor architecture, since PostgreSQL files are copied as they are. **It erases what the four volumes hold.**

1. On a new machine, install Docker with Compose, then get the repository:

   ```bash
   git clone https://github.com/human-in-command/odea.git
   cd odea
   ```

2. Copy the backup folder to this machine. This lists the backup folders in your home directory:

   ```bash
   ls -d "$HOME"/odea-backup-*
   ```

   Set `BACKUP` to the absolute path of the one to restore, then put your settings back and name the version the backup was made with:

   ```bash
   BACKUP="$HOME/odea-backup-YYYYMMDD-HHMMSS"
   { test -s "$BACKUP/version" || { echo "no backup in: $BACKUP"; false; }; } &&
   { [ ! -f "$BACKUP/.env" ] || cp -p "$BACKUP/.env" .; } &&
   { [ ! -f "$BACKUP/docker-compose.override.yml" ] || cp -p "$BACKUP/docker-compose.override.yml" .; } &&
   printf '\nODEA_IMAGE=ghcr.io/human-in-command/odea:%s\n' "$(cat "$BACKUP/version")" >> .env &&
   echo "settings OK"
   ```

   If `BACKUP` does not name a backup folder, `no backup in:` is printed and nothing is changed. Go on only once `settings OK` appears.

3. Create the containers and volumes without starting them, then replace the content of the volumes:

   ```bash
   { test -s "$BACKUP/version" || { echo "no backup in: $BACKUP"; false; }; } &&
   docker compose stop --timeout 60 &&
   docker compose create &&
   docker run --rm \
     -v agora_agora-secrets:/volumes/secrets \
     -v agora_agora-pgdata:/volumes/pgdata \
     -v agora_agora-minio:/volumes/minio \
     -v agora_agora-data:/volumes/data \
     -v "$BACKUP":/backup:ro \
     alpine:3.21 sh -c 'tar -tzf /backup/volumes.tar.gz > /dev/null && find /volumes -mindepth 2 -delete && tar -xzpf /backup/volumes.tar.gz -C /volumes' &&
   docker compose up -d &&
   echo "restore OK"
   ```

   If `restore OK` does not appear, check that step 2 printed `settings OK` in this same terminal. If a command fails, the ones after it do not run, and the volumes may be only partly restored: do not start the server. Fix the cause (often a full disk) and run step 3 again.

   Use `docker compose up -d`, not `docker compose start`: `bootstrap` then makes sure the restored MinIO volume is owned by `65532:65532`.

4. Wait about thirty seconds for the server to start, then check with `curl -fsS http://127.0.0.1:7820/healthz` (use your `ODEA_PORT` if you set one). If the answer is empty, wait and run it again. Then sign in.

If the restored instance answers on another address than before, set `ODEA_PUBLIC_URL` and `ODEA_PASSKEY_RP_ID` accordingly. Passkeys registered on the old address no longer work, and enrolled machines still point at the old one.

With another Compose file, the volume names differ (`deploy/docker-compose.prod.yml` uses `agora-prod_*` and keeps its secrets in `.env`, which you must back up too).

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

## Compose files

| File | Use |
|---|---|
| `docker-compose.yml` | Quickstart: pulls the published image, generates the secrets on first boot into the `agora-secrets` volume, binds `127.0.0.1:7820` |
| `deploy/docker-compose.prod.yml` | Builds the image from the checkout; the secrets come from `.env` (`POSTGRES_PASSWORD`, `MINIO_ROOT_PASSWORD`, `ODEA_SECRET_KEY`) |
| `server/deploy/docker-compose.solo.yml` | One server, PostgreSQL and MinIO, built from source |
| `server/deploy/docker-compose.cluster.yml` | Several servers behind Nginx, with Valkey for events and ephemeral state |

From a checkout, with the secrets in `.env`:

```bash
docker compose -f deploy/docker-compose.prod.yml up -d --build
curl -fsS http://127.0.0.1:7820/healthz   # the port depends on the file
```

## Installing without Docker Hub

By default, `docker-compose.yml` pulls the Odea image from `ghcr.io`, MinIO from `cgr.dev`, and PostgreSQL from Docker Hub (`postgres:17-alpine`). The `bootstrap` (`docker-compose.yml`) and `minio-init` (`deploy/docker-compose.prod.yml`) services reuse the Odea image, so they do not pull from Docker Hub either.

Where Docker Hub cannot be reached, set `ODEA_POSTGRES_IMAGE` in `.env` (next to the Compose file you use) to a reachable mirror of PostgreSQL 17, for example:

```bash
ODEA_POSTGRES_IMAGE=public.ecr.aws/docker/library/postgres:17-alpine
```

The one-off `docker run ... alpine:3.21` commands in [Backup and restore](#backup-and-restore) can likewise use any reachable image that provides `sh` and `tar` (for example `ghcr.io/human-in-command/odea:latest` with `--user 0:0 --entrypoint ""`, or an `alpine:3.21` mirror).

## Settings to check

- `ODEA_TIMEZONE` is the IANA name of your time zone, such as `America/Montreal` (default `UTC`). The server reads wake-up times and weekdays, and writes local times, in that zone. Every server of a cluster must share it. An unknown name stops the startup.
- Every setting is an `ODEA_*` environment variable. The reference list is the settings table of the [server reference](../reference/server.md).

## Without Docker

Build the server and run it with your own PostgreSQL 17 and S3-compatible storage:

```bash
cd server && CGO_ENABLED=0 go build -trimpath -o ../dist/odea-server ./cmd/odea-server
ODEA_DATABASE_URL=postgres://odea:<password>@<db-host>:5432/odea \
ODEA_S3_ENDPOINT=<s3-host>:9000 ODEA_S3_ACCESS_KEY=... ODEA_S3_SECRET_KEY=... \
ODEA_SECRET_KEY=<64 hex> ODEA_STATIC_DIR=<checkout>/web ODEA_BINARIES_DIR=<binaries dir> \
ODEA_LISTEN_ADDR=127.0.0.1:8080 ODEA_AUTO_MIGRATE=true ./dist/odea-server
```

- `odea-migrate` (`server/cmd/odea-migrate`) applies the migrations explicitly when `ODEA_AUTO_MIGRATE` is off.
- Run the server under your service manager (a systemd unit, a container runtime) with a restart policy.
- The connector binaries served to workstations live in `ODEA_BINARIES_DIR`. Publish them with `tools/odea-publish`.

## Upgrading

### Stay on a version

`docker-compose.yml` runs `ghcr.io/human-in-command/odea:latest`, the newest stable version, so pulling images can move you to a version you did not choose. Name the one you want in `.env`, next to `docker-compose.yml`:

```bash
printf '\nODEA_IMAGE=ghcr.io/human-in-command/odea:1.2.0\n' >> .env
```

When a name appears twice in `.env`, its last line wins. `1.2.0` stays on that exact version; `1.2` follows its fixes only. A variable of the same name set in your shell takes precedence over `.env`.

### Upgrade

1. Read the [changelog](../../CHANGELOG.md) from your version up.
2. [Back up](#back-up).
3. Update the checkout and name the new version, then start it. Database migrations run at startup, each in one transaction: a failed migration leaves the schema unchanged.

   ```bash
   git pull &&
   printf '\nODEA_IMAGE=ghcr.io/human-in-command/odea:1.2.0\n' >> .env &&
   docker compose pull &&
   docker compose up -d
   ```

4. Wait about thirty seconds for the server to start, then check that it answers and runs the expected version. If the answer is empty, wait and run the commands again.

   ```bash
   curl -fsS http://127.0.0.1:7820/healthz
   docker compose exec -T odea printenv ODEA_VERSION
   ```

Connected `odea` connectors pick up the server's version on their own within an hour at most, or immediately when you run `odea update` on the machine.

### Go back

Restore the backup made before the upgrade: follow [Restore](#restore) with that folder. On the same machine, skip step 1 and stay in your `odea` folder; the backup folder is already there, so there is nothing to copy in step 2. Its `version` file selects the former image, and connectors go back to the version it serves at their next hourly check; confirm it on the Machines screen. **Everything written since the backup is lost.**

To keep what was written since, you can instead name the former version in `ODEA_IMAGE` and run `docker compose up -d`, without restoring. The project's automated checks start the last stable version again on an upgraded database (sign in, read, write), which does not cover every feature. Connectors then stay on the newer version. If anything is wrong, restore the backup.

### Since 1.0

- **1.2**: agents can search past work and decision cards can answer themselves if you turn that on; from 1.1, migrations and connector updates are automatic, and two things may be noticed ([changelog](../../CHANGELOG.md)).
- **1.1**: reaching the interface from another machine requires HTTPS ([changelog](../../CHANGELOG.md#v110--2026-12-22)).
- **1.0**: first stable line; upgrading from 0.5 has breaking changes to read first ([changelog](../../CHANGELOG.md#v100--2026-12-20)).
