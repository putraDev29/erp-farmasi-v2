import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../config/app_theme.dart';
import '../../models/purchase_model.dart';
import '../../services/warehouse_service.dart';
import '../../widgets/status_badge.dart';
import '../../widgets/weight.dart';

/// Verifikasi Gudang (pembelian): gudang tidak mengubah data faktur; isian satu-satunya berat hasil timbang (boleh kosong).
/// Data dokumen, qty, batch & ED diinput Admin; gudang hanya mencocokkan fisik barang
/// dengan data tersebut, mencentang tiap item, lalu menekan Verifikasi.
class PurchaseReceiveDetailScreen extends StatefulWidget {
  final PurchaseModel purchase;

  const PurchaseReceiveDetailScreen({super.key, required this.purchase});

  @override
  State<PurchaseReceiveDetailScreen> createState() => _PurchaseReceiveDetailScreenState();
}

class _PurchaseReceiveDetailScreenState extends State<PurchaseReceiveDetailScreen> {
  late final List<bool> _ok = List.filled(widget.purchase.items.length, false);
  bool _busy = false;
  final _weighed = TextEditingController();

  @override
  void dispose() {
    _weighed.dispose();
    super.dispose();
  }

  PurchaseModel get p => widget.purchase;
  bool get _editable => p.isWaitingReceipt;
  int get _checked => _ok.where((v) => v).length;
  bool get _allChecked => _ok.isNotEmpty && _checked == _ok.length;

  String _q(double v) => v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toStringAsFixed(2);
  String _ed(String s) {
    if (s.isEmpty) return '-';
    final d = DateTime.tryParse(s);
    if (d == null) return s;
    return '${d.day.toString().padLeft(2, '0')}/${d.month.toString().padLeft(2, '0')}/${d.year}';
  }

