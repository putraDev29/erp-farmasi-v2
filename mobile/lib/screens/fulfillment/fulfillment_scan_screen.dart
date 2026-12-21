import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';

import '../../config/app_theme.dart';
import '../../models/fulfillment_model.dart';
import '../../providers/auth_provider.dart';
import '../../services/fulfillment_service.dart';
import '../../services/notification_service.dart';
import '../../services/scan_feedback.dart';
import '../../widgets/weight.dart';
import 'cancel_alert_screen.dart';
import 'label_camera_screen.dart';

/// Picking (stage PICK) atau pengecekan (stage CHECK) satu nota.
/// Label ED (YYMMDDBATCH; label lama BATCH/YYMMDD & KODE/BATCH/YYMMDD) ditempel di setiap barang: satu scan = satu barang, 10 barang = 10 scan.
/// Daftar item diurutkan rak A-Z; item yang belum selesai di atas, yang lengkap dilipat di bawah.
/// Checker: tolak per item (alasan) → Kirim Revisi (picker hanya memperbaiki item itu) / Setuju Semua.
/// Grup kirim: hanya satu invoice yang tampil, pindah lewat dropdown; scan hanya masuk ke invoice yang dibuka.
class FulfillmentScanScreen extends StatefulWidget {
  final String saleId;
  final String stage; // PICK | CHECK
  const FulfillmentScanScreen({super.key, required this.saleId, required this.stage});

  @override
  State<FulfillmentScanScreen> createState() => _FulfillmentScanScreenState();
}

/// Item yang dipilih per nota, supaya tidak hilang saat keluar-masuk layar.
final Map<String, String> _filterBySale = {};

const _rejectReasons = ['Salah obat', 'Salah batch / ED', 'Qty kurang', 'Qty lebih', 'Kemasan rusak', 'ED terlalu dekat'];
const _problemReasons = ['Barang rusak', 'Lokasi rak salah', 'Barcode tidak terbaca', 'Stok fisik beda', 'Label ED tidak ada'];

class _FulfillmentScanScreenState extends State<FulfillmentScanScreen> {
  late String _saleId = widget.saleId;
  FulfillmentDetail? _d;
  bool _loading = true;
  bool _busy = false;
  String? _error;

  String? _lineFilter;
  String? _highlight;
  final _view = ValueNotifier<ScanView?>(null);

  // Scan cepat tidak boleh hilang: diproses berurutan satu per satu
  Future<void> _tail = Future.value();
  int _pending = 0;
  int _epoch = 0; // naik saat koneksi putus → antrean scan lama dibuang
  int _rev = 0; // naik tiap hasil scan → muat ulang yang lebih lama diabaikan

  bool get _working => _busy || _pending > 0;

  final _input = TextEditingController();
  final _fakturInput = TextEditingController();
  final _focus = FocusNode();
  Timer? _clock;
  int _clockTick = 0;
  StreamSubscription<FulfillmentEvent>? _sub;

  bool get _isPick => widget.stage == 'PICK';
  String get _stageName => _isPick ? 'Picking' : 'Cek';
  String get _pendingKey => '${widget.stage}|$_saleId';
  String get _myId => Provider.of<AuthProvider>(context, listen: false).user?.id ?? '';

