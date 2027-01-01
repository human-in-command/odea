#!/usr/bin/env bash
# Signs in to Odea 1.4.0 over plain HTTP from real browsers: loopback, then the address of the machine.
set -euo pipefail
[ "${RUNNER_ENVIRONMENT:-}" = "github-hosted" ] || { echo "throwaway GitHub machines only"; exit 1; }
repo="$1"
mkdir -p "$RUNNER_TEMP/odea"; cd "$RUNNER_TEMP/odea"
curl -fsSLO https://raw.githubusercontent.com/human-in-command/odea/v1.4.0/docker-compose.yml
printf 'ODEA_IMAGE=ghcr.io/human-in-command/odea:1.4.0\nODEA_BIND_ADDR=0.0.0.0\n' > .env
docker compose up -d --no-build --quiet-pull & started=$!
python3 -m venv /tmp/venv; /tmp/venv/bin/pip -q install selenium
wait "$started"
curl -fsS --retry 60 --retry-delay 2 --retry-all-errors -o /dev/null http://127.0.0.1:7820/readyz
curl -fsS -D - -o /dev/null -H 'Content-Type: application/json' -H 'X-Odea-Interface: 1' \
  -d '{"login":"emma","email":"emma@example.test","personal_code":"trial-pass-2027"}' \
  http://127.0.0.1:7820/api/v3/ui/setup | grep -i '^set-cookie' | sed -E 's/=[^;]+;/=<value>;/'
address="$(hostname -I | tr ' ' '\n' | head -1)"
for origin in http://127.0.0.1:7820 http://localhost:7820 "http://$address:7820"; do
  /tmp/venv/bin/python "$repo/.github/trial/browser.py" "$origin" "${origin/$address/LAN-ADDRESS}" | tee -a "$GITHUB_STEP_SUMMARY"
done
