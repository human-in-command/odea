#!/usr/bin/env bash
# Backs up the docker-compose.yml installation: docs/guides/deployment.md#backup-and-restore
set -euo pipefail
umask 077

usage() {
  cat <<'USAGE'
Usage: deploy/backup.sh [FOLDER]

Stops Odea, saves its four volumes, .env and docker-compose.override.yml in
FOLDER/odea-backup-<version>-<date>.tar.gz with its .sha256 file, then starts
Odea again, even after a failure. FOLDER defaults to your home directory.
The archive holds the encryption key together with the data: keep it private.
USAGE
}

fail() {
  echo "backup: $*" >&2
  exit 1
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum < "$1" | cut -d ' ' -f 1
  else
    shasum -a 256 < "$1" | cut -d ' ' -f 1
  fi
}

case "${1:-}" in
  -h | --help) usage; exit 0 ;;
  -*) usage >&2; exit 2 ;;
esac
[ "$#" -le 1 ] || { usage >&2; exit 2; }

destination="${1:-$HOME}"
[ -d "$destination" ] || fail "no such folder: $destination"
destination="$(cd "$destination" && pwd)"
cd "$(dirname "${BASH_SOURCE[0]}")/.."
project="$(pwd)"

container="$(docker compose ps -a -q odea)"
[ -n "$container" ] || fail "no Odea installation here: start it once with 'docker compose up -d'"
image="$(docker inspect --format '{{.Image}}' "$container")"
version="$(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$container" | sed -n 's/^ODEA_VERSION=//p')"
[ -n "$version" ] || fail "the Odea container does not name its version"

mounts=()
for volume in secrets pgdata minio data; do
  docker volume inspect "agora_agora-$volume" >/dev/null 2>&1 || fail "missing volume: agora_agora-$volume"
  mounts+=(-v "agora_agora-$volume:/backup/volumes/$volume:ro")
done
for file in .env docker-compose.override.yml; do
  [ ! -f "$project/$file" ] || mounts+=(-v "$project/$file:/backup/settings/$file:ro")
done

archive="$destination/odea-backup-$version-$(date +%Y%m%d-%H%M%S).tar.gz"
[ ! -e "$archive" ] || fail "already there: $archive"
partial="$archive.partial"
stopped=0
complete=0

start_again() {
  [ "$stopped" = 1 ] || return 0
  docker compose up -d --no-recreate || return 1
  stopped=0
}

finish() {
  status=$?
  trap - EXIT
  [ "$complete" = 1 ] || rm -f "$partial" "$archive" "$archive.sha256"
  if ! start_again; then
    echo "backup: Odea did not start again: run 'docker compose up -d'" >&2
    status=1
  fi
  exit "$status"
}
trap finish EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

# PostgreSQL and MinIO stop too: a copy of their files while they write cannot be restored.
stopped=1
docker compose stop --timeout 60

docker run --rm --network none --user 0:0 --entrypoint /bin/sh -e "BACKUP_VERSION=$version" "${mounts[@]}" "$image" -eu -c '
  mkdir -p /backup/settings
  printf "%s\n" "$BACKUP_VERSION" > /backup/version
  tar --numeric-owner -C /backup -czf - version settings volumes
' > "$partial"

start_again || true

tar -tzf "$partial" >/dev/null
mv "$partial" "$archive"
printf '%s  %s\n' "$(sha256 "$archive")" "$(basename "$archive")" > "$archive.sha256"
chmod 600 "$archive" "$archive.sha256"
complete=1
echo "backup OK: $archive"
