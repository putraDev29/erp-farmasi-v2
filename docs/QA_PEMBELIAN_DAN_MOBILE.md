# Panduan Uji Manual — Menu Pembelian & Aplikasi HP Gudang

Dibuat dari pembacaan kode alur saat ini (belum dijalankan sebagai tes otomatis).
Nama tombol ditulis seperti di layar. Bila nama di layar sedikit beda, nilai fungsinya, bukan tulisannya.

Cara memakai: kerjakan **berurutan** (data tiap bagian dipakai bagian berikutnya). Beri tanda `[x]` bila hasil sesuai.
Bila ada yang tidak sesuai, catat: ID kasus, langkah, hasil yang muncul, tangkapan layar.

---

## 0. Persiapan

### 0.1 Alamat dan akun
- Web: **https://localhost:3005** (pakai `https`). Backend: http://localhost:8080/health harus menjawab 200.
- HP: emulator `Pixel_API35`, aplikasi ERP Farmasi (alamat server bawaan emulator `10.0.2.2:8080`).
- Akun yang dipakai (peran): `admin` (SuperAdmin), `purchasing`, `gudang`, `checker_1`, `kasir`. Bila OTP/authenticator berganti URL, minta reset 2FA.
- Persetujuan WhatsApp saat ini **mati** (`approval_enabled=false`). WA gateway **hidup**: jangan mengirim WA ke nomor pelanggan/supplier asli. Ganti nomor uji dengan nomor sendiri sebelum menguji tombol Kirim WA.

### 0.2 Data uji (perusahaan Kantor & Apotek Pusat)
| Kode | Nama | Satuan dasar | Konversi |
|---|---|---|---|
| UJI-001 | PARACETAMOL 500 MG TABLET | Tablet / Kaplet | Strip = 10, Box / Kotak = 100 |
| UJI-002 | AMOXICILLIN 500 MG KAPSUL (Obat Keras) | Tablet / Kaplet | Strip = 10, Box / Kotak = 100 |
| UJI-003 | OBH SIRUP 100 ML | Botol | Box / Kotak = 12 |

- Stok awal semua item = 0. Master Rak berisi 30 rak. Master supplier berisi 19 supplier.
- Siapkan 2 supplier uji, mis. supplier A (PPN) dan supplier B (non-PPN). Catat namanya: `A=______`, `B=______`.

### 0.3 Aturan umum yang diuji di setiap layar (cek sekali per layar)
- [ ] Layar terbuka tanpa galat merah dan tanpa layar putih.
- [ ] Tombol yang tidak boleh dipakai tampil nonaktif/abu-abu, bukan hilang acak.
- [ ] Setelah **Simpan** berhasil, tombol Simpan berubah hijau "✓ Tersimpan" dan muncul pesan "Tersimpan" melayang.
- [ ] Tabel bisa digulir ke kanan dan ke bawah (semua kolom terjangkau).
- [ ] Ctrl+F5 tidak membuat data hilang/ganda.

---

## 1. Usulan Pembelian — `/purchasing/suggestions`

| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| US-1 | Buka menu Pembelian → Usulan Pembelian. | Daftar obat di bawah stok minimum tampil (kosong bila belum ada yang di bawah minimum). |
| US-2 | Ubah filter/cari bila ada. | Daftar menyesuaikan. |
| US-3 | Centang beberapa item, klik **Buat PO**. | Pindah ke Pesanan Pembelian baru, item terpilih sudah terisi. Qty/supplier sesuai usulan. |
| US-4 | Kembali, klik **CSV**. | File CSV terunduh, isi sama dengan daftar di layar. |
| US-5 | Tanpa centang apa pun, klik **Buat PO**. | Ada pesan "pilih item dulu" atau tombol nonaktif, tidak pindah halaman kosong. |

---

## 2. Pesanan Pembelian — `/purchasing/orders`

### 2.1 Buat pesanan (draft)
Buka Pembelian → Pesanan Pembelian → tombol tambah (Pesanan Baru).

| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| PO-1 | Buka form baru. | No Transaksi terisi otomatis, Tanggal hari ini, Status Pesanan "Pending/Draft". Tombol: Simpan, Terpenuhi, Dokumen SP. **Tidak ada tombol Cetak** (cetak lewat Dokumen SP). |
| PO-2 | Pilih Supplier A. | Kode supplier terisi; filter di Cari Item terisi supplier itu. |
| PO-3 | Klik **+ Item** (Cari Item). | Jendela Cari Item terbuka. Kolom: Kode, Barcode, SKU, Nama, Stok Fisik, **Satuan**, Jenis, Merek, Rak, Harga Pokok, HPP Rata-rata, Harga Jual, Keterangan. |
| PO-4 | Di baris UJI-001, ganti **Satuan** ke Strip. | Stok Fisik = stok ÷ 10; Rak = rak milik satuan Strip ("-" bila belum ada); Harga Pokok/HPP/Harga Jual berubah mengikuti satuan Strip. |
| PO-5 | Ganti ke Box / Kotak lalu klik dua kali baris. | Item masuk ke form dengan satuan **Box / Kotak** dan harga satuan Box. |
| PO-6 | Buka Cari Item lagi, pilih UJI-001 dengan satuan **Tablet**. | Muncul **baris baru** (satuan beda tidak menggabung ke baris Box). |
| PO-7 | Pilih lagi UJI-001 satuan **Tablet**. | Qty baris Tablet bertambah 1 (tidak muncul baris baru). |
| PO-8 | Ubah Qty, Diskon %, Harga di baris. | Total baris dan Sub Total/Total Akhir bergerak sesuai (Qty × Harga − diskon). |
| PO-9 | Klik **Cek harga termurah** di baris. | Panel harga termurah menampilkan harga dari pembelian sebelumnya (kosong bila belum ada). |
| PO-10 | Ubah PPN (Include/Exclude/Non), Pjk %, Pot %, Pot Nota %, Biaya (centang Include Biaya). | Nom Pajak, Nom Potongan, Biaya, dan Total Akhir dihitung ulang dengan benar. Hitung manual satu contoh dan cocokkan. |
| PO-11 | Isi pembayaran: **Isi Tunai Penuh**, **Jadikan Hutang Penuh**, **Hitung DP PO (30%)**, **Reset Deposit**. | Kolom Tunai/Kredit/Deposit berubah dan **jumlahnya selalu = Total Akhir**. |
| PO-12 | Klik **Cek Barang di Bawah Stok Minimum** (ikon peringatan). | Muncul konfirmasi; bila Ya, item di bawah stok minimum ditambahkan. |
| PO-13 | Pilih baris → ikon **Pensil (Ubah Item)** dan klik dua kali baris. | Jendela Detail Item terbuka; ubah qty/harga/diskon lalu simpan, baris terupdate. |
| PO-14 | Pilih baris → ikon **Tempat Sampah**. | Baris terhapus; total ikut turun. |
| PO-15 | Kosongkan form dengan **Reset/Pesanan Baru (+ Tambah)**. | Form kembali kosong. |
| PO-16 | Klik **Simpan** tanpa supplier, lalu tanpa item. | Ditolak dengan pesan jelas, tidak ada data tersimpan. |
| PO-17 | Isi lengkap, klik **Simpan**. | Pesan "Pesanan Pembelian disimpan sebagai draft…" lalu **pindah ke daftar Pesanan Pembelian**. Tombol Simpan berubah hijau (bila masih terlihat). |

### 2.2 Daftar pesanan
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| PO-20 | Buka `/purchasing/orders`. | Pesanan draft PO-17 muncul, status PENDING. |
| PO-21 | Gunakan Cari, filter tanggal, filter status, urutan. | Daftar menyesuaikan; tidak ada galat. |
| PO-22 | Klik **Edit PO** (ikon pensil) di pesanan draft. | Form ubah terbuka berisi data lama; ubah qty lalu Simpan → kembali ke daftar, nilai berubah. |
| PO-23 | Klik **Dokumen SP** / ikon cetak. | Dokumen Surat Pesanan terbuka dengan data lengkap (supplier, item, satuan, qty); bisa dicetak. |
| PO-24 | Hapus pesanan draft (tombol hapus). | Konfirmasi lalu pesanan hilang dari daftar. (Persetujuan WA mati, jadi tanpa kode.) |

### 2.3 Proses ke Pembelian / Terpenuhi
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| PO-30 | Pada pesanan PENDING klik **Proses ke Pembelian** (atau di form: centang item → **Terpenuhi**). | Pindah ke `/purchasing/invoices/new?po_id=…` dengan semua field terisi otomatis dari pesanan (supplier, item, satuan, harga, diskon, pajak). |
| PO-31 | Di halaman itu cek tombol toolbar. | **Tidak ada** tombol Cetak dan Bayar (khusus faktur dari pesanan). |
| PO-32 | Klik **Simpan Pembelian**. | Pindah ke Daftar Pembelian; faktur status Draft "Menunggu Penerimaan Fisik Gudang". |
| PO-33 | Kembali ke Pesanan Pembelian. | Pesanan yang **semua itemnya** sudah difakturkan **tidak muncul lagi** di daftar. |
| PO-34 | Hapus faktur tadi (selagi belum diterima gudang), buka lagi Pesanan Pembelian. | Pesanan **muncul kembali**. |
| PO-35 | Buat pesanan 2 item, proses hanya 1 item ke faktur. | Pesanan tetap tampil karena masih ada sisa. |
| PO-36 | Pesanan yang sudah selesai: coba Edit/Hapus. | Terkunci ("Transaksi terkunci"), tombol ubah/hapus nonaktif. |

