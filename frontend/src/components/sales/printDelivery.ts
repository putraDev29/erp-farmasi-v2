import { api } from "@/lib/api";
import { withBusy } from "@/lib/busy";
import { ffErrMsg } from "./FulfillmentShared";
import { deliveryTypeLabel } from "./DeliveryProof";
import { code128Svg } from "./Code128";
import { fmtWeight } from "@/components/common/Weight";

// Cetak dokumen menu Pengiriman: surat jalan & label per pelanggan, daftar kiriman ekspedisi.

const esc = (s: any) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]!));

const CSS = `
  body{font-family:Arial,sans-serif;font-size:12px;margin:16px;color:#111}
  .page{break-after:page}.page:last-of-type{break-after:auto}
  .label{width:100mm;box-sizing:border-box;border:2px solid #111;padding:10px;border-radius:6px;margin-bottom:12px}
  .from{font-size:11px;border-bottom:1px dashed #555;padding-bottom:6px;margin-bottom:6px}
  .to-t{font-size:10px;letter-spacing:2px;color:#555}.to{font-size:20px;font-weight:bold}.addr{font-size:13px;margin:4px 0 8px}
  .meta{display:flex;justify-content:space-between;border-top:1px solid #111;border-bottom:1px solid #111;padding:6px 0;font-size:11px}
  .inv{font-size:11px;margin-top:4px}.box{font-size:16px;font-weight:bold;margin-top:8px;text-align:right}
  .bc{text-align:center;margin-top:8px;font-family:monospace;font-size:11px;letter-spacing:1px}
  .hd{display:flex;justify-content:space-between;border-bottom:2px solid #111;padding-bottom:8px}.kp{margin:10px 0}
  table{width:100%;border-collapse:collapse}th,td{border:1px solid #444;padding:4px 6px;text-align:left}.r{text-align:right}
  .sg{display:flex;justify-content:space-around;margin-top:40px;text-align:center}.copy{margin-top:16px;font-size:11px;font-weight:bold}
  @media print{body{margin:0}}`;

async function openPrint(ids: string[], title: string, build: (company: any, sales: any[]) => string) {
  return withBusy("Menyiapkan cetakan...", async () => {
  const w = window.open("", "_blank", "width=900,height=700");
  if (!w) return alert("Popup diblokir browser. Izinkan popup untuk mencetak.");
  w.document.write("<p style='font-family:sans-serif'>Menyiapkan dokumen...</p>");
  try {
    const d = (await api.get(`/fulfillment/shipping/label?sale_ids=${ids.join(",")}`)).data?.data || {};
    for (const s of d.sales || []) s.actual_weight = d.weighed?.[s.id] || 0;
    w.document.open();
    w.document.write(`<!DOCTYPE html><html><head><title>${esc(title)}</title><style>${CSS}</style></head><body>${build(d.company || {}, d.sales || [])}<script>window.onload=function(){window.print()}</script></body></html>`);
    w.document.close();
  } catch (e) {
    w.document.body.innerHTML = "<p style='font-family:sans-serif;color:#b91c1c'>" + esc(ffErrMsg(e)) + "</p>";
  }
});
}

/** Satu pelanggan = satu surat jalan. */
function perCustomer(sales: any[]): any[][] {
  const m = new Map<string, any[]>();
  for (const s of sales) m.set(s.customer_id, [...(m.get(s.customer_id) || []), s]);
  return Array.from(m.values());
}

const address = (c: any) => [c.address, c.city].filter(Boolean).map(esc).join(", ");
const dateOf = (s: any) => new Date(s?.delivery_date || Date.now()).toLocaleDateString("id-ID");
/** Berat satu surat jalan: hasil timbang bila ada, kalau tidak berat hitungan. */
const weightOf = (sales: any[]) => {
  const weighed = Number(sales[0]?.actual_weight) || 0;
  if (weighed > 0) return fmtWeight(weighed);
  const total = sales.reduce((s, x) => s + (Number(x.total_weight) || 0), 0);
  const missing = sales.some((x) => Number(x.weight_missing) > 0);
  return total > 0 ? fmtWeight(total) + (missing ? " (belum semua item)" : "") : "-";
};
const sign = (names: string[]) => `<div class="sg">${names.map((n) => `<div>${n}<br/><br/><br/><br/>(________________)</div>`).join("")}</div>`;

