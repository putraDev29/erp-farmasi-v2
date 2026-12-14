import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:intl/intl.dart';

import '../../config/api_config.dart';
import '../../config/app_theme.dart';
import '../../services/api_client.dart';
import '../../services/notification_service.dart';
import '../../widgets/weight.dart';

// ── Model ────────────────────────────────────────────────────────────────
double _d(dynamic v) => v is num ? v.toDouble() : double.tryParse('${v ?? ''}') ?? 0;
DateTime? _dt(dynamic v) => v == null ? null : DateTime.tryParse('$v')?.toLocal();

class GudangReturnItem {
  final String name, code, unit, batch, condition, reason;
  final double qty, unitWeight;
  final DateTime? expired;
  GudangReturnItem.fromJson(Map<String, dynamic> j)
      : name = j['name'] ?? '',
        code = j['code'] ?? '',
        unit = j['unit'] ?? '',
        batch = j['batch'] ?? '',
        condition = j['condition'] ?? '',
        reason = j['reason'] ?? '',
        qty = _d(j['qty']),
        unitWeight = _d(j['unit_weight']),
        expired = _dt(j['expired_date']);
}

class GudangReturn {
  final String id, kind, returnNo, partner, deliveryMethod, status, reason, warehouseNotes, verifiedBy;
  final DateTime? date, verifiedAt;
  final List<GudangReturnItem> items;
  GudangReturn.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        kind = j['kind'] ?? '',
        returnNo = j['return_no'] ?? '',
        partner = j['partner'] ?? '',
        deliveryMethod = j['delivery_method'] ?? '',
        status = j['status'] ?? '',
        reason = j['reason'] ?? '',
        warehouseNotes = j['warehouse_notes'] ?? '',
        verifiedBy = j['verified_by'] ?? '',
        date = _dt(j['date']),
        verifiedAt = _dt(j['verified_at']),
        items = ((j['items'] as List?) ?? []).map((e) => GudangReturnItem.fromJson(e)).toList();

  bool get isSales => kind == 'SALES';
  double get totalWeight => items.fold(0, (a, i) => a + i.qty * i.unitWeight);
  int get weightMissing => items.where((i) => i.unitWeight <= 0).length;
  bool get needCheck => status == 'DRAFT';
  bool get mismatch => warehouseNotes.startsWith('TIDAK SESUAI');
}

String _statusLabel(String s) => const {
      'DRAFT': 'Perlu Dicek',
      'VERIFIKASI_GUDANG': 'Sudah Dicek Gudang',
      'DISETUJUI_ADMIN': 'Disetujui Admin',
      'BARANG_DITERIMA': 'Barang Diterima',
      'DALAM_PENGIRIMAN': 'Dalam Pengiriman',
      'MENUNGGU_KONFIRMASI_PBF': 'Menunggu Konfirmasi Supplier',
      'SELESAI': 'Selesai',
      'DITOLAK': 'Ditolak',
    }[s] ??
    s;

class _ReturnService {
  static Future<List<GudangReturn>> list(String kind, int days) async {
    final res = await ApiClient.get('${ApiConfig.baseUrl}/warehouse/returns?kind=$kind&days=$days');
    final d = res is Map ? res['data'] : res;
    return ((d as List?) ?? []).map((e) => GudangReturn.fromJson(Map<String, dynamic>.from(e))).toList();
  }

  static Future<void> verify(GudangReturn r, String notes, {double? weighedKg}) async {
    final url = r.isSales
        ? '${ApiConfig.baseUrl}/sales/returns/${r.id}/verify-warehouse'
        : '${ApiConfig.baseUrl}/purchases/returns/${r.id}/warehouse-verify';
    await ApiClient.post(url, body: {'notes': notes, 'items': [], if (!r.isSales) 'actual_weight_kg': weighedKg});
  }
}

// ── Tab Retur ────────────────────────────────────────────────────────────
class ReturnTab extends StatefulWidget {
  const ReturnTab({super.key});
  @override
  State<ReturnTab> createState() => _ReturnTabState();
}

class _ReturnTabState extends State<ReturnTab> {
  String _kind = 'SALES';
  String _filter = 'DRAFT'; // DRAFT | DONE | ALL
  int _days = 7;
  String _q = '';
  final _search = TextEditingController();
  List<GudangReturn> _rows = [];
  bool _loading = true;
  String? _error;
  StreamSubscription? _sub;