---

## 3. Pembelian (Faktur) — `/purchasing/invoices`

### 3.1 Daftar dan filter
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| PB-1 | Buka daftar. | Kolom status/ikon tahap tampil; faktur dari PO-32 ada. |
| PB-2 | Gunakan Cari, tanggal, supplier, status verifikasi, urutan. | Daftar menyesuaikan. |
| PB-3 | Klik dua kali / pilih satu faktur. | Detail tampil. |
| PB-4 | Klik tombol **Tambah Pembelian Baru**. | Form faktur baru terbuka. |

### 3.2 Faktur baru langsung (tanpa PO)
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| PB-10 | Pilih supplier B, isi No Faktur Supplier, tanggal jatuh tempo. | Field menerima isian; jatuh tempo ≥ tanggal. |
| PB-11 | **+ Item** → Cari Item dengan **Satuan** (lihat PO-3 s/d PO-7). | Perilaku identik dengan pesanan: stok/rak/harga mengikuti satuan, baris terpisah per satuan. |
| PB-12 | Ubah satuan lewat dropdown **di baris** form (tooltip "Pilih satuan beli…"). | Harga ikut mengikuti satuan. |
| PB-13 | Isi diskon, PPN, biaya, potongan nota. | Total sama dengan hitung manual. |
| PB-14 | Isi **Data Serial** (ikon), **Informasi Tambahan Item**, ikon **Dimensi** (panjang × lebar × tinggi satuan terkecil). | Tersimpan di baris; **Simpan Serial** menutup jendela dan data tetap ada setelah dibuka lagi. |
| PB-15 | **Unggah** dokumen (Faktur asli PBF, surat jalan, e-Faktur, CoA). | File terunggah dan muncul di daftar dokumen; bisa dibuka/dihapus. |
| PB-16 | Pembayaran: Tunai/Kredit/Deposit (tombol **Isi Tunai Penuh**, **Jadikan Hutang Penuh**). | Total pembayaran = Total Akhir. Pembayaran lebih besar dari total ditolak. |
| PB-17 | Klik **Simpan Pembelian**. | Faktur tersimpan "Menunggu Penerimaan Fisik Gudang", stok **belum** berubah, hutang **belum** tercatat. |
| PB-18 | **Kirim WA** ke supplier. | Pesan terkirim ke nomor supplier (gunakan nomor sendiri). Bila tidak ada nomor → pesan jelas. |
| PB-19 | **Batalkan link PO** (bila faktur dari PO). | Tautan terputus; pesanan muncul kembali di daftar PO. |
| PB-20 | Tombol **Cetak** pada faktur yang punya PO. | Yang tercetak adalah **SP** pesanan asal. Faktur tanpa PO: pesan "SP tidak tersedia". |
| PB-21 | **Reset** / **Faktur Baru (+ Tambah)**. | Form dikosongkan. |

### 3.3 Ubah dan hapus (sebelum diterima gudang)
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| PB-30 | Faktur status **Menunggu Penerimaan**: klik Ubah, ganti qty, Simpan. | Tersimpan; Alur Pembelian tetap di tahap 1. |
| PB-31 | Hapus faktur itu. | Konfirmasi lalu hilang; stok/hutang tidak berubah. |
| PB-32 | Setelah gudang menekan **Periksa & Terima** (bagian 8): coba **Ubah** dan **Hapus**. | **Dua-duanya nonaktif/ditolak** dengan pesan "sedang diverifikasi gudang". |
| PB-33 | Faktur status Verifikasi Gudang/Approved: coba ubah/hapus lewat tombol keyboard/URL. | Server tetap menolak (bukan hanya tombol disembunyikan). |

---

## 4. Alur Pembelian (Persetujuan 4 tahap)
Tombol "Alur Pembelian" pada faktur membuka urutan tahap: 1 Menunggu Penerimaan → 2 Verifikasi Gudang → 3 Menunggu Admin → 4 Selesai.

| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| AL-1 | Faktur baru: buka Alur Pembelian. | Tahap 1 aktif; tahap lain abu-abu; tidak ada tombol Setujui. |
| AL-2 | Setelah gudang **Verifikasi** (bagian 8): buka sebagai `admin`. | Tahap 3 aktif; tombol **Setujui** dan **Tolak** ada. Sebagai `gudang`, tombol itu **tidak** ada (hanya admin). |
| AL-3 | Admin klik **Tolak**, isi alasan. | Status REJECTED; alasan tampil di daftar ("Ditolak Admin: …"); stok/hutang **tidak** berubah. |
| AL-4 | Admin klik **Setujui** pada faktur lain. | Status APPROVED, tahap 4 selesai. |
| AL-5 | Setelah APPROVED, cek: Persediaan → Kartu Stok item. | Ada mutasi masuk sesuai qty (dalam satuan yang dibeli), HPP ikut berubah. |
| AL-6 | Cek Akuntansi → Jurnal. | Jurnal pembelian terbentuk: Dr Persediaan (+ PPN Masukan bila ada), Cr Hutang/Kas sesuai pembayaran. Total debit = kredit. |
| AL-7 | Cek hutang supplier di Bayar Hutang. | Sisa hutang = total faktur − pembayaran di muka. |
| AL-8 | Cek stok per satuan (Daftar Item → Rak dan stok per satuan). | Satuan yang dibeli bertambah; bila rak/penyimpanan diisi gudang, jumlah masuk "Jumlah di Rak"; bila kosong → "Belum ditempatkan". |
| AL-9 | Klik **Cetak label barcode ED** pada faktur APPROVED. | Label tercetak untuk tiap kemasan dengan satuan yang dibeli. Untuk faktur belum APPROVED tombol tidak tersedia. |

---

## 5. Retur Pembelian — `/purchasing/returns`

| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| RB-1 | Buka daftar retur. | Daftar tampil, filter status (Semua/Menunggu/Dalam Pengiriman/Selesai) bekerja. |
| RB-2 | Buat retur **mode 1** (berdasarkan item faktur): pilih supplier, pilih faktur/item, isi qty, alasan. | Qty retur tidak boleh melebihi qty faktur (ditolak). Hapus baris dengan ikon **Hapus Baris**. |
| RB-3 | Buat retur **mode 2** (Pilih Bets): pilih supplier/distributor, pilih batch (No Batch). | Batch/ED terpilih terisi; qty dibatasi stok batch. |
| RB-4 | Simpan retur. | Status awal menunggu verifikasi gudang; muncul di tab **Retur** aplikasi HP gudang (bagian 9). |
| RB-5 | Buka **Alur Verifikasi Retur** dan **Lihat Bukti Retur**. | Tahap dan bukti tampil benar. |
| RB-6 | Setelah gudang menandai sesuai: status berlanjut (Dalam Pengiriman → Selesai). | Stok keluar sesuai qty retur; jurnal retur terbentuk (Dr Hutang, Cr Persediaan). |
| RB-7 | Hapus/ubah retur yang sudah diverifikasi. | Terkunci. |

---

## 6. History Harga Beli — `/purchasing/price-history`
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HH-1 | Buka halaman. | Tabel riwayat harga beli tampil (kosong bila belum ada pembelian approved). |
| HH-2 | Isi **Item Awal** dan **Item Akhir** lewat tombol cari. | Hasil hanya item di rentang itu. |
| HH-3 | **Cari Supplier**, lalu **Hapus Filter Supplier**. | Filter terpasang dan terlepas. |
| HH-4 | Ubah periode tanggal. | Data menyesuaikan. |
| HH-5 | **Kembali ke Pembelian**. | Pindah ke daftar Pembelian. |
| HH-6 | Cocokkan satu baris dengan faktur approved. | Harga per satuan sama dengan faktur. |

---

## 7. Bayar Hutang & Faktur Pajak

### 7.1 Bayar Hutang — `/purchasing/payments`
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| BH-1 | Buka daftar pembayaran. | Daftar tampil; status BG/Cek tertera. |
| BH-2 | Klik **Pembayaran Baru (+ Tambah)**. | Form baru. |
| BH-3 | **Cari Supplier**. | Daftar hutang supplier tampil dengan jumlah sisa hutang. |
| BH-4 | **Bayar Lunas Baris Ini** dan **Bayar Penuh**. | Kolom bayar terisi = sisa hutang. |
| BH-5 | Isi bayar sebagian. | Sisa terhitung benar. |
| BH-6 | Centang retur untuk memotong. | Muncul potongan; sisa retur muncul lagi pada pembayaran berikutnya bila belum habis. |
| BH-7 | Pilih **Akun Pembayaran** (Kas/Bank), isi No Cek/BG/Bukti dan catatan. | Wajib; kosong → ditolak. |
| BH-8 | Bayar melebihi saldo akun. | Ditolak "Saldo … hanya Rp …". Saldo awal akun **sudah dihitung** (mis. BCA Operasional Rp 25.000.000 cukup untuk hutang Rp 2.300.000). |
| BH-9 | **Simpan Pembayaran Hutang**. | Berhasil; hutang berkurang; saldo akun berkurang; jurnal Dr Hutang, Cr Kas/Bank. |
| BH-10 | **Cetak Bukti Pembayaran**. | Bukti PDF/cetak tampil. |
| BH-11 | **Hapus Pembayaran**. | Hutang dikembalikan, saldo akun dikembalikan, jurnal dibalik. |
| BH-12 | Klik dua kali baris. | Detail pembayaran tampil. |

