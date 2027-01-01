#!/usr/bin/env bash
# Dokploy's own volume backups: Odea stopped, its four volumes saved, everything erased, a new Odea restored from them.
source "$1/.github/trial/lib.sh"
python3 -m venv /tmp/venv && /tmp/venv/bin/pip -q install websocket-client & venv=$!
dokploy "$1"; id="$(template)"; https_domain "$id"; say "Odea deployed: $(deploy "$id")"; old="$(app "$id")"; healthy "$old"; sleep 4
name="$(host "$id")"; say "account $(site https "$name" /api/v3/ui/setup -d "$(account emma)"), thread $(site https "$name" /api/v3/ui/threads -d '{"subject":"Kept by the backup"}')"
minio() { sudo docker exec -i "$(container "$1" odea-minio)" sh -c 'mc alias set t http://127.0.0.1:9000 "${MINIO_ROOT_USER:-agora}" "$(tr -d "\r\n" < /secrets/minio_password)" >/dev/null; '"$2"; }
echo kept-file | minio "$old" 'mc pipe t/agora-attachments/trial.txt >/dev/null'

image="$(grep -oE 'cgr.dev/chainguard/minio@sha256:[0-9a-f]+' "$1/.github/trial/template/blueprints/odea/docker-compose.yml" | head -1)"
sudo docker run -d --name bucket -p 9100:9000 -e MINIO_ROOT_USER=trial -e MINIO_ROOT_PASSWORD=trial-pass-2027 "$image" server /tmp/data > /dev/null; sleep 4
sudo docker exec -e MC_CONFIG_DIR=/tmp/.mc bucket sh -c 'mc alias set t http://127.0.0.1:9000 trial trial-pass-2027 >/dev/null && mc mb t/backups'
destination="$(api destination.create "{\"name\":\"bucket\",\"provider\":\"Minio\",\"accessKey\":\"trial\",\"secretAccessKey\":\"trial-pass-2027\",\"bucket\":\"backups\",\"region\":\"us-east-1\",\"endpoint\":\"http://$address:9100\",\"additionalFlags\":[]}" > /dev/null; api destination.all | field 0.destinationId)"

api compose.stop "{\"composeId\":\"$id\"}" > /dev/null; sleep 12
say "containers still running after Stop: $(sudo docker ps -q --filter "label=com.docker.compose.project=$old" | wc -l)"
for volume in secrets pgdata minio data; do
  api volumeBackups.create "{\"name\":\"$volume\",\"volumeName\":\"${old}_agora-$volume\",\"prefix\":\"\",\"serviceType\":\"compose\",\"serviceName\":\"odea\",\"turnOff\":false,\"cronExpression\":\"0 3 * * *\",\"enabled\":false,\"composeId\":\"$id\",\"destinationId\":\"$destination\"}" > /tmp/created
done
for backup in $(api "volumeBackups.list?id=$id&volumeBackupType=compose" | python3 -c 'import json,sys; print(" ".join(b["volumeBackupId"] for b in json.load(sys.stdin)))'); do api volumeBackups.runManually "{\"volumeBackupId\":\"$backup\"}" | cut -c1-200; echo; done
files() { sudo docker exec -e MC_CONFIG_DIR=/tmp/.mc bucket mc find t/backups --name '*.tar' | sed 's#^t/backups/##'; }
say "saved by Dokploy: $(files | sed "s/$old/APP/g" | tr '\n' ' ')"; [ "$(files | wc -l)" = 4 ]

sudo docker compose -p "$old" down -v > /dev/null 2>&1
say "erased: $(sudo docker volume ls -q | grep -c agora || true) volume left"
new_id="$(template)"; https_domain "$new_id"; new="$(app "$new_id")"; wait "$venv"
for volume in secrets pgdata minio data; do
  /tmp/venv/bin/python "$1/.github/trial/restore.py" "$jar" "$destination" "$new_id" "${new}_agora-$volume" "$(files | grep "agora-$volume-")" | sed "s/$old/OLD/g; s/$new/NEW/g" | tail -3
done
say "volumes restored before the first start: $(sudo docker volume ls -q | grep -c agora || true)"
say "new Odea deployed on them: $(deploy "$new_id")"; healthy "$new" && say "healthy"; sleep 4; name="$(host "$new_id")"
say "same account: login $(site https "$name" /api/v3/ui/login -d "$(login emma)"), me $(site https "$name" /api/v3/ui/me)"
site https "$name" /api/v3/ui/overview > /dev/null; say "thread found again: $(grep -c 'Kept by the backup' /tmp/answer || true)"
say "file found again: $(minio "$new" 'mc cat t/agora-attachments/trial.txt')"
