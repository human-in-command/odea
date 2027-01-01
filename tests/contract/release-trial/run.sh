#!/usr/bin/env bash
# run.sh <old version> <new version> : trial of a stable version with Docker Compose. The new image is built beforehand.
set -uo pipefail
cd "$(dirname "$0")"
OLD=$1 NEW=$2 REPO=ghcr.io/human-in-command/odea
export LOGIN=trial CODE=trial-personal-code
FRESH=trial-fresh UP=trial-upgrade PROD=trial-prod KO=0
W=$(mktemp -d); chmod 700 "$W"
say() { echo "RESULT $*"; }
ko() { KO=1; say "KO $*"; }
ok() { local what=$1; shift; if "$@"; then say "ok $what"; else ko "$what"; fi; }

# Every copy gets its own volume names, and the run stops if one is missed.
own() {
  git show "$1" | sed -E "s/agora(-prod)?_agora-/$2-/; s/^name: .*/name: $2/" > "$3"
  if [ "$(grep -c "name: $2-" "$3")" != "$4" ] || grep -qE 'name: agora' "$3"; then echo "volumes not isolated in $3"; exit 2; fi
}
own "HEAD:docker-compose.yml" $FRESH "$W/fresh.yml" 4
own "v$OLD:docker-compose.yml" $UP "$W/old.yml" 4
own "HEAD:docker-compose.yml" $UP "$W/new.yml" 4
own "v$OLD:deploy/docker-compose.prod.yml" $PROD "$W/prod-old.yml" 3
own "HEAD:deploy/docker-compose.prod.yml" $PROD "$W/prod-new.yml" 3
: > "$W/quick.env"
printf 'POSTGRES_PASSWORD=%s\nMINIO_ROOT_PASSWORD=%s\nODEA_SECRET_KEY=%s\n' "$(openssl rand -hex 24)" "$(openssl rand -hex 24)" "$(openssl rand -hex 32)" > "$W/prod.env"

dc() { local p=$1 f=$2 e=quick; shift 2; [ "$p" = $PROD ] && e=prod; docker compose --env-file "$W/$e.env" -p "$p" -f "$W/$f.yml" "$@"; }
sql() { dc "$1" "$2" exec -T postgres psql -U agora -d agora -Atc "$3"; }
start() {
  local p=$1 f=$2 v=$3 port=$4 health=
  ODEA_IMAGE=$REPO:$v ODEA_GO_IMAGE=$REPO:$v ODEA_PORT=$port ODEA_BIND_ADDR=127.0.0.1 dc "$p" "$f" up -d --no-build --quiet-pull 2>&1 | grep -iE 'error|unhealthy'
  for s in $(seq 180); do
    if [ "$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 "127.0.0.1:$port/readyz")" = 200 ]; then health=$(curl -fs "127.0.0.1:$port/healthz"); break; fi
    sleep 1
  done
  case "$health" in
    *"\"version\":\"$v\""*) say "ok $f starts with $v, ready after ${s}s" ;;
    *) ko "$f with $v: ${health:-not ready}"; dc "$p" "$f" logs --tail 20 odea ;;
  esac
  if dc "$p" "$f" logs odea 2>/dev/null | grep -E '"level":"ERROR"|panic' | cut -c1-300 | grep .; then ko "$f with $v logs errors"; fi
}
mark() { sql $UP "$1" "select (select count(*) from messages)||' messages, database '||(select system_identifier from pg_control_system())"; }
same() { local now; now=$(mark "$1"); ok "$2: same database and messages" [ "$now" = "$REF" ]; ok "$2: account, message and files read again" env BASE=http://127.0.0.1:17942 node kept.js check "$THREAD"; }

echo "--- fresh install of $NEW"
start $FRESH fresh "$NEW" 17941
ok "fresh: first account, every screen, a message" env BASE=http://127.0.0.1:17941 MODE=create node screens.js
dc $FRESH fresh stop >/dev/null 2>&1

echo "--- $OLD, then $NEW"
start $UP old "$OLD" 17942
ok "$OLD: first account, every screen, a message" env BASE=http://127.0.0.1:17942 MODE=create node screens.js
THREAD=$(sql $UP old "select max(id) from threads")
ok "$OLD: two files sent" env BASE=http://127.0.0.1:17942 node kept.js send "$THREAD"
REF=$(mark old)
start $UP old "$NEW" 17942; same old "image $NEW, Compose file $OLD"
start $UP new "$NEW" 17942; same new "image $NEW, Compose file $NEW"
start $UP old "$OLD" 17942; same old "back to $OLD"
start $UP new "$NEW" 17942; same new "forward again"
ok "after the upgrade: every screen, a message" env BASE=http://127.0.0.1:17942 MODE=keep node screens.js

echo "--- production file"
start $PROD prod-old "$OLD" 17943
sql $PROD prod-old "create table trial_marker as select 'kept' as v" >/dev/null
start $PROD prod-new "$NEW" 17943; ok "prod: data kept with $NEW" [ "$(sql $PROD prod-new 'select v from trial_marker')" = kept ]
start $PROD prod-old "$OLD" 17943; ok "prod: data kept back in $OLD" [ "$(sql $PROD prod-old 'select v from trial_marker')" = kept ]

say "end: $([ $KO = 0 ] && echo 'all ok' || echo 'see KO above')"
exit $KO
