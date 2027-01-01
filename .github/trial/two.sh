#!/usr/bin/env bash
# Two Odea from the template on one server, then a neighbour whose services are also named postgres and minio.
source "$1/.github/trial/lib.sh"
dokploy "$1"; a="$(template)"; b="$(template)"
say "first: $(deploy "$a"), second: $(deploy "$b")"; https_domain "$a"; https_domain "$b"
say "with HTTPS: $(deploy "$a"), $(deploy "$b")"
for id in "$a" "$b"; do healthy "$(app "$id")"; done; sleep 4
ha="$(host "$a")"; hb="$(host "$b")"
say "accounts: emma on the first $(site https "$ha" /api/v3/ui/setup -d "$(account emma)"), paul on the second $(site https "$hb" /api/v3/ui/setup -d "$(account paul)")"
check() { say "$1: emma on the first $(site https "$ha" /api/v3/ui/login -d "$(login emma)"), paul on the second $(site https "$hb" /api/v3/ui/login -d "$(login paul)"), paul on the first $(site https "$ha" /api/v3/ui/login -d "$(login paul)")"; }
check "each on their own"
say "volumes: $(sudo docker volume ls -q | grep -c agora)"

cat > /tmp/neighbour.yml <<'YML'
services:
  postgres:
    image: postgres:17-alpine
    environment: {POSTGRES_PASSWORD: neighbour, POSTGRES_USER: neighbour}
    networks: [dokploy-network]
  minio:
    image: postgres:17-alpine
    command: ["sleep", "infinity"]
    networks: [dokploy-network]
networks:
  dokploy-network: {external: true}
YML
python3 -c 'import json,sys; print(json.dumps({"name":"neighbour","environmentId":sys.argv[1],"composeType":"docker-compose","appName":"neighbour","sourceType":"raw","composeFile":open("/tmp/neighbour.yml").read()}))' "$environment" > /tmp/create.json
n="$(api compose.create @/tmp/create.json | field composeId)"; say "neighbour with the services postgres and minio: $(deploy "$n")"
names() {
  local project="$1" odea; odea="$(container "$project" odea)"
  for service in odea-postgres odea-minio; do
    own="$(sudo docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "$(container "$project" "$service")" | tr -d ' ')"
    good=0; for _ in $(seq 1 20); do [ "$(sudo docker exec "$odea" getent hosts "$service" | awk '{print $1}' | head -1)" = "$own" ] && good=$((good + 1)); done
    echo -n "$service $good/20 to its own; "
  done
}
say "names seen by the first Odea: $(names "$(app "$a")")"
say "restarts with the neighbour there: $(deploy "$a"), $(deploy "$b")"
for id in "$a" "$b"; do sudo docker restart "$(container "$(app "$id")" odea)" > /dev/null; done
for id in "$a" "$b"; do healthy "$(app "$id")" && say "healthy after a restart" || { say "NOT healthy after a restart"; sudo docker logs --tail 15 "$(container "$(app "$id")" odea)"; }; done; sleep 4
say "names after it, first: $(names "$(app "$a")") second: $(names "$(app "$b")")"
check "with the neighbour there"
