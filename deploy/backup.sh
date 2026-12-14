#!/bin/sh
# Cadangan database + berkas unggahan. Sesi WhatsApp (skema wa_gateway) sengaja tidak ikut:
# siapa pun yang memegang kunci sesi itu bisa mengirim pesan atas nama perusahaan.
umask 077
while true; do
  T=$(date +%Y%m%d-%H%M)
  if pg_dump -Fc --exclude-schema=wa_gateway -d erp_farmasi -f "/backups/db-$T.tmp"; then
    mv "/backups/db-$T.tmp" "/backups/db-$T.dump"
    echo "cadangan db-$T.dump selesai"
  else
    rm -f "/backups/db-$T.tmp"
    echo "CADANGAN GAGAL $T"
    sleep 300
    continue
  fi
  tar -czf /backups/uploads.tmp -C /uploads . && mv /backups/uploads.tmp /backups/uploads.tar.gz
  find /backups -name 'db-*.dump' -mtime +14 -delete
  sleep 86400
done
