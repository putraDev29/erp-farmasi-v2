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
  # Berkas unggahan: hanya yang baru atau berubah yang disalin ke /backups/uploads.
  # Yang sudah dihapus dari aplikasi tetap tersimpan di cadangan. Disalin ke .part dulu,
  # supaya salinan yang terputus tidak dianggap sudah jadi.
  find /uploads -type f | {
    baru=0
    gagal=0
    while IFS= read -r f; do
      d="/backups/uploads${f#/uploads}"
      if [ -f "$d" ] && ! [ "$f" -nt "$d" ]; then continue; fi
      if mkdir -p "${d%/*}" && cp -p "$f" "$d.part" && mv "$d.part" "$d"; then
        baru=$((baru + 1))
      else
        rm -f "$d.part"
        gagal=$((gagal + 1))
      fi
    done
    echo "cadangan berkas: $baru disalin, $gagal gagal"
  }
  find /backups -name 'db-*.dump' -mtime +14 -delete
  sleep 86400
done
