#!/usr/bin/env bash
# Installs Dokploy with its official script, then deploys Odea 1.4.0 from its Compose file.
set -euo pipefail
[ "${RUNNER_ENVIRONMENT:-}" = "github-hosted" ] || { echo "throwaway GitHub machines only"; exit 1; }
say() { echo "RESULT $*" | tee -a "$GITHUB_STEP_SUMMARY"; }
base=http://127.0.0.1:3000; jar=/tmp/dokploy-cookies
api() { curl -sS -b "$jar" -H 'Content-Type: application/json' -H "Origin: $base" ${2:+-d "$2"} "$base/api/$1"; }
field() { python3 -c "import json,sys; d=json.load(sys.stdin)
for k in sys.argv[1].split('.'): d=d[int(k)] if isinstance(d,list) else d[k]
print(d)" "$1"; }

curl -fsSL https://dokploy.com/install.sh -o /tmp/install.sh
sudo DOKPLOY_VERSION=v0.32.3 sh /tmp/install.sh
curl -fsS --retry 60 --retry-delay 3 --retry-all-errors -o /dev/null "$base"
say "Dokploy $(sudo docker service inspect dokploy --format '{{.Spec.TaskTemplate.ContainerSpec.Image}}' | cut -d@ -f1) answers"

code="$(curl -sS -c "$jar" -o /tmp/signup -w '%{http_code}' -H 'Content-Type: application/json' -H "Origin: $base" \
  -d '{"email":"emma@example.test","password":"Trial-Pass-2027!","name":"Emma","lastName":"Trial"}' "$base/api/auth/sign-up/email")"
[ "$code" = 200 ] || { echo "sign-up: $code"; cut -c1-400 /tmp/signup; exit 1; }
project="$(api project.create '{"name":"odea"}')"; environment="$(echo "$project" | field environment.environmentId)"

# create NAME: a Compose service whose file is pasted, as in the web page; prints its id
create() {
  python3 - "$1" "$environment" "$2" > /tmp/create.json <<'PY'
import json, sys
print(json.dumps({"name": sys.argv[1], "environmentId": sys.argv[2], "composeType": "docker-compose",
                  "appName": sys.argv[1], "sourceType": "raw", "composeFile": open(sys.argv[3]).read()}))
PY
  api compose.create @/tmp/create.json | field composeId
}
deploy() {
  api compose.deploy "{\"composeId\":\"$1\"}" > /dev/null; sleep 5
  for _ in $(seq 1 90); do
    status="$(api "compose.one?composeId=$1" | field composeStatus)"
    case "$status" in done | error) break ;; esac; sleep 4
  done
  echo "$status"
}
logs() { sudo find /etc/dokploy/logs -name '*.log' -newer /tmp/create.json -exec tail -n 25 {} + | cut -c1-300 || true; }
settings() { api compose.saveEnvironment "{\"composeId\":\"$1\",\"env\":\"ODEA_IMAGE=ghcr.io/human-in-command/odea:1.4.0\nODEA_PUBLIC_URL=https://odea.example.test\",\"createEnvFile\":true}" > /dev/null; }

curl -fsSL https://raw.githubusercontent.com/human-in-command/odea/v1.4.0/docker-compose.yml -o /tmp/as-is.yml
id="$(create odea-as-is /tmp/as-is.yml)"; settings "$id"; status="$(deploy "$id")"
say "Compose file pasted as it is: $status"; logs
if [ "$status" != done ]; then
  python3 - <<'PY'
import re
text = open("/tmp/as-is.yml").read()
open("/tmp/no-build.yml", "w").write(re.sub(r"(?m)^    build:\n(?:      .*\n)+", "", text))
PY
  diff /tmp/as-is.yml /tmp/no-build.yml || true
  id="$(create odea-no-build /tmp/no-build.yml)"; settings "$id"; status="$(deploy "$id")"
  say "Compose file without its build sections: $status"; logs
  [ "$status" = done ]
fi

ready() { curl -fsS --retry 40 --retry-delay 3 --retry-all-errors -o /dev/null http://127.0.0.1:7820/readyz; }
ready; say "Odea answers on the loopback port of the server"
api domain.create "{\"host\":\"odea.example.test\",\"path\":\"/\",\"port\":7820,\"https\":true,\"certificateType\":\"none\",\"composeId\":\"$id\",\"serviceName\":\"odea\",\"domainType\":\"compose\"}" > /tmp/domain.json
say "domain added, second deployment: $(deploy "$id")"; logs; ready
site() { curl -ksS -b /tmp/odea-cookies -c /tmp/odea-cookies --resolve odea.example.test:443:127.0.0.1 -o /tmp/answer -w '%{http_code}' -H 'Content-Type: application/json' -H 'X-Odea-Interface: 1' "$@"; }
sleep 5
say "through Traefik over HTTPS: healthz $(site https://odea.example.test/healthz)"
say "first account: $(site -d '{"login":"emma","email":"emma@example.test","personal_code":"trial-pass-2027"}' https://odea.example.test/api/v3/ui/setup)"
say "signed in with the cookie: $(site https://odea.example.test/api/v3/ui/me)"
say "redeployment: $(deploy "$id")"; ready; sleep 5
say "same account after it: login $(site -d '{"login":"emma","code":"trial-pass-2027"}' https://odea.example.test/api/v3/ui/login), me $(site https://odea.example.test/api/v3/ui/me)"
say "volumes: $(sudo docker volume ls -q | grep agora | tr '\n' ' ')"
sudo docker ps --format '{{.Names}} {{.Status}} {{.Ports}}'
