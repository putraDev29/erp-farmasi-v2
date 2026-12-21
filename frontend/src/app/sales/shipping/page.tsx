"use client";

import React, { useEffect, useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Camera, CheckCircle2, UserRound, Image as ImageIcon, Layers, Package, Printer, RefreshCw, Store, Tag, Truck, Undo2, X } from "lucide-react";
import { api, formatCurrency } from "@/lib/api";
import { DocWeight, WeighInput, weighKg, WeightText } from "@/components/common/Weight";
import { useAuthStore } from "@/lib/auth-store";
import { FfModal, ffErrMsg, FakturScanBox } from "@/components/sales/FulfillmentShared";
import { deliveryTypeLabel, ProofModal } from "@/components/sales/DeliveryProof";
import { printDocs, printManifest } from "@/components/sales/printDelivery";
import { DeliveryLocation } from "@/components/sales/DeliveryLocation";
import { deliveryClock, deliveryTime, DELIVERY_TIME_HINT } from "@/components/sales/deliveryTime";

/**
 * Menu Pengiriman (PBF): Siap Kirim → Kirim → konfirmasi diterima = Selesai. Foto bukti tidak wajib.
 * Tidak ada sopir: petugas Gudang / Picker bisa jadi pengantar, juga lewat "Ganti Pengantar".
 * Diambil pelanggan: nama pengambil. Sopir / Sales: "Sudah Diterima" + nama penerima dari HP. Ekspedisi: Admin isi satu resi untuk semua apotek.
 */

interface ShipRow {
  id: string; invoice_no: string; date: string; customer_id: string; customer_name: string; customer_address: string; customer_phone: string; customer_lat: number | null; customer_lng: number | null;
  status: string; total_amount: number; item_count: number; total_weight: number; weight_missing: number; actual_weight: number; is_printed: boolean; ship_group_id: string | null; group_no: string; group_waiting: number; sales_user_id: string | null; picked_up_at: string | null;
  delivery_type: string; delivery_method: string; delivery_courier: string; delivery_order_no: string; manifest_no: string; tracking_no: string;
  proof_urls: string; warehouse_shipped_at: string | null; delivery_start_at: string | null; delivery_end_at: string | null; shipped_by_name: string; received_date: string | null; received_by: string;
}
interface Bundle { key: string; rows: ShipRow[] }
type Tab = "ready" | "shipping" | "done";

