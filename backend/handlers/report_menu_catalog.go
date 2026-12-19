package handlers

var menuTabs = []string{"Regulasi", "Master", "Pembelian", "Penjualan", "Hutang", "Piutang", "Persediaan", "Perakitan",
	"Deposit", "Aset", "Daftar Perkiraan", "Kas", "Laba/Jual", "Jurnal", "Buku Besar", "Keuangan"}

// Modul yang memang sudah boleh melihat harga pokok.
var menuCostModules = m("Laporan Persediaan (Excel)", "Laporan Laba Jual", "Laporan Analisa Laba Jual", "Tampil Harga Pokok pada Item Masuk")

const (
	noteBuy    = "Hanya pembelian yang sudah diterima dan disetujui. Pembelian yang masih menunggu penerimaan barang belum dihitung."
	noteReturn = "Retur yang masih draf atau ditolak tidak dihitung."
	noteOrder  = "Pesanan yang dibatalkan atau ditolak tidak dihitung."
	noteSale   = "Faktur yang dibatalkan tidak dihitung."
	noteProfit = "Penjualan bersih tanpa PPN dan ongkos kirim, sesudah potongan nota. Retur penjualan belum dikurangkan. Baris tanpa harga pokok membuat laba terlihat lebih besar dari sebenarnya."
	noteDebt   = "Saldo dihitung dari faktur, pembayaran, dan potongan retur sampai tanggal yang dipilih. Termasuk faktur pembelian yang masih menunggu penerimaan barang, sama dengan halaman Umur Hutang."
	noteCredit = "Saldo dihitung dari faktur, pembayaran, dan potongan retur sampai tanggal yang dipilih."
	noteStock  = "Dihitung dari catatan keluar masuk stok. Bila stok akhir berbeda dengan saldo stok, periksa item itu di Kartu Stok."
	noteLedger = "Faktur yang langsung lunas saat dibuat tidak ditampilkan karena tidak menimbulkan saldo."
)

func ftr(names ...string) []string { return append([]string{}, names...) }

// one: laporan dengan satu pilihan.
func one(name, note string, f menuBuild) []menuSub {
	return []menuSub{{Name: name, Note: note, build: f}}
}

func chart(name, note string, f menuBuild) []menuSub {
	return []menuSub{{Name: name, Note: note, Chart: true, build: f}}
}

func linkReport(id, tab, title, desc, link, only, module string) menuReport {
	return menuReport{ID: id, Tab: tab, Title: title, Desc: desc, Href: link, only: only, mods: m(module), Filters: []string{}, Subs: []menuSub{}}
}

var menuReports = buildMenuReports()

func buildMenuReports() []menuReport {
	var all []menuReport
	for _, part := range [][]menuReport{menuRegulasi(), menuMaster(), menuPembelian(), menuPenjualan(), menuHutangPiutang(), menuPersediaan(), menuPerakitan(), menuKeuangan()} {
		all = append(all, part...)
	}
	return all
}

func menuRegulasi() []menuReport {
	const reg, page = "Laporan Regulasi (e-Report / SIPNAP)", "/reports/regulatory?kind="
	return []menuReport{
		linkReport("reg-ereport", "Regulasi", "e-Report PBF Kemenkes (Triwulan)", "Stok awal, penerimaan, penyaluran per jenis sarana, dan stok akhir per triwulan untuk pbf.kemkes.go.id", page+"ereport", "PBF", reg),
		linkReport("reg-ewas-in", "Regulasi", "e-WAS BPOM: Pemasukan Obat (Bulanan)", "Pemasukan obat per transaksi dan batch untuk e-was.pom.go.id", page+"ewas_in", "PBF", reg),
		linkReport("reg-ewas-out", "Regulasi", "e-WAS BPOM: Penyaluran Obat (Bulanan)", "Penyaluran obat per transaksi dan batch beserta sarana tujuan untuk e-was.pom.go.id", page+"ewas_out", "PBF", reg),
		linkReport("reg-npp", "Regulasi", "Laporan NPP (Narkotika, Psikotropika, Prekursor)", "Mutasi bulanan NPP per item beserta penyaluran per jenis sarana", page+"npp", "PBF", reg),
		linkReport("reg-sipnap", "Regulasi", "SIPNAP Narkotika & Psikotropika (Bulanan)", "Pemakaian narkotika dan psikotropika apotek untuk sipnap.kemkes.go.id", page+"sipnap", "APOTEK", reg),
		linkReport("reg-oot", "Regulasi", "Laporan OOT & Prekursor", "Mutasi obat-obat tertentu dan prekursor per item", page+"oot", "", reg),
		linkReport("reg-golongan", "Regulasi", "Rekap per Golongan Obat", "Stok awal, masuk, keluar, stok akhir, dan nilai persediaan per golongan obat", page+"per_golongan", "", reg),
		linkReport("reg-mutasi", "Regulasi", "Mutasi Persediaan per Item", "Stok awal, pembelian, retur, penjualan, pemusnahan, dan stok akhir setiap item", page+"mutasi", "", reg),
		linkReport("reg-cabang", "Regulasi", "Rekap per Cabang", "Penjualan, retur, pembelian, piutang, hutang, dan nilai persediaan setiap cabang (Owner: pilih Semua Cabang)", page+"per_cabang", "", reg),
	}
}

