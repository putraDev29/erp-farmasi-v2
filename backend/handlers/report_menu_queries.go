package handlers

import (
	"fmt"

	"gorm.io/gorm/clause"
)

type menuBuild = func(*menuCtx, *sqlBuf)

const (
	notCancelled      = "NOT IN ('CANCELLED','DITOLAK','REJECTED','BATAL')"
	menuReturnCounted = "NOT IN ('DRAFT','DITOLAK','REJECTED','CANCELLED','BATAL')"
	buyPosted         = "NOT IN ('DRAFT','CANCELLED','REJECTED')"

	// nilai baris sesudah potongan nota, tanpa PPN & ongkir
	saleLineNet = "si.total_amount * (1 - CASE WHEN s.subtotal > 0 THEN s.discount / s.subtotal ELSE 0 END)"
	mvSigned    = "CASE WHEN mv.movement_type = 'OUT' THEN -mv.qty ELSE mv.qty END"

	saleJoins = `FROM sale_items si JOIN sales s ON s.id = si.sale_id JOIN products p ON p.id = si.product_id
		LEFT JOIN units u ON u.id = si.unit_id LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN brands br ON br.id = p.brand_id
		LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id
		LEFT JOIN suppliers su ON su.id = p.supplier_id`
	saleHead = `FROM sales s LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id
		LEFT JOIN users us ON us.id = s.created_by LEFT JOIN warehouses w ON w.id = s.warehouse_id LEFT JOIN territories te ON te.id = cu.territory_id`
	buyJoins = `FROM purchase_items pi JOIN purchases s ON s.id = pi.purchase_id JOIN products p ON p.id = pi.product_id
		LEFT JOIN units u ON u.id = pi.unit_id LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN suppliers su ON su.id = s.supplier_id`
	soItemJoins = `FROM sales_order_items i JOIN sales_orders s ON s.id = i.sales_order_id AND i.deleted_at IS NULL JOIN products p ON p.id = i.product_id LEFT JOIN units u ON u.id = i.unit_id
		LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id WHERE`
	saleReturnItemJoins = `FROM sales_return_items i JOIN sales_returns s ON s.id = i.sales_return_id AND i.deleted_at IS NULL JOIN products p ON p.id = i.product_id LEFT JOIN units u ON u.id = i.unit_id
		LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id WHERE`
)

// ---- Syarat WHERE bersama ----

func (r *menuCtx) custRep(b *sqlBuf) *sqlBuf {
	r.like(b, "customer", "cu.name", "cu.code")
	return r.like(b, "rep", "sr.name", "sr.code")
}

func (r *menuCtx) saleWhere(b *sqlBuf) *sqlBuf {
	b.add("WHERE")
	r.doc(b, "s", "invoice_no").add("AND NOT s.is_opening AND s.status " + notCancelled)
	r.custRep(r.warehouse(b, "s.warehouse_id"))
	if r.q("taxed") == "1" {
		b.add("AND s.tax_amount > 0")
	}
	return r.scoped(b, func(s *salesScope) clause.Expr { return s.sale("s") })
}

func (r *menuCtx) saleItemWhere(b *sqlBuf) *sqlBuf {
	return r.item(r.saleWhere(b).add("AND si.deleted_at IS NULL"))
}

func (r *menuCtx) buyWhere(b *sqlBuf) *sqlBuf {
	b.add("WHERE")
	r.doc(b, "s", "invoice_no").add("AND NOT s.is_opening AND s.status " + buyPosted)
	r.warehouse(b, "s.warehouse_id")
	if r.q("taxed") == "1" {
		b.add("AND s.tax_amount > 0")
	}
	return r.like(b, "supplier", "su.name", "su.code")
}

func (r *menuCtx) buyItemWhere(b *sqlBuf) *sqlBuf {
	return r.item(r.buyWhere(b).add("AND pi.deleted_at IS NULL"))
}

func (r *menuCtx) poWhere(b *sqlBuf) *sqlBuf {
	r.doc(b, "s", "order_no").add("AND s.status " + notCancelled)
	return r.like(r.warehouse(b, "s.warehouse_id"), "supplier", "su.name", "su.code")
}

