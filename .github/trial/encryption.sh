# encryption PROJECT: a file sent from Odea is read again, and is not found in clear in the volume of the storage.
# Needs web PATH [curl option...] (its content type is TYPE), container, minio and say; web leaves its answer in /tmp/answer.
encryption() {
  local project="$1" volume thread file marker="clear-words-$RANDOM$RANDOM" plain="control-words-$RANDOM$RANDOM"
  volume="$(sudo docker volume inspect --format '{{.Mountpoint}}' "${project}_agora-minio")"
  found() { sudo grep -rlF -- "$1" "$volume" | wc -l; }
  say "ODEA_CONTENT_ENCRYPTION in the container: '$(sudo docker exec "$(container "$project" odea)" printenv ODEA_CONTENT_ENCRYPTION)'"
  say "content_encryption_default: $(sudo docker exec "$(container "$project" odea-postgres)" psql -U agora -d agora -Atc "select value from platform_settings where key = 'content_encryption_default'")"
  web /api/v3/ui/threads -d '{"subject":"Encryption"}' > /dev/null; thread="$(field id < /tmp/answer)"
  python3 -c "print('$marker\n' * 20000, end='')" > /tmp/known.txt
  say "file of $(stat -c %s /tmp/known.txt) bytes sent: $(TYPE=text/plain web "/api/v3/ui/threads/$thread/attachments?name=known.txt" --data-binary @/tmp/known.txt)"
  file="$(field attachment.id < /tmp/answer)"
  printf '%s\n' "$plain" | minio "$project" 'mc pipe t/agora-attachments/control.txt >/dev/null'
  sleep 2
  say "objects in the storage: $(minio "$project" 'mc ls -r t/agora-attachments' < /dev/null | wc -l)"
  say "control, a file put in clear without Odea: found in $(found "$plain") place(s) of the volume"
  say "the words of the file sent from Odea: found in $(found "$marker") place(s)"
  web "/api/v3/threads/$thread/attachments/$file" > /tmp/status
  say "read again from Odea: $(cat /tmp/status), identical: $(cmp -s /tmp/answer /tmp/known.txt && echo yes || echo no)"
}
