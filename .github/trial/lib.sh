# Shared by the trials: a Dokploy of its own, and the Odea template served to it as a catalog.
set -euo pipefail
[ "${RUNNER_ENVIRONMENT:-}" = "github-hosted" ] || { echo "throwaway GitHub machines only"; exit 1; }
base=http://127.0.0.1:3000; jar=/tmp/dokploy-cookies; address="$(hostname -I | tr ' ' '\n' | head -1)"
say() { echo "RESULT $*" | tee -a "$GITHUB_STEP_SUMMARY"; }
api() { curl -sS -b "$jar" -H 'Content-Type: application/json' -H "Origin: $base" ${2:+-d "$2"} "$base/api/$1"; }
field() { python3 -c "import json,sys; d=json.load(sys.stdin)
for k in sys.argv[1].split('.'): d=d[int(k)] if isinstance(d,list) else d[k]
print(d)" "$1"; }
dokploy() {
  curl -fsSL https://dokploy.com/install.sh -o /tmp/install.sh
  sudo DOKPLOY_VERSION=v0.32.3 sh /tmp/install.sh > /tmp/install.log 2>&1 || { tail -40 /tmp/install.log; exit 1; }
  curl -fsS --retry 60 --retry-delay 2 --retry-all-errors -o /dev/null "$base"
  [ "$(curl -sS -c "$jar" -o /tmp/signup -w '%{http_code}' -H 'Content-Type: application/json' -H "Origin: $base" \
    -d '{"email":"emma@example.test","password":"Trial-Pass-2027!","name":"Emma","lastName":"Trial"}' "$base/api/auth/sign-up/email")" = 200 ]
  environment="$(api project.create '{"name":"trial"}' | field environment.environmentId)"
  python3 -m http.server 8099 --bind 0.0.0.0 --directory "$1/.github/trial/template" > /tmp/catalog.log 2>&1 &
  sleep 1
}
# template: a service made from the catalog, as with the Create button; prints its id
template() { api compose.deployTemplate "{\"environmentId\":\"$environment\",\"id\":\"odea\",\"baseUrl\":\"http://$address:8099\"}" | field composeId; }
deploy() {
  touch /tmp/mark; api compose.deploy "{\"composeId\":\"$1\"}" > /dev/null; sleep 4
  for _ in $(seq 1 90); do
    status="$(api "compose.one?composeId=$1" | field composeStatus)"
    case "$status" in done | error) break ;; esac; sleep 3
  done
  [ "$status" = done ] || sudo find /etc/dokploy/logs -name '*.log' -newer /tmp/mark -exec tail -n 30 {} + >&2
  echo "$status"
}
app() { api "compose.one?composeId=$1" | field appName; }
host() { api "compose.one?composeId=$1" | field domains.0.host; }
container() { sudo docker ps -q --filter "label=com.docker.compose.project=$1" --filter "label=com.docker.compose.service=$2"; }
healthy() { for _ in $(seq 1 60); do [ "$(sudo docker inspect --format '{{.State.Health.Status}}' "$(container "$1" odea)" 2>/dev/null)" = healthy ] && return 0; sleep 2; done; return 1; }
# site SCHEME HOST PATH [curl option...]: an Odea request through Traefik, with the cookies of that host; the cookie is kept by hand, whatever the scheme
site() {
  local scheme="$1" name="$2" path="$3" cookie="/tmp/cookie-$2"; shift 3
  curl -ksS --resolve "$name:443:127.0.0.1" --resolve "$name:80:127.0.0.1" -b "$cookie" -c "$cookie" -o /tmp/answer -w '%{http_code}' \
    -H "Content-Type: ${TYPE:-application/json}" -H 'X-Odea-Interface: 1' "$@" "$scheme://$name$path"
}
account() { printf '{"login":"%s","email":"%s@example.test","personal_code":"trial-pass-2027"}' "$1" "$1"; }
login() { printf '{"login":"%s","code":"trial-pass-2027"}' "$1"; }
https_domain() {
  local domain; domain="$(api "compose.one?composeId=$1" | python3 -c 'import json,sys
d=json.load(sys.stdin)["domains"][0]
print(json.dumps({"domainId":d["domainId"],"host":d["host"],"path":d["path"],"port":d["port"],"https":True,"certificateType":"none","serviceName":d["serviceName"],"domainType":"compose"}))')"
  api domain.update "$domain" > /tmp/domain.json
}
minio() { sudo docker exec -i "$(container "$1" odea-minio)" sh -c 'mc alias set t http://127.0.0.1:9000 "${MINIO_ROOT_USER:-agora}" "$(tr -d "\r\n" < /secrets/minio_password)" >/dev/null; '"$2"; }
