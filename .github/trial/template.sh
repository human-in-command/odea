#!/usr/bin/env bash
# The Odea template as its catalog gives it: default domain first, then HTTPS, then a redeployment.
source "$1/.github/trial/lib.sh"
python3 -m venv /tmp/venv && /tmp/venv/bin/pip -q install selenium & venv=$!
dokploy "$1"; id="$(template)"; name="$(host "$id")"; project="$(app "$id")"
say "template created: domain https=$(api "compose.one?composeId=$id" | field domains.0.https), env $(api "compose.one?composeId=$id" | field env | sed "s/$name/HOST/g" | tr '\n' ' ')"
say "template deployed as it is: $(deploy "$id")"; healthy "$project"; say "Odea is healthy"; sleep 4
say "http://HOST/healthz $(site http "$name" /healthz), https://HOST/healthz $(site https "$name" /healthz)"
wait "$venv"; mkdir -p /tmp/shots
/tmp/venv/bin/python "$1/.github/trial/person.py" "http://$name" http-default | sed "s/$name/HOST/g" | tee -a "$GITHUB_STEP_SUMMARY" || say "the browser could not go to the end over http"
# The cookie is Secure: a browser drops it over http. It is sent by hand here, only to read the line Odea would show.
curl -sS --resolve "$name:80:127.0.0.1" -D /tmp/head -o /dev/null -H 'Content-Type: application/json' -H 'X-Odea-Interface: 1' -d "$(login emma)" "http://$name/api/v3/ui/login"
cookie="$(grep -i '^set-cookie' /tmp/head | head -1 | sed -E 's/^[^:]*: ([^;]+).*/\1/')"
line() { site "$1" "$name" /api/v3/ui/installations -X POST -d '{}' -H "Cookie: $cookie" > /dev/null; field commands.unix < /tmp/answer | sed -E "s/$name/HOST/; s/-- .*/-- CODE/"; }
say "machine line while the domain is http: $(line http)"
say "what that line downloads: https://HOST/api/v3/installer $(site https "$name" /api/v3/installer), http://HOST/api/v3/installer $(site http "$name" /api/v3/installer)"
curl -sS --resolve "$name:443:127.0.0.1" "https://$name/api/v3/installer" -o /dev/null 2>&1 | sed "s/$name/HOST/g" | head -2 || true

https_domain "$id"; say "HTTPS turned on for the domain: $(deploy "$id")"; healthy "$project"; sleep 4
say "https: healthz $(site https "$name" /healthz), login $(site https "$name" /api/v3/ui/login -d "$(login emma)"), me $(site https "$name" /api/v3/ui/me), installer $(site https "$name" /api/v3/installer)"
/tmp/venv/bin/python "$1/.github/trial/person.py" "https://$name" https | sed "s/$name/HOST/g" | tee -a "$GITHUB_STEP_SUMMARY"
say "http address once HTTPS is on: $(site http "$name" /healthz)"
say "redeployment: $(deploy "$id")"; healthy "$project"; sleep 4
say "after it: me with the same cookie $(site https "$name" /api/v3/ui/me), login $(site https "$name" /api/v3/ui/login -d "$(login emma)")"
say "volumes: $(sudo docker volume ls -q | grep agora | sed "s/$project/APP/" | tr '\n' ' ')"
/tmp/venv/bin/python "$1/.github/trial/person.py" "https://$name" after-redeployment | sed "s/$name/HOST/g" | tee -a "$GITHUB_STEP_SUMMARY"
web() { site https "$name" "$@"; }
source "$1/.github/trial/encryption.sh"; encryption "$project"