  Future<void> _verify() async {
    if (!_allChecked) return;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
        title: const Text('Verifikasi barang?', style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
        content: Text(
          'Semua ${p.items.length} item fisik dari ${p.supplierName} sudah sesuai dengan data faktur.\n\nFaktur diteruskan ke Admin untuk persetujuan.',
          style: const TextStyle(fontSize: 13, height: 1.35),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Periksa Lagi')),
          ElevatedButton(
            style: ElevatedButton.styleFrom(backgroundColor: AppTheme.success, foregroundColor: Colors.white),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('Ya, Verifikasi'),
          ),
        ],
      ),
    );
    if (ok != true) return;
    await _send(notes: '');
  }

  /// Ada selisih: gudang tidak mengubah data, hanya melapor ke Admin.
  Future<void> _reportIssue() async {
    final c = TextEditingController();
    final note = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(18))),
      builder: (ctx) => Padding(
        padding: EdgeInsets.fromLTRB(18, 16, 18, 18 + MediaQuery.of(ctx).viewInsets.bottom),
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          const Text('Laporkan Ketidaksesuaian', style: TextStyle(fontSize: 17, fontWeight: FontWeight.bold)),
          const SizedBox(height: 4),
          const Text('Tulis item yang tidak sesuai (qty kurang, batch / ED beda, rusak). Admin yang memperbaiki data.',
              style: TextStyle(color: AppTheme.textSecondary, fontSize: 12.5)),
          const SizedBox(height: 12),
          Wrap(spacing: 6, runSpacing: 6, children: [
            for (final r in const ['Qty kurang', 'Batch beda', 'ED beda', 'Barang rusak', 'Barang tidak ada'])
              ActionChip(label: Text(r), onPressed: () => c.text = c.text.isEmpty ? r : '${c.text}, $r'),
          ]),
          const SizedBox(height: 10),
          TextField(
            controller: c,
            autofocus: true,
            maxLines: 3,
            decoration: InputDecoration(hintText: 'Contoh: ABBOCATH 24G datang 45 pcs, faktur 50', border: OutlineInputBorder(borderRadius: BorderRadius.circular(12))),
          ),
          const SizedBox(height: 12),
          SizedBox(
            height: 50,
            child: ElevatedButton(
              style: ElevatedButton.styleFrom(backgroundColor: AppTheme.warning, foregroundColor: Colors.white),
              onPressed: () => Navigator.pop(ctx, c.text.trim()),
              child: const Text('KIRIM KE ADMIN', style: TextStyle(fontWeight: FontWeight.bold)),
            ),
          ),
        ]),
      ),
    );
    if (note == null || note.isEmpty) return;
    await _send(notes: 'TIDAK SESUAI: $note');
  }

  Future<void> _send({required String notes}) async {
    setState(() => _busy = true);
    try {
      // items kosong = hanya verifikasi; data faktur (input Admin) tidak diubah
      await WarehouseService.receivePurchaseGoods(purchaseId: p.id, notes: notes, items: const [], actualWeightKg: parseKg(_weighed.text));
      if (!mounted) return;
      HapticFeedback.mediumImpact();
      await showDialog(
        context: context,
        barrierDismissible: false,
        builder: (ctx) => AlertDialog(
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
          icon: Icon(notes.isEmpty ? Icons.check_circle_rounded : Icons.report_rounded, color: notes.isEmpty ? AppTheme.success : AppTheme.warning, size: 48),
          title: Text(notes.isEmpty ? 'Barang terverifikasi' : 'Laporan terkirim', style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
          content: Text(
            notes.isEmpty ? 'Faktur diteruskan ke Admin untuk persetujuan.' : 'Admin menerima catatan ketidaksesuaian dan memperbaiki data faktur.',
            style: const TextStyle(fontSize: 13),
          ),
          actions: [
            ElevatedButton(
              style: ElevatedButton.styleFrom(backgroundColor: AppTheme.success, foregroundColor: Colors.white),
              onPressed: () => Navigator.pop(ctx),
              child: const Text('Kembali ke Daftar'),
            ),
          ],
        ),
      );
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('Gagal: ${e.toString().replaceAll('Exception: ', '')}'), backgroundColor: AppTheme.error));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _info(String label, String? value) => Expanded(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(label, style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
          const SizedBox(height: 2),
          Text((value ?? '').isEmpty ? '-' : value!, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
        ]),
      );

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: const Color(0xFFF8FAFC),
      appBar: AppBar(
        elevation: 0,
        backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle,
        foregroundColor: AppTheme.textPrimary,
        title: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(p.invoiceNo, style: const TextStyle(fontFamily: 'monospace', fontSize: 14, fontWeight: FontWeight.bold, color: AppTheme.primaryDark)),
          const Text('Verifikasi Fisik Barang Masuk', style: TextStyle(fontSize: 10.5, color: AppTheme.textSecondary)),
        ]),
      ),
      body: ListView(padding: const EdgeInsets.fromLTRB(14, 14, 14, 24), children: [
        Container(
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(12), border: Border.all(color: const Color(0xFFE2E8F0))),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              const Icon(Icons.domain_rounded, size: 16, color: Color(0xFF0284C7)),
              const SizedBox(width: 6),
              Expanded(child: Text(p.supplierName, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold))),
              StatusBadge(status: p.verificationStatus),
            ]),
            const SizedBox(height: 4),
            Text('${p.warehouseName}${(p.poOrderNo ?? '').isNotEmpty ? ' • PO ${p.poOrderNo}' : ''}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            const Divider(height: 22),
            Row(children: [_info('No. Surat Jalan PBF', p.pbfDeliveryOrderNo), _info('No. Faktur PBF', p.pbfInvoiceNo)]),
            if ((p.notes ?? '').isNotEmpty) ...[
              const SizedBox(height: 10),
              Text('Catatan: ${p.notes}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            ],
          ]),
        ),
        const SizedBox(height: 12),
        if (_editable)
          Container(
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(color: const Color(0xFFEFF6FF), borderRadius: BorderRadius.circular(12)),
            child: const Row(children: [
              Icon(Icons.info_outline, color: Color(0xFF2563EB), size: 20),
              SizedBox(width: 8),
              Expanded(
                child: Text('Cocokkan fisik barang dengan data di bawah, lalu centang item yang sesuai. Data diinput Admin, yang bisa diisi di sini hanya berat hasil timbang.',
                    style: TextStyle(fontSize: 12.5, color: Color(0xFF1E3A8A))),
              ),
            ]),
          ),
        const SizedBox(height: 12),
        Row(children: [
          const Text('Barang', style: TextStyle(fontSize: 14, fontWeight: FontWeight.bold)),
          const Spacer(),
          if (_editable) Text('$_checked/${p.items.length} sesuai', style: TextStyle(fontWeight: FontWeight.bold, color: _allChecked ? AppTheme.success : AppTheme.textSecondary)),
        ]),
        const SizedBox(height: 8),
        for (var i = 0; i < p.items.length; i++) _itemCard(i),
        if (_editable)
          WeighField(controller: _weighed, expected: p.totalWeight, missing: p.weightMissing)
        else
          Text(
            'Berat hitungan: ${totalWeightText(p.totalWeight, p.weightMissing)}${p.actualWeight > 0 ? '\nHasil timbang: ${fmtWeight(p.actualWeight)}' : ''}',
            style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600),
          ),
      ]),
      bottomNavigationBar: !_editable
          ? null
          : SafeArea(
              child: Container(
                padding: const EdgeInsets.fromLTRB(14, 10, 14, 12),
                decoration: const BoxDecoration(color: Colors.white, border: Border(top: BorderSide(color: Color(0xFFE2E8F0)))),
                child: Row(children: [
                  Expanded(
                    flex: 2,
                    child: SizedBox(
                      height: 52,
                      child: OutlinedButton(
                        style: OutlinedButton.styleFrom(foregroundColor: AppTheme.warning, side: const BorderSide(color: AppTheme.warning)),
                        onPressed: _busy ? null : _reportIssue,
                        child: const Text('Tidak Sesuai', style: TextStyle(fontWeight: FontWeight.bold)),
                      ),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    flex: 3,
                    child: SizedBox(
                      height: 52,
                      child: ElevatedButton.icon(
                        style: ElevatedButton.styleFrom(backgroundColor: AppTheme.success, foregroundColor: Colors.white),
                        onPressed: _allChecked && !_busy ? _verify : null,
                        icon: _busy ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white)) : const Icon(Icons.verified),
                        label: Text(_allChecked ? 'VERIFIKASI' : 'Centang semua item', style: const TextStyle(fontWeight: FontWeight.bold)),
                      ),
                    ),
                  ),
                ]),
              ),
            ),
    );
  }

  Widget _itemCard(int i) {
    final it = p.items[i];
    final on = _ok[i];
    Widget cell(String label, String value) => Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(label, style: const TextStyle(fontSize: 10.5, color: AppTheme.textSecondary)),
            Text(value, style: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.bold)),
          ]),
        );
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 10),
      color: on ? const Color(0xFFF0FDF4) : Colors.white,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: BorderSide(color: on ? AppTheme.success : const Color(0xFFE2E8F0), width: on ? 1.6 : 1)),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: _editable ? () => setState(() => _ok[i] = !on) : null,
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            if (_editable)
              Padding(
                padding: const EdgeInsets.only(right: 8),
                child: Icon(on ? Icons.check_circle : Icons.radio_button_unchecked, color: on ? AppTheme.success : const Color(0xFFCBD5E1), size: 28),
              ),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(it.productName, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14)),
                Text(it.productCode, style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
                const SizedBox(height: 8),
                Row(children: [
                  cell('Qty', '${_q(it.qty)} ${it.unitName}'),
                  cell('Batch', it.batchNumber.isEmpty ? '-' : it.batchNumber),
                  cell('ED', _ed(it.expiredDate)),
                ]),
                const SizedBox(height: 4),
                Text('Berat: ${lineWeightText(it.qty, it.unitWeight)}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
              ]),
            ),
          ]),
        ),
      ),
    );
  }
}
