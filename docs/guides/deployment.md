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

### With Dokploy

Tried with Dokploy v0.32.3 and Odea 1.4.0, by pasting `docker-compose.yml` into a Docker Compose service:

1. Remove the two `build:` sections (three lines each) before you paste the file. Dokploy always builds what they describe, and the pasted file comes without the source code, so the deployment fails.
2. Set `ODEA_IMAGE` and `ODEA_PUBLIC_URL` in the service's environment variables.
3. Add a domain with HTTPS for the service `odea`, port `7820`, then deploy. Without HTTPS, browsers do not keep you signed in.

Install Odea only once per server: see below.

## What to know before you expose anything

- Whoever administers the server host still holds the encryption key in memory: stored content is encrypted at rest (`AES-256-GCM`, enabled by default on new installations with a durable `ODEA_SECRET_KEY`), which protects backups separated from the key, but is not end-to-end encryption (see [limitations](../reference/limitations.md) and [SECURITY.md](../../.github/SECURITY.md)). Run Odea on a machine you control, keep the key separate from data backups, and treat the host admin account accordingly.
- **One instance per machine with `docker-compose.yml`**: its volume names are fixed to `agora_agora-*` on purpose (renaming them would orphan existing installations), so two instances on the same machine share the same data, even in another folder or under another Compose project name. A restore or `docker compose down -v` in one reaches the other.
- The threat model, known limitations and how to report vulnerabilities are in [SECURITY.md](../../.github/SECURITY.md).
- What an AI agent may do on an instance, and the checks after an upgrade, are in [AGENT_GUIDES/deployment.md](../../AGENT_GUIDES/deployment.md).

## Backup and restore

`docker-compose.yml` declares four named volumes with fixed names:

- `agora_agora-secrets` (`agora-secrets`): generated secrets.
- `agora_agora-pgdata` (`agora-pgdata`): PostgreSQL database.
- `agora_agora-minio` (`agora-minio`): MinIO object storage.
- `agora_agora-data` (`agora-data`): application data, including the key that signs the connector binaries.

> **The encryption key and the data belong to two different risks.** Without `ODEA_SECRET_KEY` (and any former key used when the backup was taken), an encrypted PostgreSQL and MinIO backup is **unreadable**. Conversely, an archive that bundles `agora-secrets` (or `.env`) together with `pgdata` and `minio` **protects nothing** if that archive leaks: anyone who has both the backup and the key can read everything. Encrypt any combined archive separately, or store the key apart from the data backup.

Two scripts in `deploy/` back up and restore an installation made with `docker-compose.yml`. Run them from your checkout, in a shell with Bash (Linux, macOS or WSL).

### Without a clone

