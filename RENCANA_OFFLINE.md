# Rencana Kerja Offline: Server Lokal per Lokasi

> **Status: ditunda.** Dicatat 14 Desember 2026. Belum ada kode yang dibuat.

## 1. Tujuan

Mati lampu sering terjadi dan memutus internet. PBF dan apotek harus tetap bisa bekerja, lalu datanya tersinkron otomatis saat internet kembali.

**Sudah diputuskan:**
- Setiap lokasi punya server lokal.
- PBF juga harus bisa offline, bukan hanya kasir apotek.
- Data antar lokasi harus tetap sinkron.

Bagian lain di dokumen ini masih usulan. Hal yang belum diputuskan ada di [bagian 10](#10-yang-belum-diputuskan).

**Batasannya:** selama koneksi putus, data antar lokasi pasti tertunda. Yang harus dijamin adalah tidak ada data yang hilang atau dobel, dan semua lokasi kembali sama setelah tersambung.

## 2. Gambaran sistem

```
   PBF / Kantor               VPS pusat                Apotek
┌────────────────┐        ┌──────────────┐       ┌────────────────┐
│ Server lokal   │ <────> │ Data master  │ <───> │ Server lokal   │
│ PC admin,      │ sinkron│ Gabungan     │sinkron│ PC kasir,      │
│ gudang, picker │        │ laporan      │       │ gudang         │
└────────────────┘        │ HP sales     │       └────────────────┘
                          └──────────────┘
```

- PC di setiap lokasi terhubung ke server lokalnya lewat jaringan lokal, bukan langsung ke VPS.
- Aplikasi desktop adalah jendela yang membuka server lokal, sehingga sebagian besar layar ERP sekarang tetap terpakai.
- Server lokal menjalankan backend, web, dan PostgreSQL sendiri.

## 3. Satu data, satu pemilik

Aturan ini mencegah dua lokasi mengubah data yang sama.

| Data | Yang boleh mengubah |
|---|---|
| Stok dan transaksi PBF | Server PBF |
| Stok dan transaksi apotek | Server apotek masing-masing |
| Obat, harga, pelanggan, pengguna, hak akses | VPS pusat |
| Laporan gabungan | Dihitung di VPS pusat |

- Stok lokasi lain hanya bisa dilihat.
- Data master di server lokal adalah salinan. Pelanggan baru yang dibuat saat offline berstatus sementara sampai tersambung.
- Aturan "siapa cepat dapat" di PBF tetap berlaku, karena semua admin PBF memakai satu server.

## 4. Alur sinkronisasi

1. Transaksi disimpan di server lokal. Pada saat yang sama, transaksi masuk ke antrean kirim. Keduanya tersimpan bersama atau batal bersama.
2. Saat online, antrean dikirim ke VPS setiap beberapa detik, sesuai urutan.
3. VPS menyimpan data dan membalas dengan tanda terima. Antrean baru ditandai selesai setelah tanda terima datang.
4. Jika koneksi putus di tengah, data dikirim ulang. VPS mengenali duplikat dari ID-nya.
5. Server lokal mengambil perubahan dari VPS: data master, pesanan, dan dokumen dari lokasi lain.
6. Setiap malam, total nota, stok, dan jurnal lokal dicocokkan dengan VPS. Jika berbeda, muncul peringatan.

**Aturan tambahan:**
- Transaksi yang sudah dikirim tidak ditimpa. Koreksi dibuat sebagai pembatalan atau dokumen baru.
- Data yang ditolak masuk daftar **"Perlu diperiksa"**, tidak dibuang dan tidak diubah diam-diam.
- Layar selalu menampilkan status, misalnya "Tersinkron 10.42" atau "Offline, 12 transaksi menunggu".

### File unggahan (gambar dan dokumen)

- File disimpan di disk server lokal, di folder `uploads` seperti sekarang. Object storage cloud tidak dipakai sebagai penyimpanan utama, karena file tidak bisa diunggah atau dibuka saat offline.
- MinIO atau sejenisnya tidak perlu dipasang di tiap lokasi.
- VPS menyimpan salinan file, dikirim lewat antrean yang sama dengan data.

| Jenis file | Dibuat di | Arah sinkron |
|---|---|---|
| Dokumen transaksi dan pesanan | Lokasi | Lokal ke VPS; diteruskan ke lokasi lain yang memerlukan |
| Gambar produk dan berkas perusahaan | VPS pusat | VPS ke semua lokasi |

- Data bisa sampai lebih dulu daripada filenya. Layar harus bisa menampilkan "File belum tersinkron".
- File yang gagal terkirim dicoba ulang, lalu dicocokkan dalam pengecekan malam.
- Nama file dokumen unggahan dibuat acak, sehingga praktis tidak bentrok antar lokasi. Nama file jenis lain perlu dicek saat pengerjaan.
- Setiap server lokal dicadangkan ke disk kedua atau USB, karena file yang belum tersinkron hanya ada di sana.
- Cadangan di luar server (usulan: Cloudflare R2, terenkripsi, beberapa versi) berlaku untuk VPS. Jika data harus berada di Indonesia, pakai penyedia lokal.
- Saat ini `/uploads` bisa dibuka tanpa login oleh siapa saja yang tahu alamatnya. Perlu dibatasi, terutama untuk dokumen yang memuat data pasien atau resep.

## 5. Yang terjadi saat PBF offline

| Kegiatan | Perilaku |
|---|---|
| SO, picking, faktur, dan kirim dari kantor PBF | Tetap jalan |
| Pesanan dari HP sales | Masuk VPS sebagai "Menunggu konfirmasi". Stok dipesan setelah server PBF tersambung, sesuai urutan masuk |
| Apotek memesan ke PBF | Menunggu sampai kedua lokasi tersambung |
| Persetujuan owner lewat WA | Tidak bisa; perlu cara cadangan, misalnya kode authenticator |
| Batas kredit | Dicek dengan data terakhir di server PBF |

## 6. Nomor dokumen per lokasi

```
Sekarang :  INV/2026/12/00072
Nanti    :  INV/PBF/2026/12/00072
```

| Cabang | Kode usulan | Contoh |
|---|---|---|
| Kantor & Apotek Pusat (PBF) | `PBF` | `INV/PBF/2026/12/00072` |
| Gudang Non PPN (PBF) | `NPN` | `INV/NPN/2026/12/00001` |
| Apotek Berkat Pusat | `APP` | `SI/APP/2026/12/00001` |
| Apotek A | `APA` | `SI/APA/2026/12/00001` |

- **Pakai kode lokasi:** faktur, SO, surat jalan, retur, PO, pembelian, pembayaran, transfer, opname, karantina, pemusnahan, kas, jurnal, dan shift kasir.
- **Tetap satu urutan pusat:** kode obat, pelanggan, supplier, dan akun.
- **Nomor seri faktur pajak** mengikuti Coretax.
- Dokumen lama tidak diubah.
- Kode lokasi tidak boleh diganti setelah dipakai.
- Cabang yang memakai server yang sama tidak wajib punya kode sendiri.

### Contoh dokumen antar lokasi

1. Apotek A memesan: `PO/APA/2026/12/00008`
2. PBF memproses: `SO/PBF/2026/12/00029`, dengan referensi PO.
3. PBF mengirim: `SJ/PBF/2026/12/00026` dan `INV/PBF/2026/12/00073`. Stok PBF berkurang dan barang tercatat "dalam perjalanan".
4. Apotek A menerima: `PI/APA/2026/12/00005`, dengan referensi faktur PBF. Stok apotek bertambah.

## 7. Kesiapan ERP saat ini

| Bagian | Status |
|---|---|
| ID data unik antar server (UUID) | Siap |
| Stok terpisah per gudang dan cabang | Siap |
| Nomor dokumen per lokasi | Belum; sekarang satu urutan per perusahaan |
| Pengulangan nomor per tahun | Belum; pengaturannya ada, tetapi `GenerateDocNumber` tidak menjalankannya |
| Antrean kirim, tanda terima, dan penolak duplikat | Belum ada |
| Aturan pemilik data per lokasi | Belum ada |
| Persetujuan owner saat offline | Belum ada |
| Pembaruan versi di semua server | Belum ada |

## 8. Perangkat per lokasi

- Mini PC dengan SSD sebagai server
- UPS untuk server, switch, Wi-Fi, dan modem, yang bisa mematikan server dengan aman
- Laptop, atau PC dengan UPS, untuk kasir dan admin
- Modem 4G cadangan
- Genset jika mati lampu lebih lama dari daya UPS
- Backup otomatis di setiap server lokal

Listrik cadangan tetap wajib. Tanpa itu, server lokal pun ikut mati.

## 9. Urutan pengerjaan

| Tahap | Pekerjaan | Selesai jika |
|---|---|---|
| 0 | UPS dan 4G terpasang; versi online berjalan | Gangguan dicatat selama 2–4 minggu |
| 1 | Nomor per lokasi, pengulangan nomor, dan aturan pemilik data | Dua lokasi membuat dokumen tanpa nomor bentrok |
| 2 | Mesin sinkronisasi | Lolos uji putus jaringan, mati mendadak, dan kirim ulang di dua server uji |
| 3 | Sinkron penjualan, stok, dan kas | Jumlah di server lokal dan VPS sama |
| 4 | Sinkron pembelian, pesanan apotek ke PBF, dan akuntansi | Alur di bagian 6 berjalan walau salah satu lokasi sempat offline |
| 5 | Persetujuan offline, status sinkron, aplikasi desktop, dan pembaruan versi | Bisa dipakai tanpa bantuan teknis |
| 6 | Uji coba di PBF selama 2–4 minggu | Pencocokan malam tidak menemukan selisih |
| 7 | Pemasangan di apotek, satu per satu | Setiap apotek stabil sebelum lanjut |

- Tahap 1 sebaiknya selesai **sebelum migrasi data dari aplikasi lama**.
- Semua pengujian dilakukan di salinan database, bukan di data asli.

## 10. Yang belum diputuskan

- [ ] Lokasi mana saja yang punya server sendiri? Apakah PBF dan Gudang Non PPN satu gedung?
- [ ] Siapa yang boleh mengubah obat dan harga: kantor pusat saja, atau setiap lokasi?
- [ ] Bolehkah penjualan kredit tetap jalan saat offline dengan data batas kredit terakhir?
- [ ] Apakah kode `PBF`, `NPN`, `APP`, dan `APA` sudah cocok?
- [ ] Urutan nomor diulang setiap tahun (disarankan) atau setiap bulan?
- [ ] Berapa lama mati lampu biasanya, dan apakah sinyal 4G tetap ada?
- [ ] Apa cara persetujuan owner saat offline?
- [ ] Bolehkah narkotika, psikotropika, dan prekursor dijual saat offline?
