import { escapeXml } from "@/lib/xlsxExport";

const rp = (v: any) =>
  Number(v || 0).toLocaleString("id-ID", { minimumFractionDigits: 0, maximumFractionDigits: 2 });
const tgl = (v: any) => {
  if (!v) return "-";
  const d = new Date(v);
  if (isNaN(d.getTime())) return String(v);
  return `${String(d.getDate()).padStart(2, "0")}/${String(d.getMonth() + 1).padStart(2, "0")}/${d.getFullYear()}`;
};
const e = (v: any) => escapeXml(String(v ?? ""));

/** Cetak Surat Pesanan Penjualan (SP) dari data GET /sales/orders/:id. */
export function printSalesOrderDocument(so: any, company: any): boolean {
  const items: any[] = so?.items || [];
  const rows = items
    .map(
      (it, i) => `<tr>
        <td class="c">${i + 1}</td>
        <td>${e(it.product?.code)}</td>
        <td>${e(it.product?.name)}</td>
        <td class="r">${rp(it.qty)}</td>
        <td>${e(it.unit?.name)}</td>
        <td class="r">${rp(it.unit_price)}</td>
        <td class="r">${rp(it.discount)}</td>
        <td class="r">${rp(it.total_amount)}</td>
      </tr>`
    )
    .join("");

  const html = `<!DOCTYPE html><html><head><meta charset="utf-8"><title>${e(so?.order_no)}</title>
<style>
  @page { size: A4; margin: 12mm; }
  body { font-family: Arial, sans-serif; font-size: 11px; color: #111; }
  h1 { font-size: 16px; margin: 0; } h2 { font-size: 14px; text-align: center; margin: 10px 0 6px; letter-spacing: 1px; }
  .head { display: flex; justify-content: space-between; border-bottom: 2px solid #111; padding-bottom: 6px; }
  .meta { display: flex; justify-content: space-between; margin: 6px 0 8px; gap: 16px; }
  .meta table td { padding: 1px 6px 1px 0; vertical-align: top; }
  table.items { width: 100%; border-collapse: collapse; }
  table.items th, table.items td { border: 1px solid #555; padding: 3px 4px; }
  table.items th { background: #eee; }
  .r { text-align: right; } .c { text-align: center; }
  .tot { width: 45%; margin-left: auto; margin-top: 6px; border-collapse: collapse; }
  .tot td { padding: 2px 4px; } .tot tr.g td { border-top: 1px solid #111; font-weight: bold; }
  .sign { display: flex; justify-content: space-between; margin-top: 36px; text-align: center; }
  .sign div { width: 30%; } .sign .line { margin-top: 48px; border-top: 1px solid #111; }
  .note { margin-top: 8px; }
</style></head><body>
  <div class="head">
    <div><h1>${e(company?.name || "")}</h1><div>${e(company?.address || "")}</div><div>${e(company?.phone || "")}</div></div>
    <div class="r"><div>No: <b>${e(so?.order_no)}</b></div><div>Tanggal: ${tgl(so?.date)}</div>${so?.print_count > 1 ? `<div>Cetak ke-${e(so.print_count)}</div>` : ""}</div>
  </div>
  <h2>SURAT PESANAN PENJUALAN</h2>
  <div class="meta">
    <table>
      <tr><td>Kepada</td><td>: <b>${e(so?.customer?.name)}</b></td></tr>
      <tr><td>Alamat</td><td>: ${e(so?.customer?.address || "-")}</td></tr>
      <tr><td>Telepon</td><td>: ${e(so?.customer?.phone || "-")}</td></tr>
    </table>
    <table>
      <tr><td>Sales</td><td>: ${e(so?.sales_rep?.name || "-")}</td></tr>
      <tr><td>Gudang</td><td>: ${e(so?.warehouse?.name || "-")}</td></tr>
      <tr><td>Tgl Kirim</td><td>: ${tgl(so?.expected_date)}</td></tr>
      ${so?.customer_sp_number ? `<tr><td>No SP Pelanggan</td><td>: ${e(so.customer_sp_number)}</td></tr>` : ""}
    </table>
  </div>
  <table class="items">
    <thead><tr><th>No</th><th>Kode</th><th>Nama Barang</th><th>Qty</th><th>Satuan</th><th>Harga</th><th>Diskon</th><th>Jumlah</th></tr></thead>
    <tbody>${rows || `<tr><td colspan="8" class="c">Tidak ada item</td></tr>`}</tbody>
  </table>
  <table class="tot">
    <tr><td>Subtotal</td><td class="r">${rp(so?.subtotal)}</td></tr>
    ${Number(so?.discount) ? `<tr><td>Diskon</td><td class="r">-${rp(so.discount)}</td></tr>` : ""}
    ${Number(so?.tax_amount) ? `<tr><td>PPN ${rp(so?.tax_percent)}%${so?.tax_include ? " (termasuk)" : ""}</td><td class="r">${rp(so.tax_amount)}</td></tr>` : ""}
    ${Number(so?.shipping_fee) ? `<tr><td>Ongkos Kirim</td><td class="r">${rp(so.shipping_fee)}</td></tr>` : ""}
    <tr class="g"><td>TOTAL</td><td class="r">${rp(so?.total_amount)}</td></tr>
    ${Number(so?.paid_amount) ? `<tr><td>DP / Dibayar</td><td class="r">${rp(so.paid_amount)}</td></tr><tr><td>Sisa</td><td class="r">${rp(so.remaining_amount)}</td></tr>` : ""}
  </table>
  ${so?.notes ? `<div class="note">Catatan: ${e(so.notes)}</div>` : ""}
  <div class="sign">
    <div>Pemesan<div class="line">${e(so?.customer?.name || "")}</div></div>
    <div>Sales<div class="line">${e(so?.sales_rep?.name || "")}</div></div>
    <div>Hormat Kami<div class="line">${e(company?.name || "")}</div></div>
  </div>
  <script>window.onload = function () { window.print(); };</script>
</body></html>`;

  const w = window.open("", "_blank", "width=900,height=700");
  if (!w) return false;
  w.document.open();
  w.document.write(html);
  w.document.close();
  return true;
}
