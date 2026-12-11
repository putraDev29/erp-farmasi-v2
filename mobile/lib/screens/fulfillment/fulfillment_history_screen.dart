import 'dart:async';

import 'package:flutter/material.dart';

import '../../config/app_theme.dart';
import '../../models/fulfillment_model.dart';
import '../../services/fulfillment_service.dart';
import '../../services/notification_service.dart';

/// Riwayat invoice yang sudah diselesaikan user ini:
/// picker → nota yang selesai di-picking; checker → nota yang lulus cek.
class FulfillmentHistoryView extends StatefulWidget {
  final String stage; // PICK | CHECK
  /// Saring posisi nota sekarang: MENUNGGU_CEK, CEK, REVISI, SIAP_KIRIM, DIKIRIM, SELESAI, BATAL (null = semua)
  final String? positionFilter;
  const FulfillmentHistoryView({super.key, required this.stage, this.positionFilter});

  @override
  State<FulfillmentHistoryView> createState() => _FulfillmentHistoryViewState();
}

class _FulfillmentHistoryViewState extends State<FulfillmentHistoryView> with AutomaticKeepAliveClientMixin {
  int _days = 1;
  String _q = '';
  bool _loading = true;
  String? _error;
  FulfillmentHistory? _data;
  Timer? _debounce;
  Timer? _printPoll;
  StreamSubscription? _sub;
  String? _printing;
  final _search = TextEditingController();