func (r *menuCtx) soWhere(b *sqlBuf) *sqlBuf {
	r.doc(b, "s", "order_no").add("AND s.status " + notCancelled)
	r.custRep(r.warehouse(b, "s.warehouse_id"))
	return r.scoped(b, func(s *salesScope) clause.Expr { return s.order("s") })
}

func (r *menuCtx) buyReturnWhere(b *sqlBuf) *sqlBuf {
	r.doc(b, "s", "return_no").add("AND s.status " + menuReturnCounted)
	return r.like(r.warehouse(b, "s.warehouse_id"), "supplier", "su.name", "su.code")
}

func (r *menuCtx) saleReturnWhere(b *sqlBuf) *sqlBuf {
	r.doc(b, "s", "return_no").add("AND s.status " + menuReturnCounted)
	r.custRep(r.warehouse(b, "s.warehouse_id"))
	return r.scoped(b, func(s *salesScope) clause.Expr { return s.ret("s") })
}

// ---- Penjualan & pembelian ----

// saleGroup: penjualan per item dikelompokkan menurut dimensi (satuan tidak dicampur).
func saleGroup(label, expr string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT ` + expr + ` AS "` + label + `", p.code AS "Kode Item", p.name AS "Nama Item", COALESCE(u.name,'-') AS "Satuan", SUM(si.qty) AS "+Qty",
			COUNT(DISTINCT s.id) AS "Jml Faktur", SUM(si.total_amount) AS "+Nilai Jual", SUM(si.total_amount - ` + saleLineNet + `) AS "+Potongan Nota", SUM(` + saleLineNet + `) AS "+Nilai Bersih" ` + saleJoins)
		r.saleItemWhere(b).add(`GROUP BY 1, p.code, p.name, u.name ORDER BY 1, p.name, 4`)
	}
}

func buyGroup(label, expr string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT ` + expr + ` AS "` + label + `", p.code AS "Kode Item", p.name AS "Nama Item", COALESCE(u.name,'-') AS "Satuan", SUM(pi.qty) AS "+Qty",
			COUNT(DISTINCT s.id) AS "Jml Faktur", MIN(pi.unit_price) AS "Harga Terendah", MAX(pi.unit_price) AS "Harga Tertinggi", SUM(pi.total_amount) AS "+Nilai Beli" ` + buyJoins)
		r.buyItemWhere(b).add(`GROUP BY 1, p.code, p.name, u.name ORDER BY 1, p.name, 4`)
	}
}

func saleRecap(extra string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT s.invoice_no AS "No Faktur", s.date AS "Tanggal", s.due_date AS "Jatuh Tempo", COALESCE(cu.name,'Umum') AS "Pelanggan", sr.name AS "Sales", us.username AS "Dibuat Oleh", w.name AS "Gudang", REPLACE(s.status,'_',' ') AS "Status",
			s.subtotal AS "+Subtotal", s.discount AS "+Potongan", s.tax_amount AS "+PPN", s.shipping_fee AS "+Ongkir", s.total_amount AS "+Total", s.remaining_amount AS "+Sisa Piutang" ` + saleHead)
		r.saleWhere(b).add(extra + " ORDER BY s.date, s.invoice_no")
	}
}

func saleChart(label, group string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT ` + group + ` AS "` + label + `", COUNT(*) AS "+Jml Faktur", COUNT(DISTINCT s.customer_id) AS "Jml Pelanggan", SUM(s.total_amount) AS "+Total Penjualan" ` + saleHead)
		r.saleWhere(b).add("GROUP BY 1 ORDER BY 1")
	}
}