  @override
  void initState() {
    super.initState();
    _load();
    _sub = NotificationService.events.listen((e) {
      if (e.event == 'return_check' && mounted) _load();
    });
  }

  @override
  void dispose() {
    _sub?.cancel();
    _search.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final r = await _ReturnService.list(_kind, _days);
      if (mounted) setState(() => _rows = r);
    } catch (e) {
      if (mounted) setState(() => _error = e.toString().replaceAll('Exception: ', ''));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  List<GudangReturn> get _shown {
    final q = _q.toLowerCase().trim();
    return _rows.where((r) {
      if (_filter == 'DRAFT' && !r.needCheck) return false;
      if (_filter == 'DONE' && r.needCheck) return false;
      if (q.isEmpty) return true;
      return r.returnNo.toLowerCase().contains(q) ||
          r.partner.toLowerCase().contains(q) ||
          r.items.any((i) => i.name.toLowerCase().contains(q) || i.code.toLowerCase().contains(q));
    }).toList();
  }

  int get _pending => _rows.where((r) => r.needCheck).length;

  Widget _seg(String label, String kind, IconData icon) {
    final sel = _kind == kind;
    return Expanded(
      child: InkWell(
        onTap: () {
          if (sel) return;
          setState(() => _kind = kind);
          _load();
        },
        borderRadius: BorderRadius.circular(9),
        child: Container(
          padding: const EdgeInsets.symmetric(vertical: 9),
          decoration: BoxDecoration(
            color: sel ? AppTheme.primaryDark : Colors.transparent,
            borderRadius: BorderRadius.circular(9),
          ),
          child: Row(mainAxisAlignment: MainAxisAlignment.center, children: [
            Icon(icon, size: 16, color: sel ? Colors.white : AppTheme.textSecondary),
            const SizedBox(width: 6),
            Text(label, style: TextStyle(fontSize: 12, fontWeight: FontWeight.bold, color: sel ? Colors.white : AppTheme.textSecondary)),
          ]),
        ),
      ),
    );
  }

  Widget _chip(String label, String value, {int? count}) {
    final sel = _filter == value;
    return InkWell(
      onTap: () => setState(() => _filter = value),
      borderRadius: BorderRadius.circular(20),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
        decoration: BoxDecoration(
          color: sel ? AppTheme.primaryDark : Colors.white,
          borderRadius: BorderRadius.circular(20),
          border: Border.all(color: sel ? AppTheme.primaryDark : const Color(0xFFCBD5E1)),
        ),
        child: Row(mainAxisSize: MainAxisSize.min, children: [
          Text(label, style: TextStyle(fontSize: 11, fontWeight: sel ? FontWeight.bold : FontWeight.w500, color: sel ? Colors.white : AppTheme.textSecondary)),
          if (count != null && count > 0) ...[
            const SizedBox(width: 6),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
              decoration: BoxDecoration(color: sel ? Colors.white24 : AppTheme.error, borderRadius: BorderRadius.circular(10)),
              child: Text('$count', style: const TextStyle(fontSize: 9.5, fontWeight: FontWeight.bold, color: Colors.white)),
            ),
          ],
        ]),
      ),
    );
  }

  Widget _dayChip(String label, int days) {
    final sel = _days == days;
    return InkWell(
      onTap: () {
        if (sel) return;
        setState(() => _days = days);
        _load();
      },
      borderRadius: BorderRadius.circular(8),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
        decoration: BoxDecoration(
          color: sel ? const Color(0xFF10B981) : Colors.white,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: sel ? const Color(0xFF10B981) : const Color(0xFFCBD5E1)),
        ),
        child: Text(label, style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: sel ? Colors.white : AppTheme.textPrimary)),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final shown = _shown;
    return Column(children: [
      Container(
        color: Colors.white,
        padding: const EdgeInsets.fromLTRB(14, 10, 14, 12),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Container(
            padding: const EdgeInsets.all(3),
            decoration: BoxDecoration(color: const Color(0xFFF1F5F9), borderRadius: BorderRadius.circular(11), border: Border.all(color: const Color(0xFFE2E8F0))),
            child: Row(children: [
              _seg('Dari Pelanggan', 'SALES', Icons.assignment_return_rounded),
              _seg('Ke Supplier', 'PURCHASE', Icons.local_shipping_rounded),
            ]),
          ),
          const SizedBox(height: 10),
          Row(children: [
            _dayChip('Hari ini', 1),
            const SizedBox(width: 8),
            _dayChip('7 Hari', 7),
            const SizedBox(width: 8),
            _dayChip('30 Hari', 30),
          ]),
          const SizedBox(height: 10),
          Container(
            height: 40,
            decoration: BoxDecoration(color: const Color(0xFFF8FAFC), borderRadius: BorderRadius.circular(10), border: Border.all(color: const Color(0xFFE2E8F0))),
            child: TextField(
              controller: _search,
              style: const TextStyle(fontSize: 12.5),
              onChanged: (v) => setState(() => _q = v),
              decoration: InputDecoration(
                hintText: _kind == 'SALES' ? 'Cari no. retur / pelanggan / obat' : 'Cari no. retur / supplier / obat',
                hintStyle: const TextStyle(fontSize: 11.5, color: Color(0xFF94A3B8)),
                prefixIcon: const Icon(Icons.search_rounded, size: 19, color: Color(0xFF64748B)),
                border: InputBorder.none,
                contentPadding: const EdgeInsets.symmetric(vertical: 10),
              ),
            ),
          ),
          const SizedBox(height: 10),
          SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: Row(children: [
              _chip('Perlu Dicek', 'DRAFT', count: _pending),
              const SizedBox(width: 6),
              _chip('Sudah Dicek', 'DONE'),
              const SizedBox(width: 6),
              _chip('Semua', 'ALL'),
            ]),
          ),
        ]),
      ),
      const Divider(height: 1, thickness: 1, color: Color(0xFFE2E8F0)),
      Expanded(
        child: _loading
            ? const Center(child: CircularProgressIndicator())
            : _error != null
                ? Center(
                    child: Padding(
                      padding: const EdgeInsets.all(24),
                      child: Column(mainAxisSize: MainAxisSize.min, children: [
                        Text(_error!, textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.error)),
                        const SizedBox(height: 10),
                        OutlinedButton(onPressed: _load, child: const Text('Coba Lagi')),
                      ]),
                    ),
                  )
                : RefreshIndicator(
                    onRefresh: _load,
                    child: shown.isEmpty
                        ? ListView(children: [
                            const SizedBox(height: 90),
                            const Icon(Icons.assignment_return_outlined, size: 54, color: AppTheme.textMuted),
                            const SizedBox(height: 10),
                            Text(_filter == 'DRAFT' ? 'Tidak ada retur yang perlu dicek' : 'Belum ada retur', textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.textSecondary)),
                          ])
                        : ListView.builder(
                            padding: const EdgeInsets.fromLTRB(12, 10, 12, 16),
                            itemCount: shown.length,
                            itemBuilder: (_, i) => _card(shown[i]),
                          ),
                  ),
      ),
    ]);
  }

  Widget _card(GudangReturn r) {
    final color = r.needCheck ? AppTheme.warning : (r.mismatch ? AppTheme.error : AppTheme.success);
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 8),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: BorderSide(color: r.needCheck ? AppTheme.warning : AppTheme.borderLight, width: r.needCheck ? 1.4 : 1)),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () async {
          final changed = await Navigator.push<bool>(context, MaterialPageRoute(builder: (_) => ReturnCheckScreen(ret: r)));
          if (changed == true) _load();
        },
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Expanded(child: Text(r.returnNo, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14))),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                decoration: BoxDecoration(color: color.withValues(alpha: 0.12), borderRadius: BorderRadius.circular(6)),
                child: Text(r.mismatch && !r.needCheck ? 'Tidak Sesuai' : _statusLabel(r.status), style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.bold, color: color)),
              ),
            ]),
            const SizedBox(height: 4),
            Text(r.partner, style: const TextStyle(fontSize: 12.5, color: AppTheme.textPrimary, fontWeight: FontWeight.w600)),
            const SizedBox(height: 4),
            Text(
              '${r.items.length} item • ${r.date != null ? DateFormat('dd MMM yyyy').format(r.date!) : '-'} • ${r.deliveryMethod == 'DIKIRIM' ? 'Dikirim' : 'Diambil/Diantar'}',
              style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
            ),
            if (r.needCheck) ...[
              const SizedBox(height: 8),
              Row(children: [
                const Icon(Icons.touch_app_rounded, size: 15, color: AppTheme.warning),
                const SizedBox(width: 4),
                Text(r.isSales ? 'Ketuk untuk cek fisik barang retur' : 'Ketuk untuk cek barang yang akan diretur', style: const TextStyle(fontSize: 11.5, color: AppTheme.warning, fontWeight: FontWeight.w600)),
              ]),
            ],
          ]),
        ),
      ),
    );
  }
}