  bool get _isCheck => widget.stage == 'CHECK';

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _load();
    if (_isCheck) {
      _sub = NotificationService.events.listen((e) {
        if (mounted && (e.event == 'printed' || e.event == 'print_failed')) _load();
      });
      // Selama ada faktur di antrean cetak, status diperbarui walau notifikasi tidak sampai
      _printPoll = Timer.periodic(const Duration(seconds: 4), (_) {
        if (_data?.rows.any((r) => r.needPrint && r.printRequested) ?? false) _load();
      });
    }
  }

  Future<void> _print(HistoryRow r) async {
    setState(() => _printing = r.id);
    String msg;
    var ok = true;
    try {
      msg = await FulfillmentService.printFaktur(r.id);
    } catch (e) {
      ok = false;
      msg = e.toString().replaceAll('Exception: ', '');
    }
    if (!mounted) return;
    setState(() => _printing = null);
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: ok ? null : AppTheme.error, content: Text(msg)));
    _load();
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _printPoll?.cancel();
    _sub?.cancel();
    _search.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = _data == null;
      _error = null;
    });
    try {
      final d = await FulfillmentService.history(days: _days, q: _q);
      if (!mounted) return;
      setState(() {
        _data = d;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.toString().replaceAll('Exception: ', '');
        _loading = false;
      });
    }
  }

  static String _dur(int sec) {
    if (sec <= 0) return '-';
    final h = sec ~/ 3600, m = (sec % 3600) ~/ 60, s = sec % 60;
    if (h > 0) return '${h}j ${m}m';
    if (m > 0) return '${m}m ${s.toString().padLeft(2, '0')}d';
    return '${s}d';
  }

  static String _two(int n) => n.toString().padLeft(2, '0');
  static String _time(DateTime? t) => t == null ? '-' : '${_two(t.hour)}:${_two(t.minute)}';
  static String _date(DateTime t) => '${_two(t.day)}/${_two(t.month)}/${t.year}';

  static String posKey(HistoryRow r) {
    final st = r.status.toUpperCase();
    if (st == 'CANCELLED' || r.fulfillmentStatus == 'BATAL') return 'BATAL';
    if (st == 'SELESAI' || st == 'DITERIMA') return 'SELESAI';
    if (st == 'DIKIRIM') return 'DIKIRIM';
    switch (r.fulfillmentStatus) {
      case 'SIAP_KIRIM':
        return 'SIAP_KIRIM';
      case 'MENUNGGU_CEK':
        return 'MENUNGGU_CEK';
      case 'CEK':
      case 'MENUNGGU_CETAK':
        return 'CEK';
      default:
        return 'REVISI';
    }
  }

  /// Posisi nota sekarang (setelah lepas dari tangan user).
  static (String, Color) _position(HistoryRow r) {
    final st = r.status.toUpperCase();
    if (st == 'CANCELLED' || r.fulfillmentStatus == 'BATAL') return ('Dibatalkan', AppTheme.error);
    if (st == 'SELESAI' || st == 'DITERIMA') return ('Selesai', const Color(0xFF059669));
    if (st == 'DIKIRIM') return ('Dikirim', const Color(0xFF0891B2));
    switch (r.fulfillmentStatus) {
      case 'SIAP_KIRIM':
        return ('Siap Kirim', const Color(0xFF059669));
      case 'MENUNGGU_CEK':
        return ('Menunggu Checker', const Color(0xFF4F46E5));
      case 'CEK':
        return ('Sedang Dicek', const Color(0xFF7C3AED));
      case 'MENUNGGU_CETAK':
        return ('Menunggu Cetak / Scan Faktur', AppTheme.error);
      case 'PERLU_REVISI':
      case 'PICKING':
        return ('Revisi Picker', const Color(0xFFD97706));
      default:
        return (r.fulfillmentStatus, AppTheme.textSecondary);
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final raw = _data;
    final d = raw == null || widget.positionFilter == null
        ? raw
        : FulfillmentHistory.filtered(raw, raw.rows.where((r) => posKey(r) == widget.positionFilter).toList());
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 24),
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          Row(children: [
            for (final o in const [(1, 'Hari ini'), (7, '7 Hari'), (30, '30 Hari')])
              Padding(
                padding: const EdgeInsets.only(right: 8),
                child: ChoiceChip(
                  label: Text(o.$2),
                  selected: _days == o.$1,
                  showCheckmark: false,
                  selectedColor: AppTheme.primary,
                  labelStyle: TextStyle(
                      color: _days == o.$1 ? Colors.white : AppTheme.textPrimary, fontWeight: FontWeight.w600),
                  onSelected: (_) {
                    setState(() => _days = o.$1);
                    _load();
                  },
                ),
              ),
          ]),
          const SizedBox(height: 8),
          TextField(
            controller: _search,
            decoration: InputDecoration(
              isDense: true,
              hintText: 'Cari no. invoice / pelanggan',
              prefixIcon: const Icon(Icons.search, size: 20),
              suffixIcon: _q.isEmpty
                  ? null
                  : IconButton(
                      icon: const Icon(Icons.close, size: 18),
                      onPressed: () {
                        _search.clear();
                        setState(() => _q = '');
                        _load();
                      },
                    ),
              filled: true,
              fillColor: Colors.white,
              border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(12), borderSide: const BorderSide(color: Color(0xFFE2E8F0))),
              enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(12), borderSide: const BorderSide(color: Color(0xFFE2E8F0))),
            ),
            onChanged: (v) {
              _debounce?.cancel();
              _debounce = Timer(const Duration(milliseconds: 450), () {
                setState(() => _q = v.trim());
                _load();
              });
            },
          ),
          const SizedBox(height: 12),
          if (d != null)
            Row(children: [
              _stat('Invoice', '${d.invoices}', Icons.receipt_long_outlined),
              const SizedBox(width: 8),
              _stat('Item', '${d.items}', Icons.medication_outlined),
              const SizedBox(width: 8),
              _stat(_isCheck ? 'Rata cek' : 'Rata pick', _dur(d.avgSec), Icons.timer_outlined),
            ]),
          const SizedBox(height: 12),
          if (_loading)
            const Padding(padding: EdgeInsets.only(top: 60), child: Center(child: CircularProgressIndicator()))
          else if (_error != null)
            _empty(Icons.cloud_off_outlined, _error!, retry: true)
          else if (d == null || d.rows.isEmpty)
            _empty(
                Icons.history_rounded,
                _q.isNotEmpty
                    ? 'Tidak ada invoice yang cocok.'
                    : 'Belum ada invoice yang ${_isCheck ? 'lulus cek' : 'selesai di-picking'} pada periode ini.')
          else
            ..._grouped(d.rows),
        ],
      ),
    );
  }

  List<Widget> _grouped(List<HistoryRow> rows) {
    final out = <Widget>[];
    String? last;
    for (final r in rows) {
      final t = r.doneAt?.toLocal();
      final key = t == null ? '-' : _date(t);
      if (key != last) {
        final now = DateTime.now();
        final label = key == _date(now)
            ? 'Hari ini'
            : key == _date(now.subtract(const Duration(days: 1)))
                ? 'Kemarin'
                : key;
        out.add(Padding(
          padding: const EdgeInsets.only(top: 6, bottom: 6, left: 2),
          child: Text(label,
              style: const TextStyle(fontSize: 12, fontWeight: FontWeight.bold, color: AppTheme.textSecondary)),
        ));
        last = key;
      }
      out.add(_card(r));
    }
    return out;
  }

  Widget _stat(String label, String value, IconData icon) => Expanded(
        child: Container(
          padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 10),
          decoration: BoxDecoration(
              color: Colors.white,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: const Color(0xFFE2E8F0))),
          child: Row(children: [
            Icon(icon, size: 20, color: AppTheme.primary),
            const SizedBox(width: 8),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(value,
                    style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15), overflow: TextOverflow.ellipsis),
                Text(label, style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
              ]),
            ),
          ]),
        ),
      );

  Widget _empty(IconData icon, String text, {bool retry = false}) => Padding(
        padding: const EdgeInsets.only(top: 50),
        child: Column(children: [
          Icon(icon, size: 48, color: const Color(0xFFCBD5E1)),
          const SizedBox(height: 10),
          Text(text, textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.textSecondary)),
          if (retry) TextButton(onPressed: _load, child: const Text('Coba lagi')),
        ]),
      );

  Widget _card(HistoryRow r) {
    final (pos, color) = _position(r);
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 8),
      color: Colors.white,
      shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(12), side: const BorderSide(color: Color(0xFFE2E8F0))),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () => _openDetail(r),
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Expanded(child: Text(r.invoiceNo, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14.5))),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                decoration:
                    BoxDecoration(color: color.withValues(alpha: 0.12), borderRadius: BorderRadius.circular(20)),
                child: Text(pos, style: TextStyle(color: color, fontWeight: FontWeight.bold, fontSize: 11)),
              ),
            ]),
            const SizedBox(height: 2),
            Text(r.customerName,
                style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary),
                maxLines: 1,
                overflow: TextOverflow.ellipsis),
            const SizedBox(height: 8),
            Wrap(spacing: 12, runSpacing: 4, crossAxisAlignment: WrapCrossAlignment.center, children: [
              _meta(Icons.check_circle_outline, 'Selesai ${_time(r.doneAt?.toLocal())}'),
              _meta(Icons.timer_outlined, _dur(r.durationSec)),
              _meta(Icons.medication_outlined, '${r.itemCount} item'),
              if (_isCheck && r.pickerName.isNotEmpty) _meta(Icons.person_outline, 'Picker ${r.pickerName}'),
              if (!_isCheck && r.checkerName.isNotEmpty)
                _meta(Icons.verified_user_outlined, 'Checker ${r.checkerName}'),
            ]),
            if (r.rejected > 0 || r.cancelled > 0 || r.shipGroupNo.isNotEmpty) ...[
              const SizedBox(height: 6),
              Wrap(spacing: 6, runSpacing: 4, children: [
                if (r.rejected > 0) _tag('${r.rejected} item ditolak checker', const Color(0xFFD97706)),
                if (r.cancelled > 0) _tag('${r.cancelled} item dibatalkan', AppTheme.error),
                if (r.shipGroupNo.isNotEmpty) _tag('Grup ${r.shipGroupNo}', const Color(0xFFA21CAF)),
              ]),
            ],
            if (_isCheck && r.needPrint) ...[
              const SizedBox(height: 10),
              SizedBox(
                width: double.infinity,
                height: 44,
                child: ElevatedButton.icon(
                  style: ElevatedButton.styleFrom(backgroundColor: AppTheme.error, foregroundColor: Colors.white),
                  onPressed: r.printRequested || _printing != null ? null : () => _print(r),
                  icon: const Icon(Icons.print_rounded, size: 18),
                  label: Text(r.printRequested ? 'Menunggu Stasiun Cetak...' : 'CETAK FAKTUR', style: const TextStyle(fontWeight: FontWeight.bold)),
                ),
              ),
            ],
          ]),
        ),
      ),
    );
  }

  Widget _meta(IconData i, String t) => Row(mainAxisSize: MainAxisSize.min, children: [
        Icon(i, size: 14, color: AppTheme.textSecondary),
        const SizedBox(width: 3),
        Flexible(child: Text(t, style: const TextStyle(fontSize: 12, color: AppTheme.textPrimary))),
      ]);

  Widget _tag(String t, Color c) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
        decoration: BoxDecoration(color: c.withValues(alpha: 0.1), borderRadius: BorderRadius.circular(6)),
        child: Text(t, style: TextStyle(fontSize: 11, color: c, fontWeight: FontWeight.w600)),
      );

  void _openDetail(HistoryRow r) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.white,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(18))),
      builder: (_) => DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.7,
        maxChildSize: 0.95,
        builder: (ctx, sc) => _HistoryDetail(row: r, controller: sc, isCheck: _isCheck),
      ),
    );
  }
}