func cardReport(methods ...string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT s.invoice_no AS "No Faktur", s.date AS "Tanggal", COALESCE(cu.name,'Umum') AS "Pelanggan", COALESCE(em.name, bk.name, pa.name, x.method) AS "Kartu / E-Money",
			x.reference_no AS "No Referensi", s.total_amount AS "Total Faktur", x.amount AS "+Dibayar"
			FROM sale_payments x JOIN sales s ON s.id = x.sale_id LEFT JOIN customers cu ON cu.id = s.customer_id LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id
			LEFT JOIN e_moneys em ON em.id = x.e_money_id LEFT JOIN banks bk ON bk.id = x.bank_id LEFT JOIN accounts pa ON pa.id = x.account_id`)
		r.saleWhere(b).add("AND x.deleted_at IS NULL AND x.method IN ? ORDER BY s.date, s.invoice_no", methods)
	}
}

// ---- Buku hutang & piutang ----
// ev = semua kejadian yang mengubah saldo faktur. Selisih antara total, pelunasan tercatat, dan sisa tagihan
// dibukukan pada tanggal faktur (uang muka / bayar di tempat), sehingga saldo hari ini selalu = sisa tagihan.

func (r *menuCtx) ledger(b *sqlBuf, ar bool) {
	detSQL := `), det AS (
		SELECT d.%[1]s_id AS doc_id, h.date, h.payment_no AS ref, d.amount_paid AS paid, d.discount AS disc, d.return_amount AS ret
		FROM %[2]s_payment_details d JOIN %[2]s_payments h ON h.id = d.%[2]s_payment_id
		WHERE d.deleted_at IS NULL AND h.deleted_at IS NULL AND d.%[1]s_id IN (SELECT id FROM inv)
		UNION ALL SELECT c.%[1]s_id, h.date, h.return_no, 0, 0, c.amount FROM %[3]s_return_debt_cuts c JOIN %[3]s_returns h ON h.id = c.%[3]s_return_id
		WHERE c.deleted_at IS NULL AND h.deleted_at IS NULL AND c.%[2]s_payment_id IS NULL AND c.%[1]s_id IN (SELECT id FROM inv)`
	if ar {
		b.add(`WITH inv AS (SELECT s.id, s.invoice_no AS doc_no, s.date, s.due_date, s.total_amount, s.remaining_amount, cu.code AS party_code, cu.name AS party, cu.id AS party_id,
				COALESCE(te.name,'(Tanpa wilayah)') AS territory, COALESCE(sr.name,'(Tanpa sales)') AS rep
			FROM sales s JOIN customers cu ON cu.id = s.customer_id LEFT JOIN territories te ON te.id = cu.territory_id
			LEFT JOIN sales_representatives sr ON sr.id = COALESCE(s.sales_rep_id, cu.sales_rep_id) WHERE`)
		r.custRep(r.unit(b, "s").add("AND s.status <> 'CANCELLED' AND s.total_amount > 0"))
		r.scoped(b, func(s *salesScope) clause.Expr { return s.sale("s") })
		r.numbers(b, "s.invoice_no").add(fmt.Sprintf(detSQL, "sale", "customer", "sales"))
	} else {
		b.add(`WITH inv AS (SELECT s.id, s.invoice_no || COALESCE(' / ' || NULLIF(NULLIF(s.pbf_invoice_no,''), s.invoice_no), '') AS doc_no, s.date, s.due_date, s.total_amount, s.remaining_amount,
				su.code AS party_code, su.name AS party, su.id AS party_id, '' AS territory, '' AS rep
			FROM purchases s JOIN suppliers su ON su.id = s.supplier_id WHERE`)
		r.like(r.unit(b, "s").add("AND s.status <> 'CANCELLED' AND s.total_amount > 0"), "supplier", "su.name", "su.code")
		r.numbers(b, "s.invoice_no").add(fmt.Sprintf(detSQL, "purchase", "supplier", "purchase"))
	}
	b.add(`), bal AS (SELECT inv.*, inv.total_amount - inv.remaining_amount - COALESCE((SELECT SUM(paid+disc+ret) FROM det WHERE det.doc_id = inv.id),0) AS upfront FROM inv),
		ev AS (
			SELECT b.id AS doc_id, b.date, 1 AS seq, b.doc_no AS ref, 'Faktur' AS info, b.total_amount AS plus, 0::numeric AS minus FROM bal b WHERE ABS(b.total_amount - b.upfront) > 0.009
			UNION ALL SELECT b.id, b.date, 2, b.doc_no, 'Uang muka / bayar di tempat / penyesuaian', 0, b.upfront FROM bal b WHERE ABS(b.upfront) > 0.009 AND ABS(b.total_amount - b.upfront) > 0.009
			UNION ALL SELECT doc_id, date, 3, ref, 'Pembayaran', 0, paid FROM det WHERE ABS(paid) > 0.009
			UNION ALL SELECT doc_id, date, 4, ref, 'Potongan', 0, disc FROM det WHERE ABS(disc) > 0.009
			UNION ALL SELECT doc_id, date, 5, ref, 'Potong retur', 0, ret FROM det WHERE ABS(ret) > 0.009)`)
}

// openDocs: od = faktur yang masih bersaldo per tanggal akhir.
func (r *menuCtx) openDocs(b *sqlBuf, ar bool) {
	r.ledger(b, ar)
	b.add(`, od AS (SELECT bal.*, x.saldo FROM bal JOIN (SELECT doc_id, SUM(plus - minus) AS saldo FROM ev WHERE date <= ? GROUP BY doc_id) x ON x.doc_id = bal.id WHERE ABS(x.saldo) > 0.009)`, r.end)
}

func partyLabel(ar bool) string {
	if ar {
		return "Pelanggan"
	}
	return "Supplier"
}

func ledgerOutstanding(ar bool) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		r.openDocs(b, ar)
		b.add(`SELECT party_code AS "Kode", party AS "`+partyLabel(ar)+`", doc_no AS "No Faktur", date AS "Tanggal", due_date AS "Jatuh Tempo",
			GREATEST(CAST(? AS timestamp)::date - due_date::date, 0) AS "Hari Lewat", total_amount AS "+Total Faktur", total_amount - saldo AS "+Sudah Dibayar", saldo AS "+Sisa"
			FROM od ORDER BY party, due_date, doc_no`, r.end)
	}
}

func ledgerRecap(ar bool, cols, order string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		r.openDocs(b, ar)
		b.add(`SELECT `+cols+`, COUNT(*) AS "+Jml Faktur", SUM(total_amount) AS "+Total Faktur", SUM(saldo) AS "+Sisa",
			SUM(CASE WHEN due_date::date < CAST(? AS timestamp)::date THEN saldo ELSE 0 END) AS "+Lewat Jatuh Tempo"
			FROM od GROUP BY `+order+` ORDER BY `+order, r.end)
	}
}

func ledgerSubsidiary(ar bool) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		r.ledger(b, ar)
		b.add(`SELECT party_code AS "Kode", party AS "`+partyLabel(ar)+`",
				SUM(CASE WHEN ev.date < ? THEN plus - minus ELSE 0 END) AS "+Saldo Awal",
				SUM(CASE WHEN ev.date >= ? THEN plus ELSE 0 END) AS "+Faktur Baru",
				SUM(CASE WHEN ev.date >= ? AND seq IN (2,3) THEN minus ELSE 0 END) AS "+Dibayar",
				SUM(CASE WHEN ev.date >= ? AND seq = 4 THEN minus ELSE 0 END) AS "+Potongan",
				SUM(CASE WHEN ev.date >= ? AND seq = 5 THEN minus ELSE 0 END) AS "+Potong Retur",
				SUM(plus - minus) AS "+Saldo Akhir"
			FROM ev JOIN bal ON bal.id = ev.doc_id WHERE ev.date <= ? GROUP BY party_code, party
			HAVING SUM(CASE WHEN ev.date >= ? THEN ABS(plus) + ABS(minus) ELSE 0 END) > 0.009 OR ABS(SUM(plus - minus)) > 0.009
			ORDER BY party`, r.start, r.start, r.start, r.start, r.start, r.end, r.start)
	}
}

func ledgerMutation(ar, perDoc bool) menuBuild {
	word := "Hutang"
	if ar {
		word = "Piutang"
	}
	return func(r *menuCtx, b *sqlBuf) {
		r.ledger(b, ar)
		part, order := "party_id", "party, party_id, ev.date, doc_no, seq, ref"
		if perDoc {
			part, order = "bal.id", "party, party_id, doc_no, bal.id, ev.date, seq, ref"
		}
		b.add(`SELECT party AS "` + partyLabel(ar) + `", doc_no AS "No Faktur", date AS "Tanggal", ref AS "No Bukti", info AS "Keterangan", plus AS "+` + word + ` Bertambah", minus AS "+` + word + ` Berkurang", saldo AS "Saldo"
			FROM (SELECT party, doc_no, ev.date, ref, info, plus, minus, ROW_NUMBER() OVER (ORDER BY ` + order + `) AS rn,
				SUM(plus - minus) OVER (PARTITION BY ` + part + ` ORDER BY ev.date, doc_no, seq, ref ROWS UNBOUNDED PRECEDING) AS saldo
				FROM ev JOIN bal ON bal.id = ev.doc_id) z WHERE 1=1`)
		r.period(b, "date").add("ORDER BY rn")
	}
}

// ---- Persediaan & perakitan ----

// stockJoin: st = stok & nilai per item pada cabang (dan gudang) yang dilihat.
func (r *menuCtx) stockJoin(b *sqlBuf, join, having string) {
	b.add(join+` (SELECT sb.product_id, SUM(sb.qty) AS qty, SUM(sb.qty * sb.avg_cost) AS value FROM stock_balances sb JOIN warehouses w ON w.id = sb.warehouse_id
		WHERE sb.deleted_at IS NULL AND w.deleted_at IS NULL AND w.branch_id IN ?`, r.branches)
	r.warehouse(b, "sb.warehouse_id").add("GROUP BY sb.product_id " + having + ") st ON st.product_id = p.id")
}

func itemList(kind string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT p.code AS "Kode Item", p.barcode AS "Barcode", p.name AS "Nama Item", cat.name AS "Kategori", u.name AS "Satuan", COALESCE(st.qty,0) AS "+Stok"`)
		switch kind {
		case "cost":
			b.add(`, COALESCE(st.value / NULLIF(st.qty,0), p.purchase_price) AS "Harga Pokok", COALESCE(st.value,0) AS "+Nilai Persediaan"`)
		case "sell":
			b.add(`, p.selling_price AS "Harga Jual"`)
			for _, n := range []string{"1", "2", "3"} {
				b.add(`, (SELECT MAX(pp.price) FROM product_prices pp WHERE pp.product_id = p.id AND pp.deleted_at IS NULL AND pp.price_type = 'LEVEL' AND pp.tier_index = ` + n + ` AND pp.unit_id = p.base_unit_id) AS "Harga Level ` + n + `"`)
			}
		case "plain":
			b.add(`, COALESCE(NULLIF(p.rack,''), p.storage_location) AS "Lokasi Rak"`)
		case "full":
			b.add(`, br.name AS "Merek", REPLACE(p.drug_classification,'_',' ') AS "Golongan Obat", p.bpom_number AS "No Izin Edar", su.name AS "Supplier", p.selling_price AS "Harga Jual",
				p.min_stock AS "Stok Min", p.max_stock AS "Stok Maks", p.weight AS "Berat (g)", COALESCE(NULLIF(p.rack,''), p.storage_location) AS "Lokasi Rak",
				CASE WHEN p.sales_status = 'MASIH_DIJUAL' THEN 'Dijual' ELSE REPLACE(p.sales_status,'_',' ') END AS "Status Jual"`)
		}
		b.add(`FROM products p LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN brands br ON br.id = p.brand_id LEFT JOIN units u ON u.id = p.base_unit_id LEFT JOIN suppliers su ON su.id = p.supplier_id`)
		r.stockJoin(b, "LEFT JOIN", "")
		b.add("WHERE p.deleted_at IS NULL AND p.company_id = ?", r.companyID)
		r.like(r.item(b), "supplier", "su.name", "su.code")
		if r.q("in_stock") == "1" {
			b.add("AND COALESCE(st.qty,0) > 0")
		}
		b.add("ORDER BY p.code")
	}
}

