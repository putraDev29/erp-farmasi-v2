-- Daftar dokumen lama yang stoknya bergerak TANPA dikalikan isi satuan (misal jual 1 Box hanya memotong 1 Tablet).
-- Hanya membaca data. Jalankan di database produksi, lalu cocokkan dengan stok fisik / opname.
-- "seharusnya" dan "tercatat" dalam satuan dasar. Isi satuan memakai pengaturan saat ini.
WITH doc AS (
  SELECT 'PENJUALAN' AS jenis, s.company_id, s.date, s.invoice_no AS no_dokumen, NULLIF(s.delivery_order_no, '') AS no_lain, i.product_id, i.unit_id, i.qty, 'OUT' AS arah
    FROM sale_items i JOIN sales s ON s.id = i.sale_id WHERE i.deleted_at IS NULL AND s.deleted_at IS NULL
  UNION ALL
  SELECT 'PEMBELIAN', p.company_id, p.date, p.invoice_no, NULL, i.product_id, i.unit_id, i.qty, 'IN'
    FROM purchase_items i JOIN purchases p ON p.id = i.purchase_id WHERE i.deleted_at IS NULL AND p.deleted_at IS NULL
  UNION ALL
  SELECT 'RETUR JUAL', r.company_id, r.date, r.return_no, NULL, i.product_id, i.unit_id, COALESCE(NULLIF(i.accepted_qty, 0), i.qty), 'IN'
    FROM sales_return_items i JOIN sales_returns r ON r.id = i.sales_return_id WHERE i.deleted_at IS NULL AND r.deleted_at IS NULL
  UNION ALL
  SELECT 'RETUR BELI', r.company_id, r.date, r.return_no, NULL, i.product_id, i.unit_id, i.qty, 'OUT'
    FROM purchase_return_items i JOIN purchase_returns r ON r.id = i.purchase_return_id WHERE i.deleted_at IS NULL AND r.deleted_at IS NULL
), besar AS (
  SELECT d.jenis, d.company_id, d.date, d.no_dokumen, d.no_lain, d.product_id, d.arah,
         SUM(d.qty) AS jumlah_satuan, SUM(d.qty * uc.multiplier) AS seharusnya
    FROM doc d
    JOIN products pr ON pr.id = d.product_id
    JOIN LATERAL (SELECT multiplier FROM unit_conversions c WHERE c.product_id = d.product_id AND c.from_unit_id = d.unit_id
                   AND c.from_unit_id IS DISTINCT FROM pr.base_unit_id AND c.deleted_at IS NULL AND c.multiplier > 1 LIMIT 1) uc ON true
   GROUP BY 1, 2, 3, 4, 5, 6, 7
)
SELECT c.name AS unit_usaha, b.jenis, b.date::date AS tanggal, b.no_dokumen, pr.code AS kode, pr.name AS obat,
       b.jumlah_satuan, b.seharusnya, m.tercatat, b.seharusnya - m.tercatat AS selisih
  FROM besar b
  JOIN companies c ON c.id = b.company_id
  JOIN products pr ON pr.id = b.product_id
  JOIN LATERAL (SELECT SUM(sm.qty) AS tercatat FROM stock_movements sm
                 WHERE sm.company_id = b.company_id AND sm.product_id = b.product_id AND sm.movement_type = b.arah
                   AND sm.doc_no IN (b.no_dokumen, b.no_lain) AND sm.deleted_at IS NULL) m ON true
 WHERE m.tercatat IS NOT NULL AND m.tercatat < b.seharusnya - 0.001
 ORDER BY b.date, b.no_dokumen, pr.name;
