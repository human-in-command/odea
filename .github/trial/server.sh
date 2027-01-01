#!/usr/bin/env bash
# Starts Odea 1.4.0 from its published Compose file and images.
set -euo pipefail
[ "${RUNNER_ENVIRONMENT:-}" = "github-hosted" ] || { echo "throwaway GitHub machines only"; exit 1; }
mkdir -p "$RUNNER_TEMP/odea"; cd "$RUNNER_TEMP/odea"
curl -fsSLO https://raw.githubusercontent.com/human-in-command/odea/v1.4.0/docker-compose.yml
echo 'ODEA_IMAGE=ghcr.io/human-in-command/odea:1.4.0' >.env
docker compose up -d --no-build --quiet-pull
curl -fsS --retry 60 --retry-delay 2 --retry-all-errors -o /dev/null http://127.0.0.1:7820/readyz
