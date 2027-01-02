"use client";

import React, { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Loader2, Save, ShieldCheck, X } from "lucide-react";
import { api, formatCurrency } from "@/lib/api";

interface HargaJualModalProps {
  isOpen: boolean;
  onClose: () => void;
  productId: string;
  productName: string;
  unitId?: string;
  unitName?: string;
  purchasePrice: number;
  currentSellingPrice?: number;
  onSaved: (sellingPrice: number, markupPercent: number) => void;
}

interface TierRow {
  tier_index: number;
  label: string;
  pct: string;
  price: string;
}

const TIER_LABELS: Record<number, string> = {
  1: "Harga 1 (Utama / Kasir)",
  2: "Harga 2 (Grosir)",
  3: "Harga 3 (Member / Reseller)",
  4: "Harga 4",
  5: "Harga 5",
  6: "Harga 6",
};

const calcPct = (cost: number, price: number) =>
  cost > 0 && price > 0 ? Math.round(((price - cost) / cost) * 10000) / 100 : 0;

export const HargaJualModal: React.FC<HargaJualModalProps> = ({
  isOpen,
  onClose,
  productId,
  productName,
  unitId = "",
  unitName = "",
  purchasePrice,
  currentSellingPrice = 0,
  onSaved,
}) => {
  const queryClient = useQueryClient();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [costBasis, setCostBasis] = useState<number>(purchasePrice || 0);
  const [existingPrice, setExistingPrice] = useState<number>(currentSellingPrice || 0);
  const [existingPct, setExistingPct] = useState<number>(0);
  const [initialTiers, setInitialTiers] = useState<Record<number, { price: number; pct: number }>>({});
  const [tiers, setTiers] = useState<TierRow[]>([]);

  useEffect(() => {
    if (!isOpen || !productId) return;
    let cancelled = false;
    setLoading(true);
    api
      .get(`/products/${productId}`)
      .then((res) => {
        if (cancelled) return;
        const p = res.data?.data || {};
        const isBase = !unitId || unitId === p.base_unit_id;
        const conv = !isBase
          ? (p.conversions || []).find((c: any) => c.from_unit_id === unitId)
          : null;
        const mult = conv && Number(conv.multiplier) > 1 ? Number(conv.multiplier) : 1;
        const baseCost =
          Number(purchasePrice) > 0 ? Number(purchasePrice) : Number(p.purchase_price || 0) * mult;
        const targetUnitId = unitId || p.base_unit_id || "";
        const curPrice = conv ? Number(conv.selling_price || 0) : Number(p.selling_price || 0);
        const curPct = conv ? Number(conv.markup_percent || 0) : Number(p.markup_percent || 0);

        const levelPrices = (p.prices || []).filter(
          (pr: any) => pr.unit_id === targetUnitId && (!pr.price_type || pr.price_type === "LEVEL")
        );
        const byTier: Record<number, { price: number; pct: number }> = {};
        for (const lp of levelPrices) {
          const ti = Number(lp.tier_index || 1);
          const prVal = Number(lp.price || 0);
          const pcVal = Number(lp.markup_percent || 0) || calcPct(baseCost, prVal);
          byTier[ti] = { price: prVal, pct: pcVal };
        }
        if (!byTier[1] || (byTier[1].price === 0 && curPrice > 0)) {
          byTier[1] = {
            price: curPrice,
            pct: curPct > 0 ? curPct : calcPct(baseCost, curPrice),
          };
        }

        const built: TierRow[] = [1, 2, 3, 4, 5, 6].map((ti) => {
          const row = byTier[ti] || { price: 0, pct: 0 };
          return {
            tier_index: ti,
            label: TIER_LABELS[ti] || `Harga ${ti}`,
            pct: row.pct > 0 ? String(row.pct) : "0",
            price: row.price > 0 ? String(row.price) : "0",
          };
        });

        setCostBasis(baseCost);
        setExistingPrice(byTier[1].price);
        setExistingPct(byTier[1].pct);
        setInitialTiers(byTier);
        setTiers(built);
      })
      .catch(() => {
        if (cancelled) return;
        const baseCost = Number(purchasePrice) || 0;
        const pct = calcPct(baseCost, currentSellingPrice || 0);
        setCostBasis(baseCost);
        setExistingPrice(currentSellingPrice || 0);
        setExistingPct(pct);
        setInitialTiers({ 1: { price: currentSellingPrice || 0, pct } });
        setTiers(
          [1, 2, 3, 4, 5, 6].map((ti) => ({
            tier_index: ti,
            label: TIER_LABELS[ti] || `Harga ${ti}`,
            pct: ti === 1 && pct > 0 ? String(pct) : "0",
            price: ti === 1 && currentSellingPrice > 0 ? String(currentSellingPrice) : "0",
          }))
        );
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [isOpen, productId, unitId, purchasePrice, currentSellingPrice]);

  if (!isOpen) return null;

  const tier1 = tiers[0];
  const numPrice1 = Math.max(0, Number(tier1?.price) || 0);
  const numPct1 = Math.max(0, Number(tier1?.pct) || 0);
  const alreadyConfigured = existingPrice > 0 && existingPct > 0;
  const hasChanged = tiers.some((t) => {
    const old = initialTiers[t.tier_index] || { price: 0, pct: 0 };
    const np = Math.max(0, Number(t.price) || 0);
    const nm = Math.max(0, Number(t.pct) || 0);
    return Math.abs(np - old.price) >= 0.01 || Math.abs(nm - old.pct) >= 0.01;
  });

  const handleTierPctChange = (tierIndex: number, val: string) => {
    const pct = parseFloat(val);
    setTiers((prev) =>
      prev.map((t) => {
        if (t.tier_index !== tierIndex) return t;
        const nextPrice =
          !Number.isNaN(pct) && pct >= 0 && costBasis > 0
            ? String(Math.round(costBasis * (1 + pct / 100)))
            : t.price;
        return { ...t, pct: val, price: nextPrice };
      })
    );
  };

  const handleTierPriceChange = (tierIndex: number, val: string) => {
    const pr = parseFloat(val);
    setTiers((prev) =>
      prev.map((t) => {
        if (t.tier_index !== tierIndex) return t;
        const nextPct =
          !Number.isNaN(pr) && pr >= 0 && costBasis > 0
            ? String(calcPct(costBasis, pr))
            : t.pct;
        return { ...t, price: val, pct: nextPct };
      })
    );
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (saving) return;
    setSaving(true);
    try {
      await api.patch(`/products/${productId}/selling-price`, {
        unit_id: unitId || "",
        markup_percent: numPct1,
        selling_price: numPrice1,
        tiers: tiers.map((t) => ({
          tier_index: t.tier_index,
          markup_percent: Math.max(0, Number(t.pct) || 0),
          price: Math.max(0, Number(t.price) || 0),
        })),
      });
      queryClient.invalidateQueries({ queryKey: ["products"] });
      queryClient.invalidateQueries({ queryKey: ["product-unit-options"] });
      onSaved(numPrice1, numPct1);
      onClose();
    } catch (err: any) {
      const msg = err?.response?.data?.message || err?.message || "Gagal menyimpan harga jual";
      if (err?.response?.status !== 428) {
        alert(msg);
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-black/40 backdrop-blur-2xs flex items-center justify-center p-4">
      <form
        onSubmit={handleSave}
        className="bg-white rounded-xl shadow-2xl border border-slate-200 p-4 max-w-lg w-full space-y-3 text-xs"
      >
        <div className="flex items-center justify-between border-b border-slate-200 pb-2">
          <div>
            <h3 className="font-bold text-slate-800 text-sm">Atur Harga Jual &amp; Persentase</h3>
            <p className="text-[11px] text-slate-500">
              {productName} {unitName ? `(${unitName})` : ""}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="text-slate-400 hover:text-slate-600 p-1 rounded"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        {loading ? (
          <div className="py-8 flex items-center justify-center gap-2 text-slate-500">
            <Loader2 className="w-4 h-4 animate-spin" />
            <span>Memuat data harga item...</span>
          </div>
        ) : (
          <>
            <div className="grid grid-cols-2 gap-2 bg-slate-50 border border-slate-200 rounded px-3 py-2">
              <div>
                <span className="text-[10px] text-slate-500 block">Harga Beli / Pokok</span>
                <span className="font-mono font-bold text-slate-800">
                  {formatCurrency(costBasis)}
                </span>
              </div>
              <div className="text-right">
                <span className="text-[10px] text-slate-500 block">Harga Jual Utama Saat Ini</span>
                <span className="font-mono font-bold text-emerald-700">
                  {formatCurrency(existingPrice)} ({existingPct}%)
                </span>
              </div>
            </div>

            <div className="border border-slate-200 rounded-lg overflow-hidden">
              <table className="w-full text-left text-xs border-collapse">
                <thead className="bg-slate-100 border-b border-slate-200 font-semibold text-slate-700">
                  <tr>
                    <th className="py-1.5 px-2.5">Level</th>
                    <th className="py-1.5 px-2.5 text-center w-28">Persentase (%)</th>
                    <th className="py-1.5 px-2.5 text-right w-36">Harga Jual (Rp)</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {tiers.map((t) => (
                    <tr key={t.tier_index} className={t.tier_index === 1 ? "bg-emerald-50/40" : "hover:bg-slate-50"}>
                      <td className={`py-1.5 px-2.5 ${t.tier_index === 1 ? "font-semibold text-slate-900" : "text-slate-700"}`}>
                        {t.label}
                      </td>
                      <td className="py-1 px-2">
                        <input
                          type="number"
                          min={0}
                          step="any"
                          value={t.pct}
                          onChange={(e) => handleTierPctChange(t.tier_index, e.target.value)}
                          onFocus={(e) => e.target.select()}
                          className="w-full h-7 px-2 border border-slate-300 rounded font-mono text-right bg-white focus:outline-none focus:border-emerald-500"
                        />
                      </td>
                      <td className="py-1 px-2">
                        <input
                          type="number"
                          min={0}
                          step="any"
                          autoFocus={t.tier_index === 1}
                          value={t.price}
                          onChange={(e) => handleTierPriceChange(t.tier_index, e.target.value)}
                          onFocus={(e) => e.target.select()}
                          className={`w-full h-7 px-2 border border-slate-300 rounded font-mono text-right bg-white focus:outline-none focus:border-emerald-500 ${
                            t.tier_index === 1 ? "font-bold text-emerald-700" : "text-slate-800"
                          }`}
                        />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            {alreadyConfigured && hasChanged ? (
              <div className="flex items-start gap-1.5 rounded border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-800">
                <ShieldCheck className="w-4 h-4 shrink-0 mt-0.5 text-amber-600" />
                <span>
                  Harga jual &amp; persentase sudah ada. Perubahan oleh selain SuperAdmin akan
                  mengirim verifikasi WhatsApp ke SuperAdmin.
                </span>
              </div>
            ) : !alreadyConfigured ? (
              <div className="rounded border border-emerald-200 bg-emerald-50 px-2.5 py-1.5 text-[11px] text-emerald-800">
                Harga jual / persentase belum lengkap — dapat langsung disimpan tanpa verifikasi WA.
              </div>
            ) : null}
          </>
        )}

        <div className="flex justify-end gap-2 pt-1">
          <button
            type="button"
            onClick={onClose}
            className="px-3.5 py-1.5 border border-slate-300 rounded font-medium text-xs text-slate-700 hover:bg-slate-50"
          >
            Tutup
          </button>
          <button
            type="submit"
            disabled={loading || saving}
            className="px-4 py-1.5 bg-emerald-600 hover:bg-emerald-700 text-white rounded font-semibold text-xs inline-flex items-center gap-1.5 disabled:opacity-50"
          >
            <Save className="w-3.5 h-3.5" />
            <span>{saving ? "Menyimpan..." : "Simpan Harga Jual"}</span>
          </button>
        </div>
      </form>
    </div>
  );
};