func slowItems(r *menuCtx, b *sqlBuf) {
	b.add(`SELECT p.code AS "Kode Item", p.name AS "Nama Item", cat.name AS "Kategori", su.name AS "Supplier", u.name AS "Satuan", st.qty AS "+Stok"` + r.costCols(`, st.value AS "+Nilai Persediaan"`) + `, ls.last_date AS "Terakhir Terjual" FROM products p`)
	r.stockJoin(b, "JOIN", "HAVING SUM(sb.qty) > 0")
	b.add(`LEFT JOIN (SELECT si.product_id, MAX(s.date) AS last_date, COUNT(*) FILTER (WHERE s.date >= ? AND s.date <= ?) AS n FROM sale_items si JOIN sales s ON s.id = si.sale_id
		WHERE si.deleted_at IS NULL AND s.status `+notCancelled+` AND`, r.start, r.end)
	r.warehouse(r.unit(b, "s"), "s.warehouse_id").add(`GROUP BY si.product_id) ls ON ls.product_id = p.id
		LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN suppliers su ON su.id = p.supplier_id LEFT JOIN units u ON u.id = p.base_unit_id
		WHERE p.deleted_at IS NULL AND p.company_id = ? AND COALESCE(ls.n,0) = 0`, r.companyID)
	r.like(r.item(b), "supplier", "su.name", "su.code").add("ORDER BY ls.last_date NULLS FIRST, p.name")
}