// ── Detail & cek fisik ───────────────────────────────────────────────────
class ReturnCheckScreen extends StatefulWidget {
  final GudangReturn ret;
  const ReturnCheckScreen({super.key, required this.ret});
  @override
  State<ReturnCheckScreen> createState() => _ReturnCheckScreenState();
}

class _ReturnCheckScreenState extends State<ReturnCheckScreen> {
  late final Set<int> _checked = {};
  final _weighed = TextEditingController();
  bool _busy = false;

  @override
  void dispose() {
    _weighed.dispose();
    super.dispose();
  }

  GudangReturn get r => widget.ret;
  bool get _all => _checked.length == r.items.length && r.items.isNotEmpty;

  String _q(double v) => v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toString();

  Future<void> _verify() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Semua barang sesuai?'),
        content: Text('${r.items.length} item retur ${r.returnNo} sudah dicek fisik dan sesuai. Diteruskan ke Admin untuk persetujuan.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          ElevatedButton(
            style: ElevatedButton.styleFrom(backgroundColor: AppTheme.success, foregroundColor: Colors.white),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('Ya, Sesuai'),
          ),
        ],
      ),
    );
    if (ok == true) await _send('');
  }

  Future<void> _report() async {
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
          const Text('Tulis item yang tidak sesuai. Admin yang memperbaiki data retur.', style: TextStyle(color: AppTheme.textSecondary, fontSize: 12.5)),
          const SizedBox(height: 12),
          Wrap(spacing: 6, runSpacing: 6, children: [
            for (final x in const ['Qty kurang', 'Qty lebih', 'Batch beda', 'ED beda', 'Kondisi beda', 'Barang tidak ada'])
              ActionChip(label: Text(x), onPressed: () => c.text = c.text.isEmpty ? x : '${c.text}, $x'),
          ]),
          const SizedBox(height: 10),
          TextField(
            controller: c,
            autofocus: true,
            maxLines: 3,
            decoration: InputDecoration(hintText: 'Contoh: AMOXICILLIN datang 8 box, retur 10', border: OutlineInputBorder(borderRadius: BorderRadius.circular(12))),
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
    await _send('TIDAK SESUAI: $note');
  }

  Future<void> _send(String notes) async {
    setState(() => _busy = true);
    try {
      await _ReturnService.verify(r, notes, weighedKg: parseKg(_weighed.text));
      HapticFeedback.mediumImpact();
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(
        backgroundColor: notes.isEmpty ? AppTheme.success : AppTheme.warning,
        content: Text(notes.isEmpty ? 'Retur terverifikasi, diteruskan ke Admin' : 'Laporan ketidaksesuaian terkirim ke Admin'),
      ));
      Navigator.pop(context, true);
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: AppTheme.error, content: Text(e.toString().replaceAll('Exception: ', ''))));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final can = r.needCheck;
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(title: Text(r.returnNo, style: const TextStyle(fontSize: 16))),
      body: ListView(padding: const EdgeInsets.fromLTRB(12, 12, 12, 24), children: [
        Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(12), border: Border.all(color: AppTheme.borderLight)),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(r.isSales ? 'RETUR DARI PELANGGAN' : 'RETUR KE SUPPLIER', style: const TextStyle(fontSize: 10.5, fontWeight: FontWeight.bold, color: AppTheme.textMuted, letterSpacing: .5)),
            const SizedBox(height: 4),
            Text(r.partner, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold)),
            const SizedBox(height: 4),
            Text('${r.date != null ? DateFormat('dd MMM yyyy').format(r.date!) : '-'} • ${r.deliveryMethod == 'DIKIRIM' ? 'Dikirim' : 'Diambil/Diantar'} • ${_statusLabel(r.status)}',
                style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            if (r.reason.isNotEmpty) ...[const SizedBox(height: 6), Text('Alasan: ${r.reason}', style: const TextStyle(fontSize: 12.5))],
            if (!can && r.verifiedAt != null) ...[
              const SizedBox(height: 6),
              Text('Dicek ${r.verifiedBy} • ${DateFormat('dd MMM HH:mm').format(r.verifiedAt!)}', style: const TextStyle(fontSize: 12, color: AppTheme.success, fontWeight: FontWeight.w600)),
            ],
            if (r.warehouseNotes.isNotEmpty) ...[
              const SizedBox(height: 4),
              Text(r.warehouseNotes, style: TextStyle(fontSize: 12, color: r.mismatch ? AppTheme.error : AppTheme.textSecondary)),
            ],
          ]),
        ),
        const SizedBox(height: 10),
        if (can)
          Padding(
            padding: const EdgeInsets.only(bottom: 8, left: 2),
            child: Text(
              r.isSales ? 'Cocokkan barang yang dikembalikan pelanggan. Ketuk tiap item yang sesuai (${_checked.length}/${r.items.length}).' : 'Ambil barang dari rak & cocokkan. Ketuk tiap item yang sesuai (${_checked.length}/${r.items.length}).',
              style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary),
            ),
          ),
        for (var i = 0; i < r.items.length; i++) _itemCard(i, can),
        if (can && !r.isSales)
          WeighField(controller: _weighed, expected: r.totalWeight, missing: r.weightMissing)
        else
          Text('Total berat: ${totalWeightText(r.totalWeight, r.weightMissing)}', style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
      ]),
      bottomNavigationBar: can
          ? SafeArea(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
                child: Row(children: [
                  Expanded(
                    child: SizedBox(
                      height: 50,
                      child: OutlinedButton(
                        style: OutlinedButton.styleFrom(foregroundColor: AppTheme.warning, side: const BorderSide(color: AppTheme.warning)),
                        onPressed: _busy ? null : _report,
                        child: const Text('Tidak Sesuai', style: TextStyle(fontWeight: FontWeight.bold)),
                      ),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    flex: 2,
                    child: SizedBox(
                      height: 50,
                      child: ElevatedButton.icon(
                        style: ElevatedButton.styleFrom(backgroundColor: _all ? AppTheme.success : AppTheme.textMuted, foregroundColor: Colors.white),
                        onPressed: _busy || !_all ? null : _verify,
                        icon: const Icon(Icons.verified_rounded),
                        label: Text(_all ? 'VERIFIKASI' : 'Cek ${r.items.length - _checked.length} item lagi', style: const TextStyle(fontWeight: FontWeight.bold)),
                      ),
                    ),
                  ),
                ]),
              ),
            )
          : null,
    );
  }

  Widget _itemCard(int i, bool can) {
    final it = r.items[i];
    final ok = _checked.contains(i);
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 8),
      color: ok ? const Color(0xFFF0FDF4) : Colors.white,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: BorderSide(color: ok ? AppTheme.success : AppTheme.borderLight, width: ok ? 1.6 : 1)),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: can
            ? () {
                HapticFeedback.selectionClick();
                setState(() => ok ? _checked.remove(i) : _checked.add(i));
              }
            : null,
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Row(children: [
            if (can) ...[
              Icon(ok ? Icons.check_circle_rounded : Icons.radio_button_unchecked, color: ok ? AppTheme.success : AppTheme.textMuted, size: 26),
              const SizedBox(width: 10),
            ],
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(it.name, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 13.5)),
                const SizedBox(height: 3),
                Text(
                  [
                    if (it.batch.isNotEmpty) 'Batch ${it.batch}',
                    if (it.expired != null) 'ED ${DateFormat('MM/yyyy').format(it.expired!)}',
                    if (it.condition.isNotEmpty) it.condition,
                  ].join(' • '),
                  style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
                ),
                if (it.reason.isNotEmpty) Text(it.reason, style: const TextStyle(fontSize: 11.5, color: AppTheme.textMuted)),
              ]),
            ),
            const SizedBox(width: 8),
            Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
              Text('${_q(it.qty)} ${it.unit}', style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14)),
              Text(lineWeightText(it.qty, it.unitWeight), style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
            ]),
          ]),
        ),
      ),
    );
  }
}
