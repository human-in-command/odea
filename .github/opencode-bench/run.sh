#!/usr/bin/env bash
# What OpenCode 2 does to the data of OpenCode 1, with a fake provider and no real account.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
WORK="${RUNNER_TEMP:?}/bench"
mkdir -p "$WORK"

title() { printf '\n\n########## %s ##########\n' "$*"; }
run() {
  printf '\n$ %s\n' "$*"
  timeout 150 "$@" </dev/null 2>&1 | tail -n 60
  printf '[exit %s]\n' "${PIPESTATUS[0]}"
}

title "Packages and binaries"
for major in v1:opencode-ai v2:@opencode/cli; do
  name="${major%%:*}"
  run npm install -g --prefix "$WORK/$name" "${major#*:}"
  run ls -l "$WORK/$name/bin"
  run "$WORK/$name/bin/opencode" --version
done

title "Both packages in one npm prefix"
run npm install -g --prefix "$WORK/both" opencode-ai
run npm install -g --prefix "$WORK/both" @opencode/cli
run ls -l "$WORK/both/bin"
run "$WORK/both/bin/opencode" --version

V1="$WORK/v1/bin/opencode"
V2="$WORK/v2/bin/opencode"

title "Help of each major"
for bin in "$V1" "$V2"; do
  run "$bin" --help
  run "$bin" run --help
done
run "$V2" service --help
run "$V2" session --help

python3 "$HERE/fake_provider.py" 2>"$WORK/fake.log" &
FAKE=$!
sleep 2

config() {
  mkdir -p "${XDG_CONFIG_HOME:-$HOME/.config}/opencode"
  local file="${XDG_CONFIG_HOME:-$HOME/.config}/opencode/opencode.json"
  local url="http://127.0.0.1:8765/v1"
  if [ "$1" = v1 ]; then
    printf '{"provider":{"fake":{"npm":"@ai-sdk/openai-compatible","name":"Fake","options":{"baseURL":"%s","apiKey":"fake-key"},"models":{"fake-model":{"name":"Fake model"}}}},"model":"fake/fake-model","autoupdate":false}\n' "$url" >"$file"
  else
    printf '{"providers":{"fake":{"name":"Fake","package":"@opencode/ai/providers/openai-compatible","settings":{"baseURL":"%s","apiKey":"fake-key"},"models":{"fake-model":{"name":"Fake model"}}}},"model":"fake/fake-model","update":"disable"}\n' "$url" >"$file"
  fi
}

fresh() {
  export HOME="$WORK/$1/home"
  unset XDG_DATA_HOME XDG_CONFIG_HOME XDG_STATE_HOME XDG_CACHE_HOME OPENCODE_DB
  mkdir -p "$HOME" "$WORK/$1/repo" "$WORK/$1/plain"
  git -C "$WORK/$1/repo" init -q
  git -C "$WORK/$1/repo" -c user.name=bench -c user.email=bench@example.invalid commit -q --allow-empty -m bench
  REPO="$WORK/$1/repo"
  PLAIN="$WORK/$1/plain"
}

dump() { title "Files and databases: $*"; python3 "$HERE/dump.py" "$WORK/$SCENARIO"; }

v1() { (config v1; cd "$1" && shift && run "$V1" "$@"); }
v2() { (cd "$1" && shift && run "$V2" "$@"); }

v1_creates() {
  v1 "$REPO" run "ping from the repository" --model fake/fake-model
  v1 "$PLAIN" run "ping from a plain folder" --model fake/fake-model
}

v1_still_works() {
  title "OpenCode 1 after OpenCode 2"
  v1 "$REPO" session list
  v1 "$PLAIN" session list
  v1 "$REPO" run --continue "second ping from the repository" --model fake/fake-model
  v1 "$REPO" run "new session after OpenCode 2" --model fake/fake-model
}

v2_uses() {
  v2 "$REPO" debug paths
  v2 "$REPO" run "ping from OpenCode 2" --model fake/fake-model
  sleep 20
  v2 "$REPO" session list
  v2 "$PLAIN" session list
  v2 "$REPO" api get /api/session
  v2 "$REPO" service status
  run pgrep -af opencode
}

stop_all() {
  v2 "$REPO" service stop
  pkill -f "$WORK/v[12]" || true
  sleep 3
}

SCENARIO=shared
title "Scenario shared: one home, one data folder"
fresh "$SCENARIO"
v1_creates
v1 "$REPO" debug paths
dump "after OpenCode 1"
title "OpenCode 2 reading the OpenCode 1 configuration"
config v1
v2 "$REPO" run "ping with the version 1 configuration" --model fake/fake-model
sleep 20
dump "after OpenCode 2, version 1 configuration"
config v2
v2_uses
dump "after OpenCode 2"
title "OpenCode 1 while the OpenCode 2 service runs"
v1_still_works
dump "after OpenCode 1 came back"
config v2
v2 "$REPO" session list
v2 "$REPO" run --continue "ping after OpenCode 1 came back" --model fake/fake-model
stop_all

SCENARIO=data
title "Scenario data: only XDG_DATA_HOME differs per major"
fresh "$SCENARIO"
export XDG_DATA_HOME="$WORK/$SCENARIO/data1"
v1_creates
export XDG_DATA_HOME="$WORK/$SCENARIO/data2"
config v2
v2_uses
export XDG_DATA_HOME="$WORK/$SCENARIO/data1"
v1_still_works
dump "end"
export XDG_DATA_HOME="$WORK/$SCENARIO/data2"
stop_all

SCENARIO=database
title "Scenario database: shared folders, OPENCODE_DB for version 2"
fresh "$SCENARIO"
v1_creates
export OPENCODE_DB=opencode-v2.db
config v2
v2_uses
stop_all
unset OPENCODE_DB
v1_still_works
dump "end"

SCENARIO=apart
title "Scenario apart: the four XDG folders differ per major"
fresh "$SCENARIO"
apart() {
  export XDG_DATA_HOME="$WORK/$SCENARIO/$1/data" XDG_CONFIG_HOME="$WORK/$SCENARIO/$1/config"
  export XDG_STATE_HOME="$WORK/$SCENARIO/$1/state" XDG_CACHE_HOME="$WORK/$SCENARIO/$1/cache"
}
apart one
v1_creates
apart two
config v2
v2_uses
apart one
v1_still_works
dump "end"
apart two
stop_all

title "Requests received by the fake provider"
kill "$FAKE"
wc -l "$WORK/fake.log"
tail -n 20 "$WORK/fake.log"
