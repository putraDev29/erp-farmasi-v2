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
  List<String> _racks = const [];

  @override
  void dispose() {
    _weighed.dispose();
    super.dispose();
  }

  late PurchaseModel _p = widget.purchase;
  bool _hintsReady = false;

  @override
  void initState() {
    super.initState();
    fetchActiveRackCodes().then((r) {
      if (mounted) setState(() => _racks = r);
    }).catchError((_) {});
    _loadHints();
  }

  /// Ambil data terbaru (membawa rak & penyimpanan sebelumnya per satuan), lalu isi otomatis isian yang masih kosong.
  Future<void> _loadHints() async {
    if (_editable) {
      try {
        final fresh = await WarehouseService.getPurchaseDetail(_p.id);
        if (!mounted) return;
        if (fresh.items.length == _p.items.length) _p = fresh;
      } catch (_) {}
    }
    for (final it in _p.items) {
      final i = it.hintUnits.indexWhere((u) => u.unitId == it.unitId);
      if (i < 0) continue;
      if (it.receiveRack.isEmpty) it.receiveRack = it.hintUnits[i].rack;
      if (it.receiveStorage.isEmpty) it.receiveStorage = it.hintUnits[i].storage;
      if (i > 0 && it.receiveOpenRack.isEmpty) it.receiveOpenRack = it.hintUnits[i - 1].rack;
    }
    if (mounted) setState(() => _hintsReady = true);
  }

  PurchaseModel get p => _p;
  bool get _editable => p.isWaitingReceipt || p.isWarehouseInProgress;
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
    String? err;
    final note = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(18))),
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setM) => Padding(
          padding: EdgeInsets.fromLTRB(18, 16, 18, 18 + MediaQuery.of(ctx).viewInsets.bottom),
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            const Text('Laporkan Ketidaksesuaian', style: TextStyle(fontSize: 17, fontWeight: FontWeight.bold)),
            const SizedBox(height: 4),
            const Text('Tulis item yang tidak sesuai (qty kurang, batch / ED beda, rusak). Admin yang memperbaiki data.',
                style: TextStyle(color: AppTheme.textSecondary, fontSize: 12.5)),
            const SizedBox(height: 12),
            Wrap(spacing: 6, runSpacing: 6, children: [
              for (final r in const ['Qty kurang', 'Batch beda', 'ED beda', 'Barang rusak', 'Barang tidak ada'])
                ActionChip(
                  label: Text(r),
                  onPressed: () => setM(() {
                    c.text = c.text.isEmpty ? r : '${c.text}, $r';
                    err = null;
                  }),
                ),
            ]),
            const SizedBox(height: 10),
            TextField(
              controller: c,
              autofocus: true,
              maxLines: 3,
              onChanged: (_) {
                if (err != null) setM(() => err = null);
              },
              decoration: InputDecoration(
                hintText: 'Contoh: ABBOCATH 24G datang 45 pcs, faktur 50',
                errorText: err,
                border: OutlineInputBorder(borderRadius: BorderRadius.circular(12)),
              ),
            ),
            const SizedBox(height: 12),
            SizedBox(
              height: 50,
              child: ElevatedButton(
                style: ElevatedButton.styleFrom(backgroundColor: AppTheme.warning, foregroundColor: Colors.white),
                onPressed: () {
                  final v = c.text.trim();
                  if (v.isEmpty) {
                    setM(() => err = 'Catatan ketidaksesuaian wajib diisi.');
                    return;
                  }
                  Navigator.pop(ctx, v);
                },
                child: const Text('KIRIM KE ADMIN', style: TextStyle(fontWeight: FontWeight.bold)),
              ),
            ),
          ]),
        ),
      ),
    );
    c.dispose();
    if (note == null || note.isEmpty) return;
    await _send(notes: 'TIDAK SESUAI: $note');
  }

  Future<void> _send({required String notes}) async {
    setState(() => _busy = true);
    try {
      // items kosong = hanya verifikasi; data faktur (input Admin) tidak diubah
      await WarehouseService.receivePurchaseGoods(purchaseId: p.id, notes: notes, items: const [], actualWeightKg: parseKg(_weighed.text), racks: [
        for (final it in p.items)
          if (it.receiveRack.trim().isNotEmpty || it.receiveStorage.trim().isNotEmpty || it.receiveOpenQty > 0 || it.receiveOpenRack.trim().isNotEmpty)
            {
              'item_id': it.id,
              'rack': it.receiveRack.trim(),
              'storage': it.receiveStorage.trim(),
              'open_qty': it.receiveOpenQty,
              'open_rack': it.receiveOpenQty > 0 ? it.receiveOpenRack.trim() : '',
            },
      ]);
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
              StatusBadge(
                status: p.verificationStatus,
                label: p.isApprovedByAdmin
                    ? 'Disetujui Admin'
                    : (p.verificationStatus == 'VERIFIKASI_GUDANG'
                        ? 'Verifikasi Gudang'
                        : (p.isWaitingReceipt ? 'Menunggu Penerimaan' : p.verificationStatus)),
              ),
            ]),
            const SizedBox(height: 4),
            Text(
              '${p.warehouseName}${(p.poOrderNo ?? '').isNotEmpty ? (p.poOrderNo!.toUpperCase().startsWith('PO') ? ' • ${p.poOrderNo}' : ' • PO ${p.poOrderNo}') : ''}',
              style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary),
            ),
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
                child: Text('Cocokkan fisik barang dengan data di bawah, lalu centang item yang sesuai. Rak, penyimpanan, buka dus ke rak eceran, dan berat timbang (opsional) dapat diisi di sini.',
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

  InputDecoration _dec(String label, {String? hint}) => InputDecoration(
        labelText: label,
        hintText: hint,
        isDense: true,
        border: OutlineInputBorder(borderRadius: BorderRadius.circular(8)),
      );

  /// Pilihan rak dari Master Rak; bila Master Rak masih kosong, rak boleh diketik bebas.
  Widget _rackPick(String key, String label, String value, void Function(String) onChanged) {
    if (_racks.isEmpty) {
      return TextFormField(
        key: ValueKey(key),
        initialValue: value,
        textCapitalization: TextCapitalization.characters,
        decoration: _dec(label),
        onChanged: onChanged,
      );
    }
    return InkWell(
      key: ValueKey('$key-$value'),
      borderRadius: BorderRadius.circular(8),
      onTap: () async {
        final r = await _pickRackSheet(label, value);
        if (r != null) setState(() => onChanged(r));
      },
      child: InputDecorator(
        decoration: _dec(label).copyWith(
          suffixIcon: value.isEmpty
              ? const Icon(Icons.search, size: 20)
              : IconButton(
                  tooltip: 'Kosongkan',
                  icon: const Icon(Icons.close, size: 20),
                  onPressed: () => setState(() => onChanged('')),
                ),
        ),
        child: Text(
          value.isEmpty ? 'Cari / pilih rak' : value,
          style: TextStyle(fontSize: 14, color: value.isEmpty ? AppTheme.textSecondary : null),
        ),
      ),
    );
  }

  /// Daftar rak yang bisa dicari. Mengembalikan kode rak, '' bila dikosongkan, atau null bila ditutup.
  Future<String?> _pickRackSheet(String label, String current) {
    return showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (ctx) {
        var q = '';
        return StatefulBuilder(builder: (ctx, setM) {
          final opts = <String>{..._racks, if (current.isNotEmpty) current}
              .where((r) => r.toLowerCase().contains(q.toLowerCase()))
              .toList();
          return Padding(
            padding: EdgeInsets.fromLTRB(16, 16, 16, MediaQuery.of(ctx).viewInsets.bottom + 16),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(label, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15)),
              const SizedBox(height: 10),
              TextField(
                autofocus: true,
                textCapitalization: TextCapitalization.characters,
                decoration: _dec('Cari rak'),
                onChanged: (v) => setM(() => q = v.trim()),
              ),
              const SizedBox(height: 6),
              ListTile(
                dense: true,
                leading: const Icon(Icons.layers_clear_outlined),
                title: const Text('Kosongkan (tanpa rak)'),
                onTap: () => Navigator.pop(ctx, ''),
              ),
              const Divider(height: 1),
              Flexible(
                child: opts.isEmpty
                    ? const Padding(padding: EdgeInsets.all(16), child: Text('Rak tidak ditemukan'))
                    : ListView(shrinkWrap: true, children: [
                        for (final r in opts)
                          ListTile(
                            dense: true,
                            title: Text(r),
                            trailing: r == current ? const Icon(Icons.check, size: 18) : null,
                            onTap: () => Navigator.pop(ctx, r),
                          ),
                      ]),
              ),
            ]),
          );
        });
      },
    );
  }

  /// Rak, penyimpanan, dan (opsional) buka dus langsung ke rak eceran. Rak & penyimpanan sebelumnya terisi otomatis.
  Widget _rackSection(PurchaseItemModel it) {
    final i = it.hintUnits.indexWhere((u) => u.unitId == it.unitId);
    final me = i >= 0 ? it.hintUnits[i] : null;
    final small = i > 0 ? it.hintUnits[i - 1] : null;
    final maxOpen = it.qty.floor();
    return Container(
      margin: const EdgeInsets.only(top: 10),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: const Color(0xFFF8FAFC),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0xFFE2E8F0)),
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text('Rak & penyimpanan ${it.unitName} (opsional)', style: const TextStyle(fontSize: 12, fontWeight: FontWeight.bold)),
        const SizedBox(height: 2),
        const Text('Kosongkan = masuk gudang dus-dusan, penempatan rak dilakukan nanti di menu Rak.',
            style: TextStyle(fontSize: 10.5, color: AppTheme.textSecondary)),
        const SizedBox(height: 8),
        _rackPick('${it.id}-rak', 'Rak ${it.unitName}', it.receiveRack, (v) => it.receiveRack = v),
        const SizedBox(height: 8),
        TextFormField(
          key: ValueKey('${it.id}-simpan'),
          initialValue: it.receiveStorage,
          decoration: _dec('Penyimpanan', hint: 'mis. Suhu ruang (< 30°C), terlindung dari cahaya'),
          onChanged: (v) => it.receiveStorage = v,
        ),
        if (small != null && me != null && maxOpen > 0) ...[
          const Divider(height: 20),
          Row(children: [
            Expanded(
              child: Text('Langsung buka ${it.unitName} ke rak ${small.unitName}',
                  style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600)),
            ),
            IconButton(
              visualDensity: VisualDensity.compact,
              onPressed: it.receiveOpenQty > 0 ? () => setState(() => it.receiveOpenQty -= 1) : null,
              icon: const Icon(Icons.remove_circle_outline),
            ),
            Text(_q(it.receiveOpenQty), style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold)),
            IconButton(
              visualDensity: VisualDensity.compact,
              onPressed: it.receiveOpenQty < maxOpen ? () => setState(() => it.receiveOpenQty += 1) : null,
              icon: const Icon(Icons.add_circle_outline),
            ),
          ]),
          if (it.receiveOpenQty > 0) ...[
            Text(
              '${_q(it.receiveOpenQty)} ${it.unitName} dibuka = ${_q(it.receiveOpenQty * me.multiplier / small.multiplier)} ${small.unitName} masuk rak eceran',
              style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
            ),
            const SizedBox(height: 8),
            _rackPick('${it.id}-eceran', 'Rak ${small.unitName}', it.receiveOpenRack, (v) => it.receiveOpenRack = v),
          ],
        ],
      ]),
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
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (_editable)
            InkWell(
              borderRadius: BorderRadius.circular(20),
              onTap: () => setState(() => _ok[i] = !on),
              child: Padding(
                padding: const EdgeInsets.only(right: 8, bottom: 8),
                child: Icon(on ? Icons.check_circle : Icons.radio_button_unchecked, color: on ? AppTheme.success : const Color(0xFFCBD5E1), size: 28),
              ),
            ),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              InkWell(
                onTap: _editable ? () => setState(() => _ok[i] = !on) : null,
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
              if (_editable && _hintsReady && it.hintUnits.isNotEmpty)
                _rackSection(it)
              else if (it.receiveRack.trim().isNotEmpty || it.receiveStorage.trim().isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: Text(
                    'Rak: ${it.receiveRack.isEmpty ? '-' : it.receiveRack}  •  Simpan: ${it.receiveStorage.isEmpty ? '-' : it.receiveStorage}'
                    '${it.receiveOpenQty > 0 ? '  •  Dibuka ${_q(it.receiveOpenQty)} ${it.unitName}${it.receiveOpenRack.isEmpty ? '' : ' → rak ${it.receiveOpenRack}'}' : ''}',
                    style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: AppTheme.textSecondary),
                  ),
                ),
            ]),
          ),
        ]),
      ),
    );
  }
}
