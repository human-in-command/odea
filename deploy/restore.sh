#!/usr/bin/env bash
# Restores an archive of deploy/backup.sh: docs/guides/deployment.md#backup-and-restore
set -euo pipefail
umask 077

usage() {
  cat <<'USAGE'
Usage: deploy/restore.sh [--force] ARCHIVE

Checks ARCHIVE against ARCHIVE.sha256, restores the four volumes, .env and
docker-compose.override.yml, then starts Odea. Nothing is changed when the
archive is damaged, or when data or other settings are already there.
  --force  replace what the volumes, .env and docker-compose.override.yml hold
USAGE
}

fail() {
  echo "restore: $*" >&2
  exit 1
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum < "$1" | cut -d ' ' -f 1
  else
    shasum -a 256 < "$1" | cut -d ' ' -f 1
  fi
}

force=0
archive=""
for argument in "$@"; do
  case "$argument" in
    -h | --help) usage; exit 0 ;;
    --force) force=1 ;;
    -*) usage >&2; exit 2 ;;
    *)
      [ -z "$archive" ] || { usage >&2; exit 2; }
      archive="$argument"
      ;;
  esac
done
[ -n "$archive" ] || { usage >&2; exit 2; }

[ -f "$archive" ] || fail "no such archive: $archive"
[ -f "$archive.sha256" ] || fail "no checksum file: $archive.sha256"
archive="$(cd "$(dirname "$archive")" && pwd)/$(basename "$archive")"

listing="$(mktemp)"
changing=0
finish() {
  status=$?
  trap - EXIT
  rm -f "$listing"
  if [ "$status" != 0 ] && [ "$changing" = 1 ]; then
    echo "restore: failed, the restore is incomplete and Odea may be stopped. Fix the cause and run again with --force." >&2
  fi
  exit "$status"
}
trap finish EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

[ "$(cut -d ' ' -f 1 < "$archive.sha256")" = "$(sha256 "$archive")" ] ||
  fail "damaged archive, its checksum does not match: nothing was changed"
tar -tzf "$archive" > "$listing" 2>/dev/null || fail "damaged archive, it cannot be read: nothing was changed"
if grep -Ev '^(version|settings/(\.env|docker-compose\.override\.yml)?|volumes/((secrets|pgdata|minio|data)/.*)?)$' "$listing" >/dev/null ||
  grep -E '(^|/)\.\.(/|$)' "$listing" >/dev/null; then
  fail "not an Odea backup, it holds unexpected files: nothing was changed"
fi
for member in version volumes/secrets/ volumes/pgdata/PG_VERSION volumes/minio/ volumes/data/; do
  grep -Fx "$member" "$listing" >/dev/null || fail "not an Odea backup, $member is missing: nothing was changed"
done
version="$(tar -xzOf "$archive" version)"
[[ "$version" =~ ^[0-9A-Za-z.+-]+$ ]] || fail "not an Odea backup, unreadable version: nothing was changed"

cd "$(dirname "${BASH_SOURCE[0]}")/.."

image_setting() {
  sed -n 's/^ODEA_IMAGE=//p' | tail -n 1 | tr -d "\"'\r"
}

current=""
if grep -Fx settings/.env "$listing" >/dev/null; then
  current="$(tar -xzOf "$archive" settings/.env | image_setting)"
elif [ -f .env ]; then
  current="$(image_setting < .env)"
fi
image="${ODEA_IMAGE:-$current}"
pin=""
repository="ghcr.io/human-in-command/odea"
# Only a published version has an image to name; a build from source keeps the image of its checkout.
if [ -z "${ODEA_IMAGE:-}" ] && [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]]; then
  case "$current" in
    *@* | *:"$version") ;;
    *)
      [ -z "$current" ] || repository="$(printf '%s' "$current" | sed 's/:[^:/]*$//')"
      pin="$repository:$version"
      image="$pin"
      ;;
  esac
fi
[ -n "$image" ] || image="$repository:latest"

# in_container SCRIPT [docker run option...]
in_container() {
  local script="$1"
  shift
  docker run --rm --network none --user 0:0 --entrypoint /bin/sh "$@" "$image" -eu -c "$script"
}

if [ "$force" = 0 ]; then
  for file in .env docker-compose.override.yml; do
    if [ -f "$file" ] && grep -Fx "settings/$file" "$listing" >/dev/null &&
      ! tar -xzOf "$archive" "settings/$file" | cmp -s - "$file"; then
      fail "$file differs from the one in the backup: nothing was changed. Pass --force to replace it."
    fi
  done
  for volume in secrets pgdata minio data; do
    if docker volume inspect "agora_agora-$volume" >/dev/null 2>&1; then
      found="$(in_container 'find /volume -mindepth 1 -print -quit' -v "agora_agora-$volume:/volume:ro")"
      [ -z "$found" ] || fail "volume agora_agora-$volume is not empty: nothing was changed. Pass --force to replace its content."
    fi
  done
fi

changing=1
docker compose stop --timeout 60

for file in .env docker-compose.override.yml; do
  if grep -Fx "settings/$file" "$listing" >/dev/null; then
    tar -xzOf "$archive" "settings/$file" > "$file"
  elif [ -f "$file" ]; then
    echo "restore: kept your $file, which the backup does not have" >&2
  fi
done

[ -z "$pin" ] || printf '\nODEA_IMAGE=%s\n' "$pin" >> .env

docker compose create
image_version="$(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$(docker compose ps -a -q odea)" | sed -n 's/^ODEA_VERSION=//p')"
[ "$image_version" = "$version" ] ||
  echo "restore: warning, the backup was made with $version and this image is $image_version" >&2

mounts=()
for volume in secrets pgdata minio data; do
  mounts+=(-v "agora_agora-$volume:/volumes/$volume")
done
in_container 'find /volumes -mindepth 2 -delete && tar --numeric-owner -xzpf /archive.tar.gz -C / volumes' \
  "${mounts[@]}" -v "$archive:/archive.tar.gz:ro"

# 'up', not 'start': bootstrap then gives the MinIO volume back to its user.
docker compose up -d
changing=0
echo "restore OK"