class _HistoryDetail extends StatelessWidget {
  final HistoryRow row;
  final ScrollController controller;
  final bool isCheck;
  const _HistoryDetail({required this.row, required this.controller, required this.isCheck});

  String _q(double q) => q == q.roundToDouble() ? q.toStringAsFixed(0) : q.toStringAsFixed(2);
  String _ed(DateTime? d) => d == null ? '' : ' • ED ${d.month.toString().padLeft(2, '0')}/${d.year}';

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<FulfillmentDetail>(
      future: FulfillmentService.detail(row.id),
      builder: (ctx, snap) {
        return ListView(
          controller: controller,
          padding: const EdgeInsets.fromLTRB(16, 10, 16, 24),
          children: [
            Center(
                child: Container(
                    width: 40,
                    height: 4,
                    decoration: BoxDecoration(color: const Color(0xFFCBD5E1), borderRadius: BorderRadius.circular(4)))),
            const SizedBox(height: 12),
            Text(row.invoiceNo, style: const TextStyle(fontSize: 17, fontWeight: FontWeight.bold)),
            Text(row.customerName, style: const TextStyle(color: AppTheme.textSecondary)),
            const SizedBox(height: 4),
            Text(
              [
                if (row.pickerName.isNotEmpty) 'Picker: ${row.pickerName}',
                if (row.checkerName.isNotEmpty) 'Checker: ${row.checkerName}'
              ].join('  •  '),
              style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary),
            ),
            const Divider(height: 22),
            if (snap.connectionState != ConnectionState.done)
              const Padding(padding: EdgeInsets.all(30), child: Center(child: CircularProgressIndicator()))
            else if (snap.hasError)
              Text(snap.error.toString().replaceAll('Exception: ', ''), style: const TextStyle(color: AppTheme.error))
            else
              ...snap.data!.lines.map((l) {
                final batches = isCheck ? l.checks : l.picks;
                return Padding(
                  padding: const EdgeInsets.only(bottom: 10),
                  child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Container(
                      width: 46,
                      padding: const EdgeInsets.symmetric(vertical: 3),
                      decoration: BoxDecoration(color: const Color(0xFFF1F5F9), borderRadius: BorderRadius.circular(6)),
                      child: Text(l.rack.isEmpty ? '-' : l.rack,
                          textAlign: TextAlign.center,
                          style: const TextStyle(fontSize: 11, fontWeight: FontWeight.bold, fontFamily: 'monospace')),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                        Text(l.productName, style: const TextStyle(fontWeight: FontWeight.w600)),
                        for (final b in batches)
                          Text('Batch ${b.batchNumber}${_ed(b.expiredDate)} • ${_q(b.qty)}',
                              style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
                      ]),
                    ),
                    Text('${_q(l.qty)} ${l.unitName}', style: const TextStyle(fontWeight: FontWeight.bold)),
                  ]),
                );
              }),
            if (snap.hasData && snap.data!.cancellations.isNotEmpty) ...[
              const Divider(height: 18),
              const Text('Item dibatalkan', style: TextStyle(fontWeight: FontWeight.bold, color: AppTheme.error)),
              const SizedBox(height: 4),
              ...snap.data!.cancellations.map((c) =>
                  Text('• ${c.productName} — ${_q(c.qty)} ${c.unitName}', style: const TextStyle(fontSize: 12.5))),
            ],
          ],
        );
      },
    );
  }
}