### 7.2 Status Lunas BG/Cek — `/purchasing/payments/bg-check-status`
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| BG-1 | Buka halaman, **Cari Supplier**. | Daftar BG/Cek per supplier. |
| BG-2 | Ubah status BG/Cek (Cair/Batal) lalu **Simpan Perubahan Status BG/Cek**. | Tersimpan; pembayaran yang BG-nya dibatalkan terbalik ("BG/Cek dibatalkan, pembayaran sudah dibalik"). |
| BG-3 | **Cetak Laporan BG/Cek**. | Laporan tampil. |
| BG-4 | **Kembali ke Pembayaran**. | Pindah halaman. |

### 7.3 Faktur Pajak Masukan — `/purchasing/tax-invoices`
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| FP-1 | Buka, isi periode lalu **Proses**; **Reset** untuk bersihkan. | Daftar faktur pajak masukan tampil. |
| FP-2 | **Cari** (no transaksi/supplier/no faktur pajak). | Hasil sesuai. |
| FP-3 | **Lihat rincian barang**, **Lihat detail supplier**, **Buka detail pembelian**. | Setiap tombol membuka detail yang benar. |
| FP-4 | **Export CSV**, **Export Excel**, **Export XML InputSpecialDocBulk**. | Tiga file terunduh; kolom sesuai tag Coretax. |
| FP-5 | Halaman **Bandingkan (compare)**: impor data Coretax, pilih pembelian untuk faktur, **Simpan**, **Batalkan tanda dicek**, **Hapus data impor**. | Status pencocokan (cocok/selisih) benar; selisih bisa diberi alasan. |

---

## 8. Aplikasi HP — Gudang: tab **Terima PO**
Login `gudang` di emulator. Pastikan ada faktur Menunggu Penerimaan (bagian 3). Tab yang tampil: **Picking, Terima PO, Retur, Stok, Rak**.

### 8.1 Daftar
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HP-1 | Buka tab Terima PO. | Daftar faktur menunggu tampil; saat memuat ada teks "Memuat daftar faktur pembelian…". |
| HP-2 | Cari nomor faktur/supplier; bila tidak ada hasil: **Reset Pencarian**, **Segarkan Data**. | Daftar menyesuaikan; tombol berfungsi. |
| HP-3 | Matikan jaringan server lalu buka. | Pesan galat + **Coba Lagi**; setelah server hidup dan **Coba Lagi** data muncul. |
| HP-4 | Faktur belum diperiksa: kartu menampilkan tombol **Periksa & Terima**. | Tombol ada. |

### 8.2 Periksa & Terima (mengunci faktur)
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HP-10 | Tekan **Periksa & Terima**. | Faktur pindah ke status **Verifikasi Gudang** dan **terkunci**; tombol berubah menjadi **Lanjut Verifikasi**. (Bila "akses ditolak" → peran gudang belum punya izin; catat.) |
| HP-11 | Di web, buka faktur yang sama: coba **Ubah** dan **Hapus**. | Keduanya nonaktif/ditolak (PB-32). |
| HP-12 | Tutup aplikasi, buka lagi → tab Terima PO. | Faktur tetap di daftar dengan tombol **Lanjut Verifikasi** selama belum diverifikasi. |

### 8.3 Detail dan pengisian
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HP-20 | Buka **Lanjut Verifikasi**. | Header "Verifikasi Fisik Barang Masuk", catatan faktur, daftar **Barang**; tiap kartu menampilkan nama, qty, satuan, **Berat** satuan. |
| HP-21 | Di kartu item, bagian **"Rak & penyimpanan <satuan> (opsional)"**: ketuk pilihan **Rak**. | Sheet daftar rak aktif dari Master Rak, ada kolom pencarian; ketik huruf → daftar menyaring; bila tidak cocok → "Rak tidak ditemukan". |
| HP-22 | Pilih rak. | Rak terisi di kartu. |
| HP-23 | Ketuk **Kosongkan (tanpa rak)** atau tombol silang. | Rak kembali kosong, keterangan "Kosongkan = masuk gudang dus-dusan, penempatan rak nanti di menu Rak". |
| HP-24 | Isi **Penyimpanan** (lokasi). | Tersimpan di kartu. |
| HP-25 | Untuk satuan besar (Box): atur **buka dus ke rak eceran** (stepper 0 s/d jumlah dus) dan rak tujuan eceran. | Stepper tidak melebihi jumlah dus; rak tujuan wajib bila dus dibuka. |
| HP-26 | Item yang **sudah pernah punya rak/penyimpanan** (terima kedua kalinya): buka kartu. | Rak/penyimpanan sebelumnya **terisi otomatis**. |
| HP-27 | Master Rak kosong (uji di perusahaan lain bila perlu). | Kolom rak berupa isian teks bebas huruf besar. |
| HP-28 | Rak di luar Master Rak diketik paksa (jika isian bebas aktif). | Verifikasi ditolak dengan pesan jelas. |