func menuMaster() []menuReport {
	itemF := ftr("item", "category", "supplier", "warehouse", "in_stock")
	return []menuReport{
		{ID: "item", Tab: "Master", Title: "Daftar Item", Desc: "Daftar item beserta stok cabang yang sedang dibuka", mods: m("Daftar Item"), sales: true, Filters: itemF,
			Subs: []menuSub{{Name: "Daftar Item Harga Jual", build: itemList("sell")}, {Name: "Daftar Item Tanpa Harga", build: itemList("plain")}}},
		{ID: "item-cost", Tab: "Master", Title: "Daftar Item Harga Pokok", Desc: "Harga pokok rata-rata dan nilai persediaan setiap item", mods: menuCostModules, Filters: itemF,
			Subs: one("Daftar Item Harga Pokok", "Item tanpa stok memakai harga beli di master item.", itemList("cost"))},
		{ID: "item-lengkap", Tab: "Master", Title: "Daftar Item Lengkap", Desc: "Golongan obat, izin edar, merek, supplier, batas stok, berat, dan lokasi rak", mods: m("Daftar Item"), Filters: itemF,
			Subs: one("Daftar Item Lengkap", "", itemList("full"))},
		{ID: "supplier", Tab: "Master", Title: "Daftar Supplier", Desc: "Data supplier beserta izin dan termin", mods: m("Supplier"), Filters: ftr("supplier"),
			Subs: one("Daftar Supplier", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT su.code AS "Kode", su.name AS "Nama Supplier", su.address AS "Alamat", su.city AS "Kota", su.phone AS "Telepon", su.contact_person AS "Kontak", su.term_of_payment_days AS "Termin (hari)",
					su.npwp AS "NPWP", su.pbf_license_no AS "No Izin PBF", su.pbf_license_expiry_date AS "Izin PBF s/d", su.cdob_license_no AS "No CDOB", su.cdob_license_expiry_date AS "CDOB s/d", su.is_active AS "Aktif"
					FROM suppliers su WHERE su.deleted_at IS NULL AND su.company_id = ?`, r.companyID)
				r.like(b, "supplier", "su.name", "su.code").add("ORDER BY su.code")
			})},
		{ID: "customer", Tab: "Master", Title: "Daftar Pelanggan", Desc: "Data pelanggan beserta plafon, termin, dan sales penanggung jawab", mods: m("Pelanggan"), sales: true, Filters: ftr("customer", "rep"),
			Subs: []menuSub{{Name: "Daftar Pelanggan", build: customerList("cu.code")}, {Name: "Daftar Pelanggan per Sales", build: customerList("sr.name NULLS LAST, cu.name")}}},
		{ID: "sales", Tab: "Master", Title: "Daftar Sales", Desc: "Data sales, jabatan, atasan, dan wilayah", mods: m("Sales"), Filters: ftr("rep"),
			Subs: one("Daftar Sales", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT sr.code AS "Kode", sr.name AS "Nama Sales", sr.level AS "Jabatan", pr.name AS "Atasan", te.name AS "Wilayah", sr.phone AS "Telepon",
					(SELECT COUNT(*) FROM customers c WHERE c.sales_rep_id = sr.id AND c.deleted_at IS NULL) AS "+Jml Pelanggan", sr.monthly_target AS "+Target Bulanan",
					CASE WHEN sr.custom_rate THEN sr.commission_rate::text || '% (khusus)' ELSE 'Ikut aturan' END AS "Tarif Insentif", sr.is_active AS "Aktif"
					FROM sales_representatives sr LEFT JOIN sales_representatives pr ON pr.id = sr.parent_id LEFT JOIN territories te ON te.id = sr.territory_id WHERE sr.deleted_at IS NULL AND sr.company_id = ?`, r.companyID)
				r.like(b, "rep", "sr.name", "sr.code").add("ORDER BY sr.code")
			})},
	}
}

