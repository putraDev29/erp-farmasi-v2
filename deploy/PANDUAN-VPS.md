# Memasang ERP di VPS

Kebutuhan: VPS Ubuntu 24.04, RAM 4 GB, disk 60 GB, dan satu domain (contoh di bawah: `erp.perusahaan.co.id`).

Gateway WhatsApp sudah ada di dalam backend. Tidak ada program, port, atau langganan lain yang perlu dipasang.

## 1. Siapkan server

Arahkan domain (DNS, record A) ke IP VPS, lalu di VPS:

```sh
curl -fsSL https://get.docker.com | sh
ufw allow OpenSSH && ufw allow 80/tcp && ufw allow 443 && ufw enable
git clone <alamat-repo> /opt/erp && cd /opt/erp
sh deploy/buat-env.sh erp.perusahaan.co.id
```

Login SSH sebaiknya memakai kunci, bukan password.

Salin kunci Firebase (notifikasi HP) dari komputer lama ke `/opt/erp/backend/secrets/`. Folder ini tidak ikut git.

## 2. Pindahkan data lama

Lakukan langkah ini sebelum backend dinyalakan pertama kali.

1. Di komputer lama, matikan backend supaya tidak ada transaksi baru, lalu buat dump tanpa sesi WhatsApp:

   ```sh
   pg_dump -U postgres -Fc --exclude-schema=wa_gateway -f erp.dump erp-frmasi
   ```

2. Salin `erp.dump` dan folder `backend/uploads` ke `/opt/erp` di VPS (pakai `scp`).
3. Buka `.env` di VPS. Ganti `TOTP_SECRET_KEY` dengan nilai dari `backend/.env` yang lama. Bila tidak diganti, semua pengguna harus memasang authenticator ulang.
4. Isi database dan berkas unggahan:

   ```sh
   docker compose up -d postgres
   docker compose exec -T postgres pg_restore -U postgres -d erp_farmasi --no-owner < erp.dump
   docker compose create backend
   docker compose cp backend/uploads/. backend:/app/uploads/
   ```

5. Hapus `erp.dump` dari VPS setelah data terbukti lengkap.

Setelah pindah, backend di komputer lama jangan dinyalakan lagi untuk transaksi.

## 3. Nyalakan

```sh
docker compose up -d --build
docker compose ps
```

Buka `https://erp.perusahaan.co.id`. Sertifikat HTTPS dibuat otomatis dalam beberapa menit pertama.

## 4. Sambungkan WhatsApp

Login sebagai owner, buka **Pengaturan > Persetujuan & WhatsApp**:

1. Tab **Sambungan WhatsApp**: klik **Tampilkan QR**, lalu scan dari HP nomor khusus perusahaan.
2. Tab **Pengaturan**: isi nomor owner, klik **Tes**, centang **Wajib kode owner**, lalu **Simpan**.

## 5. Aplikasi HP

Build ulang dengan alamat baru, lalu pasang di HP petugas:

```sh
flutter build apk --release --dart-define=API_URL=https://erp.perusahaan.co.id/api/v1
```

## Pemeliharaan

| Keperluan | Perintah |
|---|---|
| Memasang versi baru | `git pull && docker compose up -d --build` |
| Melihat log backend | `docker compose logs -f --tail 100 backend` |
| Memeriksa cadangan | `ls -lh backups/harian` dan `docker compose logs backup` |
| Authenticator superadmin hilang | `docker compose exec backend ./server reset-2fa <username>` |

**Cadangan.** Database dan berkas unggahan dicadangkan setiap hari ke `backups/harian`; dump database disimpan 14 hari. Berkas unggahan disalin ke `backups/harian/uploads`, hanya yang baru atau berubah, dan tidak ikut dihapus bila berkas aslinya dihapus. Salin juga ke luar VPS secara rutin, karena cadangan ini ikut hilang bila VPS rusak.

Memulihkan berkas unggahan: `docker compose cp backups/harian/uploads/. backend:/app/uploads/`

**Ganti domain.** Ubah `DOMAIN` di `.env`, lalu `docker compose up -d --build`. Aplikasi HP juga harus di-build ulang.

## Keamanan

- `.env`, `backend/secrets`, dan isi `backups` adalah rahasia. Jangan dikirim lewat chat atau masuk ke git.
- Siapa pun yang bisa membaca skema `wa_gateway` di database bisa mengirim WhatsApp atas nama perusahaan. Karena itu skema ini tidak ikut cadangan harian. Bila data dipulihkan ke server baru, scan QR sekali lagi.
- Server uji yang memakai salinan database wajib memakai `WA_GATEWAY=off`.
- Bila VPS dicurigai diretas, buka WhatsApp di HP nomor perusahaan, pilih **Perangkat Tertaut**, lalu keluarkan **ERP Berkat Jaya**.