func movementFrom(r *menuCtx, b *sqlBuf) *sqlBuf {
	b.add(`FROM stock_movements mv JOIN products p ON p.id = mv.product_id LEFT JOIN units u ON u.id = p.base_unit_id
		LEFT JOIN categories cat ON cat.id = p.category_id JOIN warehouses w ON w.id = mv.warehouse_id
		WHERE mv.deleted_at IS NULL AND mv.company_id = ? AND w.branch_id IN ?`, r.companyID, r.branches)
	return r.item(r.warehouse(b, "mv.warehouse_id"))
}

func stockMutation(r *menuCtx, b *sqlBuf) {
	b.add(`SELECT p.code AS "Kode Item", p.name AS "Nama Item", w.name AS "Gudang", u.name AS "Satuan",
		SUM(CASE WHEN mv.created_at < ? THEN `+mvSigned+` ELSE 0 END) AS "+Stok Awal",
		SUM(CASE WHEN mv.created_at >= ? AND mv.movement_type <> 'OUT' THEN mv.qty ELSE 0 END) AS "+Masuk",
		SUM(CASE WHEN mv.created_at >= ? AND mv.movement_type = 'OUT' THEN mv.qty ELSE 0 END) AS "+Keluar", SUM(`+mvSigned+`) AS "+Stok Akhir"`, r.start, r.start, r.start)
	movementFrom(r, b).add("AND mv.created_at <= ? GROUP BY p.code, p.name, w.name, u.name ORDER BY p.name, w.name", r.end)
}

