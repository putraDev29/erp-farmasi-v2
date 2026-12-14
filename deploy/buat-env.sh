#!/bin/sh
# Membuat .env berisi kunci acak. Contoh: sh deploy/buat-env.sh erp.perusahaan.co.id
set -e
cd "$(dirname "$0")/.."
[ -n "$1" ] || { echo "Tulis domainnya: sh deploy/buat-env.sh erp.perusahaan.co.id"; exit 1; }
[ ! -e .env ] || { echo ".env sudah ada, tidak diubah."; exit 1; }
r() { openssl rand -hex 32; }
umask 077
cat > .env <<EOF
DOMAIN=$1
DB_PASSWORD=$(r)
JWT_SECRET=$(r)
# Pindah dari server lama: ganti dengan TOTP_SECRET_KEY dari backend/.env yang lama, supaya authenticator pengguna tetap berlaku.
TOTP_SECRET_KEY=$(r)
# off = gateway WhatsApp mati
WA_GATEWAY=on
EOF
echo ".env dibuat untuk $1. Simpan salinannya di tempat aman."