const fmtDT = (s?: string | null) => (s ? new Date(s).toLocaleString("id-ID", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" }) : "-");
const idsOf = (rows: ShipRow[]) => rows.map((r) => r.id);
const uniq = (list: string[]) => Array.from(new Set(list.filter(Boolean)));
// Siap Kirim: nota gabungan = satu baris. Sesudah dikirim: satu kartu per kiriman ekspedisi / surat jalan.
const bundleKey = (r: ShipRow, t: Tab) => (t === "ready" ? r.ship_group_id || r.id : r.manifest_no || r.delivery_order_no || r.id);
const sumOf = (rows: ShipRow[], k: "total_weight" | "weight_missing") => rows.reduce((s, r) => s + (Number(r[k]) || 0), 0);
/** Berat satu kiriman; hasil timbang tersimpan per surat jalan, jadi dijumlah sekali per surat jalan. */
const weightOf = (rows: ShipRow[]) => ({
  total_weight: sumOf(rows, "total_weight"), weight_missing: sumOf(rows, "weight_missing"),
  actual_weight: Array.from(new Map(rows.map((r) => [r.delivery_order_no || r.id, Number(r.actual_weight) || 0])).values()).reduce((s, n) => s + n, 0),
});
interface Carrier { id: string; name: string; backup: boolean }
const useCarriers = (type: string, enabled: boolean) => useQuery<Carrier[]>({
  queryKey: ["delivery-drivers", type],
  queryFn: async () => (await api.get(`/fulfillment/drivers?type=${type}`)).data?.data || [],
  enabled,
});
/** Pilihan pengantar: sopir dulu, lalu petugas Gudang / Picker sebagai pengganti. */
function CarrierOptions({ list }: { list: Carrier[] }) {
  const main = list.filter((d) => !d.backup), backup = list.filter((d) => d.backup);
  const options = (l: Carrier[]) => l.map((d) => <option key={d.id} value={d.id}>{d.name}</option>);
  return <>{options(main)}{backup.length > 0 && <optgroup label="Petugas Gudang / Picker (pengganti)">{options(backup)}</optgroup>}</>;
}
const customersOf = (rows: ShipRow[]) => Array.from(new Map(rows.map((r) => [r.customer_id, r])).values());

const btn = "h-9 px-3 rounded-md border border-slate-300 bg-white inline-flex items-center gap-1.5 font-semibold text-slate-700 hover:bg-slate-50";
const btnMain = "h-9 px-4 rounded-md bg-emerald-600 text-white font-bold inline-flex items-center gap-1.5 hover:bg-emerald-700 disabled:opacity-50";
const input = "mt-1 w-full h-10 px-3 border border-slate-300 rounded-md text-sm bg-white focus:outline-none focus:border-emerald-500";

const TYPE_STYLE: Record<string, { icon: React.ElementType; tone: string }> = {
  DIAMBIL: { icon: Store, tone: "bg-amber-100 text-amber-800" },
  SOPIR: { icon: Truck, tone: "bg-sky-100 text-sky-800" },
  SALES: { icon: UserRound, tone: "bg-teal-100 text-teal-800" },
  EKSPEDISI: { icon: Package, tone: "bg-violet-100 text-violet-800" },
};

function TypeBadge({ type }: { type: string }) {
  const s = TYPE_STYLE[type] || { icon: Truck, tone: "bg-slate-100 text-slate-700" };
  return <span className={"inline-flex items-center gap-1 px-2 py-0.5 rounded font-semibold " + s.tone}><s.icon className="w-3.5 h-3.5" />{deliveryTypeLabel(type)}</span>;
}

export default function ShippingPage() {
  const qc = useQueryClient();
  const { user } = useAuthStore();
  const isGudang = user?.username?.toLowerCase() === "gudang" || !!user?.roles?.some((r: any) => String(typeof r === "string" ? r : r?.name || "").toUpperCase().includes("GUDANG"));
  // Sama dengan server: Admin = bukan Gudang, Checker, atau Sales
  const isAdmin = user?.username?.toLowerCase() !== "gudang" && !user?.roles?.some((r: any) => {
    const role = String(typeof r === "string" ? r : r?.name || "").toUpperCase();
    return role.includes("GUDANG") || role.includes("CHECKER") || (role.includes("SALES") && !role.includes("ADMIN"));
  });
  const [tab, setTab] = useState<Tab>("ready");
  const [picked, setPicked] = useState<string[]>([]);
  const [ship, setShip] = useState<ShipRow[] | null>(null);
  const [sent, setSent] = useState<{ message: string; rows: ShipRow[]; type: string } | null>(null);
  const [upload, setUpload] = useState<Bundle | null>(null);
  const [cancel, setCancel] = useState<Bundle | null>(null);
  const [swap, setSwap] = useState<Bundle | null>(null);
  const [proof, setProof] = useState<ShipRow | null>(null);
  const [flash, setFlash] = useState("");

  const list = (t: Tab) => ({
    queryKey: ["shipping-list", t],
    queryFn: async (): Promise<ShipRow[]> => (await api.get(`/fulfillment/shipping?tab=${t}`)).data?.data || [],
    refetchInterval: 20000,
  });
  const ready = useQuery(list("ready"));
  const shipping = useQuery(list("shipping"));
  const done = useQuery({ ...list("done"), enabled: tab === "done" });
  const cur = { ready, shipping, done }[tab];

  const refresh = () => {
    ["shipping-list", "fulfillment-queue", "sales-invoices", "sales-deliveries"].forEach((k) => qc.invalidateQueries({ queryKey: [k] }));
  };
  useEffect(() => {
    const h = () => qc.invalidateQueries({ queryKey: ["shipping-list"] });
    window.addEventListener("ff-web-event", h);
    return () => window.removeEventListener("ff-web-event", h);
  }, [qc]);

  const bundles = useMemo<Bundle[]>(() => {
    const m = new Map<string, Bundle>();
    for (const r of cur.data || []) {
      const key = bundleKey(r, tab);
      if (!m.has(key)) m.set(key, { key, rows: [] });
      m.get(key)!.rows.push(r);
    }
    return Array.from(m.values());
  }, [cur.data, tab]);

  const count = (t: Tab, rows?: ShipRow[]) => rows && new Set(rows.map((r) => bundleKey(r, t))).size;
  const canPick = (b: Bundle) => b.rows.every((r) => r.is_printed && !r.group_waiting);
  const pickable = tab === "ready" ? bundles.filter(canPick) : [];
  const chosen = pickable.filter((b) => picked.includes(b.key));
  const chosenRows = chosen.flatMap((b) => b.rows);
  const toggle = (k: string) => setPicked((p) => (p.includes(k) ? p.filter((x) => x !== k) : [...p, k]));

  const saved = (msg: string) => { setFlash(msg); refresh(); };
  const finish = (msg: string) => {
    setFlash(msg);
    setUpload(null);
    setCancel(null);
    setSwap(null);
    refresh();
  };

  return (
    <>
    <div className="p-4 space-y-3 text-xs">
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-lg font-bold text-slate-800">Pengiriman</h1>
        <button onClick={refresh} className={btn} title="Muat ulang"><RefreshCw className={"w-4 h-4 " + (cur.isFetching ? "animate-spin" : "")} /></button>
      </div>

      <div className="grid grid-cols-3 gap-2">
        {([["ready", "Siap Kirim", count("ready", ready.data)], ["shipping", "Dalam Pengiriman", count("shipping", shipping.data)], ["done", "Selesai", undefined]] as const).map(([k, t, n]) => (
          <button key={k} onClick={() => { setTab(k); setFlash(""); }}
            className={"min-h-11 px-2 rounded-lg border-2 font-bold text-sm " + (tab === k ? "border-emerald-600 bg-emerald-50 text-emerald-800" : "border-slate-200 bg-white text-slate-500 hover:border-slate-300")}>
            {t}{n !== undefined && <span className="ml-2 px-2 rounded-full bg-slate-200 text-slate-700 text-xs">{n}</span>}
          </button>
        ))}
      </div>

      {flash && (
        <div className="px-3 py-2 rounded-md border bg-emerald-50 border-emerald-200 text-emerald-800 flex justify-between text-sm">
          <span>{flash}</span><button onClick={() => setFlash("")}><X className="w-4 h-4" /></button>
        </div>
      )}
      {cur.isError && <div className="px-3 py-2 rounded-md border bg-rose-50 border-rose-200 text-rose-700">{ffErrMsg(cur.error)}</div>}
      {!cur.isError && bundles.length === 0 && (
        <div className="py-14 text-center text-slate-400 text-sm">
          {cur.isLoading ? "Memuat..." : { ready: "Tidak ada barang yang menunggu dikirim.", shipping: "Tidak ada barang di jalan.", done: "Belum ada pengiriman selesai dalam 30 hari." }[tab]}
        </div>
      )}

      {tab === "ready" && bundles.length > 0 && (
        <div className="bg-white border border-slate-200 rounded-lg divide-y divide-slate-100">
          <label className="flex items-center gap-3 px-3 py-2 text-slate-500 cursor-pointer">
            <input type="checkbox" className="w-5 h-5 accent-emerald-600" disabled={!pickable.length} checked={pickable.length > 0 && chosen.length === pickable.length}
              onChange={(e) => setPicked(e.target.checked ? pickable.map((b) => b.key) : [])} />
            Pilih semua
          </label>
          {bundles.map((b) => {
            const r = b.rows[0];
            const ok = canPick(b);
            const on = ok && picked.includes(b.key);
            return (
              <label key={b.key} className={"flex items-center gap-3 px-3 py-3 " + (ok ? "cursor-pointer " : "opacity-70 ") + (on ? "bg-emerald-50" : "hover:bg-slate-50")}>
                <input type="checkbox" className="w-5 h-5 accent-emerald-600 shrink-0" disabled={!ok} checked={on} onChange={() => toggle(b.key)} />
                <div className="flex-1 min-w-0">
                  <div className="font-bold text-sm text-slate-800">{r.customer_name}</div>
                  <div className="text-slate-500 truncate">{r.customer_address || "Alamat belum diisi"}</div>
                  <DeliveryLocation dest={r} canEdit={isAdmin || isGudang} onSaved={saved} />
                  <div className="text-slate-600 mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1">
                    <span>{b.rows.map((x) => x.invoice_no).join(", ")}</span>
                    {r.group_no && <span className="inline-flex items-center gap-1 px-1.5 rounded bg-fuchsia-100 text-fuchsia-800 font-semibold"><Layers className="w-3 h-3" />Digabung</span>}
                    {r.delivery_method?.toUpperCase() === "DIAMBIL" && <span className="px-1.5 rounded bg-amber-100 text-amber-800 font-semibold">Minta diambil</span>}
                    {!ok && <span className="px-1.5 rounded bg-rose-100 text-rose-700 font-semibold">{r.group_waiting ? `Menunggu ${r.group_waiting} nota gabungan lain` : "Faktur belum dicetak checker"}</span>}
                  </div>
                </div>
                <div className="text-right shrink-0">
                  <div className="font-semibold text-slate-800">{formatCurrency(b.rows.reduce((s, x) => s + Number(x.total_amount), 0))}</div>
                  <div className="text-slate-500">{b.rows.reduce((s, x) => s + Number(x.item_count), 0)} item</div>
                  <div className="text-slate-600"><WeightText total={sumOf(b.rows, "total_weight")} missing={sumOf(b.rows, "weight_missing")} /></div>
                </div>
              </label>
            );
          })}
        </div>
      )}

      {tab === "ready" && chosen.length > 0 && (
        <div className="sticky bottom-3 bg-slate-800 text-white rounded-lg px-4 py-3 flex items-center justify-between gap-3 shadow-lg">
          <span className="text-sm"><b>{customersOf(chosenRows).length} pelanggan</b> · {chosenRows.length} faktur dipilih · <WeightText total={sumOf(chosenRows, "total_weight")} missing={sumOf(chosenRows, "weight_missing")} className="[&_span]:text-amber-300" /></span>
          <button onClick={() => setShip(chosenRows)} className="h-11 px-6 rounded-md bg-emerald-500 hover:bg-emerald-400 font-bold text-sm inline-flex items-center gap-2"><Truck className="w-5 h-5" />Kirim</button>
        </div>
      )}

      {tab !== "ready" && (
        <div className="grid lg:grid-cols-2 gap-3">
          {bundles.map((b) => {
            const r = b.rows[0];
            const cargo = r.delivery_type === "EKSPEDISI";
            const custs = customersOf(b.rows);
            const managed = ["DIAMBIL", "SOPIR", "SALES", "EKSPEDISI"].includes(r.delivery_type);
            return (
              <div key={b.key} className="bg-white border border-slate-200 rounded-lg p-3 space-y-2.5">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="font-bold text-sm text-slate-800">{r.manifest_no ? `${r.delivery_courier} · ${custs.length} pelanggan` : r.customer_name}</div>
                    <div className="text-slate-500">{r.manifest_no || r.delivery_order_no}{["SOPIR", "SALES"].includes(r.delivery_type) ? ` · ${r.delivery_courier}` : ""} · {fmtDT(r.warehouse_shipped_at)}</div>
                  </div>
                  <TypeBadge type={r.delivery_type} />
                </div>
                {tab === "shipping" && !cargo && r.delivery_type !== "DIAMBIL" && (
                  <div className="text-slate-600">{r.customer_address || "Alamat belum diisi"} <DeliveryLocation dest={r} canEdit={isAdmin || isGudang} onSaved={saved} /></div>
                )}
                <DeliveryTimer row={r} />
                <div className="rounded bg-slate-50 px-2.5 py-1.5 space-y-1 text-slate-700">
                  {r.manifest_no
                    ? custs.map((c) => <div key={c.customer_id}><b>{c.customer_name}</b> · {b.rows.filter((x) => x.customer_id === c.customer_id).map((x) => x.invoice_no).join(", ")}</div>)
                    : b.rows.map((x) => x.invoice_no).join(", ")}
                </div>
                <div className="text-slate-600">Berat: <DocWeight doc={weightOf(b.rows)} /></div>
                {tab === "shipping" && b.rows.some((x) => x.status === "SELESAI") && <div className="text-emerald-700">Pelanggan sudah menekan Diterima di aplikasinya.</div>}
                {tab === "done" && <div className="text-slate-600">{cargo && r.tracking_no ? <>Resi <b>{r.tracking_no}</b></> : <>Diterima <b>{r.received_by || "-"}</b></>} · {fmtDT(r.received_date)}</div>}
                <div className="flex flex-wrap items-center gap-2">
                  {tab === "shipping" && managed && (cargo && !isAdmin
                    ? <span className="px-3 py-2 rounded-md bg-amber-50 text-amber-800 font-semibold">Menunggu Admin isi resi</span>
                    : isAdmin
                      ? <button onClick={() => setUpload(b)} className={btnMain}><CheckCircle2 className="w-4 h-4" />{cargo ? "Isi Resi" : "Sudah Diterima"}</button>
                      : <span className="px-3 py-2 rounded-md bg-sky-50 text-sky-800 font-semibold">{r.delivery_type === "SALES" ? "Menunggu konfirmasi sales" : r.picked_up_at ? `Diambil ${r.delivery_courier} ${fmtDT(r.picked_up_at)}, menunggu foto bukti` : `Menunggu ${r.delivery_courier} scan Ambil Barang`}</span>)}
                  {tab === "done" && r.proof_urls && <button onClick={() => setProof(r)} className={btnMain}><ImageIcon className="w-4 h-4" />Lihat Bukti</button>}
                  {tab === "done" && isAdmin && managed && <button onClick={() => setUpload(b)} className={btn}><Camera className="w-4 h-4" />{r.proof_urls ? "Ganti Foto" : "Tambah Foto"}</button>}
                  {tab === "done"
                    ? <button onClick={() => printDocs(idsOf(b.rows), "do")} className={btn}><Printer className="w-4 h-4" />Surat Jalan</button>
                    : <PrintButtons rows={b.rows} type={r.delivery_type} />}
                  {tab === "shipping" && r.delivery_type === "SOPIR" && (isAdmin || isGudang) && b.rows.every((x) => x.status === "DIKIRIM") && (
                    <button onClick={() => setSwap(b)} className={btn}><UserRound className="w-4 h-4" />Ganti Pengantar</button>
                  )}
                  {tab === "shipping" && managed && b.rows.every((x) => x.status === "DIKIRIM") && (
                    <button onClick={() => setCancel(b)} className="h-9 px-2 ml-auto inline-flex items-center gap-1 text-rose-600 font-semibold hover:underline"><Undo2 className="w-4 h-4" />Batal Kirim</button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}

    </div>

      {ship && <ShipModal rows={ship} onClose={() => setShip(null)} onDone={(message, type) => { setSent({ message, rows: ship, type }); setShip(null); setPicked([]); setFlash(""); refresh(); }} />}
      {sent && (
        <FfModal title="Berhasil" onClose={() => setSent(null)} footer={<button onClick={() => setSent(null)} className={btnMain}>Selesai</button>}>
          <div className="text-center py-2 space-y-2">
            <CheckCircle2 className="w-12 h-12 mx-auto text-emerald-600" />
            <div className="text-sm font-bold text-slate-800">{sent.message}</div>
            <div className="text-slate-500">
              {sent.type === "SOPIR" && "Cetak surat jalan 3 rangkap dan label box. Pengantar scan label box saat mengambil barang, lalu upload foto surat jalan bertanda tangan di apotek."}
              {sent.type === "SALES" && "Cetak surat jalan 3 rangkap untuk dibawa sales. Selesai setelah sales menekan Sudah Diterima di aplikasi Sales."}
              {sent.type === "EKSPEDISI" && "Cetak surat jalan dan daftar kiriman. Selesai setelah Admin mengisi nomor resi."}
            </div>
          </div>
          <div className="flex flex-wrap justify-center gap-2"><PrintButtons rows={sent.rows} type={sent.type} /></div>
        </FfModal>
      )}
      {upload && (tab === "done"
        ? <PhotoModal bundle={upload} onClose={() => setUpload(null)} onDone={finish} />
        : <UploadModal bundle={upload} onClose={() => setUpload(null)} onDone={finish} />)}
      {cancel && <CancelModal bundle={cancel} onClose={() => setCancel(null)} onDone={finish} />}
      {swap && <ReassignModal bundle={swap} onClose={() => setSwap(null)} onDone={finish} />}
      {proof && <ProofModal title={`Bukti ${proof.manifest_no || proof.delivery_order_no}`} urls={proof.proof_urls} onClose={() => setProof(null)} />}
    </>
  );
}

function PrintButtons({ rows, type }: { rows: ShipRow[]; type: string }) {
  return (
    <>
      <button onClick={() => printDocs(idsOf(rows), "do")} className={btn}><Printer className="w-4 h-4" />Surat Jalan</button>
      {type !== "DIAMBIL" && <button onClick={() => printDocs(idsOf(rows), "label")} className={btn}><Tag className="w-4 h-4" />Label</button>}
      {type === "EKSPEDISI" && <button onClick={() => printManifest(idsOf(rows))} className={btn}><Printer className="w-4 h-4" />Daftar Kiriman</button>}
    </>
  );
}

/** Pilih foto: kamera di HP, file di komputer. */
function PhotoInput({ files, onChange, label }: { files: File[]; onChange: (f: File[]) => void; label: string }) {
  const previews = useMemo(() => files.map((f) => ({ name: f.name, url: f.type.startsWith("image/") ? URL.createObjectURL(f) : "" })), [files]);
  useEffect(() => () => previews.forEach((p) => p.url && URL.revokeObjectURL(p.url)), [previews]);
  return (
    <div>
      <label className="flex flex-col items-center justify-center gap-1 h-24 rounded-lg border-2 border-dashed border-slate-300 bg-slate-50 cursor-pointer hover:border-emerald-500 text-slate-600">
        <Camera className="w-6 h-6" />
        <span className="font-bold text-sm">{files.length ? "Tambah foto" : label}</span>
        <input type="file" accept="image/jpeg,image/png,image/webp,application/pdf" multiple className="sr-only"
          onChange={(e) => { onChange([...files, ...Array.from(e.target.files || [])].slice(0, 5)); e.target.value = ""; }} />
      </label>
      {files.length > 0 && (
        <div className="flex flex-wrap gap-2 mt-2">
          {previews.map((p, i) => (
            <div key={i} className="relative w-20 h-20 rounded border border-slate-200 overflow-hidden bg-white flex items-center justify-center">
              {p.url ? <img src={p.url} alt={p.name} className="w-full h-full object-cover" /> : <span className="p-1 text-[10px] break-all">{p.name}</span>}
              <button type="button" onClick={() => onChange(files.filter((_, j) => j !== i))} className="absolute top-0.5 right-0.5 bg-black/60 text-white rounded-full p-0.5" title="Hapus foto"><X className="w-3.5 h-3.5" /></button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

const postForm = (url: string, data: object, files: File[]) => {
  const fd = new FormData();
  fd.append("data", JSON.stringify(data));
  files.forEach((f) => fd.append("files", f));
  return api.post(url, fd, { headers: { "Content-Type": "multipart/form-data" } });
};

const ErrBox = ({ text }: { text: string }) => (text ? <div className="px-3 py-2 rounded-md bg-rose-50 border border-rose-200 text-rose-700 font-semibold">{text}</div> : null);

function ShipModal({ rows, onClose, onDone }: { rows: ShipRow[]; onClose: () => void; onDone: (msg: string, type: string) => void }) {
  const custs = customersOf(rows);
  const single = custs.length === 1;
  const [type, setType] = useState(single && rows.every((r) => r.delivery_method?.toUpperCase() === "DIAMBIL") ? "DIAMBIL" : "");
  const [scanned, setScanned] = useState<string[]>([]);
  const [driver, setDriver] = useState("");
  const [name, setName] = useState(""); // pengambil / nama sopir atau sales tanpa akun / ekspedisi
  const [files, setFiles] = useState<File[]>([]);
  const [weights, setWeights] = useState<Record<string, string>>({}); // berat timbang (kg) per pelanggan
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const carried = type === "SOPIR" || type === "SALES";
  const who = type === "SALES" ? "sales" : "pengantar";
  const { data: drivers = [], isSuccess: driversLoaded } = useCarriers(type, carried);
  // Dibawa Sales: pilih awal sales pada nota (bila semua nota dari sales yang sama dan punya akun)
  const noteSales = uniq(rows.map((r) => r.sales_user_id || ""));
  const defaultSales = noteSales.length === 1 && rows.every((r) => r.sales_user_id) ? noteSales[0] : "";
  useEffect(() => {
    if (type === "SALES" && !driver && defaultSales && drivers.some((d) => d.id === defaultSales)) setDriver(defaultSales);
  }, [type, drivers, driver, defaultSales]);
  const { data: cargoNames = [] } = useQuery<string[]>({
    queryKey: ["shipping-list", "cargo-names"],
    queryFn: async () => {
      const [done, setting] = await Promise.all([api.get("/fulfillment/shipping?tab=done"), api.get("/fulfillment/settings")]);
      const used = ((done.data?.data || []) as ShipRow[]).filter((r) => r.delivery_type === "EKSPEDISI").map((r) => r.delivery_courier);
      const saved = ((setting.data?.data?.fleet || []) as string[]).filter((f) => !/internal|diambil|^ekspedisi/i.test(f));
      return uniq([...used, ...saved]);
    },
  });
  const noDriver = driversLoaded && drivers.length === 0;
  const typedDriver = driver === "__other" || noDriver;
  const invoices = rows.map((r) => r.invoice_no);
  const allScanned = invoices.every((i) => scanned.includes(i));
  const pick = (t: string) => { setType(t); setName(""); setDriver(""); setErr(""); };

  const submit = async () => {
    if (!allScanned) return setErr("Scan barcode semua faktur dulu.");
    if (!type) return setErr("Pilih cara kirim.");
    if (type === "DIAMBIL" && !name.trim()) return setErr("Isi nama pengambil.");
    if (carried && !(typedDriver ? name.trim() : driver)) return setErr(`Pilih ${who}.`);
    if (type === "EKSPEDISI" && !name.trim()) return setErr("Isi nama ekspedisi.");
    setErr("");
    setBusy(true);
    try {
      const data = {
        sale_ids: idsOf(rows), delivery_type: type, scanned_invoices: scanned,
        driver_id: carried && !typedDriver ? driver : null,
        courier: type === "DIAMBIL" ? "" : name.trim(),
        received_by: type === "DIAMBIL" ? name.trim() : "",
        weights: custs.flatMap((c) => { const kg = weighKg(weights[c.customer_id] || ""); return kg ? [{ customer_id: c.customer_id, kg }] : []; }),
      };
      const res = type === "DIAMBIL" && files.length ? await postForm("/fulfillment/ship", data, files) : await api.post("/fulfillment/ship", data);
      onDone(res.data?.message || "Barang dikirim", type);
    } catch (e) {
      setErr(ffErrMsg(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <FfModal title={single ? `Kirim ke ${custs[0].customer_name}` : `Kirim ke ${custs.length} pelanggan`} onClose={onClose}
      footer={<>
        <button onClick={onClose} className={btn}>Tutup</button>
        <button onClick={submit} disabled={busy} className={btnMain}>{busy ? "Menyimpan..." : type === "DIAMBIL" ? "Serahkan & Selesai" : "Kirim"}</button>
      </>}>
      <FakturScanBox invoices={invoices} scanned={scanned} onChange={setScanned} />
      <div>
        <div className="font-bold text-sm mb-1.5">Cara kirim</div>
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
          {([["EKSPEDISI", "Dikirim ke Ekspedisi"], ["SOPIR", "Dikirim ke Pelanggan"], ["SALES", "Dibawa Sales"], ["DIAMBIL", "Diambil Pelanggan"]] as const).map(([v, t]) => {
            const Icon = TYPE_STYLE[v].icon;
            const off = v === "DIAMBIL" && !single;
            return (
              <button key={v} type="button" disabled={off} title={off ? "Hanya untuk satu pelanggan" : ""} onClick={() => pick(v)}
                className={"min-h-20 p-2 rounded-lg border-2 font-bold flex flex-col items-center justify-center gap-1.5 disabled:opacity-40 " + (type === v ? "border-emerald-600 bg-emerald-50 text-emerald-800" : "border-slate-200 text-slate-600 hover:border-slate-400")}>
                <Icon className="w-6 h-6" /><span className="text-center leading-tight">{t}{v === "SOPIR" && <span className="block text-[10px] font-normal">sopir / petugas gudang</span>}</span>
              </button>
            );
          })}
        </div>
      </div>
      {type === "DIAMBIL" && (
        <>
          <label className="block font-semibold">Nama pengambil<input className={input} value={name} maxLength={100} onChange={(e) => setName(e.target.value)} /></label>
          <PhotoInput files={files} onChange={setFiles} label="Foto (tidak wajib)" />
        </>
      )}
      {carried && (
        <>
          {!noDriver && (
            <label className="block font-semibold">{type === "SALES" ? "Sales" : "Pengantar"}
              <select className={input} value={driver} onChange={(e) => { setDriver(e.target.value); setName(""); }}>
                <option value="">Pilih {who}</option>
                <CarrierOptions list={drivers} />
                <option value="__other">Lainnya (ketik nama)</option>
              </select>
            </label>
          )}
          {typedDriver && (
            <>
              <label className="block font-semibold">Nama {who}<input className={input} value={name} maxLength={100} onChange={(e) => setName(e.target.value)} /></label>
              <p className="text-slate-500">{type === "SALES"
                ? "Sales tanpa akun tidak bisa konfirmasi dari HP, jadi Admin yang menekan Sudah Diterima. Buat akunnya di Pengaturan → Pengguna dengan role Sales."
                : "Pengantar tanpa akun tidak bisa konfirmasi dari HP, jadi Admin yang menekan Sudah Diterima. Buat akunnya di Pengaturan → Pengguna dengan role Sopir atau Gudang."}</p>
            </>
          )}
        </>
      )}
      {type === "EKSPEDISI" && (
        <label className="block font-semibold">Nama ekspedisi
          <input className={input} list="cargo-names" value={name} maxLength={100} onChange={(e) => setName(e.target.value)} />
          <datalist id="cargo-names">{cargoNames.map((n) => <option key={n} value={n} />)}</datalist>
        </label>
      )}
      {type && custs.map((c) => {
        const own = rows.filter((r) => r.customer_id === c.customer_id);
        return <WeighInput key={c.customer_id} label={single ? "Berat hasil timbang (kg)" : `Berat timbang ${c.customer_name} (kg)`} value={weights[c.customer_id] || ""}
          onChange={(v) => setWeights((w) => ({ ...w, [c.customer_id]: v }))} expected={sumOf(own, "total_weight")} missing={sumOf(own, "weight_missing")} />;
      })}
      <ErrBox text={err} />
    </FfModal>
  );
}

function UploadModal({ bundle, onClose, onDone }: { bundle: Bundle; onClose: () => void; onDone: (m: string) => void }) {
  const r = bundle.rows[0];
  const cargo = r.delivery_type === "EKSPEDISI";
  const driver = r.delivery_type === "SOPIR"; // bukti = foto surat jalan, nama penerima tidak wajib
  const [tracking, setTracking] = useState(r.tracking_no || "");
  const [receiver, setReceiver] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    if (cargo && !tracking.trim()) return setErr("Isi nomor resi.");
    if (!cargo && !driver && !receiver.trim()) return setErr("Isi nama penerima.");
    if (driver && !files.length) return setErr("Pilih foto surat jalan yang sudah ditandatangani.");
    setErr("");
    setBusy(true);
    try {
      const data = { delivery_no: r.delivery_order_no, tracking_no: tracking.trim(), received_by: receiver.trim() };
      const res = files.length ? await postForm("/fulfillment/ship/proof", data, files) : await api.post("/fulfillment/ship/proof", data);
      onDone(res.data?.message || "Selesai");
    } catch (e) {
      setErr(ffErrMsg(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <FfModal title={cargo ? `Resi ${r.delivery_courier}` : `Sudah diterima ${r.customer_name}`} onClose={onClose}
      footer={<><button onClick={onClose} className={btn}>Tutup</button><button onClick={submit} disabled={busy} className={btnMain}>{busy ? "Menyimpan..." : "Simpan & Selesai"}</button></>}>
      {cargo
        ? <>
          <p className="text-slate-600">Satu resi untuk {customersOf(bundle.rows).length} pelanggan, {bundle.rows.length} faktur.</p>
          <label className="block font-semibold">Nomor resi<input autoFocus className={input} value={tracking} maxLength={100} onChange={(e) => setTracking(e.target.value)} /></label>
        </>
        : <label className="block font-semibold">Nama penerima di apotek{driver ? " (tidak wajib)" : ""}<input autoFocus className={input} value={receiver} maxLength={100} onChange={(e) => setReceiver(e.target.value)} /></label>}
      <PhotoInput files={files} onChange={setFiles} label={driver ? "Foto surat jalan bertanda tangan" : "Foto (tidak wajib)"} />
      <ErrBox text={err} />
    </FfModal>
  );
}

/** Admin: tambah / ganti foto bukti pengiriman yang sudah Selesai. */
function PhotoModal({ bundle, onClose, onDone }: { bundle: Bundle; onClose: () => void; onDone: (m: string) => void }) {
  const r = bundle.rows[0];
  const [files, setFiles] = useState<File[]>([]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    if (!files.length) return setErr("Pilih fotonya dulu.");
    setBusy(true);
    try {
      const res = await postForm("/fulfillment/ship/proof", { delivery_no: r.delivery_order_no }, files);
      onDone(res.data?.message || "Foto tersimpan");
    } catch (e) {
      setErr(ffErrMsg(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <FfModal title={`Foto bukti ${r.manifest_no || r.delivery_order_no}`} onClose={onClose}
      footer={<><button onClick={onClose} className={btn}>Tutup</button><button onClick={submit} disabled={busy} className={btnMain}>{busy ? "Mengupload..." : "Simpan Foto"}</button></>}>
      {r.proof_urls && <p className="text-slate-600">Foto lama diganti dengan foto baru.</p>}
      <PhotoInput files={files} onChange={setFiles} label="Pilih foto" />
      <ErrBox text={err} />
    </FfModal>
  );
}

function CancelModal({ bundle, onClose, onDone }: { bundle: Bundle; onClose: () => void; onDone: (m: string) => void }) {
  const [reason, setReason] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    if (!reason.trim()) return setErr("Isi alasannya.");
    setBusy(true);
    try {
      const res = await api.post("/fulfillment/ship/cancel", { delivery_no: bundle.rows[0].delivery_order_no, reason: reason.trim() });
      onDone(res.data?.message || "Kembali ke Siap Kirim");
    } catch (e) {
      setErr(ffErrMsg(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <FfModal title="Batal Kirim" onClose={onClose}
      footer={<><button onClick={onClose} className={btn}>Tutup</button><button onClick={submit} disabled={busy} className="h-9 px-4 rounded-md bg-rose-600 text-white font-bold hover:bg-rose-700 disabled:opacity-50">{busy ? "Menyimpan..." : "Batal Kirim"}</button></>}>
      <p className="text-sm text-slate-700">{bundle.rows.map((r) => r.invoice_no).join(", ")} kembali ke <b>Siap Kirim</b> dan bisa dikirim ulang.</p>
      <label className="block font-semibold">Alasan<input autoFocus className={input} value={reason} maxLength={255} placeholder="Contoh: apotek tutup" onChange={(e) => setReason(e.target.value)} /></label>
      <ErrBox text={err} />
    </FfModal>
  );
}

function ReassignModal({ bundle, onClose, onDone }: { bundle: Bundle; onClose: () => void; onDone: (m: string) => void }) {
  const r = bundle.rows[0];
  const { data: carriers = [] } = useCarriers("SOPIR", true);
  const [driver, setDriver] = useState("");
  const [reason, setReason] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    if (!driver) return setErr("Pilih pengantar baru.");
    if (!reason.trim()) return setErr("Isi alasannya.");
    setBusy(true);
    try {
      const res = await api.post("/fulfillment/ship/reassign", { delivery_no: r.delivery_order_no, driver_id: driver, reason: reason.trim() });
      onDone(res.data?.message || "Pengantar diganti");
    } catch (e) {
      setErr(ffErrMsg(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <FfModal title={`Ganti pengantar ${r.customer_name}`} onClose={onClose}
      footer={<><button onClick={onClose} className={btn}>Tutup</button><button onClick={submit} disabled={busy} className={btnMain}>{busy ? "Menyimpan..." : "Ganti Pengantar"}</button></>}>
      <p className="text-sm text-slate-700">Sekarang: <b>{r.delivery_courier}</b>. Surat jalan {r.delivery_order_no} tetap dipakai.{r.picked_up_at ? " Barang sudah diambil, jadi pengantar baru harus scan Ambil Barang lagi." : ""}</p>
      <label className="block font-semibold">Pengantar baru
        <select className={input} value={driver} onChange={(e) => setDriver(e.target.value)}>
          <option value="">Pilih pengantar</option>
          <CarrierOptions list={carriers} />
        </select>
      </label>
      <label className="block font-semibold">Alasan<input className={input} value={reason} maxLength={255} placeholder="Contoh: sopir tidak masuk" onChange={(e) => setReason(e.target.value)} /></label>
      <ErrBox text={err} />
    </FfModal>
  );
}

/** Waktu pengiriman di kartu: berjalan (biru, diperbarui tiap 30 detik) atau total waktu bila sudah selesai. */
function DeliveryTimer({ row }: { row: ShipRow }) {
  const [now, setNow] = React.useState(() => Date.now());
  const t = deliveryTime(row, now);
  React.useEffect(() => {
    if (!t.running) return;
    const id = setInterval(() => setNow(Date.now()), 30000);
    return () => clearInterval(id);
  }, [t.running]);
  if (t.text === "-") return null;
  const cls = t.running ? "bg-sky-50 text-sky-800" : t.waiting ? "bg-amber-50 text-amber-800" : "bg-emerald-50 text-emerald-800";
  const label = t.waiting ? t.text : t.running ? `Waktu pengiriman: ${t.text} (berjalan)` : row.delivery_type === "DIAMBIL" ? "Diserahkan langsung" : `Waktu pengiriman: ${t.text}`;
  return <div title={DELIVERY_TIME_HINT} className={`inline-flex items-center gap-1.5 rounded px-2 py-1 font-semibold ${cls}`}>⏱ {label}{deliveryClock(row) && <span className="font-normal">{deliveryClock(row)}</span>}</div>;
}