func menuPembelian() []menuReport {
	docF := ftr("date", "doc", "warehouse", "supplier")
	buyF := append(ftr(docF...), "taxed")
	return []menuReport{
		{ID: "po", Tab: "Pembelian", Title: "Pesanan Pembelian", Desc: "Surat pesanan ke supplier dan jumlah yang sudah diterima", mods: m("Pesanan Pembelian"), Filters: docF, Subs: []menuSub{
			{Name: "Pesanan Pembelian Rekap", Note: noteOrder, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.order_no AS "No Pesanan", s.date AS "Tanggal", su.name AS "Supplier", w.name AS "Gudang", s.sp_type AS "Jenis SP", s.process_status AS "Status",
					(SELECT SUM(i.qty) FROM purchase_order_items i WHERE i.purchase_order_id = s.id AND i.deleted_at IS NULL) AS "+Qty Pesan",
					(SELECT SUM(i.received_qty) FROM purchase_order_items i WHERE i.purchase_order_id = s.id AND i.deleted_at IS NULL) AS "+Qty Diterima",
					s.subtotal AS "+Subtotal", s.discount AS "+Potongan", s.tax_amount AS "+PPN", s.total_amount AS "+Total"
					FROM purchase_orders s LEFT JOIN suppliers su ON su.id = s.supplier_id LEFT JOIN warehouses w ON w.id = s.warehouse_id WHERE`)
				r.poWhere(b).add("ORDER BY s.date, s.order_no")
			}},
			{Name: "Pesanan Pembelian Detail", Note: noteOrder, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.order_no AS "No Pesanan", s.date AS "Tanggal", su.name AS "Supplier", p.code AS "Kode Item", p.name AS "Nama Item", u.name AS "Satuan",
					i.qty AS "+Qty Pesan", i.received_qty AS "+Qty Diterima", i.cancelled_qty AS "+Qty Batal", i.unit_price AS "Harga", i.discount AS "+Potongan", i.total_amount AS "+Jumlah"
					FROM purchase_order_items i JOIN purchase_orders s ON s.id = i.purchase_order_id JOIN products p ON p.id = i.product_id LEFT JOIN units u ON u.id = i.unit_id
					LEFT JOIN suppliers su ON su.id = s.supplier_id WHERE i.deleted_at IS NULL AND`)
				r.poWhere(b).add("ORDER BY s.date, s.order_no, p.name")
			}},
		}},
		{ID: "purchase", Tab: "Pembelian", Title: "Pembelian", Desc: "Faktur pembelian yang barangnya sudah diterima", mods: m("Pembelian"), Filters: buyF, Subs: []menuSub{
			{Name: "Pembelian Rekap", Note: noteBuy, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.invoice_no AS "No Transaksi", s.pbf_invoice_no AS "No Faktur Supplier", s.date AS "Tanggal", s.due_date AS "Jatuh Tempo", su.name AS "Supplier", w.name AS "Gudang",
					s.subtotal AS "+Subtotal", s.discount AS "+Potongan", s.tax_amount AS "+PPN", s.shipping_fee AS "+Ongkir", s.total_amount AS "+Total", s.remaining_amount AS "+Sisa Hutang"
					FROM purchases s LEFT JOIN suppliers su ON su.id = s.supplier_id LEFT JOIN warehouses w ON w.id = s.warehouse_id`)
				r.buyWhere(b).add("ORDER BY s.date, s.invoice_no")
			}},
			{Name: "Pembelian Detail", Note: noteBuy, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.invoice_no AS "No Transaksi", s.date AS "Tanggal", su.name AS "Supplier", p.code AS "Kode Item", p.name AS "Nama Item", pi.batch_number AS "Batch", pi.expired_date AS "Kadaluarsa",
					u.name AS "Satuan", pi.qty AS "+Qty", pi.unit_price AS "Harga", pi.discount AS "+Potongan", pi.total_amount AS "+Jumlah" ` + buyJoins)
				r.buyWhere(b).add("AND pi.deleted_at IS NULL ORDER BY s.date, s.invoice_no, p.name")
			}},
			{Name: "Pembelian Harian", Note: noteBuy, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.date::date AS "Tanggal", COUNT(*) AS "+Jml Faktur", SUM(s.subtotal) AS "+Subtotal", SUM(s.discount) AS "+Potongan", SUM(s.tax_amount) AS "+PPN", SUM(s.total_amount) AS "+Total"
					FROM purchases s LEFT JOIN suppliers su ON su.id = s.supplier_id`)
				r.buyWhere(b).add("GROUP BY 1 ORDER BY 1")
			}},
		}},
		{ID: "purchase-item", Tab: "Pembelian", Title: "Pembelian Per Item", Desc: "Jumlah dan nilai pembelian setiap item", mods: m("Pembelian"), Filters: append(ftr(buyF...), "item", "category"), Subs: []menuSub{
			{Name: "Per Kategori dan Item", Note: noteBuy, build: buyGroup("Kategori", "COALESCE(cat.name,'-')")},
			{Name: "Per Supplier dan Item", Note: noteBuy, build: buyGroup("Supplier", "su.name")},
		}},
		{ID: "purchase-return", Tab: "Pembelian", Title: "Retur Pembelian", Desc: "Barang yang dikembalikan ke supplier", mods: m("Retur Beli"), Filters: docF, Subs: []menuSub{
			{Name: "Retur Pembelian Rekap", Note: noteReturn, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.return_no AS "No Retur", s.date AS "Tanggal", su.name AS "Supplier", pu.invoice_no AS "No Pembelian", REPLACE(s.status,'_',' ') AS "Status", REPLACE(s.settlement_type,'_',' ') AS "Penyelesaian", s.reason AS "Alasan", s.total_amount AS "+Total"
					FROM purchase_returns s LEFT JOIN suppliers su ON su.id = s.supplier_id LEFT JOIN purchases pu ON pu.id = s.purchase_id WHERE`)
				r.buyReturnWhere(b).add("ORDER BY s.date, s.return_no")
			}},
			{Name: "Retur Pembelian Detail", Note: noteReturn, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.return_no AS "No Retur", s.date AS "Tanggal", su.name AS "Supplier", p.code AS "Kode Item", p.name AS "Nama Item", i.batch_number AS "Batch", u.name AS "Satuan",
					i.qty AS "+Qty", i.unit_price AS "Harga", i.total_amount AS "+Jumlah", COALESCE(NULLIF(i.reason,''), s.reason) AS "Alasan"
					FROM purchase_return_items i JOIN purchase_returns s ON s.id = i.purchase_return_id JOIN products p ON p.id = i.product_id LEFT JOIN units u ON u.id = i.unit_id
					LEFT JOIN suppliers su ON su.id = s.supplier_id WHERE i.deleted_at IS NULL AND`)
				r.buyReturnWhere(b).add("ORDER BY s.date, s.return_no, p.name")
			}},
		}},
	}
}

func menuPenjualan() []menuReport {
	docF := ftr("date", "doc", "warehouse", "customer", "rep")
	docItemF := append(ftr(docF...), "item", "category")
	saleF := append(ftr(docF...), "taxed")
	saleItemF := append(ftr(saleF...), "item", "category")
	return []menuReport{
		{ID: "so", Tab: "Penjualan", Title: "Pesanan Penjualan", Desc: "Pesanan pelanggan dan status prosesnya", mods: m("Pesanan Penjualan"), sales: true, Filters: docF, Subs: []menuSub{
			{Name: "Pesanan Penjualan Rekap", Note: noteOrder, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.order_no AS "No Pesanan", s.date AS "Tanggal", cu.name AS "Pelanggan", sr.name AS "Sales", s.customer_sp_number AS "No SP", s.process_status AS "Status",
					s.subtotal AS "+Subtotal", s.discount AS "+Potongan", s.tax_amount AS "+PPN", s.total_amount AS "+Total"
					FROM sales_orders s LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id WHERE`)
				r.soWhere(b).add("ORDER BY s.date, s.order_no")
			}},
			{Name: "Pesanan Penjualan Detail", Note: noteOrder, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.order_no AS "No Pesanan", s.date AS "Tanggal", cu.name AS "Pelanggan", p.code AS "Kode Item", p.name AS "Nama Item", u.name AS "Satuan", i.qty AS "+Qty", i.delivered_qty AS "+Qty Dikirim",
					i.unit_price AS "Harga", i.discount AS "+Potongan", i.total_amount AS "+Jumlah" ` + soItemJoins)
				r.soWhere(b).add("ORDER BY s.date, s.order_no, p.name")
			}},
		}},
		{ID: "so-item", Tab: "Penjualan", Title: "Pesanan Penjualan Per Item", Desc: "Jumlah pesanan setiap item", mods: m("Pesanan Penjualan"), sales: true, Filters: docItemF,
			Subs: one("Pesanan Penjualan Per Item", noteOrder, func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT p.code AS "Kode Item", p.name AS "Nama Item", u.name AS "Satuan", COUNT(DISTINCT s.id) AS "Jml Pesanan", SUM(i.qty) AS "+Qty Pesan", SUM(i.delivered_qty) AS "+Qty Dikirim", SUM(i.total_amount) AS "+Nilai" ` + soItemJoins)
				r.item(r.soWhere(b)).add("GROUP BY p.code, p.name, u.name ORDER BY p.name")
			})},
		{ID: "sale", Tab: "Penjualan", Title: "Penjualan", Desc: "Faktur penjualan dan transaksi kasir", mods: m("Penjualan"), sales: true, Filters: saleF, Subs: []menuSub{
			{Name: "Penjualan Rekap", Note: noteSale, build: saleRecap("")},
			{Name: "Penjualan Detail", Note: noteSale, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.invoice_no AS "No Faktur", s.date AS "Tanggal", COALESCE(cu.name,'Umum') AS "Pelanggan", p.code AS "Kode Item", p.name AS "Nama Item", si.batch_number AS "Batch", si.expired_date AS "Kadaluarsa",
					u.name AS "Satuan", si.qty AS "+Qty", si.unit_price AS "Harga", si.discount AS "+Potongan", si.total_amount AS "+Jumlah" ` + saleJoins)
				r.saleWhere(b).add("AND si.deleted_at IS NULL ORDER BY s.date, s.invoice_no, p.name")
			}},
			{Name: "Penjualan Harian", Note: noteSale, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.date::date AS "Tanggal", COUNT(*) AS "+Jml Faktur", SUM(s.subtotal) AS "+Subtotal", SUM(s.discount) AS "+Potongan", SUM(s.tax_amount) AS "+PPN", SUM(s.shipping_fee) AS "+Ongkir", SUM(s.total_amount) AS "+Total", SUM(s.remaining_amount) AS "+Sisa Piutang" ` + saleHead)
				r.saleWhere(b).add("GROUP BY 1 ORDER BY 1")
			}},
			{Name: "Penjualan Kasir", Note: noteSale, build: saleRecap("AND (s.channel = 'KASIR' OR s.invoice_no LIKE 'POS/%')")},
		}},
		{ID: "sale-item", Tab: "Penjualan", Title: "Penjualan Per Item", Desc: "Jumlah dan nilai penjualan setiap item", mods: m("Penjualan"), sales: true, Filters: saleItemF, Subs: []menuSub{
			{Name: "Per Kategori dan Item", Note: noteSale, build: saleGroup("Kategori", "COALESCE(cat.name,'-')")},
			{Name: "Per Merek dan Item", Note: noteSale, build: saleGroup("Merek", "COALESCE(br.name,'-')")},
		}},
		{ID: "sale-return", Tab: "Penjualan", Title: "Retur Penjualan", Desc: "Barang yang dikembalikan pelanggan", mods: m("Retur Jual"), sales: true, Filters: docF, Subs: []menuSub{
			{Name: "Retur Penjualan Rekap", Note: noteReturn, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.return_no AS "No Retur", s.date AS "Tanggal", cu.name AS "Pelanggan", sr.name AS "Sales", sa.invoice_no AS "No Faktur", REPLACE(s.status,'_',' ') AS "Status", REPLACE(s.settlement_type,'_',' ') AS "Penyelesaian", s.reason AS "Alasan", s.total_amount AS "+Total"
					FROM sales_returns s LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id LEFT JOIN sales sa ON sa.id = s.sale_id WHERE`)
				r.saleReturnWhere(b).add("ORDER BY s.date, s.return_no")
			}},
			{Name: "Retur Penjualan Detail", Note: noteReturn, build: func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.return_no AS "No Retur", s.date AS "Tanggal", cu.name AS "Pelanggan", p.code AS "Kode Item", p.name AS "Nama Item", i.batch_number AS "Batch", i.condition AS "Kondisi", u.name AS "Satuan",
					i.qty AS "+Qty", i.unit_price AS "Harga", i.total_amount AS "+Jumlah" ` + saleReturnItemJoins)
				r.saleReturnWhere(b).add("ORDER BY s.date, s.return_no, p.name")
			}},
		}},
		{ID: "sale-return-item", Tab: "Penjualan", Title: "Retur Penjualan Per Item", Desc: "Jumlah dan nilai retur setiap item", mods: m("Retur Jual"), sales: true, Filters: docItemF,
			Subs: one("Retur Penjualan Per Item", noteReturn, func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT p.code AS "Kode Item", p.name AS "Nama Item", u.name AS "Satuan", COUNT(DISTINCT s.id) AS "Jml Retur", SUM(i.qty) AS "+Qty", SUM(i.total_amount) AS "+Nilai" ` + saleReturnItemJoins)
				r.item(r.saleReturnWhere(b)).add("GROUP BY p.code, p.name, u.name ORDER BY p.name")
			})},
		{ID: "sale-supplier", Tab: "Penjualan", Title: "Penjualan Per Supplier", Desc: "Penjualan dikelompokkan menurut supplier item", mods: m("Penjualan"), Filters: saleItemF,
			Subs: one("Penjualan Per Supplier", "Supplier diambil dari master item, bukan dari faktur pembeliannya. "+noteSale, saleGroup("Supplier", "COALESCE(su.name,'(Belum diisi)')"))},
		{ID: "sale-territory", Tab: "Penjualan", Title: "Penjualan Per Wilayah Pelanggan", Desc: "Penjualan dikelompokkan menurut wilayah pelanggan", mods: m("Penjualan"), sales: true, Filters: saleF,
			Subs: one("Penjualan Per Wilayah", noteSale, func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT COALESCE(te.name,'(Tanpa wilayah)') AS "Wilayah", COUNT(DISTINCT s.customer_id) AS "Jml Pelanggan", COUNT(*) AS "+Jml Faktur", SUM(s.subtotal - s.discount) AS "+Penjualan Bersih", SUM(s.tax_amount) AS "+PPN", SUM(s.total_amount) AS "+Total", SUM(s.remaining_amount) AS "+Sisa Piutang" ` + saleHead)
				r.saleWhere(b).add("GROUP BY 1 ORDER BY 1")
			})},
		{ID: "sales-commission", Tab: "Penjualan", Title: "Insentif Sales", Desc: "Hasil hitung insentif setiap periode", mods: m("Insentif Sales"), Filters: ftr("date", "rep"),
			Subs: one("Insentif Sales", "Hanya periode yang sudah dihitung di menu Insentif Sales, dipilih menurut bulan pada rentang tanggal.", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT ip.period AS "Periode", sr.name AS "Sales", x.level AS "Jabatan", x.target AS "+Target", x.personal_base AS "+Omzet Sendiri", x.achievement_pct AS "Capaian %", x.sales_amount AS "+Insentif Sendiri", x.override_amount AS "+Insentif Tim",
					x.bonus_amount + x.outlet_amount AS "+Bonus", x.return_amount AS "+Potongan Retur", x.overdue_amount AS "+Potongan Macet", x.refund_amount AS "+Pengembalian", x.carry_amount AS "+Saldo Lalu", x.total_amount AS "+Total Insentif", ip.status AS "Status", x.payment_no AS "No Bayar"
					FROM incentive_payouts x JOIN incentive_periods ip ON ip.id = x.period_id AND ip.deleted_at IS NULL LEFT JOIN sales_representatives sr ON sr.id = x.sales_rep_id
					WHERE x.deleted_at IS NULL AND x.company_id = ? AND ip.period BETWEEN ? AND ?`, r.companyID, r.start[:7], r.end[:7])
				r.like(b, "rep", "sr.name", "sr.code").add("ORDER BY ip.period, sr.name")
			})},
		{ID: "sales-commission-pay", Tab: "Penjualan", Title: "Pembayaran Insentif Sales", Desc: "Insentif yang sudah dibayarkan", mods: m("Bayar Komisi Sales"), Filters: ftr("date", "doc", "rep"),
			Subs: one("Pembayaran Insentif Sales", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.payment_no AS "No Pembayaran", s.date AS "Tanggal", sr.name AS "Sales", s.payment_method AS "Cara Bayar", s.notes AS "Keterangan", s.total_amount AS "+Jumlah"
					FROM sales_commission_payments s LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id WHERE`)
				r.like(r.doc(b, "s", "payment_no"), "rep", "sr.name", "sr.code").add("ORDER BY s.date, s.payment_no")
			})},
		{ID: "sale-card", Tab: "Penjualan", Title: "Pembayaran dengan Kartu", Desc: "Penjualan yang dibayar dengan kartu debit atau kredit", mods: m("Penjualan"), sales: true, Filters: saleF,
			Subs: one("Pembayaran Kartu Debit/Kredit", noteSale, cardReport("CARD", "DEBIT", "CREDIT_CARD", "KARTU"))},
		{ID: "sale-emoney", Tab: "Penjualan", Title: "Pembayaran dengan E-Money", Desc: "Penjualan yang dibayar dengan QRIS atau e-money", mods: m("Penjualan"), sales: true, Filters: saleF,
			Subs: one("Pembayaran QRIS / E-Money", noteSale, cardReport("EMONEY", "E_MONEY", "QRIS"))},
		{ID: "chart-best-item", Tab: "Penjualan", Title: "Grafik Item Terlaris", Desc: "20 item dengan nilai penjualan tertinggi", mods: m("Penjualan"), sales: true, Filters: saleItemF,
			Subs: chart("20 Item Terlaris", noteSale, func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT p.name AS "Nama Item", u.name AS "Satuan", SUM(si.qty) AS "Qty", SUM(` + saleLineNet + `) AS "+Nilai Bersih" ` + saleJoins)
				r.saleItemWhere(b).add("GROUP BY p.id, p.name, u.name ORDER BY 4 DESC LIMIT 20")
			})},
		{ID: "chart-daily-sale", Tab: "Penjualan", Title: "Grafik Penjualan Harian", Desc: "Total penjualan setiap hari", mods: m("Penjualan"), sales: true, Filters: saleF,
			Subs: chart("Penjualan Harian", noteSale, saleChart("Tanggal", "s.date::date"))},
		{ID: "chart-monthly-sale", Tab: "Penjualan", Title: "Grafik Penjualan Bulanan", Desc: "Total penjualan setiap bulan", mods: m("Penjualan"), sales: true, Filters: saleF, Range: "year",
			Subs: chart("Penjualan Bulanan", noteSale, saleChart("Bulan", "to_char(s.date,'YYYY-MM')"))},
		{ID: "chart-customer-visit", Tab: "Penjualan", Title: "Grafik Kedatangan Pelanggan", Desc: "Jumlah transaksi menurut jam", mods: m("Penjualan"), sales: true, Filters: saleF,
			Subs: chart("Transaksi per Jam", "Menurut jam faktur disimpan. "+noteSale, func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT to_char(s.created_at,'HH24') || ':00' AS "Jam", SUM(s.total_amount) AS "+Total Penjualan", COUNT(*) AS "+Jml Transaksi" ` + saleHead)
				r.saleWhere(b).add("GROUP BY 1 ORDER BY 1")
			})},
		{ID: "customer-points", Tab: "Penjualan", Title: "Point Pelanggan", Desc: "Saldo poin serta poin didapat dan ditukar pada periode", mods: m("Point Pelanggan", "Cek Point"), Filters: ftr("date", "customer"),
			Subs: one("Poin Pelanggan", "Saldo poin adalah saldo saat ini.", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT cu.code AS "Kode", cu.name AS "Pelanggan", COALESCE(x.earned,0) AS "+Poin Didapat", COALESCE(x.used,0) AS "+Poin Ditukar", cu.points AS "+Saldo Poin"
					FROM customers cu LEFT JOIN (SELECT s.customer_id, SUM(s.points_earned) AS earned, SUM(s.points_redeemed) AS used FROM sales s WHERE`)
				r.doc(b, "s", "").add("AND s.status "+notCancelled+` GROUP BY s.customer_id) x ON x.customer_id = cu.id
					WHERE cu.deleted_at IS NULL AND cu.company_id = ? AND (cu.points <> 0 OR COALESCE(x.earned,0) <> 0 OR COALESCE(x.used,0) <> 0)`, r.companyID)
				r.like(b, "customer", "cu.name", "cu.code").add("ORDER BY cu.points DESC, cu.name")
			})},
	}
}

func menuHutangPiutang() []menuReport {
	const aging = "Umur Piutang / Hutang"
	debt, credit := m("Bayar Hutang"), m("Bayar Piutang")
	return []menuReport{
		{ID: "debt-outstanding", Tab: "Hutang", Title: "Hutang Beredar", Desc: "Faktur pembelian yang belum lunas per tanggal tertentu", mods: debt, Filters: ftr("asof", "doc", "supplier"), Subs: []menuSub{
			{Name: "Hutang Belum Lunas", Note: noteDebt, build: ledgerOutstanding(false)},
			{Name: "Rekap Hutang per Supplier", Note: noteDebt, build: ledgerRecap(false, `party_code AS "Kode", party AS "Supplier"`, "party, party_code")},
		}},
		linkReport("debt-aging", "Hutang", "Umur Hutang", "Hutang menurut lama lewat jatuh tempo", "/reports/aging?type=AP", "", aging),
		{ID: "debt-subsidiary", Tab: "Hutang", Title: "Buku Bantu Hutang", Desc: "Saldo awal, faktur, pembayaran, dan saldo akhir setiap supplier", mods: debt, Filters: ftr("date", "supplier"), Subs: one("Buku Bantu Hutang Per Supplier", noteDebt, ledgerSubsidiary(false))},
		{ID: "debt-mutation", Tab: "Hutang", Title: "Mutasi Hutang", Desc: "Setiap penambahan dan pengurangan hutang beserta saldonya", mods: debt, Filters: ftr("date", "supplier"), Subs: one("Mutasi Hutang", noteLedger, ledgerMutation(false, false))},
		{ID: "debt-per-tx", Tab: "Hutang", Title: "Buku Hutang Per Transaksi", Desc: "Rincian saldo setiap faktur pembelian", mods: debt, Filters: ftr("date", "doc", "supplier"), Subs: one("Rincian Hutang Faktur", noteLedger, ledgerMutation(false, true))},
		{ID: "debt-payment", Tab: "Hutang", Title: "Pembayaran Hutang", Desc: "Pembayaran ke supplier per faktur", mods: debt, Filters: ftr("date", "doc", "supplier"),
			Subs: one("Pembayaran Hutang Supplier", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.payment_no AS "No Pembayaran", s.date AS "Tanggal", su.name AS "Supplier", COALESCE(pu.invoice_no, po.order_no) AS "No Faktur / Pesanan", s.payment_method AS "Cara Bayar", s.check_no AS "No Cek/BG", a.name AS "Kas / Bank",
					COALESCE(d.amount_paid, s.total_amount) AS "+Dibayar", d.discount AS "+Potongan", d.return_amount AS "+Potong Retur"
					FROM supplier_payments s LEFT JOIN supplier_payment_details d ON d.supplier_payment_id = s.id AND d.deleted_at IS NULL LEFT JOIN purchases pu ON pu.id = d.purchase_id LEFT JOIN purchase_orders po ON po.id = d.purchase_order_id
					LEFT JOIN suppliers su ON su.id = s.supplier_id LEFT JOIN accounts a ON a.id = s.account_id WHERE`)
				r.like(r.doc(b, "s", "payment_no"), "supplier", "su.name", "su.code").add("ORDER BY s.date, s.payment_no")
			})},

		{ID: "credit-outstanding", Tab: "Piutang", Title: "Piutang Beredar", Desc: "Faktur penjualan yang belum lunas per tanggal tertentu", mods: credit, sales: true, Filters: ftr("asof", "doc", "customer", "rep"), Subs: []menuSub{
			{Name: "Piutang Belum Lunas", Note: noteCredit, build: ledgerOutstanding(true)},
			{Name: "Rekap Piutang per Pelanggan", Note: noteCredit, build: ledgerRecap(true, `party_code AS "Kode", party AS "Pelanggan"`, "party, party_code")},
		}},
		{ID: "credit-sales", Tab: "Piutang", Title: "Piutang Per Sales", Desc: "Sisa piutang menurut sales", mods: credit, sales: true, Filters: ftr("asof", "customer", "rep"),
			Subs: one("Piutang Per Sales", noteCredit+" Faktur tanpa sales memakai sales penanggung jawab pelanggan.", ledgerRecap(true, `rep AS "Sales", party AS "Pelanggan"`, "rep, party"))},
		{ID: "credit-territory", Tab: "Piutang", Title: "Piutang Per Wilayah", Desc: "Sisa piutang menurut wilayah pelanggan", mods: credit, sales: true, Filters: ftr("asof", "customer", "rep"),
			Subs: one("Piutang Per Wilayah", noteCredit, ledgerRecap(true, `territory AS "Wilayah", party AS "Pelanggan"`, "territory, party"))},
		linkReport("credit-aging", "Piutang", "Umur Piutang", "Piutang menurut lama lewat jatuh tempo", "/reports/aging?type=AR", "", aging),
		{ID: "credit-subsidiary", Tab: "Piutang", Title: "Buku Bantu Piutang", Desc: "Saldo awal, faktur, pembayaran, dan saldo akhir setiap pelanggan", mods: credit, sales: true, Filters: ftr("date", "customer", "rep"), Subs: one("Buku Bantu Piutang Pelanggan", noteCredit, ledgerSubsidiary(true))},
		{ID: "credit-mutation", Tab: "Piutang", Title: "Mutasi Piutang", Desc: "Setiap penambahan dan pengurangan piutang beserta saldonya", mods: credit, sales: true, Filters: ftr("date", "customer", "rep"), Subs: one("Mutasi Piutang", noteLedger, ledgerMutation(true, false))},
		{ID: "credit-per-tx", Tab: "Piutang", Title: "Buku Piutang Per Transaksi", Desc: "Rincian saldo setiap faktur penjualan", mods: m("Laporan Buku Piutang Per Transaksi", "Bayar Piutang"), sales: true, Filters: ftr("date", "doc", "customer", "rep"), Subs: one("Rincian Piutang Faktur", noteLedger, ledgerMutation(true, true))},
		{ID: "credit-payment", Tab: "Piutang", Title: "Pembayaran Piutang", Desc: "Pembayaran dari pelanggan per faktur", mods: m("Laporan Pembayaran Piutang", "Bayar Piutang"), sales: true, Filters: ftr("date", "doc", "customer"),
			Subs: one("Pembayaran Piutang Pelanggan", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.payment_no AS "No Pembayaran", s.date AS "Tanggal", cu.name AS "Pelanggan", COALESCE(sa.invoice_no, so.order_no) AS "No Faktur / Pesanan", s.payment_method AS "Cara Bayar", s.bg_check_no AS "No Cek/BG", a.name AS "Kas / Bank",
					COALESCE(d.amount_paid, s.total_amount) AS "+Dibayar", d.discount AS "+Potongan", d.return_amount AS "+Potong Retur"
					FROM customer_payments s LEFT JOIN customer_payment_details d ON d.customer_payment_id = s.id AND d.deleted_at IS NULL LEFT JOIN sales sa ON sa.id = d.sale_id LEFT JOIN sales_orders so ON so.id = d.sales_order_id
					LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN accounts a ON a.id = s.account_id WHERE`)
				r.like(r.doc(b, "s", "payment_no"), "customer", "cu.name", "cu.code")
				if r.scope != nil { // satu pembayaran bisa memuat faktur sales lain: saring per baris
					b.add("AND ? AND (d.id IS NULL OR ?)", r.scope.payment("s"), r.scope.payDetail("d"))
				}
				b.add("ORDER BY s.date, s.payment_no")
			})},
	}
}

func menuPersediaan() []menuReport {
	docF := ftr("date", "doc", "warehouse")
	reason := `, REPLACE(s.reason,'_',' ') AS "Alasan"`
	return []menuReport{
		{ID: "inv-in", Tab: "Persediaan", Title: "Item Masuk", Desc: "Barang masuk di luar pembelian", mods: m("Laporan Item Masuk"), Filters: docF, Subs: []menuSub{
			{Name: "Item Masuk Rekap", build: stockDoc("item_entries", "item_entry", "", "s.sub_total", "", "", false)},
			{Name: "Item Masuk Detail", build: stockDoc("item_entries", "item_entry", "", "", "i.unit_price", "i.total_price", true)},
		}},
		{ID: "inv-out", Tab: "Persediaan", Title: "Item Keluar", Desc: "Barang keluar di luar penjualan (rusak, hilang, dimusnahkan)", mods: m("Laporan Item Keluar"), Filters: docF, Subs: []menuSub{
			{Name: "Item Keluar Rekap", build: stockDoc("item_exits", "item_exit", reason, "s.total_value", "", "", false)},
			{Name: "Item Keluar Detail", build: stockDoc("item_exits", "item_exit", reason, "", "i.unit_cost", "i.qty * i.unit_cost", true)},
		}},
		{ID: "inv-opname", Tab: "Persediaan", Title: "Stok Opname", Desc: "Hasil hitung fisik dibanding stok sistem", mods: m("Laporan Item Opname"), Filters: append(ftr(docF...), "item", "category"),
			Subs: one("Hasil Stok Opname", "Opname yang dibatalkan tidak ditampilkan. Selisih baru mengubah stok setelah opname disetujui.", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.opname_no AS "No Opname", s.date AS "Tanggal", w.name AS "Gudang", REPLACE(s.status,'_',' ') AS "Status", p.code AS "Kode Item", p.name AS "Nama Item", i.batch_number AS "Batch", i.expired_date AS "Kadaluarsa", u.name AS "Satuan",
					i.system_qty AS "+Stok Sistem", CASE WHEN i.uncounted THEN NULL ELSE i.physical_qty END AS "+Stok Fisik", CASE WHEN i.uncounted THEN NULL ELSE i.difference_qty END AS "+Selisih"` +
					r.costCols(`, CASE WHEN i.uncounted THEN NULL ELSE i.difference_qty * i.cost_per_unit END AS "+Nilai Selisih"`) + `, i.notes AS "Catatan"
					FROM stock_opname_items i JOIN stock_opnames s ON s.id = i.opname_id JOIN products p ON p.id = i.product_id LEFT JOIN units u ON u.id = p.base_unit_id
					LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN warehouses w ON w.id = s.warehouse_id WHERE i.deleted_at IS NULL AND`)
				r.item(r.warehouse(r.doc(b, "s", "opname_no"), "s.warehouse_id")).add("AND s.cancelled_at IS NULL ORDER BY s.date, s.opname_no, p.name")
			})},
		{ID: "inv-transfer-order", Tab: "Persediaan", Title: "Pesanan Item Transfer", Desc: "Permintaan pindah barang antar gudang", mods: m("Laporan Pesanan Item Transfer"), Filters: docF,
			Subs: one("Pesanan Transfer Antar Gudang", noteOrder, func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.order_no AS "No Pesanan", s.date AS "Tanggal", wf.name AS "Dari Gudang", wt.name AS "Ke Gudang", s.process_status AS "Status", i.product_code AS "Kode Item", i.product_name AS "Nama Item", i.unit_name AS "Satuan", i.qty AS "+Qty Pesan", i.received_qty AS "+Qty Diterima"
					FROM item_transfer_order_items i JOIN item_transfer_orders s ON s.id = i.transfer_order_id LEFT JOIN warehouses wf ON wf.id = s.from_warehouse_id LEFT JOIN warehouses wt ON wt.id = s.to_warehouse_id WHERE i.deleted_at IS NULL AND`)
				r.warehouse(r.doc(b, "s", "order_no"), "s.from_warehouse_id", "s.to_warehouse_id").add("AND COALESCE(s.status,'') " + notCancelled + " ORDER BY s.date, s.order_no, i.product_name")
			})},
		{ID: "inv-transfer", Tab: "Persediaan", Title: "Item Transfer", Desc: "Perpindahan barang antar gudang", mods: m("Laporan Item Transfer"), Filters: docF,
			Subs: one("Transfer Antar Gudang", "Transfer yang dibatalkan tidak ditampilkan.", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.transfer_no AS "No Transfer", s.date AS "Tanggal", wf.name AS "Dari Gudang", wt.name AS "Ke Gudang", REPLACE(s.status,'_',' ') AS "Status", i.product_code AS "Kode Item", i.product_name AS "Nama Item", i.batch_number AS "Batch", i.expired_date AS "Kadaluarsa",
					i.unit_name AS "Satuan", i.qty AS "+Qty Kirim", i.received_qty AS "+Qty Diterima"`+r.costCols(`, i.qty * i.cost AS "+Nilai"`)+`
					FROM warehouse_transfer_items i JOIN warehouse_transfers s ON s.id = i.transfer_id LEFT JOIN warehouses wf ON wf.id = s.from_warehouse_id LEFT JOIN warehouses wt ON wt.id = s.to_warehouse_id
					WHERE i.deleted_at IS NULL AND s.deleted_at IS NULL AND s.cancelled_at IS NULL AND s.company_id = ? AND (wf.branch_id IN ? OR wt.branch_id IN ?)`, r.companyID, r.branches, r.branches)
				r.warehouse(r.numbers(r.period(b, "s.date"), "s.transfer_no"), "s.from_warehouse_id", "s.to_warehouse_id").add("ORDER BY s.date, s.transfer_no, i.product_name")
			})},
		{ID: "inv-mutation", Tab: "Persediaan", Title: "Mutasi Item", Desc: "Stok awal, masuk, keluar, dan stok akhir", mods: m("Laporan Mutasi Item", "Kartu Stok"), Filters: ftr("date", "warehouse", "item", "category"), Subs: []menuSub{
			{Name: "Mutasi Per Item", Note: noteStock, build: stockMutation},
			{Name: "Kartu Stok Rinci", Note: noteStock, build: stockCard},
		}},
		{ID: "inv-slow", Tab: "Persediaan", Title: "Item Tidak Laku", Desc: "Item yang masih berstok tetapi tidak terjual pada periode", mods: m("Laporan Item Tidak Laku"), Filters: ftr("date", "warehouse", "item", "category", "supplier"), Range: "quarter",
			Subs: one("Item Tidak Laku", "Stok adalah stok saat ini.", slowItems)},
	}
}