If you installed Odea from `docker-compose.yml` alone, as in the [README](../../README.md#quickstart), get the two scripts once. Run this in the folder that holds `docker-compose.yml`:

```bash
mkdir -p deploy
curl -fsSL https://raw.githubusercontent.com/human-in-command/odea/main/deploy/backup.sh -o deploy/backup.sh
curl -fsSL https://raw.githubusercontent.com/human-in-command/odea/main/deploy/restore.sh -o deploy/restore.sh
chmod +x deploy/backup.sh deploy/restore.sh
```

The commands below then work from that folder as they are. Keep the scripts in `deploy/`: they look for `docker-compose.yml` in the folder above them.

### Back up

```bash
deploy/backup.sh
```

The script stops Odea (PostgreSQL and MinIO included, so that their files are copied at rest), saves the four volumes, `.env` and `docker-compose.override.yml`, and starts Odea again, even after a failure. It writes two files in your home directory, readable by you only: `odea-backup-<version>-<date>.tar.gz` and its `.sha256` checksum. `deploy/backup.sh <folder>` writes them in another folder.

If `backup OK` does not appear, there is no new backup: fix the cause (often a full disk) and start again. Then copy both files to a disk or a machine that only you can read, for example over SSH (replace the file name and `user@other-machine`):

```bash
scp -p "$HOME"/odea-backup-1.4.0-20270101-120000.tar.gz* user@other-machine:
```

### Restore

This works on the same machine or on another one with the same processor architecture, since PostgreSQL files are copied as they are.

1. On a new machine, install Docker with Compose, then get the repository:

   ```bash
   git clone https://github.com/human-in-command/odea.git
   cd odea
   ```

   Without Git, create the folder, download `docker-compose.yml`, then [get the scripts](#without-a-clone):

   ```bash
   mkdir -p odea && cd odea
   curl -fsSLO https://raw.githubusercontent.com/human-in-command/odea/main/docker-compose.yml
   ```

2. Copy the archive and its `.sha256` file to this machine, then name the archive:

   ```bash
   deploy/restore.sh "$HOME/odea-backup-<version>-<date>.tar.gz"
   ```

   The script first checks the archive against its checksum, and refuses a damaged one without changing anything. It also changes nothing when the four volumes already hold data, or when your `.env` or `docker-compose.override.yml` differ from those of the backup: add `--force` to replace them. **`--force` erases what the four volumes hold.** It then restores the settings and the volumes, names the version of the backup in `ODEA_IMAGE` (in `.env`) and starts Odea.

   If `restore OK` does not appear after the volumes started to change, they may be only partly restored: do not start the server. Fix the cause (often a full disk) and run the command again with `--force`.

3. Wait about thirty seconds for the server to start, then check with `curl -fsS http://127.0.0.1:7820/healthz` (use your `ODEA_PORT` if you set one). If the answer is empty, wait and run it again. Then sign in.

A backup folder made with the commands of an earlier version of this guide is restored with the guide of that version.

If the restored instance answers on another address than before, set `ODEA_PUBLIC_URL` and `ODEA_PASSKEY_RP_ID` accordingly. Passkeys registered on the old address no longer work, and enrolled machines still point at the old one.

**Restoring older encrypted backups**: an older backup stays readable after later key rotations as long as the key that sealed it is still available in `ODEA_SECRET_KEY` (or in `ODEA_SECRET_FORMER_KEYS` if you restore onto a server running a newer active key). Without that matching key, restoring the database and object store succeeds at the storage level, but encrypted rows and attachments cannot be opened.

The scripts do not handle another Compose file, whose volume names differ: back up those volumes with your own tools (`deploy/docker-compose.prod.yml` uses `agora-prod_*` and keeps its secrets in `.env`, which you must back up too).

## Locked out

If a platform administrator can still sign in, they create an access link for your account: Administration, Accounts, "Access link". If none can, create the link on the server, for an administrator account:

```bash
docker compose run --rm odea recover --login <login>
```

Without Docker, run `odea-server recover --login <login>` with the server's `ODEA_DATABASE_URL` and `ODEA_PUBLIC_URL`.

The command prints a link that works once, for 24 hours. Open it and choose a new code: your other browsers are signed out and your passkeys are kept. A link still pending for that account is revoked. Without `ODEA_PUBLIC_URL`, replace the placeholder address in the printed link with the one you open Odea at. Whoever can run this command can take over an administrator account: keep access to the server and its database as protected as that account.

## The content encryption key

`ODEA_SECRET_KEY` (64 hexadecimal characters, `AES-256-GCM`) encrypts stored thread content, documents, decks, notes, attachments, keyed search marks, one-time secrets, and the API keys entrusted to Odea (always, even with `ODEA_CONTENT_ENCRYPTION=off`) at rest. It also signs attachment download links and derives the code shown for a gateway that is not activated yet.

### Where the key lives

`ODEA_SECRET_KEY` is never written to PostgreSQL or MinIO:

- With `docker-compose.yml`: generated on first start and stored in the `agora_agora-secrets` volume (`/secrets/odea_secret_key`), unless overridden in `docker-compose.override.yml`.
- With `deploy/docker-compose.prod.yml`, `server/deploy/docker-compose.solo.yml`, or `server/deploy/docker-compose.cluster.yml`: stored in the `.env` file passed to Docker Compose.
- Without Docker: provided in the server process environment (`ODEA_SECRET_KEY`, `ODEA_SECRET_KEY_ID`, `ODEA_SECRET_FORMER_KEYS`).

### Default behavior on new and existing installations

- **New installations**: when a durable `ODEA_SECRET_KEY` is configured on an empty database, Odea starts with content encryption **`on`** automatically.
- **Upgraded installations**: an existing installation is **never** switched on by an upgrade. It remains in plain text until you explicitly set `ODEA_CONTENT_ENCRYPTION=on` (and configure a durable `ODEA_SECRET_KEY`).
- **Without a durable key**: the server refuses `ODEA_CONTENT_ENCRYPTION=on`. With encryption `off`, it still starts with an ephemeral key that dies with the process and logs a warning: after a restart, pending one-time secrets cannot be read, issued download links stop working, and pending gateway codes can no longer be displayed.

When encryption is enabled on an existing database, a resumable background task encrypts existing rows and attachments in small batches and populates search marks so search results remain unchanged. You can monitor remaining plain rows, attachments, and old-key items in the `/admin` console, or run `odea-server reencrypt` to finish the pass immediately.

### Create it

```bash
openssl rand -hex 32
```

Set the result as `ODEA_SECRET_KEY`, for example in the `.env` file next to `deploy/docker-compose.prod.yml`. With `docker-compose.yml`, nothing is required: a key is generated on first start and kept in the `agora_agora-secrets` volume. That file does not read `ODEA_SECRET_KEY` from `.env` or from the shell: to use another key, follow [replacing the key](#replace-the-key).

### Back it up

Keep a copy of `ODEA_SECRET_KEY` and its identifier (`ODEA_SECRET_KEY_ID`, `v1` by default) **outside the server and separate from database and object-store backups**:

- **A backup without the key is unreadable**: encrypted PostgreSQL dumps and MinIO snapshots cannot be decrypted if the key is lost.
- **A backup holding both the data and the key protects nothing**: storing the key inside the same unencrypted backup as `pgdata` and `minio` gives anyone who gets that backup access to all content.
- **Old backups stay readable**: keep retired keys in your key archive for as long as you keep database or object-store backups made with them; restoring an older backup only requires supplying that key again.

A generated key lives in `agora_agora-secrets`; if you have written a `docker-compose.override.yml`, keep a copy of it in your key archive too.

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

1. Back up the database, object storage, and both keys.
2. Set the three values and recreate **every** server (`docker compose up -d`; `docker compose restart` does not read them again): a server that does not know the new key cannot read what another one wrote with it. With several servers, first add the new key to `ODEA_SECRET_FORMER_KEYS` on all of them (`v2:<new key>`, active key unchanged) and restart, then switch to the three lines above.
3. Let the resumable background task rotate existing content, attachments, search marks, one-time secrets, and entrusted API keys to the new key, or run the command explicitly to complete it right away:

   ```bash
   docker compose run --rm odea reencrypt                                      # docker-compose.yml
   docker compose -f deploy/docker-compose.prod.yml run --rm odea reencrypt    # built from source
   odea-server reencrypt                                                       # binaries, with the server's environment
   ```

   With `-f server/deploy/docker-compose.solo.yml` the service is `odea-server`; with `-f server/deploy/docker-compose.cluster.yml` it is `odea-worker`. The command and background task both work in small batches and can be interrupted and resumed without losing data or encrypting anything twice.
4. Check the `/admin` console (Content encryption section) or the command exit code before removing `ODEA_SECRET_FORMER_KEYS`: remove a former key and recreate the servers **only once `/admin` reports that it is safe to remove (0 remaining rows and attachments) or `reencrypt` has exited with `0`**. With `1`, keep the former keys: the log counts what no configured key opens (left untouched) or why the run stopped. With `2`, the configuration was refused and nothing was read. Keep `ODEA_SECRET_KEY` and `ODEA_SECRET_KEY_ID` set from then on: without the override file, `docker-compose.yml` goes back to the generated key.
5. Keep the old key in your separate key archive for as long as any backup that depends on it is kept, so old backups remain readable.

Replacing the key stops download links already issued from working (ask for a new one) and hides the code of a pending gateway: it still activates, create a new one if the code was lost.

### Return to plain text before going back to an older version

An Odea release built before content encryption cannot read encrypted rows or encrypted attachments. If you plan to downgrade without restoring a pre-encryption backup, return every stored row and attachment to plain text first:

1. Keep `ODEA_SECRET_KEY` (and any needed `ODEA_SECRET_FORMER_KEYS`) configured, set `ODEA_CONTENT_ENCRYPTION=off` explicitly, and recreate every server (`docker compose up -d`).
2. Let the background task decrypt existing rows and attachments, or run `odea-server reencrypt` with `ODEA_CONTENT_ENCRYPTION=off` in the environment until it exits `0`:

   ```bash
   docker compose run --rm -e ODEA_CONTENT_ENCRYPTION=off odea reencrypt
   ```

3. Open `/admin` and confirm that **0 encrypted content rows and attachments remain** and that the status shows **ready for downgrade**.
4. Only then switch `ODEA_IMAGE` back to the older release and restart.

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

The [backup and restore](#backup-and-restore) scripts run their one-off containers from the Odea image, so they do not pull from Docker Hub either.

## Settings to check

- `ODEA_TIMEZONE` is the IANA name of your time zone, such as `America/Montreal` (default `UTC`). The server reads wake-up times and weekdays, and writes local times, in that zone. Every server of a cluster must share it. An unknown name stops the startup. Write it in `.env`, next to `docker-compose.yml`, then run `docker compose up -d`.
- `ODEA_UPDATE_CHECK` (default `false`) tells the administration screen when a newer version exists. When on, the server sends GitHub one ordinary web request a day for the latest stable release, carrying nothing about the instance, and nothing installs by itself. Every server of a cluster must share it; the cluster asks once.
- `ODEA_GOAL_REVIEW_REFUSE_AT` is the number of ignored stale goal reminders after which the messages and requests of the thread's pilot are refused until the goal is changed or confirmed (default `10`, `0` turns the refusal off).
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

   Without a clone, download the Compose file of that version instead of `git pull`. This replaces `docker-compose.yml`: your own changes belong in `.env` or `docker-compose.override.yml`.

   ```bash
   curl -fsSLO https://raw.githubusercontent.com/human-in-command/odea/v1.2.0/docker-compose.yml &&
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

Restore the backup made before the upgrade: follow [Restore](#restore) with that archive. On the same machine, skip step 1, stay in your `odea` folder and pass `--force`. The restore selects the former image, and connectors go back to the version it serves at their next hourly check; confirm it on the Machines screen. **Everything written since the backup is lost.**

To keep what was written since, you can instead name the former version in `ODEA_IMAGE` and run `docker compose up -d`, without restoring. If content encryption was turned on, [return to plain text first](#return-to-plain-text-before-going-back-to-an-older-version) so the older release can read every row and attachment. The project's automated checks start the last stable version again on an upgraded database (sign in, read, write), which does not cover every feature. Connectors then stay on the newer version. If anything is wrong, restore the backup. Do not do this from 1.5 to 1.4: since 1.5, sessions that succeed each other share one code, and a 1.4 server may deliver a message to the wrong one. Restore the backup.

### Since 1.0

- **1.2**: agents can search past work and decision cards can answer themselves if you turn that on; from 1.1, migrations and connector updates are automatic, and two things may be noticed ([changelog](../../CHANGELOG.md)).
- **1.1**: reaching the interface from another machine requires HTTPS ([changelog](../../CHANGELOG.md#v110--2026-12-22)).
- **1.0**: first stable line; upgrading from 0.5 has breaking changes to read first ([changelog](../../CHANGELOG.md#v100--2026-12-20)).
