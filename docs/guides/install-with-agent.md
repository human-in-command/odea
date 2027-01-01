# Install Odea With Your AI Agent

Give this guide to an existing AI agent on your computer (Claude Code, Codex CLI, Cursor, Gemini CLI, OpenCode, or any assistant with shell access). It installs a local, self-hosted Odea server without cloning the source repository, verifies that the server responds, and leaves security defaults untouched.

**Odea is an orchestrator, not an AI agent**: it sits above yours and gets them working together — it contains no model and buys no tokens (your agents still spend their own provider tokens). It runs the official unmodified CLI binaries already installed on your machine, using your own logins.

---

## Boundaries for the Agent

Follow these rules strictly while running this guide:

1. **Stay on loopback (`127.0.0.1:7820`)** unless the user explicitly asks to expose Odea on a private network or reverse proxy. Never bind `0.0.0.0` on your own initiative.
2. **Do not modify `docker-compose.yml`** unless port `7820` is already in use, in which case set `ODEA_PORT=<free-port>` in a local `.env` file and tell the user which port you chose.
3. **Never write or inspect user credentials, API keys, or provider tokens** during server setup. First-Run Setup happens in the user's browser.
4. **Install Docker only after the user says yes** (Step 1). The user accepts Docker's terms, types any administrator password and restarts the computer themselves.
5. **Do not install the host connector (`odea`) automatically** until the user has completed the First-Run Setup wizard in their browser and copied an enrollment code from **Machines**.

---

## Step 1 — Check Prerequisites

Verify that Docker and the Compose plugin are installed and that the Docker daemon is running:

```bash
docker --version && docker compose version && docker info >/dev/null
```

If Docker is installed but stopped, start it, or ask the user to open Docker Desktop, then run the check again.

If Docker is missing, tell the user in one sentence what it is (the program that runs Odea's server in isolated containers) and offer to install it. Without a clear yes, stop here. With a yes, follow the official page for the system:

- **Windows**: [Docker Desktop for Windows](https://docs.docker.com/desktop/setup/install/windows-install/). It needs WSL 2: turning it on can ask for an administrator and a restart.
- **macOS**: [Docker Desktop for Mac](https://docs.docker.com/desktop/setup/install/mac-install/).
- **Linux**: [Docker Engine](https://docs.docker.com/engine/install/) with the Compose plugin, then [its steps after installation](https://docs.docker.com/engine/install/linux-postinstall/). Before adding the user to the `docker` group, tell them that it gives root-level rights on the computer.

Docker Desktop is free for personal use and small businesses; larger companies need a paid subscription. Say so before the user accepts its terms. Then run the check above again before going on.

Check that Git is installed too (`git --version`): the first question asked from Odea needs it. If it is missing, offer to install it from [git-scm.com](https://git-scm.com/downloads).

Check whether port `7820` is free. If it is occupied, pick another local port (for example `7821` or `8080`) and write `ODEA_PORT=8080` into `.env` inside the `odea` directory in Step 2.

---

## Step 2 — Download the Compose File and Start Odea

No `git clone` is required. The single `docker-compose.yml` file pulls the public multi-architecture image (`ghcr.io/human-in-command/odea:latest`), PostgreSQL 17, and MinIO, and generates random per-instance secrets automatically into a Docker volume.

The server uses UTC unless told otherwise, and wake-ups would then fire at the wrong hour. Before the first start, write the user's time zone in `.env`, as an IANA name such as `Europe/Paris`. An unknown name stops the server at startup. Replace the value below:

- **Linux**: `timedatectl show -p Timezone --value` prints it.
- **macOS**: `readlink /etc/localtime` prints a path that ends with it.
- **Windows**: `(Get-TimeZone).Id` prints a Windows name; find the matching IANA name and confirm it with the user.

### Linux / macOS / WSL

```bash
mkdir -p odea && cd odea
curl -fsSLO https://raw.githubusercontent.com/human-in-command/odea/main/docker-compose.yml
printf '\nODEA_TIMEZONE=Europe/Paris\n' >> .env
docker compose up -d --no-build
```

### Windows (PowerShell)

```powershell
mkdir odea -Force | Out-Null
cd odea
irm https://raw.githubusercontent.com/human-in-command/odea/main/docker-compose.yml -OutFile docker-compose.yml
Add-Content -Encoding ascii .env "ODEA_TIMEZONE=Europe/Paris"
docker compose up -d --no-build
```

*(To pin a specific stable release such as `1.2.0`, also add `ODEA_IMAGE=ghcr.io/human-in-command/odea:1.2.0` to `.env` before starting.)*

---

## Step 3 — Verify Startup

The first start downloads the images, so `docker compose up` in Step 2 can take several minutes: let it finish. Then wait for `postgres`, `minio`, and `odea` to be healthy, however long that takes:

```bash
docker compose ps
```

Verify that the server health endpoint responds on loopback (replace `7820` if you configured `ODEA_PORT`). The command retries for about five minutes while the server starts:

```bash
curl -fsS --retry 60 --retry-delay 5 --retry-all-errors -o /dev/null -w "%{http_code}\n" http://127.0.0.1:7820/healthz
```

On Windows PowerShell, `curl` names another command: write `curl.exe`.

```powershell
curl.exe -fsS --retry 60 --retry-delay 5 --retry-all-errors -o NUL -w "%{http_code}\n" http://127.0.0.1:7820/healthz
```

Expected result: HTTP `200`. If a container exits or stays unhealthy, inspect `docker compose logs --tail=50 odea` and report the exact error to the user without guessing.

---

## Step 4 — Hand Back to the Human

Open the page for the user, in Chrome or Firefox when one of them is installed (use your `ODEA_PORT` if you set one):

- **Linux**: `xdg-open http://127.0.0.1:7820`
- **macOS**: `open -a "Google Chrome" http://127.0.0.1:7820`, or `open -a Firefox http://127.0.0.1:7820`
- **Windows (PowerShell)**: `Start-Process http://127.0.0.1:7820`

If there is no display, or if it fails, give the address. Then report to the user in three short lines:

1. **Where Odea is installed**: the full path to the `odea/` folder containing `docker-compose.yml`.
2. **Where to open it**: `http://127.0.0.1:7820` (use Chrome or Firefox on loopback so the `Secure` session cookie works over `http://127.0.0.1`; for access from another machine, phone, LAN or Tailscale, HTTPS is required — see [deployment.md](deployment.md)).
3. **Next step**: complete the **First-Run Setup** wizard (EN/FR), then open **Machines** in Odea to copy the one-time enrollment command that connects this workstation's CLI agents or local models.

---

## Useful Commands Later

- **Stop Odea** (keeps all data and secrets): `docker compose stop`
- **Update to the latest stable image** (back up first — see [deployment.md](deployment.md#without-a-clone)): `docker compose pull && docker compose up -d --no-build`
- **Remove containers and volumes completely** (destroys all local Odea data): `docker compose down -v`