func menuPerakitan() []menuReport {
	docF := ftr("date", "doc", "warehouse")
	return []menuReport{
		{ID: "assembly-order", Tab: "Perakitan", Title: "Pesanan Perakitan", Desc: "Rencana perakitan dan jumlah yang sudah jadi", mods: m("Pesanan Perakitan"), Filters: docF,
			Subs: one("Pesanan Perakitan", noteOrder, func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.order_no AS "No Pesanan", s.date AS "Tanggal", s.customer_name AS "Pelanggan", s.product_name AS "Item Rakitan", u.name AS "Satuan", s.process_status AS "Status", s.target_qty AS "+Target", s.finished_qty AS "+Jadi"` +
					r.costCols(`, s.total_cost AS "+Total Biaya"`) + ` FROM assembly_orders s LEFT JOIN units u ON u.id = s.unit_id WHERE`)
				r.warehouse(r.doc(b, "s", "order_no"), "s.warehouse_id").add("AND COALESCE(s.status,'') " + notCancelled + " ORDER BY s.date, s.order_no")
			})},
		{ID: "assembly", Tab: "Perakitan", Title: "Perakitan", Desc: "Transaksi proses perakitan", mods: m("Perakitan"), Filters: docF,
			Subs: one("Transaksi Perakitan", "", assemblyDocs("assembly_processes", "process_no", `s.process_qty AS "+Qty Proses", s.finished_qty AS "+Qty Jadi"`))},
		{ID: "assembly-finished", Tab: "Perakitan", Title: "Proses Jadi", Desc: "Perakitan yang sudah jadi", mods: m("Proses Jadi"), Filters: docF,
			Subs: one("Hasil Proses Jadi", "", assemblyDocs("assembly_finisheds", "finished_no", `s.total_process AS "+Qty Jadi"`))},
		{ID: "assembly-item", Tab: "Perakitan", Title: "Perakitan Per Bahan", Desc: "Pemakaian bahan pada pesanan perakitan", mods: m("Pesanan Perakitan"), Filters: append(ftr(docF...), "item", "category"),
			Subs: one("Perakitan Per Bahan", noteOrder, func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT p.code AS "Kode Bahan", p.name AS "Nama Bahan", u.name AS "Satuan", COUNT(DISTINCT s.id) AS "Jml Pesanan", SUM(i.planned_qty) AS "+Qty Rencana", SUM(i.actual_qty) AS "+Qty Terpakai"` + r.costCols(`, SUM(i.total_cost) AS "+Biaya"`) + `
					FROM assembly_order_items i JOIN assembly_orders s ON s.id = i.assembly_order_id JOIN products p ON p.id = i.product_id LEFT JOIN units u ON u.id = i.unit_id LEFT JOIN categories cat ON cat.id = p.category_id WHERE i.deleted_at IS NULL AND`)
				r.item(r.warehouse(r.doc(b, "s", "order_no"), "s.warehouse_id")).add("AND COALESCE(s.status,'') " + notCancelled + " GROUP BY p.code, p.name, u.name ORDER BY p.name")
			})},
		{ID: "assembly-finished-item", Tab: "Perakitan", Title: "Proses Jadi Per Item", Desc: "Jumlah jadi setiap item rakitan", mods: m("Proses Jadi"), Filters: docF,
			Subs: one("Hasil Jadi Per Item", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.product_name AS "Item Rakitan", COUNT(*) AS "+Jml Transaksi", SUM(s.total_process) AS "+Qty Jadi" FROM assembly_finisheds s WHERE`)
				r.warehouse(r.doc(b, "s", "finished_no"), "s.warehouse_id").add("AND COALESCE(s.status,'') " + notCancelled + " GROUP BY s.product_name ORDER BY s.product_name")
			})},
	}
}

func menuKeuangan() []menuReport {
	cashF := ftr("date", "doc")
	laba := m("Laporan Laba Jual", "Laporan Analisa Laba Jual")
	saleF := ftr("date", "doc", "warehouse", "customer", "rep", "taxed")
	return []menuReport{
		{ID: "deposit-customer", Tab: "Deposit", Title: "Deposit Pelanggan", Desc: "Deposit masuk dan keluar milik pelanggan", mods: m("Laporan Deposit Pelanggan"), Filters: ftr("date", "doc", "customer"), Subs: one("Deposit Pelanggan", "", depositReport("CUSTOMER", "customers", "customer"))},
		{ID: "deposit-supplier", Tab: "Deposit", Title: "Deposit Supplier", Desc: "Deposit masuk dan keluar di supplier", mods: m("Laporan Deposit Supplier"), Filters: ftr("date", "doc", "supplier"), Subs: one("Deposit Supplier", "", depositReport("SUPPLIER", "suppliers", "supplier"))},

		{ID: "asset", Tab: "Aset", Title: "Daftar Aset", Desc: "Harga perolehan, akumulasi penyusutan, dan nilai buku", mods: m("Laporan Daftar Aset"), Filters: ftr("asof"),
			Subs: one("Daftar Aset", "Aset yang diperoleh sampai tanggal yang dipilih. Akumulasi penyusutan dan nilai buku adalah nilai saat ini.", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT s.asset_code AS "Kode Aset", s.name AS "Nama Aset", s.acquisition_date AS "Tgl Perolehan", s.useful_life_months AS "Umur (bulan)", s.status AS "Status", s.acquisition_cost AS "+Harga Perolehan", s.salvage_value AS "+Nilai Sisa", s.accumulated_deprec AS "+Akumulasi Penyusutan", s.book_value AS "+Nilai Buku"
					FROM fixed_assets s WHERE`)
				r.unit(b, "s").add("AND s.acquisition_date <= ? ORDER BY s.asset_code", r.end)
			})},
		{ID: "asset-deprec", Tab: "Aset", Title: "Penyusutan", Desc: "Penyusutan yang sudah dibukukan", mods: m("Laporan Penyusutan"), Filters: ftr("date"),
			Subs: one("Penyusutan Aset", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT d.period_date AS "Periode", s.asset_code AS "Kode Aset", s.name AS "Nama Aset", j.doc_no AS "No Jurnal", d.amount AS "+Penyusutan"
					FROM asset_depreciations d JOIN fixed_assets s ON s.id = d.fixed_asset_id LEFT JOIN journals j ON j.id = d.journal_id WHERE d.deleted_at IS NULL AND`)
				r.period(r.unit(b, "s"), "d.period_date").add("ORDER BY d.period_date, s.asset_code")
			})},

		{ID: "accounts", Tab: "Daftar Perkiraan", Title: "Daftar Perkiraan", Desc: "Daftar akun unit usaha ini", mods: m("Daftar Perkiraan"), Filters: ftr(),
			Subs: one("Daftar Perkiraan", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT a.code AS "Kode", a.name AS "Nama Akun", a.type AS "Jenis", a.normal_balance AS "Saldo Normal", pa.name AS "Akun Induk", a.is_header AS "Akun Judul", a.is_active AS "Aktif"
					FROM accounts a LEFT JOIN accounts pa ON pa.id = a.parent_id WHERE a.deleted_at IS NULL AND a.company_id = ? ORDER BY a.code`, r.companyID)
			})},

		{ID: "kas-in", Tab: "Kas", Title: "Kas Masuk", Desc: "Semua penerimaan kas dan bank, termasuk penjualan dan pelunasan piutang", mods: m("Laporan Kas Masuk"), Filters: cashF,
			Subs: []menuSub{{Name: "Kas Masuk Rekap", build: cashReport("IN", false)}, {Name: "Kas Masuk Detail", build: cashReport("IN", true)}}},
		{ID: "kas-out", Tab: "Kas", Title: "Kas Keluar", Desc: "Semua pengeluaran kas dan bank, termasuk pembayaran hutang", mods: m("Laporan Kas Keluar"), Filters: cashF,
			Subs: []menuSub{{Name: "Kas Keluar Rekap", build: cashReport("OUT", false)}, {Name: "Kas Keluar Detail", build: cashReport("OUT", true)}}},
		{ID: "kas-transfer", Tab: "Kas", Title: "Kas Transfer", Desc: "Pemindahan antar rekening kas dan bank", mods: m("Laporan Kas Transfer"), Filters: cashF,
			Subs: one("Transfer Kas & Bank", "", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT t.trx_no AS "No Transaksi", t.date AS "Tanggal", a.name AS "Dari", o.name AS "Ke", t.description AS "Keterangan", t.amount AS "+Jumlah"
					FROM cash_transactions t LEFT JOIN accounts a ON a.id = t.account_id LEFT JOIN accounts o ON o.id = COALESCE(t.target_account_id, t.opposite_acc_id) WHERE t.type = 'TRANSFER' AND`)
				r.doc(b, "t", "trx_no").add("ORDER BY t.date, t.trx_no")
			})},

		{ID: "profit-item", Tab: "Laba/Jual", Title: "Laba Jual Per Item", Desc: "Laba kotor setiap item", mods: laba, Filters: append(ftr(saleF...), "item", "category"),
			Subs: one("Laba Jual Per Item", noteProfit, profitWrap(`p.code AS "Kode Item", p.name AS "Nama Item", u.name AS "Satuan", SUM(si.qty) AS "+Qty"`, "p.code, p.name, u.name", `"+Laba Kotor" DESC`, (*menuCtx).saleItemWhere))},
		{ID: "profit-invoice", Tab: "Laba/Jual", Title: "Laba Jual Per Faktur", Desc: "Laba kotor setiap faktur penjualan", mods: laba, Filters: saleF,
			Subs: one("Laba Jual Per Faktur", noteProfit, profitWrap(`s.invoice_no AS "No Faktur", s.date AS "Tanggal", COALESCE(cu.name,'Umum') AS "Pelanggan", sr.name AS "Sales"`, "s.id, s.invoice_no, s.date, cu.name, sr.name", `"Tanggal", "No Faktur"`, (*menuCtx).saleWhere))},

		{ID: "journal-list", Tab: "Jurnal", Title: "Daftar Jurnal", Desc: "Semua jurnal beserta rincian akunnya", mods: m("Laporan Daftar Jurnal"), Filters: cashF, Subs: []menuSub{
			{Name: "Semua Jurnal", build: journalReport("")},
			{Name: "Jurnal Manual / Penyesuaian", Note: "Jurnal yang diketik sendiri, termasuk jurnal penyesuaian.", build: journalReport("AND j.ref_type = 'MANUAL'")},
		}},
		{ID: "journal-unbalanced", Tab: "Jurnal", Title: "Jurnal Tidak Seimbang", Desc: "Jurnal yang total debit dan kreditnya berbeda", mods: m("Laporan Jurnal Tidak Seimbang"), Filters: cashF,
			Subs: one("Jurnal Tidak Seimbang", "Kosong berarti semua jurnal pada periode ini seimbang.", func(r *menuCtx, b *sqlBuf) {
				b.add(`SELECT j.doc_no AS "No Jurnal", j.date AS "Tanggal", j.ref_type AS "Jenis", j.ref_no AS "Referensi", j.description AS "Keterangan", COALESCE(SUM(e.debit),0) AS "+Debit", COALESCE(SUM(e.credit),0) AS "+Kredit", COALESCE(SUM(e.debit - e.credit),0) AS "+Selisih"
					FROM journals j LEFT JOIN journal_entries e ON e.journal_id = j.id AND e.deleted_at IS NULL WHERE j.status = 'POSTED' AND`)
				r.doc(b, "j", "doc_no").add("GROUP BY j.id HAVING ABS(COALESCE(SUM(e.debit - e.credit),0)) > 0.009 ORDER BY j.date, j.doc_no")
			})},

		// Halaman akuntansi yang sudah menghitung dari jurnal
		linkReport("ledger", "Buku Besar", "Buku Besar", "Mutasi debit, kredit, dan saldo setiap akun", "/accounting/ledger", "", "Buku Besar"),
		linkReport("trial-balance", "Buku Besar", "Neraca Saldo", "Saldo semua akun pada periode", "/accounting/trial-balance", "", "Laporan Neraca Saldo"),
		linkReport("profit-loss", "Keuangan", "Laba Rugi", "Pendapatan, beban, dan laba bersih", "/accounting/profit-and-loss", "", "Laporan Laba/Rugi"),
		linkReport("balance-sheet", "Keuangan", "Neraca", "Posisi aset, kewajiban, dan modal", "/accounting/balance-sheet", "", "Laporan Neraca"),
	}
}