### 8.4 Tidak sesuai
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HP-30 | Tekan **Tidak Sesuai**. | Sheet **Laporkan Ketidaksesuaian**, kolom catatan (contoh: "ABBOCATH 24G datang 45 pcs, faktur 50"). |
| HP-31 | Kirim dengan catatan kosong. | Ditolak, minta catatan. |
| HP-32 | Isi catatan, **KIRIM KE ADMIN**. | Faktur ditandai bermasalah; Admin melihat laporan di web; faktur belum APPROVED. |

### 8.5 Verifikasi
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HP-40 | Tekan **Verifikasi** (tombol bawah). | Dialog "Verifikasi barang?" dengan **Periksa Lagi** dan **Ya, Verifikasi**. |
| HP-41 | **Periksa Lagi**. | Dialog tutup, tidak ada perubahan. |
| HP-42 | **Ya, Verifikasi**. | Berhasil; tampil pesan sukses + tombol **Kembali ke Daftar**; faktur hilang dari daftar menunggu; di web tahap 3 "Menunggu Admin". |
| HP-43 | Lihat rak/penyimpanan yang dipilih di web (Faktur → rincian / Daftar Item → Rak dan stok per satuan). | Terbaca sesuai pilihan; setelah Admin **Setujui**, stok masuk ke rak itu (satuan yang sudah punya rak tidak ditimpa). |
| HP-44 | Verifikasi dua kali (buka ulang dari riwayat bila ada). | Tidak bisa dobel; pesan jelas. |

---

## 9. Aplikasi HP — Gudang: tab **Retur**
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HR-1 | Buat retur pembelian di web (bagian 5). Buka tab Retur. | Retur menunggu verifikasi tampil; **Coba Lagi** bila galat. |
| HR-2 | Buka retur: lihat item, qty, batch, alasan. | Data sama dengan web. |
| HR-3 | Tekan **Tidak Sesuai** → catatan → **KIRIM KE ADMIN**. | Retur ditandai tidak sesuai, Admin diberi tahu. |
| HR-4 | Tekan tombol konfirmasi sesuai → dialog "Semua barang sesuai?" → **Batal** / **Ya, Sesuai**. | Batal = tidak berubah; Ya = retur lanjut (Dicek oleh <user> • waktu tampil). |

---

## 10. Aplikasi HP — Gudang: tab **Stok** (opname)
| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HS-1 | Buat lembar Stock Opname di web (pilih gudang atau rak), status siap dihitung. | Lembar muncul di tab Stok HP. |
| HS-2 | Buka lembar → ketuk baris belum dihitung. | Dialog jumlah dengan baris **Tidak ada (0)** + **Stok pas** (sejajar), di bawahnya **Batal** + **Simpan** (sejajar). |
| HS-3 | Isi jumlah fisik → Simpan. | Tersimpan atas nama petugas; angka stok sistem **tidak** terlihat (hitung buta). |
| HS-4 | **Stok pas**. | Konfirmasi peringatan; baris tampil "Stok pas"; di web selisih 0, sumber PAS, tanpa jurnal. |
| HS-5 | Coba **Stok pas** pada baris yang sudah dihitung. | Ditolak (tidak boleh mengintip stok). |
| HS-6 | Di web Admin **Setujui** lembar dengan selisih. | Jurnal masuk akun **5-2200 PENGATURAN STOK**: selisih kurang Dr 5-2200 / Cr Persediaan; selisih lebih sebaliknya. Keterangan jurnal otomatis menyebut asal selisih (nomor opname, gudang). |

---

## 11. Aplikasi HP — Gudang: tab **Rak** (isi ulang rak eceran)
Syarat: rak eceran (mis. Strip) sisa **≤ 3** setelah transaksi penjualan; ada stok dus (Box) di gudang dus-dusan.