func stockCard(r *menuCtx, b *sqlBuf) {
	b.add(`SELECT item AS "Nama Item", wh AS "Gudang", at AS "Tanggal", REPLACE(doc_type,'_',' ') AS "Jenis", doc_no AS "No Bukti", batch_number AS "Batch", unit AS "Satuan", masuk AS "+Masuk", keluar AS "+Keluar", saldo AS "Saldo"
		FROM (SELECT p.name AS item, w.name AS wh, mv.created_at AS at, mv.doc_type, mv.doc_no, mv.batch_number, u.name AS unit, mv.id,
			CASE WHEN mv.movement_type <> 'OUT' THEN mv.qty ELSE 0 END AS masuk, CASE WHEN mv.movement_type = 'OUT' THEN mv.qty ELSE 0 END AS keluar,
			SUM(` + mvSigned + `) OVER (PARTITION BY mv.product_id, mv.warehouse_id ORDER BY mv.created_at, mv.id ROWS UNBOUNDED PRECEDING) AS saldo`)
	movementFrom(r, b).add(") z WHERE 1=1")
	r.period(b, "at").add("ORDER BY item, wh, at, id")
}

// stockDoc: dokumen item masuk / item keluar. items=true menampilkan per barang.
func stockDoc(table, fk, extra, total, unitCost, lineTotal string, items bool) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT s.doc_no AS "No Transaksi", s.date AS "Tanggal", w.name AS "Gudang"` + extra)
		itemTable := fk + "_items"
		if items {
			b.add(`, i.product_code AS "Kode Item", i.product_name AS "Nama Item", i.batch_number AS "Batch", i.expired_date AS "Kadaluarsa", i.unit_name AS "Satuan", i.qty AS "+Qty"` +
				r.costCols(`, `+unitCost+` AS "Harga Pokok", `+lineTotal+` AS "+Nilai"`) +
				` FROM ` + itemTable + ` i JOIN ` + table + ` s ON s.id = i.` + fk + `_id AND i.deleted_at IS NULL`)
		} else {
			b.add(`, s.notes AS "Keterangan", s.created_by_name AS "Dibuat Oleh", (SELECT SUM(i.qty) FROM ` + itemTable + ` i WHERE i.` + fk + `_id = s.id AND i.deleted_at IS NULL) AS "+Qty"` +
				r.costCols(`, `+total+` AS "+Nilai"`) + ` FROM ` + table + ` s`)
		}
		b.add("LEFT JOIN warehouses w ON w.id = s.warehouse_id WHERE")
		r.warehouse(r.doc(b, "s", "doc_no"), "s.warehouse_id").add("AND COALESCE(s.status,'') " + notCancelled + " ORDER BY s.date, s.doc_no")
	}
}

func assemblyDocs(table, no, cols string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT s.` + no + ` AS "No Transaksi", s.date AS "Tanggal", w.name AS "Gudang", s.customer_name AS "Pelanggan", s.product_name AS "Item Rakitan", s.status AS "Status", ` + cols + `, s.notes AS "Keterangan"
			FROM ` + table + ` s LEFT JOIN warehouses w ON w.id = s.warehouse_id WHERE`)
		r.warehouse(r.doc(b, "s", no), "s.warehouse_id").add("AND COALESCE(s.status,'') " + notCancelled + " ORDER BY s.date, s." + no)
	}
}