export function printDocs(ids: string[], kind: "label" | "do") {
  return openPrint(ids, kind === "label" ? "Label" : "Surat Jalan", (co, all) =>
    perCustomer(all).map((sales) => {
      const s0 = sales[0];
      const cust = s0.customer || {};
      const doNo = esc(s0.delivery_order_no || "-");
      if (kind === "label")
        return `<div class="page"><div class="label">
          <div class="from">Pengirim: <b>${esc(co.name)}</b><br/>${esc(co.address)} ${co.phone ? "· " + esc(co.phone) : ""}</div>
          <div class="to-t">KEPADA</div><div class="to">${esc(cust.name)}</div>
          <div class="addr">${address(cust)}<br/>${cust.phone ? "Telp " + esc(cust.phone) : ""}</div>
          <div class="meta"><div>Surat Jalan<br/><b>${doNo}</b></div><div>${esc(deliveryTypeLabel(s0.delivery_type))}<br/><b>${esc(s0.delivery_courier || "-")}</b></div></div>
          <div class="inv">Faktur: ${sales.map((s) => esc(s.invoice_no)).join(", ")}</div>
          ${s0.delivery_order_no ? `<div class="bc">${code128Svg(s0.delivery_order_no)}<div>${doNo}</div></div>` : ""}
          <div class="box">Berat: ${weightOf(sales)} &nbsp; Koli: ____ / ____</div>
        </div></div>`;
      let no = 0;
      const rows = sales.flatMap((s) => (s.items || []).map((it: any) =>
        `<tr><td>${++no}</td><td>${esc(s.invoice_no)}</td><td>${esc(it.product?.name)}</td><td>${esc(it.batch_number)}</td><td class="r">${Number(it.quantity ?? it.qty ?? 0)}</td><td>${esc(it.unit?.name)}</td><td class="r">${Number(it.unit_weight) > 0 ? fmtWeight(Number(it.unit_weight) * Number(it.quantity ?? it.qty ?? 0)) : "-"}</td></tr>`)).join("");
      // Sopir / Sales: 3 rangkap, arsip Perusahaan / pembawa / Apotek
      const carrier = ({ SOPIR: "Sopir", SALES: "Sales" } as Record<string, string>)[s0.delivery_type];
      const copies = carrier ? ["Lembar 1: Perusahaan", `Lembar 2: ${carrier}`, "Lembar 3: Apotek"] : [""];
      return copies.map((copy) => `<div class="page">
        <div class="hd"><div><b style="font-size:16px">${esc(co.name)}</b><br/>${esc(co.address)}<br/>${esc(co.phone)}</div>
          <div style="text-align:right"><b style="font-size:18px">SURAT JALAN</b><br/>No: <b>${doNo}</b><br/>Tanggal: ${dateOf(s0)}</div></div>
        <div class="kp">Kepada: <b>${esc(cust.name)}</b><br/>${address(cust)}<br/>${esc(deliveryTypeLabel(s0.delivery_type))}: ${esc(s0.delivery_courier || "-")}</div>
        <table><thead><tr><th>No</th><th>Faktur</th><th>Nama Obat</th><th>Batch</th><th>Qty</th><th>Satuan</th><th>Berat</th></tr></thead><tbody>${rows}<tr><td colspan="6" class="r"><b>Total berat</b></td><td class="r"><b>${weightOf(sales)}</b></td></tr></tbody></table>
        ${sign(["Pengirim", carrier || "Pembawa", "Penerima (nama, ttd, cap)"])}
        ${copy ? `<div class="copy">${copy}</div>` : ""}
      </div>`).join("");
    }).join("")
  );
}

/** Satu lembar daftar semua pelanggan dalam satu kiriman ekspedisi (untuk dipilah ekspedisi). */
export function printManifest(ids: string[]) {
  return openPrint(ids, "Daftar Kiriman", (co, all) => {
    const s0 = all[0] || {};
    const rows = perCustomer(all).map((sales, i) => {
      const c = sales[0].customer || {};
      return `<tr><td>${i + 1}</td><td><b>${esc(c.name)}</b><br/>${address(c)}${c.phone ? "<br/>Telp " + esc(c.phone) : ""}</td><td>${esc(sales[0].delivery_order_no)}</td><td>${sales.map((s) => esc(s.invoice_no)).join("<br/>")}</td><td class="r">${weightOf(sales)}</td><td style="width:60px"></td></tr>`;
    }).join("");
    return `<div class="hd"><div><b style="font-size:16px">${esc(co.name)}</b><br/>${esc(co.address)}<br/>${esc(co.phone)}</div>
        <div style="text-align:right"><b style="font-size:18px">DAFTAR KIRIMAN EKSPEDISI</b><br/>Ekspedisi: <b>${esc(s0.delivery_courier)}</b><br/>Tanggal: ${dateOf(s0)}</div></div><br/>
      <table><thead><tr><th>No</th><th>Tujuan</th><th>Surat Jalan</th><th>Faktur</th><th>Berat</th><th>Koli</th></tr></thead><tbody>${rows}</tbody></table>
      ${sign(["Pengirim", "Petugas Ekspedisi"])}`;
  });
}
