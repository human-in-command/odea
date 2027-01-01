#!/usr/bin/env bash
# Plays the commands of docs/guides as written, from a folder that holds only docker-compose.yml.
set -euo pipefail
[ "${RUNNER_ENVIRONMENT:-}" = "github-hosted" ] || { echo "throwaway GitHub machines only"; exit 1; }
repo="$1"
guide="$repo/docs/guides/deployment.md"
agent="$repo/docs/guides/install-with-agent.md"
block() { python3 "$repo/.github/trial/blocks.py" "$1" "$2"; }
play() { echo "--- $1"; cat "$2"; bash -eu "$2"; }
say() { echo "RESULT $*" | tee -a "$GITHUB_STEP_SUMMARY"; }
ready() { curl -fsS --retry 60 --retry-delay 3 --retry-all-errors -o /dev/null http://127.0.0.1:7820/readyz; }
post() { curl -sS -o /tmp/answer -w '%{http_code}' -H 'Content-Type: application/json' -H 'X-Odea-Interface: 1' -d "$2" "http://127.0.0.1:7820$1"; }
version() { docker compose exec -T odea printenv ODEA_VERSION | tr -d '\r'; }
sign_in() { [ "$(post /api/v3/ui/login '{"login":"emma","code":"trial-pass-2027"}')" = 200 ] || { cat /tmp/answer; exit 1; }; }

home="$(mktemp -d)"; cd "$home"
block "$agent" "### Linux / macOS / WSL" | sed 's/^docker compose up.*/printf "ODEA_IMAGE=ghcr.io\/human-in-command\/odea:1.3.1\\n" >> .env; &/' > install.sh
sed -i 's#/main/docker-compose.yml#/v1.3.1/docker-compose.yml#' install.sh
play "install, pinned on 1.3.1 to upgrade later" install.sh
cd odea; ready
say "installed $(version), timezone $(docker compose exec -T odea printenv ODEA_TIMEZONE | tr -d '\r'), folder holds: $(ls -A | tr '\n' ' ')"
[ "$(post /api/v3/ui/setup '{"login":"emma","email":"emma@example.test","personal_code":"trial-pass-2027"}')" = 201 ] || { cat /tmp/answer; exit 1; }
sign_in; say "account created and signed in"

block "$guide" "### Without a clone" > ../scripts.sh; play "get the scripts" ../scripts.sh
block "$guide" "### Back up" > ../backup.sh; play "back up" ../backup.sh
archive="$(ls "$HOME"/odea-backup-*.tar.gz)"; ready; sign_in
say "backup written: $(basename "$archive"), $(stat -c '%a %s bytes' "$archive")"

docker compose down -v; cd "$home"; rm -rf odea
[ -z "$(docker volume ls -q --filter name=agora_agora-)" ] || { echo "volumes left"; exit 1; }
say "installation erased: no volume, no folder"

block "$guide" "Without Git, create the folder" > folder.sh; play "new folder" folder.sh
cd odea; play "get the scripts" ../scripts.sh
echo "--- restore"; deploy/restore.sh "$archive"; ready; sign_in
say "restored $(version), same account signed in, timezone $(docker compose exec -T odea printenv ODEA_TIMEZONE | tr -d '\r')"

block "$guide" "Without a clone, download the Compose file of that version" | sed 's/1\.2\.0/1.4.0/g' > ../upgrade.sh
play "upgrade to 1.4.0" ../upgrade.sh; sleep 5; ready; sign_in
[ "$(version)" = 1.4.0 ] || { echo "not upgraded: $(version)"; exit 1; }
say "upgraded to $(version), same account signed in, timezone $(docker compose exec -T odea printenv ODEA_TIMEZONE | tr -d '\r')"