// ---- Master, kas, deposit, jurnal ----

func customerList(order string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT cu.code AS "Kode", cu.name AS "Nama Pelanggan", sr.name AS "Sales", cg.name AS "Grup", te.name AS "Wilayah", cu.pharmacy_type AS "Jenis Sarana", cu.address AS "Alamat", cu.city AS "Kota", cu.phone AS "Telepon",
			cu.credit_limit AS "Plafon Kredit", cu.term_of_payment_days AS "Termin (hari)", cu.sia_number AS "No Izin Sarana", cu.sia_expiry_date AS "Izin s/d", cu.is_active AS "Aktif"
			FROM customers cu LEFT JOIN sales_representatives sr ON sr.id = cu.sales_rep_id LEFT JOIN customer_groups cg ON cg.id = cu.customer_group_id LEFT JOIN territories te ON te.id = cu.territory_id
			WHERE cu.deleted_at IS NULL AND cu.company_id = ?`, r.companyID)
		r.scoped(r.custRep(b), func(s *salesScope) clause.Expr { return s.customer("cu") }).add("ORDER BY " + order)
	}
}

func cashReport(kind string, detail bool) menuBuild {
	party := "Dibayar Kepada"
	if kind == "IN" {
		party = "Diterima Dari"
	}
	return func(r *menuCtx, b *sqlBuf) {
		if !detail {
			b.add(`SELECT a.code AS "Kode Akun", COALESCE(a.name,'(Tanpa akun)') AS "Kas / Bank", COUNT(*) AS "+Jml Transaksi", SUM(t.amount) AS "+Jumlah"
				FROM cash_transactions t LEFT JOIN accounts a ON a.id = t.account_id WHERE t.type = ? AND`, kind)
			r.doc(b, "t", "trx_no").add("GROUP BY a.code, a.name ORDER BY a.code")
			return
		}
		b.add(`SELECT t.trx_no AS "No Transaksi", t.date AS "Tanggal", a.name AS "Kas / Bank", COALESCE(ia.code || ' ' || ia.name, o.code || ' ' || o.name) AS "Akun Lawan",
			t.payee_recipient AS "`+party+`", COALESCE(NULLIF(i.notes,''), t.description) AS "Keterangan", COALESCE(i.amount, t.amount) AS "+Jumlah"
			FROM cash_transactions t LEFT JOIN cash_transaction_items i ON i.transaction_id = t.id AND i.deleted_at IS NULL
				AND (SELECT SUM(x.amount) FROM cash_transaction_items x WHERE x.transaction_id = t.id AND x.deleted_at IS NULL) = t.amount -- rincian yang tidak cocok dengan totalnya tidak dipakai
			LEFT JOIN accounts a ON a.id = t.account_id LEFT JOIN accounts o ON o.id = t.opposite_acc_id LEFT JOIN accounts ia ON ia.id = i.account_id WHERE t.type = ? AND`, kind)
		r.doc(b, "t", "trx_no").add("ORDER BY t.date, t.trx_no")
	}
}

func depositReport(party, table, key string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT s.doc_no AS "No Transaksi", s.date AS "Tanggal", x.name AS "Nama", a.name AS "Kas / Bank", s.notes AS "Keterangan",
			CASE WHEN s.deposit_type = 'DOUT' THEN 0 ELSE s.amount END AS "+Deposit Masuk", CASE WHEN s.deposit_type = 'DOUT' THEN s.amount ELSE 0 END AS "+Deposit Keluar"
			FROM deposit_records s LEFT JOIN `+table+` x ON x.id = s.`+key+`_id LEFT JOIN accounts a ON a.id = s.cash_account_id WHERE s.party_type = ? AND`, party)
		r.like(r.doc(b, "s", "doc_no"), key, "x.name", "x.code").add("ORDER BY s.date, s.doc_no")
	}
}