  @override
  void initState() {
    super.initState();
    _restorePending();
    _load();
    _clock = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && _isPick && _d?.pickStartedAt != null) setState(() {});
      // Menunggu cetak: cek status tiap 3 detik (bila kabar dari server terlewat)
      final d = _d;
      if (mounted && !_loading && d != null && !_isPick && d.fulfillmentStatus == 'MENUNGGU_CETAK' && !d.isPrinted && _clockTick++ % 3 == 0) _load();
    });
    _sub = NotificationService.events.listen((e) {
      final d = _d;
      if (d == null) return;
      final related = e.saleId == _saleId || d.groupSales.any((g) => g.id == e.saleId);
      if (related) _load();
    });
  }

  void _restorePending() => _lineFilter = _filterBySale[_pendingKey];

  void _savePending() {
    final f = _lineFilter;
    f == null ? _filterBySale.remove(_pendingKey) : _filterBySale[_pendingKey] = f;
  }

  @override
  void dispose() {
    _savePending();
    _clock?.cancel();
    _sub?.cancel();
    _input.dispose();
    _fakturInput.dispose();
    _focus.dispose();
    _view.dispose();
    super.dispose();
  }

  String _err(Object e) => e.toString().replaceAll('Exception: ', '');

  Future<void> _load() async {
    final id = _saleId;
    final rev = _rev;
    try {
      final d = await FulfillmentService.detail(id);
      if (!mounted || id != _saleId) return; // sudah pindah invoice: jangan tampilkan item invoice lama
      if (rev != _rev) return await _load(); // ada scan masuk saat memuat: angkanya sudah usang
      setState(() {
        _d = d;
        _loading = false;
        _error = null;
      });
      // Nota sudah tidak di tangan saya (dilepas Admin / selesai di HP lain)
      final st = d.fulfillmentStatus;
      final stillMine = _isPick
          ? (st == 'PICKING' && d.pickerId == _myId)
          : ((st == 'CEK' || st == 'MENUNGGU_CETAK' || (st == 'SIAP_KIRIM' && d.isPrinted)) && d.checkerId == _myId);
      if (!stillMine && _myId.isNotEmpty) {
        await _info('Nota ${d.invoiceNo} tidak lagi di tangan Anda',
            'Status sekarang: ${fulfillmentStatusLabel[st] ?? st}. Kembali ke antrian.');
        if (mounted) Navigator.of(context).pop();
      }
    } catch (e) {
      if (!mounted || id != _saleId) return;
      setState(() {
        _error = _err(e);
        _loading = false;
      });
      if (_error!.contains('tidak ditemukan') || _error!.contains('tidak melalui alur')) {
        _filterBySale.remove(_pendingKey);
        await _info('Nota tidak tersedia', 'Nota ini sudah dihapus / dibatalkan Admin. Kembalikan barang yang sudah diambil ke raknya.');
        if (mounted) Navigator.of(context).pop();
      }
    }
  }

  Future<void> _info(String title, String body) => showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: Text(title),
          content: Text(body),
          actions: [ElevatedButton(onPressed: () => Navigator.pop(ctx), child: const Text('OK'))],
        ),
      );

  bool get _allComplete => _d != null && _d!.lines.isNotEmpty && _d!.lines.every((l) => l.complete(widget.stage));
  int get _rejectedCount => _d?.rejectedLines.length ?? 0;

  /// Invoice lain dalam grup kirim yang juga sedang saya kerjakan di tahap ini.
  List<GroupSale> get _myGroup {
    final d = _d;
    if (d == null || d.groupSales.length < 2) return [];
    return d.groupSales.where((g) {
      return _isPick ? (g.fulfillmentStatus == 'PICKING' && g.pickerId == _myId) : ((g.fulfillmentStatus == 'CEK' || g.fulfillmentStatus == 'MENUNGGU_CETAK') && g.checkerId == _myId);
    }).toList();
  }

  void _switchTo(String saleId) {
    if (saleId == _saleId || _working) return;
    _savePending();
    setState(() {
      _saleId = saleId;
      _loading = true;
      _restorePending();
      _highlight = null;
    });
    _view.value = null;
    _load();
  }

  /// Selesai setelah scan ini diproses server.
  Future<void> _onCode(String raw) {
    final code = raw.trim().toUpperCase();
    _input.clear();
    if (code.isEmpty || _busy) return Future.value();
    setState(() => _pending++);
    final epoch = _epoch;
    return _tail = _tail.then((_) => _scanOne(code, epoch));
  }

  Future<void> _scanOne(String code, int epoch) async {
    if (!mounted) return;
    if (epoch != _epoch) {
      setState(() => _pending--);
      return;
    }
    try {
      final r = await FulfillmentService.scan(_saleId, widget.stage, label: code, saleItemId: _lineFilter);
      if (!mounted) return;
      final l = r.detail.lines.where((x) => x.saleItemId == r.saleItemId).firstOrNull;
      final complete = l?.complete(widget.stage) ?? false;
      _rev++;
      setState(() {
        _d = r.detail;
        _highlight = r.saleItemId;
        if (complete) _lineFilter = null;
      });
      ScanFeedback.ok(complete: complete);
      _view.value = ScanView(
        ok: true,
        complete: complete,
        count: l == null ? '' : '${_fmtQty(l.done(widget.stage))}/${_fmtQty(l.target(widget.stage))}',
        title: l?.productName ?? '',
        message: complete ? 'LENGKAP' : 'Batch ${_batchOf(code)}',
        warning: r.warning,
      );
    } catch (e) {
      if (!mounted) return;
      if (e is TimeoutException || e is http.ClientException) {
        _epoch++;
        _rev++;
        _feedback(false, 'Koneksi bermasalah. Cek angka pada item sebelum lanjut scan.');
        await _load();
      } else {
        _feedback(false, _err(e));
        // Masih ada antrean: tahan sebentar supaya pesan merah terbaca
        if (_pending > 1) await Future.delayed(const Duration(milliseconds: 1500));
      }
    } finally {
      if (mounted) setState(() => _pending--);
    }
  }

  void _feedback(bool ok, String msg) {
    if (!mounted) return;
    ok ? ScanFeedback.ok() : ScanFeedback.error();
    _view.value = ScanView(ok: ok, message: msg);
  }

  Future<void> _camera() async {
    _focus.unfocus();
    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => LabelCameraScreen(view: _view, onCode: _onCode)));
  }

  /// one: kurangi satu barang; selain itu seluruh hasil scan batch dibatalkan.
  Future<void> _undo(FulfillmentPick p, {bool one = false}) async {
    if (!one && !await _confirm('Batalkan semua scan batch ini?', 'Batch ${p.batchNumber}: ${_fmtQty(p.qty)} barang kembali ke 0.', yes: 'Batalkan Scan')) return;
    if (!mounted || _working) return;
    setState(() => _busy = true);
    try {
      final d = await FulfillmentService.undo(_saleId, p.id, one: one);
      if (!mounted) return;
      HapticFeedback.selectionClick();
      _rev++;
      setState(() => _d = d);
      _view.value = null;
    } catch (e) {
      _feedback(false, _err(e));
    } finally {
      if (mounted) setState(() => _busy = false);
      _focus.requestFocus();
    }
  }

  Future<bool> _confirm(String title, String body, {String yes = 'Ya', Color? color}) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(title),
        content: Text(body),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          ElevatedButton(
            style: color == null ? null : ElevatedButton.styleFrom(backgroundColor: color, foregroundColor: Colors.white),
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(yes),
          ),
        ],
      ),
    );
    return ok == true;
  }

  /// Lembar pilihan alasan (chip) + catatan bebas. Mengembalikan teks gabungan.
  Future<String?> _reasonSheet({
    required String title,
    required String subtitle,
    required List<String> reasons,
    required String button,
    required Color color,
    bool requireText = false,
    List<FulfillmentLine>? lines,
    void Function(String?)? onLine,
  }) {
    final picked = <String>{};
    final c = TextEditingController();
    String? lineId;
    return showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(20))),
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setS) => Padding(
          padding: EdgeInsets.fromLTRB(18, 16, 18, 16 + MediaQuery.of(ctx).viewInsets.bottom),
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            Center(child: Container(width: 40, height: 4, decoration: BoxDecoration(color: Colors.grey.shade300, borderRadius: BorderRadius.circular(2)))),
            const SizedBox(height: 12),
            Text(title, style: const TextStyle(fontSize: 17, fontWeight: FontWeight.bold)),
            Text(subtitle, style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
            if (lines != null && lines.isNotEmpty) ...[
              const SizedBox(height: 10),
              DropdownButtonFormField<String?>(
                initialValue: lineId,
                isExpanded: true,
                decoration: const InputDecoration(labelText: 'Item terkait (opsional)', isDense: true, border: OutlineInputBorder()),
                items: [
                  const DropdownMenuItem<String?>(value: null, child: Text('Seluruh nota')),
                  ...lines.map((l) => DropdownMenuItem<String?>(value: l.saleItemId, child: Text(l.productName, overflow: TextOverflow.ellipsis))),
                ],
                onChanged: (v) {
                  setS(() => lineId = v);
                  onLine?.call(v);
                },
              ),
            ],
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: reasons
                  .map((r) => FilterChip(
                        label: Text(r),
                        selected: picked.contains(r),
                        selectedColor: color.withValues(alpha: 0.15),
                        checkmarkColor: color,
                        onSelected: (v) => setS(() => v ? picked.add(r) : picked.remove(r)),
                      ))
                  .toList(),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: c,
              maxLines: 2,
              decoration: const InputDecoration(hintText: 'Catatan tambahan, mis. "kurang 2 strip"', border: OutlineInputBorder(), isDense: true),
              onChanged: (_) => setS(() {}),
            ),
            const SizedBox(height: 14),
            SizedBox(
              width: double.infinity,
              height: 50,
              child: ElevatedButton(
                style: ElevatedButton.styleFrom(backgroundColor: color, foregroundColor: Colors.white, shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
                onPressed: (picked.isEmpty && c.text.trim().isEmpty) || (requireText && picked.isEmpty && c.text.trim().isEmpty)
                    ? null
                    : () => Navigator.pop(ctx, [...picked, if (c.text.trim().isNotEmpty) c.text.trim()].join('; ')),
                child: Text(button, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15)),
              ),
            ),
          ]),
        ),
      ),
    );
  }

  // ── Checker: tolak / batal tolak per item ──
  Future<void> _rejectLine(FulfillmentLine l) async {
    final note = await _reasonSheet(
      title: 'Tolak item',
      subtitle: '${l.productName} • ${_fmtQty(l.qty)} ${l.unitName}',
      reasons: _rejectReasons,
      button: 'Tandai DITOLAK',
      color: AppTheme.error,
    );
    if (note == null) return;
    setState(() => _busy = true);
    try {
      final d = await FulfillmentService.rejectItem(_saleId, l.saleItemId, note);
      HapticFeedback.mediumImpact();
      if (mounted) setState(() => _d = d);
    } catch (e) {
      _feedback(false, _err(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _unrejectLine(FulfillmentLine l) async {
    setState(() => _busy = true);
    try {
      final d = await FulfillmentService.unrejectItem(_saleId, l.saleItemId);
      if (mounted) setState(() => _d = d);
    } catch (e) {
      _feedback(false, _err(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _problem() async {
    String? lineId;
    final note = await _reasonSheet(
      title: 'Catatan Masalah',
      subtitle: 'Dikirim ke Admin. Status nota tidak berubah.',
      reasons: _problemReasons,
      button: 'Kirim ke Admin',
      color: AppTheme.warning,
      lines: _d?.lines,
      onLine: (v) => lineId = v,
    );
    if (note == null) return;
    try {
      final m = await FulfillmentService.problem(_saleId, widget.stage, note, saleItemId: lineId);
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: AppTheme.success, content: Text(m)));
    } catch (e) {
      _feedback(false, _err(e));
    }
  }

  Future<void> _short() async {
    final note = await _reasonSheet(
      title: 'Lapor Stok Kurang',
      subtitle: 'Nota dikembalikan ke Admin untuk revisi qty.',
      reasons: const ['Stok rak habis', 'Stok kurang dari nota', 'Batch ED tidak layak'],
      button: 'Laporkan',
      color: AppTheme.warning,
    );
    if (note == null) return;
    await _transition('short', note: note);
  }

  Future<void> _release() async {
    final ok = await _confirm(
      'Serahkan Tugas?',
      'Nota ${_d?.invoiceNo} kembali ke antrian agar diambil rekan lain. Hasil scan $_stageName Anda di nota ini dihapus — kembalikan barang yang sudah diambil ke raknya.',
      yes: 'Serahkan',
      color: AppTheme.warning,
    );
    if (ok) await _transition('release');
  }

  Future<void> _ackCheckerCancels() async {
    setState(() => _busy = true);
    try {
      await FulfillmentService.checkerAckCancellations(_saleId);
      HapticFeedback.mediumImpact();
      await _load();
    } catch (e) {
      _feedback(false, e.toString().replaceAll('Exception: ', ''));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _checkerCancelBox(List<CancelItem> list) => Container(
        margin: const EdgeInsets.only(bottom: 10),
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(color: const Color(0xFFFFF1F2), borderRadius: BorderRadius.circular(12), border: Border.all(color: AppTheme.error, width: 1.8)),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Row(children: [
            const Icon(Icons.remove_shopping_cart_outlined, color: AppTheme.error),
            const SizedBox(width: 8),
            Expanded(child: Text('${list.length} item DIBATALKAN — keluarkan dari paket', style: const TextStyle(fontWeight: FontWeight.bold, color: AppTheme.error, fontSize: 14))),
          ]),
          const SizedBox(height: 8),
          ...list.map((c) => Padding(
                padding: const EdgeInsets.only(bottom: 4),
                child: Text('${c.productName}  ${_fmtQty(c.qty)} ${c.unitName}${c.reason.isNotEmpty ? '  (${c.reason})' : ''}',
                    style: const TextStyle(fontSize: 13, color: Color(0xFF7F1D1D), decoration: TextDecoration.lineThrough, fontWeight: FontWeight.w600)),
              )),
          const SizedBox(height: 6),
          const Text('Item ini tidak bisa discan. Setelah dikeluarkan, tekan KONFIRMASI — item hilang dari daftar.', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
          const SizedBox(height: 10),
          SizedBox(
            height: 46,
            child: ElevatedButton.icon(
              style: ElevatedButton.styleFrom(backgroundColor: AppTheme.error, foregroundColor: Colors.white, shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10))),
              onPressed: _busy ? null : _ackCheckerCancels,
              icon: const Icon(Icons.check_circle_outline),
              label: const Text('KONFIRMASI SUDAH DIKELUARKAN', style: TextStyle(fontWeight: FontWeight.bold)),
            ),
          ),
        ]),
      );

  Future<void> _finish() async {
    if (!_isPick && _d!.cancellations.any((c) => c.needCheckerAck)) {
      _feedback(false, 'Konfirmasi dulu item yang DIBATALKAN');
      return;
    }
    if (!_allComplete) {
      final left = _d!.lines.where((l) => !l.complete(widget.stage)).length;
      _feedback(false, 'Masih ada $left item belum lengkap');
      return;
    }
    final ok = await _confirm(
      _isPick ? 'Selesai picking ${_d!.invoiceNo}?' : 'Setuju semua item ${_d!.invoiceNo}?',
      _isPick
          ? (_d!.checkerId != null ? 'Item revisi dikirim kembali ke checker ${_d!.checkerName}.' : 'Nota masuk antrian Checker.')
          : 'Semua item sesuai. Stok & jurnal dibukukan. Berikutnya: CETAK FAKTUR, lalu scan barcode faktur untuk masuk Pengiriman.',
      yes: _isPick ? 'Selesai' : 'Setuju Semua',
      color: AppTheme.success,
    );
    if (ok) await _transition('finish');
  }

  Future<void> _sendRevision() async {
    final n = _rejectedCount;
    final ok = await _confirm(
      'Kirim revisi ke picker?',
      '$n item ditolak dikembalikan ke picker ${_d?.pickerName ?? ''}. Picker hanya memperbaiki item itu, lalu nota kembali ke Anda.',
      yes: 'Kirim Revisi',
      color: AppTheme.error,
    );
    if (ok) await _transition('reject');
  }

  Future<void> _transition(String action, {String? note}) async {
    setState(() => _busy = true);
    try {
      final msg = await FulfillmentService.transition(_saleId, widget.stage, action, note: note);
      if (!mounted) return;
      _lineFilter = null;
      _filterBySale.remove(_pendingKey);
      HapticFeedback.mediumImpact();
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: AppTheme.success, content: Text(msg)));
      // Checker: setelah Setuju Semua tetap di layar ini → Cetak Faktur & serah ke Pengiriman
      if (action == 'finish' && !_isPick) {
        await _load();
        if (mounted) setState(() => _busy = false);
        return;
      }
      // Grup kirim: lanjut ke invoice berikutnya yang masih saya pegang
      if (action == 'finish') {
        final next = _myGroup.where((g) => g.id != _saleId).toList();
        if (next.isNotEmpty) {
          setState(() => _busy = false);
          _switchTo(next.first.id);
          return;
        }
      }
      Navigator.of(context).pop(true);
    } catch (e) {
      _feedback(false, _err(e));
      setState(() => _busy = false);
    }
  }

  /// Batch: setelah 6 angka ED (label baru), atau bagian sebelum ED (label lama).
  String _batchOf(String code) {
    final p = code.split('/');
    if (p.length < 2) return code.length > 6 ? code.substring(6) : '';
    return p[p.length - 2];
  }

  String _fmtQty(double q) => q == q.roundToDouble() ? q.toStringAsFixed(0) : q.toStringAsFixed(2);
  String _fmtDate(DateTime? d) => d == null ? '-' : DateFormat('dd/MM/yyyy').format(d);

  // ── UI ──
  @override
  Widget build(BuildContext context) {
    final d = _d;
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(
        backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle,
        foregroundColor: AppTheme.textPrimary,
        elevation: 0,
        titleSpacing: 0,
        title: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('$_stageName ${d?.invoiceNo ?? ''}',
              maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
          if (d != null) Text('${d.customerName} • ${totalWeightText(d.totalWeight, d.weightMissing)}', maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
        ]),
        actions: [
          if (d != null && _isPick) _timerChip(d),
          PopupMenuButton<String>(
            onSelected: (v) {
              switch (v) {
                case 'problem':
                  _problem();
                  break;
                case 'short':
                  _short();
                  break;
                case 'release':
                  _release();
                  break;
              }
            },
            itemBuilder: (_) => [
              const PopupMenuItem(value: 'problem', child: ListTile(dense: true, leading: Icon(Icons.report_outlined), title: Text('Catatan Masalah'))),
              if (_isPick) const PopupMenuItem(value: 'short', child: ListTile(dense: true, leading: Icon(Icons.inventory_outlined), title: Text('Lapor Stok Kurang'))),
              const PopupMenuItem(value: 'release', child: ListTile(dense: true, leading: Icon(Icons.swap_horiz), title: Text('Serahkan Tugas'))),
            ],
          ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : d == null
              ? Center(child: Text(_error ?? 'Nota tidak ditemukan'))
              : _awaitingPrint(d)
                  ? Column(children: [
                      if (_myGroup.length > 1 || d.shipGroupNo.isNotEmpty) _groupBar(d),
                      Expanded(child: _printPanel(d)),
                    ])
                  : Column(children: [
                      if (_myGroup.length > 1 || d.shipGroupNo.isNotEmpty) _groupBar(d),
                      _scanPanel(d),
                      Expanded(key: ValueKey(d.id), child: _lineList(d)),
                    ]),
      bottomNavigationBar: d == null || _awaitingPrint(d) ? null : _bottomBar(d),
    );
  }

  Widget _timerChip(FulfillmentDetail d) {
    if (d.pickStartedAt == null || d.pickLimitMin <= 0) return const SizedBox.shrink();
    final left = Duration(minutes: d.pickLimitMin) - DateTime.now().difference(d.pickStartedAt!);
    final late = left.isNegative;
    final a = left.abs();
    final txt = '${late ? '+' : ''}${a.inMinutes}:${(a.inSeconds % 60).toString().padLeft(2, '0')}';
    final c = late ? AppTheme.error : (left.inMinutes < 2 ? AppTheme.warning : AppTheme.success);
    return Container(
      margin: const EdgeInsets.symmetric(vertical: 12),
      padding: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(color: c.withValues(alpha: 0.12), borderRadius: BorderRadius.circular(8)),
      child: Row(children: [
        Icon(late ? Icons.alarm_on : Icons.timer_outlined, size: 16, color: c),
        const SizedBox(width: 4),
        Text(txt, style: TextStyle(fontWeight: FontWeight.bold, color: c, fontFeatures: const [FontFeature.tabularFigures()])),
      ]),
    );
  }

  /// Grup kirim: hanya satu invoice yang tampil; pindah invoice lewat dropdown.
  Widget _groupBar(FulfillmentDetail d) {
    const purple = Color(0xFF86198F);
    final mine = _myGroup.map((g) => g.id).toSet();
    final options = d.groupSales.where((g) => g.id == d.id || mine.contains(g.id)).toList();
    return Container(
      width: double.infinity,
      color: const Color(0xFFFDF4FF),
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          const Icon(Icons.layers, size: 16, color: Color(0xFFA21CAF)),
          const SizedBox(width: 6),
          Expanded(
            child: Text('Grup kirim ${d.shipGroupNo} — ${d.groupSales.length} invoice, 1 Surat Jalan',
                style: const TextStyle(fontSize: 12, fontWeight: FontWeight.bold, color: purple)),
          ),
        ]),
        if (options.length > 1) ...[
          const SizedBox(height: 6),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            decoration: BoxDecoration(
              color: Colors.white,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: const Color(0xFFE879F9)),
            ),
            child: DropdownButtonHideUnderline(
              child: DropdownButton<String>(
                value: d.id,
                isExpanded: true,
                icon: const Icon(Icons.expand_more, color: purple),
                items: options
                    .map((g) => DropdownMenuItem(
                          value: g.id,
                          child: Text('${g.invoiceNo}  •  ${g.itemCount} item',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
                        ))
                    .toList(),
                onChanged: _working ? null : (id) => id == null ? null : _switchTo(id),
              ),
            ),
          ),
        ],
      ]),
    );
  }

  Widget _scanPanel(FulfillmentDetail d) {
    String? lineName;
    if (_lineFilter != null) {
      lineName = d.lines.where((l) => l.saleItemId == _lineFilter).map((l) => l.productName).firstOrNull;
    }
    return Container(
      color: Colors.white,
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 10),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        ValueListenableBuilder<ScanView?>(valueListenable: _view, builder: (_, v, __) => ScanResultPanel(view: v)),
        const SizedBox(height: 8),
        Row(children: [
          Expanded(
            child: TextField(
              controller: _input,
              focusNode: _focus,
              autofocus: true,
              textInputAction: TextInputAction.done,
              onEditingComplete: () {}, // fokus tetap di sini supaya alat scanner bisa terus menembak
              onSubmitted: _onCode,
              decoration: InputDecoration(
                isDense: true,
                hintText: 'Scan label ED',
                prefixIcon: const Icon(Icons.qr_code_2, size: 20),
                border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
              ),
            ),
          ),
          const SizedBox(width: 8),
          SizedBox(
            height: 48,
            width: 56,
            child: ElevatedButton(
              style: ElevatedButton.styleFrom(
                backgroundColor: AppTheme.secondary,
                foregroundColor: Colors.white,
                padding: EdgeInsets.zero,
                shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
              ),
              onPressed: _busy ? null : _camera,
              child: _working
                  ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white))
                  : const Icon(Icons.photo_camera_outlined, size: 26),
            ),
          ),
        ]),
        if (lineName != null)
          Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Row(children: [
              Expanded(child: Text('Untuk item: $lineName', style: const TextStyle(fontSize: 11, color: AppTheme.secondary))),
              InkWell(onTap: () => setState(() => _lineFilter = null), child: const Icon(Icons.close, size: 16)),
            ]),
          ),
      ]),
    );
  }

  Widget _banner(IconData icon, Color c, Color bg, String title, String body, {Widget? action}) => Container(
        margin: const EdgeInsets.only(bottom: 8),
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(10), border: Border.all(color: c.withValues(alpha: 0.5))),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Icon(icon, color: c),
          const SizedBox(width: 10),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: TextStyle(fontWeight: FontWeight.bold, color: c, fontSize: 13)),
              if (body.isNotEmpty) Text(body, style: const TextStyle(fontSize: 12, color: AppTheme.textPrimary)),
              if (action != null) Padding(padding: const EdgeInsets.only(top: 6), child: action),
            ]),
          ),
        ]),
      );

  Widget _lineList(FulfillmentDetail d) {
    final st = widget.stage;
    final pending = d.lines.where((l) => !l.complete(st) || l.rejected).toList();
    final done = d.lines.where((l) => l.complete(st) && !l.rejected).toList();
    final revised = d.lines.where((l) => l.revised).length;
    final cancels = _isPick ? d.cancellations : d.cancellations.where((c) => !c.needCheckerAck && c.status != 'SELESAI').toList();
    final checkerCancels = _isPick ? <CancelItem>[] : d.cancellations.where((c) => c.needCheckerAck).toList();
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
        children: [
          if (checkerCancels.isNotEmpty) _checkerCancelBox(checkerCancels),
          if (cancels.isNotEmpty)
            _banner(
              Icons.cancel,
              AppTheme.error,
              const Color(0xFFFFF1F2),
              '${cancels.length} item DIBATALKAN Admin — jangan diambil',
              cancels.map((c) => '• ${c.productName} ${_fmtQty(c.qty)} ${c.unitName}${c.mustReturn ? ' (kembalikan ke rak)' : ''}').join('\n'),
              action: _isPick && cancels.any((c) => c.unread || c.mustReturn)
                  ? OutlinedButton.icon(
                      style: OutlinedButton.styleFrom(foregroundColor: AppTheme.error),
                      onPressed: () async {
                        await CancelAlert.openReturns();
                        _load();
                      },
                      icon: const Icon(Icons.assignment_return_outlined, size: 18),
                      label: const Text('Tangani sekarang'),
                    )
                  : null,
            ),
          if (_isPick && d.isRework)
            _banner(Icons.replay, AppTheme.error, const Color(0xFFFFF1F2), 'REVISI DARI CHECKER ${d.checkerName}',
                'Perbaiki hanya $_rejectedCount item bertanda merah. Item lain sudah benar, jangan diubah.'),
          if (!_isPick && revised > 0)
            _banner(Icons.fact_check, AppTheme.warning, const Color(0xFFFFFBEB), 'Cek ulang $revised item yang diperbaiki picker', ''),
          if (d.note.isNotEmpty && !(_isPick && d.isRework))
            _banner(Icons.info_outline, AppTheme.warning, const Color(0xFFFFFBEB), 'Catatan', d.note),
          if (pending.isEmpty && done.isNotEmpty)
            _banner(Icons.check_circle, AppTheme.success, const Color(0xFFECFDF5),
                _isPick ? 'Semua item sudah diambil' : 'Semua item sudah dicek', 'Tekan ${_finishLabel(d)} di bawah.'),
          ...pending.map(_lineCard),
          if (done.isNotEmpty)
            Theme(
              data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
              child: ExpansionTile(
                tilePadding: const EdgeInsets.symmetric(horizontal: 4),
                initiallyExpanded: pending.isEmpty || !_isPick,
                title: Text('Sudah lengkap (${done.length})', style: const TextStyle(fontSize: 13, fontWeight: FontWeight.bold, color: AppTheme.success)),
                children: done.map(_lineCard).toList(),
              ),
            ),
        ],
      ),
    );
  }

  String _finishLabel(FulfillmentDetail d) =>
      d.groupSales.length > 1 ? (_isPick ? 'SELESAI INVOICE INI' : 'SETUJU INVOICE INI') : (_isPick ? 'SELESAI SEMUA' : 'SETUJU SEMUA');

  Widget _lineCard(FulfillmentLine l) {
    final st = widget.stage;
    final complete = l.complete(st) && !l.rejected;
    final target = l.target(st);
    final done = l.done(st);
    final selected = _lineFilter == l.saleItemId;
    final scans = l.scans(st);
    final borderColor = l.rejected
        ? AppTheme.error
        : selected
            ? AppTheme.secondary
            : (_highlight == l.saleItemId ? AppTheme.primary : (complete ? AppTheme.success.withValues(alpha: 0.4) : AppTheme.borderLight));
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 8),
      color: l.rejected ? const Color(0xFFFFF1F2) : (complete ? const Color(0xFFF0FDF4) : Colors.white),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: BorderSide(color: borderColor, width: l.rejected || selected || _highlight == l.saleItemId ? 1.8 : 1),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: complete ? null : () => setState(() => _lineFilter = selected ? null : l.saleItemId),
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              // Rak besar di kiri: jalur ambil
              Container(
                width: 52,
                padding: const EdgeInsets.symmetric(vertical: 6),
                decoration: BoxDecoration(
                  color: complete ? AppTheme.success.withValues(alpha: 0.12) : const Color(0xFFF1F5F9),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Column(children: [
                  const Text('RAK', style: TextStyle(fontSize: 8.5, color: AppTheme.textMuted, fontWeight: FontWeight.bold)),
                  Text(l.rack.isEmpty ? '-' : l.rack,
                      textAlign: TextAlign.center,
                      maxLines: 2,
                      style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w900, color: AppTheme.textPrimary)),
                ]),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text(l.productName, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14)),
                  const SizedBox(height: 2),
                  Text(l.productCode, style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
                ]),
              ),
              Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
                Text('${_fmtQty(done)}/${_fmtQty(target)}',
                    style: TextStyle(fontSize: 17, fontWeight: FontWeight.w900, color: complete ? AppTheme.success : AppTheme.textPrimary)),
                Text(l.unitName, style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
                Text(lineWeightText(target, l.unitWeight), style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
              ]),
            ]),
            if (l.rejected)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Row(children: [
                  const Icon(Icons.block, size: 16, color: AppTheme.error),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text('DITOLAK: ${l.checkNote}', style: const TextStyle(fontSize: 12, fontWeight: FontWeight.bold, color: AppTheme.error)),
                  ),
                ]),
              ),
            if (l.revised)
              const Padding(
                padding: EdgeInsets.only(top: 6),
                child: Text('Sudah diperbaiki picker — cek ulang', style: TextStyle(fontSize: 12, fontWeight: FontWeight.bold, color: AppTheme.warning)),
              ),
            if (!_isPick && l.picks.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text('Diambil picker: ${l.picks.map((p) => '${p.batchNumber} (${_fmtQty(p.qty)})').join(', ')}',
                    style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
              ),
            if (_isPick && !complete && l.suggestions.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(
                  'Ambil dulu (FEFO): ${l.suggestions.map((s) => '${s.batchNumber} ED ${_fmtDate(s.expiredDate)} (stok ${_fmtQty(s.availableQty)})').join(' • ')}',
                  style: const TextStyle(fontSize: 11.5, color: AppTheme.primaryDark),
                ),
              ),
            ...scans.map((p) => Padding(
                  padding: const EdgeInsets.only(top: 4),
                  child: Row(children: [
                    const Icon(Icons.qr_code_scanner, size: 14, color: AppTheme.textMuted),
                    const SizedBox(width: 6),
                    Expanded(
                      child: Text('Batch ${p.batchNumber} • ED ${_fmtDate(p.expiredDate)} • ${_fmtQty(p.qty)} ${l.unitName}',
                          style: const TextStyle(fontSize: 11.5)),
                    ),
                    SizedBox(
                      height: 34,
                      child: OutlinedButton(
                        style: OutlinedButton.styleFrom(
                          foregroundColor: AppTheme.error,
                          side: const BorderSide(color: AppTheme.error),
                          padding: const EdgeInsets.symmetric(horizontal: 12),
                          minimumSize: const Size(48, 34),
                        ),
                        onPressed: _working ? null : () => _undo(p, one: true),
                        child: const Text('−1', style: TextStyle(fontWeight: FontWeight.bold)),
                      ),
                    ),
                    IconButton(
                      tooltip: 'Batalkan semua scan batch ini',
                      visualDensity: VisualDensity.compact,
                      onPressed: _working ? null : () => _undo(p),
                      icon: const Icon(Icons.delete_outline, size: 20, color: AppTheme.textMuted),
                    ),
                  ]),
                )),
            if (!_isPick)
              Align(
                alignment: Alignment.centerRight,
                child: Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: l.rejected
                      ? TextButton.icon(
                          onPressed: _working ? null : () => _unrejectLine(l),
                          icon: const Icon(Icons.undo, size: 18),
                          label: const Text('Batal tolak'),
                        )
                      : OutlinedButton.icon(
                          style: OutlinedButton.styleFrom(foregroundColor: AppTheme.error, side: const BorderSide(color: AppTheme.error)),
                          onPressed: _working ? null : () => _rejectLine(l),
                          icon: const Icon(Icons.block, size: 18),
                          label: const Text('Tolak item'),
                        ),
                ),
              ),
          ]),
        ),
      ),
    );
  }

  Widget _bottomBar(FulfillmentDetail d) {
    final total = d.lines.length;
    final ok = d.lines.where((l) => l.complete(widget.stage) && !l.rejected).length;
    final rejected = _rejectedCount;
    Widget primary;
    if (!_isPick && rejected > 0) {
      primary = _bigButton('KIRIM REVISI ($rejected item)', Icons.reply, AppTheme.error, _working ? null : _sendRevision);
    } else {
      final ready = _allComplete;
      primary = _bigButton(
        _finishLabel(d),
        _isPick ? Icons.check_circle_outline : Icons.verified_outlined,
        ready ? AppTheme.success : AppTheme.textMuted,
        _working || !ready ? null : _finish,
      );
    }
    return SafeArea(
      child: Container(
        decoration: const BoxDecoration(color: Colors.white, border: Border(top: BorderSide(color: AppTheme.borderLight))),
        padding: const EdgeInsets.fromLTRB(12, 8, 12, 10),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Row(children: [
            Expanded(
              child: ClipRRect(
                borderRadius: BorderRadius.circular(4),
                child: LinearProgressIndicator(
                  value: total == 0 ? 0 : ok / total,
                  minHeight: 6,
                  backgroundColor: const Color(0xFFE2E8F0),
                  valueColor: const AlwaysStoppedAnimation(AppTheme.success),
                ),
              ),
            ),
            const SizedBox(width: 8),
            Text('$ok/$total item', style: const TextStyle(fontSize: 12, fontWeight: FontWeight.bold)),
          ]),
          const SizedBox(height: 8),
          Row(children: [
            SizedBox(
              height: 52,
              child: OutlinedButton(
                style: OutlinedButton.styleFrom(
                  foregroundColor: AppTheme.textSecondary,
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                ),
                onPressed: _working ? null : _release,
                child: const Column(mainAxisAlignment: MainAxisAlignment.center, children: [
                  Icon(Icons.swap_horiz, size: 20),
                  Text('Serahkan', style: TextStyle(fontSize: 10.5)),
                ]),
              ),
            ),
            const SizedBox(width: 8),
            Expanded(child: primary),
          ]),
        ]),
      ),
    );
  }

  // ── Cetak Faktur → scan barcode faktur → Pengiriman (checker) ──
  // Tetap tampil setelah masuk Pengiriman (SIAP_KIRIM) supaya checker melihat konfirmasinya
  bool _awaitingPrint(FulfillmentDetail d) =>
      !_isPick && (d.fulfillmentStatus == 'MENUNGGU_CETAK' || (d.fulfillmentStatus == 'SIAP_KIRIM' && d.isPrinted));

  void _nextOrClose() {
    final next = _myGroup.where((g) => g.id != _saleId).toList();
    if (next.isNotEmpty) {
      _switchTo(next.first.id);
      return;
    }
    Navigator.of(context).pop(true);
  }

  Future<void> _printFaktur() async {
    if (_d != null && _d!.cancellations.any((c) => c.needCheckerAck)) {
      _feedback(false, 'Konfirmasi dulu item yang DIBATALKAN');
      return;
    }
    setState(() => _busy = true);
    try {
      final msg = await FulfillmentService.printFaktur(_saleId);
      HapticFeedback.mediumImpact();
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(msg)));
      await _load();
    } catch (e) {
      _feedback(false, _err(e));
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: AppTheme.error, content: Text(_err(e))));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  bool _fakturOpen = false; // kamera scan faktur sedang terbuka

  /// Scan barcode di kertas faktur. Cocok → pengecekan selesai, nota masuk Pengiriman.
  Future<void> _handover(String raw) async {
    final code = raw.trim();
    _fakturInput.clear();
    if (code.isEmpty || _busy) return;
    setState(() => _busy = true);
    try {
      final msg = await FulfillmentService.handover(_saleId, code);
      _feedback(true, msg);
      HapticFeedback.mediumImpact();
      if (_fakturOpen && mounted) {
        _fakturOpen = false;
        Navigator.of(context).pop();
      }
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: AppTheme.success, content: Text(msg)));
      await _load();
    } catch (e) {
      _feedback(false, _err(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _fakturCamera() async {
    _view.value = null;
    _fakturOpen = true;
    await Navigator.of(context).push(MaterialPageRoute(
        builder: (_) => LabelCameraScreen(
            view: _view, onCode: _handover, title: 'Scan barcode faktur', hint: 'Arahkan kamera ke barcode di kertas faktur ${_d?.invoiceNo ?? ''}.')));
    _fakturOpen = false;
  }

  Widget _printPanel(FulfillmentDetail d) {
    final job = d.printJob;
    final printed = d.isPrinted;
    final handed = d.fulfillmentStatus == 'SIAP_KIRIM'; // faktur sudah discan, masuk Pengiriman
    final pending = job?.pending ?? false;
    String two(int n) => n.toString().padLeft(2, '0');
    String hm(DateTime? t) => t == null ? '-' : '${two(t.hour)}:${two(t.minute)}';

    Widget step(int n, String title, String sub, {required bool done, required bool active}) => Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          CircleAvatar(
            radius: 14,
            backgroundColor: done ? AppTheme.success : (active ? AppTheme.secondary : const Color(0xFFE2E8F0)),
            child: done ? const Icon(Icons.check, size: 16, color: Colors.white) : Text('$n', style: TextStyle(color: active ? Colors.white : AppTheme.textSecondary, fontWeight: FontWeight.bold)),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: TextStyle(fontWeight: FontWeight.bold, fontSize: 14, color: done || active ? AppTheme.textPrimary : AppTheme.textSecondary)),
              Text(sub, style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            ]),
          ),
        ]);

    String status;
    Color statusColor;
    IconData statusIcon;
    if (handed) {
      status = 'Pengecekan selesai. Nota sudah masuk Pengiriman. Sertakan faktur di paket.';
      statusColor = AppTheme.success;
      statusIcon = Icons.check_circle;
    } else if (printed) {
      status = 'Faktur dicetak ${hm(d.printedAt)}${job != null && job.stationName.isNotEmpty ? ' di ${job.stationName}' : ''}. Ambil faktur di printer, lalu scan barcode-nya.';
      statusColor = AppTheme.secondary;
      statusIcon = Icons.qr_code_scanner;
    } else if (job?.status == 'PROSES') {
      status = 'Sedang dicetak di ${job!.stationName}...';
      statusColor = AppTheme.secondary;
      statusIcon = Icons.print;
    } else if (job?.status == 'ANTRI') {
      status = d.stationOnline ? 'Menunggu giliran di Stasiun Cetak...' : 'Stasiun Cetak tidak aktif. Minta Admin membuka halaman Stasiun Cetak di PC.';
      statusColor = d.stationOnline ? AppTheme.secondary : AppTheme.warning;
      statusIcon = d.stationOnline ? Icons.hourglass_top : Icons.print_disabled;
    } else if (job?.status == 'GAGAL') {
      status = 'Cetak gagal: ${job!.error}. Periksa printer lalu tekan Cetak Faktur lagi.';
      statusColor = AppTheme.error;
      statusIcon = Icons.error;
    } else {
      status = 'Faktur belum dicetak. Order tertahan dan tidak masuk menu Pengiriman.';
      statusColor = AppTheme.error;
      statusIcon = Icons.warning_amber_rounded;
    }

    return ListView(padding: const EdgeInsets.fromLTRB(16, 16, 16, 24), children: [
      if (!printed)
        Container(
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(color: const Color(0xFFFEF2F2), borderRadius: BorderRadius.circular(14), border: Border.all(color: AppTheme.error, width: 1.6)),
          child: const Row(children: [
            Icon(Icons.print_disabled, color: AppTheme.error, size: 30),
            SizedBox(width: 10),
            Expanded(
              child: Text('FAKTUR BELUM DICETAK', style: TextStyle(color: AppTheme.error, fontWeight: FontWeight.w900, fontSize: 17, letterSpacing: 0.5)),
            ),
          ]),
        ),
      if (!printed) const SizedBox(height: 14),
      Container(
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(14), border: Border.all(color: const Color(0xFFE2E8F0))),
        child: Column(children: [
          step(1, 'Lulus cek', 'Stok & jurnal sudah dibukukan', done: true, active: false),
          const SizedBox(height: 12),
          step(2, 'Cetak Faktur', 'Tercetak di PC Stasiun Cetak & tercatat otomatis', done: printed, active: !printed),
          const SizedBox(height: 12),
          step(3, 'Scan barcode faktur', 'Pengecekan selesai, nota masuk Pengiriman', done: handed, active: printed && !handed),
        ]),
      ),
      const SizedBox(height: 14),
      Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(color: statusColor.withValues(alpha: 0.1), borderRadius: BorderRadius.circular(12)),
        child: Row(children: [
          Icon(statusIcon, color: statusColor),
          const SizedBox(width: 10),
          Expanded(child: Text(status, style: TextStyle(color: statusColor, fontWeight: FontWeight.w600, fontSize: 13))),
        ]),
      ),
      const SizedBox(height: 18),
      if (!printed)
        _bigButton(pending ? 'MENUNGGU PRINTER...' : 'CETAK FAKTUR', Icons.print, AppTheme.secondary, pending || _busy ? null : _printFaktur),
      if (printed && !handed) ...[
        ValueListenableBuilder<ScanView?>(
          valueListenable: _view,
          builder: (_, v, __) => v != null && !v.ok
              ? Padding(padding: const EdgeInsets.only(bottom: 10), child: ScanResultPanel(view: v))
              : const SizedBox.shrink(),
        ),
        TextField(
          controller: _fakturInput,
          autofocus: true,
          enabled: !_busy,
          textInputAction: TextInputAction.done,
          onSubmitted: _handover,
          style: const TextStyle(fontSize: 16),
          decoration: const InputDecoration(
            labelText: 'Barcode faktur',
            hintText: 'Scan barcode di kertas faktur',
            prefixIcon: Icon(Icons.qr_code_scanner),
            border: OutlineInputBorder(),
          ),
        ),
        const SizedBox(height: 10),
        _bigButton('SCAN FAKTUR DENGAN KAMERA', Icons.photo_camera_outlined, AppTheme.secondary, _busy ? null : _fakturCamera),
      ],
      if (handed) ...[
        const SizedBox(height: 10),
        _bigButton(_myGroup.where((g) => g.id != _saleId).isNotEmpty ? 'INVOICE BERIKUTNYA' : 'SELESAI', Icons.done_all, AppTheme.success, _nextOrClose),
      ],
      const SizedBox(height: 8),
      Text(
        handed
            ? 'Faktur fisik wajib ikut paket — petugas Pengiriman akan scan barcode-nya.'
            : (printed ? 'Nota baru masuk Pengiriman setelah barcode faktur discan.' : 'Order baru masuk menu Pengiriman setelah faktur dicetak & discan.'),
        textAlign: TextAlign.center,
        style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary),
      ),
    ]);
  }

  Widget _bigButton(String label, IconData icon, Color color, VoidCallback? onTap) => SizedBox(
        height: 52,
        child: ElevatedButton.icon(
          style: ElevatedButton.styleFrom(
            backgroundColor: color,
            foregroundColor: Colors.white,
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
          ),
          onPressed: onTap,
          icon: Icon(icon),
          label: Text(label, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15, letterSpacing: 0.3)),
        ),
      );
}