| ID | Langkah | Hasil yang diharapkan |
|---|---|---|
| HK-1 | Buat penjualan yang membuat sisa rak eceran ≤ 3 (lihat bagian 12). Buka tab Rak. | Tugas **"Isi ulang rak <rak> (<satuan>)"** muncul; tampil "Sisa rak sekarang X • buka Y <satuan besar>". Kosong → "Semua rak eceran aman". |
| HK-2 | Tekan **Ambil tugas ini**. | Tugas diklaim petugas; petugas lain tidak bisa mengambil. |
| HK-3 | Langkah 1: **Scan barcode obat** (kamera) atau ikon **Ketik kode**. | Terverifikasi "Sudah"; kode salah → ditolak. |
| HK-4 | Isi **jumlah dus yang dibuka** lalu **Terapkan jumlah dus** / **Mulai scan item**. | Target = jumlah dus × isi; tampil "Target: N". Melebihi stok dus → ditolak. |
| HK-5 | Muncul aturan **Urutan ED (FEFO)**: batch dengan ED terdekat diwajibkan lebih dulu. | Scan label batch yang bukan FEFO → ditolak/ditandai. |
| HK-6 | **Scan dus** (kamera) tiap dus: tombol "Scan dus x/y". | Counter bertambah; tidak bisa melebihi jumlah dus. |
| HK-7 | **Scan item** satu per satu (tombol scan / **Ketik kode**). | Progres n/target bertambah; label batch/ED tersimpan; scan ulang label yang sama tidak menambah di luar aturan. |
| HK-8 | Tombol **Isi jumlah** (untuk item tanpa barcode, ikut dus). | Dialog "Isi jumlah item": pilih batch, ketik jumlah; wajib scan label dus lebih dulu, bila tidak → "Scan label dus dulu sebelum mengisi jumlah item". Jumlah non-angka → ditolak. |
| HK-9 | Tombol **Batalkan scan terakhir** (undo). | Progres turun 1. |
| HK-10 | Batch ED terdekat tidak ada di gudang → dialog "Dus batch … tidak ada?" isi **alasan (wajib)** → **Simpan**/**Hapus**. | Alasan wajib; batch dilewati dicatat. |
| HK-11 | Selesaikan sebagian: dialog "Selesai sebagian?" → **Lanjut scan** / **Selesai sebagian**. | Hanya yang di-scan dipindah ke rak; sisa tetap "dus terbuka" untuk tugas berikutnya. |
| HK-12 | Ada item yang diinput bukan di-scan: dialog "Ada item yang tidak di-scan" → **Periksa lagi** / **Jumlah sudah benar**. | Peringatan teks; **Jumlah sudah benar** melanjutkan dan tercatat sebagai "diinput". |
| HK-13 | Selesai penuh: tombol "Selesai — rak terisi". | Rak eceran bertambah sesuai jumlah; stok dus berkurang; kartu stok mencatat pemindahan satuan. |
| HK-14 | **Kembalikan ke antrian**. | Tugas bebas lagi untuk petugas lain. |
| HK-15 | Web: **Laporan Rak** (riwayat/override/diinput). | Baris override FEFO dan item diinput tampil; persentase input per petugas muncul. |
| HK-16 | Tugas kedaluwarsa. | Tugas lama otomatis tertutup; peringatan stok rak tampil untuk Purchasing dan Admin. |

---

## 12. Alur lengkap (uji ujung ke ujung)
Jalankan sekali berurutan, catat angka di tiap titik.

1. **Pesanan**: PO untuk UJI-001 = 5 Box (Box/Kotak), supplier A. Simpan → pesanan draft.
2. **Proses ke Pembelian** → faktur, Simpan Pembelian (Menunggu Penerimaan). Pesanan hilang dari daftar PO.
3. **HP gudang**: Periksa & Terima → web tidak bisa ubah/hapus. Atur rak Strip = `P`, buka 1 dus ke rak eceran, Verifikasi.
4. **Web Admin**: Setujui. Cek: stok UJI-001 = 5 Box (= 500 Tablet); jurnal seimbang; hutang supplier A = total faktur.
5. **Bayar Hutang**: bayar sebagian lalu lunasi. Saldo akun berkurang, hutang 0.
6. **Retur Pembelian**: retur 1 Box → HP Retur → Sesuai → stok 4 Box; jurnal retur.
7. **Penjualan** (Faktur Penjualan, satuan **Strip**) sampai sisa rak ≤ 3 → tugas isi ulang di HP tab Rak → isi ulang.
8. **Stok opname rak tersebut**: Stok pas / hitung, setujui → jurnal 5-2200 bila ada selisih.
9. **Laporan**: Kartu Stok, Neraca Saldo, Buku Besar, Hutang — angka konsisten dengan langkah 1–8.

---

## 13. Uji negatif & batas (wajib)
- [ ] Qty 0, qty negatif, qty desimal ekstrem di PO/Faktur → ditolak.
- [ ] Harga 0 dan harga sangat besar → ditangani, total tidak meluap.
- [ ] Tanggal jatuh tempo < tanggal faktur → ditolak atau peringatan.
- [ ] No Faktur Supplier ganda untuk supplier sama → peringatan/ditolak.
- [ ] Dua pengguna membuka faktur sama, satu menekan Periksa & Terima → pengguna kedua mendapat pesan terkunci saat menyimpan.
- [ ] Sesi habis (token kedaluwarsa) di tengah mengisi form → diarahkan login, data tidak hilang diam-diam.
- [ ] Klik dua kali cepat pada Simpan → hanya satu data tersimpan.
- [ ] Ukuran layar kecil (jendela dipersempit) → tabel dapat digulir, tombol tetap terjangkau.
- [ ] HP: putar layar, tombol Back, aplikasi ke latar lalu kembali di tengah scan → progres scan tetap (disimpan server).
- [ ] HP: izin kamera ditolak → pesan jelas dan opsi **Ketik kode** tetap bisa dipakai.
- [ ] HP: kode label dari dus lain/batch lain → ditolak dengan alasan.
- [ ] Peran: `kasir` tidak melihat Pembelian; `gudang` tidak bisa Setujui/Tolak; `purchasing` tidak bisa Verifikasi di HP.

---

## 14. Daftar tombol yang harus dicek berfungsi (ringkasan)
**Pesanan Pembelian**: Pesanan Baru (+ Tambah), + Item, Pensil (Ubah Item), Tempat Sampah, Cek Barang di Bawah Stok Minimum, Info Item (i), Daftar Harga Jual Item, Cek harga termurah, Alokasi multi-supplier, Hitung DP PO (30%), Isi Tunai Penuh, Jadikan Hutang Penuh, Reset Deposit, Include Biaya, Terpenuhi, Dokumen SP, Simpan, Edit PO (daftar), Proses ke Pembelian (daftar), Hapus, Kembali.
**Pembelian**: Tambah Pembelian Baru, Cari, + Item, Dimensi, Data Serial/Simpan Serial, Informasi Tambahan Item, Unggah Dokumen, Batalkan link PO, Cetak (SP), Kirim WA supplier, Simpan Pembelian, Reset, Alur Pembelian (Setujui/Tolak), Cetak label barcode ED, Faktur Pembayaran & Riwayat Hutang, Hapus, Kembali.
**Retur**: Buat (mode 1/mode 2), Cari Supplier, Pilih Bets, Hapus Baris, Alur Verifikasi Retur, Lihat Bukti Retur, Simpan.
**History Harga**: Cari Item Awal/Akhir, Cari Supplier, Hapus Filter Supplier, Kembali.
**Bayar Hutang**: Pembayaran Baru, Cari Supplier, Bayar Lunas Baris/Semua, Hapus Baris, Kosongkan Form, Simpan, Cetak Bukti, Hapus Pembayaran, Detail.
**BG/Cek**: Cari Supplier, Simpan Perubahan Status, Cetak Laporan, Kembali.
**Faktur Pajak Masukan**: Proses, Reset, Cari, rincian barang, detail supplier, Export CSV/Excel/XML, Compare (impor, Simpan, Batalkan tanda dicek, Hapus data impor).
**HP**: Terima PO (Periksa & Terima, Lanjut Verifikasi, Rak, Penyimpanan, Buka dus, Tidak Sesuai, KIRIM KE ADMIN, Verifikasi, Kembali ke Daftar, Coba Lagi, Reset Pencarian, Segarkan Data); Retur (Sesuai/Tidak Sesuai); Stok (Stok pas, Tidak ada (0), Simpan, Batal); Rak (Ambil tugas ini, Scan barcode, Terapkan jumlah dus, Scan dus, Scan item, Ketik kode, Isi jumlah, Batalkan scan terakhir, Selesai/Selesai sebagian, Kembalikan ke antrian).

---

## 15. Catatan yang diketahui (jangan dilaporkan sebagai bug baru)
- Perubahan terakhir belum diuji lewat browser dengan login; hasil di layar adalah temuan pertama.
- Kolom **Rak** per satuan di Cari Item pembelian bergantung pada data rak per satuan dari server; bila selalu "-" untuk Strip/Box, laporkan.
- Kasir/POS hanya menjual satuan terkecil; Box/Dus hanya lewat Faktur Penjualan.
- Marketplace B2C hanya menawarkan satuan dasar.
- `TestRackEditsAreLogged` (tes otomatis) gagal karena isi Master Rak; bukan bug aplikasi.