func journalReport(extra string) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT j.doc_no AS "No Jurnal", j.date AS "Tanggal", REPLACE(j.ref_type,'_',' ') AS "Jenis", j.ref_no AS "Referensi", a.code AS "Kode Akun", a.name AS "Nama Akun", COALESCE(NULLIF(e.description,''), j.description) AS "Keterangan", e.debit AS "+Debit", e.credit AS "+Kredit"
			FROM journal_entries e JOIN journals j ON j.id = e.journal_id LEFT JOIN accounts a ON a.id = e.account_id WHERE e.deleted_at IS NULL AND j.status = 'POSTED' AND`)
		r.doc(b, "j", "doc_no").add(extra + " ORDER BY j.date, j.doc_no, e.debit DESC, a.code")
	}
}

// profitWrap: hitung margin dari kolom yang sudah dijumlahkan.
func profitWrap(cols, group, order string, where func(*menuCtx, *sqlBuf) *sqlBuf) menuBuild {
	return func(r *menuCtx, b *sqlBuf) {
		b.add(`SELECT z.*, ROUND("+Laba Kotor" * 100 / NULLIF("+Penjualan Bersih",0), 2) AS "Margin %" FROM (SELECT ` + cols + `,
			SUM(CASE WHEN si.cost_price > 0 THEN 0 ELSE 1 END) AS "+Baris Tanpa HPP", SUM(` + saleLineNet + `) AS "+Penjualan Bersih",
			SUM(si.qty * si.cost_price) AS "+Harga Pokok", SUM(` + saleLineNet + ` - si.qty * si.cost_price) AS "+Laba Kotor" ` + saleJoins)
		where(r, b).add("AND si.deleted_at IS NULL GROUP BY " + group + ") z ORDER BY " + order)
	}
}
