"""Restores one volume through the same call as the Restore button of Dokploy."""

import json
import sys

import websocket

jar, destination, service, volume, file = sys.argv[1:]
cookies = [line.removeprefix("#HttpOnly_").split("\t") for line in open(jar).read().splitlines() if line.count("\t") == 6]
cookie = "; ".join(f"{c[5]}={c[6]}" for c in cookies)
socket = websocket.create_connection("ws://127.0.0.1:3000/drawer-logs", cookie=cookie, origin="http://127.0.0.1:3000", timeout=90)
data = {"backupFileName": file, "destinationId": destination, "volumeName": volume, "id": service, "serviceType": "compose"}
socket.send(json.dumps({"id": 1, "method": "subscription", "params": {"path": "volumeBackups.restoreVolumeBackupWithLogs", "input": {"json": data}}}))
while True:
    answer = json.loads(socket.recv())
    print(json.dumps(answer)[:300])
    text = json.dumps(answer)
    if "error" in answer or '"stopped"' in text or "restore completed" in text or "❌" in text or "Error" in text:
        break
