import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:intl/intl.dart';

import '../../config/app_theme.dart';
import '../../models/fulfillment_model.dart';
import '../../services/fulfillment_service.dart';
import '../../services/notification_service.dart';
import '../../widgets/weight.dart';
import 'cancel_alert_screen.dart';
import 'fulfillment_scan_screen.dart';

/// Beranda picker (stage PICK) / checker (stage CHECK):
///  1. Kartu READY: hanya petugas READY yang menerima notifikasi & boleh mengambil nota.
///  2. Tugas Saya: nota yang sedang dipegang (maks. 1 tugas aktif) + sisa waktu.
///  3. Antrian: nota menunggu — siapa cepat dia dapat.
class FulfillmentQueueView extends StatefulWidget {
  final String stage;
  const FulfillmentQueueView({super.key, required this.stage});

  @override
  State<FulfillmentQueueView> createState() => _FulfillmentQueueViewState();
}

class _FulfillmentQueueViewState extends State<FulfillmentQueueView> {
  List<FulfillmentQueueItem> _items = [];
  WorkerStatus? _me;
  bool _loading = true;
  bool _toggling = false;
  String? _error;
  Timer? _poll;
  Timer? _tick;
  StreamSubscription<FulfillmentEvent>? _sub;

  bool get _isPick => widget.stage == 'PICK';

  @override
  void initState() {
    super.initState();
    _load();
    _sub = NotificationService.events.listen((e) => _load(silent: true));
    _poll = Timer.periodic(const Duration(seconds: 45), (_) => _load(silent: true));
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted) setState(() {}); // perbarui sisa waktu
    });
  }

  @override
  void dispose() {
    _poll?.cancel();
    _tick?.cancel();
    _sub?.cancel();
    super.dispose();
  }

  String _err(Object e) => e.toString().replaceAll('Exception: ', '');

  Future<void> _load({bool silent = false}) async {
    if (!silent) setState(() => _loading = true);
    try {
      final r = await Future.wait([FulfillmentService.queue(widget.stage), FulfillmentService.me()]);
      if (!mounted) return;
      setState(() {
        _items = r[0] as List<FulfillmentQueueItem>;
        _me = r[1] as WorkerStatus;
        _error = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = _err(e);
        _loading = false;
      });
    }
  }

  Future<void> _toggleReady() async {
    final next = !(_me?.ready ?? false);
    if (!next && _items.any((i) => i.mine)) {
      final ok = await _confirm('Set OFF?', 'Anda masih memegang nota. Status OFF hanya menghentikan nota baru; tugas yang dipegang tetap harus diselesaikan atau diserahkan.');
      if (!ok) return;
    }
    setState(() => _toggling = true);
    try {
      final msg = await FulfillmentService.setReady(next);
      HapticFeedback.mediumImpact();
      if (mounted && msg.isNotEmpty) _snack(msg, ok: true);
      await _load(silent: true);
    } catch (e) {
      _snack(_err(e));
    } finally {
      if (mounted) setState(() => _toggling = false);
    }
  }

  Future<bool> _confirm(String title, String body, {String yes = 'Ya'}) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(title),
        content: Text(body),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: Text(yes)),
        ],
      ),
    );
    return ok == true;
  }

  void _snack(String m, {bool ok = false}) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: ok ? AppTheme.success : AppTheme.error, content: Text(m)));
  }

  Future<void> _claim(FulfillmentQueueItem it) async {
    if (!(_me?.ready ?? false)) {
      _snack('Aktifkan status READY dulu untuk mengambil nota');
      return;
    }
    HapticFeedback.selectionClick();
    try {
      await FulfillmentService.claim(it.id, widget.stage);
      HapticFeedback.mediumImpact();
    } catch (e) {
      _snack(_err(e));
      _load(silent: true);
      return;
    }
    await _openScan(it.id);
  }

  Future<void> _openScan(String id) async {
    if (!mounted) return;
    await Navigator.of(context).push(MaterialPageRoute(
      builder: (_) => FulfillmentScanScreen(saleId: id, stage: widget.stage),
    ));
    _load(silent: true);
  }

  @override
  Widget build(BuildContext context) {
    if (_loading) return const Center(child: CircularProgressIndicator());
    final mine = _items.where((i) => i.mine).toList();
    final assignedMe = _items.where((i) => !i.mine && i.assignedToMe).toList();
    final waiting = _items.where((i) => !i.mine && !i.assignedToMe && i.fulfillmentStatus != 'PERLU_REVISI').toList();
    final ready = _me?.ready ?? false;
    // Nota lulus cek yang sudah diminta cetak tidak menghalangi ambil nota baru
    final busy = mine.any((i) => i.fulfillmentStatus != 'MENUNGGU_CETAK' || !i.printRequested);
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(14, 14, 14, 24),
        children: [
          _readyCard(ready),
          if (_isPick && (_me?.pendingCancels ?? 0) > 0) _returnBanner(_me!.pendingCancels),
          if (_error != null) _errorBox(_error!),
          if (assignedMe.isNotEmpty) ...[
            _sectionTitle('Ditugaskan Admin untuk Anda', Icons.assignment_turned_in_outlined),
            ...assignedMe.map((it) => _assignedCard(it, busy: busy)),
          ],
          if (mine.isNotEmpty) ...[
            _sectionTitle('Tugas Saya', Icons.assignment_ind_outlined),
            ...mine.map(_mineCard),
          ],
          _sectionTitle(
            _isPick ? 'Antrian Picking (${waiting.length})' : 'Antrian Pengecekan (${waiting.length})',
            Icons.inbox_outlined,
          ),
          if (waiting.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 36),
              child: Column(children: [
                Icon(_isPick ? Icons.inventory_2_outlined : Icons.fact_check_outlined, size: 52, color: AppTheme.textMuted),
                const SizedBox(height: 8),
                Text(ready ? 'Belum ada nota. Anda akan diberi notifikasi.' : 'Antrian kosong',
                    style: const TextStyle(color: AppTheme.textSecondary)),
              ]),
            ),
          ...waiting.map((it) => _waitingCard(it, ready: ready, busy: busy)),
        ],
      ),
    );
  }

  Widget _readyCard(bool ready) {
    final color = ready ? AppTheme.success : const Color(0xFF64748B);
    return Material(
      color: ready ? const Color(0xFFECFDF5) : const Color(0xFFF1F5F9),
      borderRadius: BorderRadius.circular(16),
      child: InkWell(
        borderRadius: BorderRadius.circular(16),
        onTap: _toggling ? null : _toggleReady,
        child: Container(
          padding: const EdgeInsets.fromLTRB(16, 14, 12, 14),
          decoration: BoxDecoration(borderRadius: BorderRadius.circular(16), border: Border.all(color: color.withValues(alpha: 0.4), width: 1.5)),
          child: Row(children: [
            Container(
              width: 46,
              height: 46,
              decoration: BoxDecoration(color: color, shape: BoxShape.circle),
              child: Icon(ready ? Icons.bolt_rounded : Icons.power_settings_new_rounded, color: Colors.white, size: 26),
            ),
            const SizedBox(width: 14),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(ready ? 'READY' : 'OFF', style: TextStyle(fontSize: 20, fontWeight: FontWeight.w900, color: color, letterSpacing: 1)),
                Text(
                  ready
                      ? 'Anda menerima notifikasi nota ${_isPick ? 'picking' : 'pengecekan'} baru'
                      : 'Tidak menerima nota. Ketuk untuk mulai bekerja',
                  style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary),
                ),
              ]),
            ),
            _toggling
                ? const SizedBox(width: 24, height: 24, child: CircularProgressIndicator(strokeWidth: 2.5))
                : Switch(value: ready, activeThumbColor: Colors.white, activeTrackColor: AppTheme.success, onChanged: (_) => _toggleReady()),
          ]),
        ),
      ),
    );
  }

  Widget _returnBanner(int n) => Padding(
        padding: const EdgeInsets.only(top: 10),
        child: Material(
          color: const Color(0xFFFFFBEB),
          borderRadius: BorderRadius.circular(12),
          child: InkWell(
            borderRadius: BorderRadius.circular(12),
            onTap: () async {
              await CancelAlert.openReturns();
              _load(silent: true);
            },
            child: Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(borderRadius: BorderRadius.circular(12), border: Border.all(color: const Color(0xFFF59E0B))),
              child: Row(children: [
                const Icon(Icons.assignment_return_outlined, color: Color(0xFFB45309)),
                const SizedBox(width: 10),
                Expanded(
                  child: Text('$n item dibatalkan harus dikembalikan ke rak',
                      style: const TextStyle(fontWeight: FontWeight.bold, color: Color(0xFF92400E))),
                ),
                const Text('Kerjakan', style: TextStyle(fontWeight: FontWeight.bold, color: Color(0xFFB45309))),
                const Icon(Icons.chevron_right, color: Color(0xFFB45309)),
              ]),
            ),
          ),
        ),
      );

  Widget _errorBox(String e) => Container(
        padding: const EdgeInsets.all(12),
        margin: const EdgeInsets.only(top: 10),
        decoration: BoxDecoration(color: const Color(0xFFFFF1F2), borderRadius: BorderRadius.circular(10)),
        child: Text(e, style: const TextStyle(color: AppTheme.error, fontSize: 12)),
      );

  Widget _sectionTitle(String t, IconData icon) => Padding(
        padding: const EdgeInsets.fromLTRB(2, 18, 2, 8),
        child: Row(children: [
          Icon(icon, size: 18, color: AppTheme.textSecondary),
          const SizedBox(width: 6),
          Text(t, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 13.5, color: AppTheme.textPrimary)),
        ]),
      );

  Widget _chip(String t, Color c, {IconData? icon}) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
        decoration: BoxDecoration(color: c.withValues(alpha: 0.12), borderRadius: BorderRadius.circular(6)),
        child: Row(mainAxisSize: MainAxisSize.min, children: [
          if (icon != null) ...[Icon(icon, size: 12, color: c), const SizedBox(width: 3)],
          Text(t, style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.bold, color: c)),
        ]),
      );

  /// Kartu tugas aktif: tombol besar LANJUTKAN + sisa waktu picking.
  Widget _mineCard(FulfillmentQueueItem it) {
    int? left;
    double progress = 0;
    if (_isPick && it.pickStartedAt != null && it.pickLimitMin > 0) {
      final used = DateTime.now().difference(it.pickStartedAt!).inSeconds / 60.0;
      left = (it.pickLimitMin - used).ceil();
      progress = (used / it.pickLimitMin).clamp(0, 1);
    }
    final late = left != null && left <= 0;
    final unprinted = it.fulfillmentStatus == 'MENUNGGU_CETAK' && !it.isPrinted;
    final toHandover = it.fulfillmentStatus == 'MENUNGGU_CETAK' && it.isPrinted;
    final accent = late || unprinted ? AppTheme.error : AppTheme.secondary;
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 10),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14), side: BorderSide(color: accent, width: 1.6)),
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: () => _openScan(it.id),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Expanded(child: Text(it.invoiceNo, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15))),
              if (it.isRework) _chip('REVISI ${it.rejectedCount} item', AppTheme.error, icon: Icons.replay),
              if (it.shipGroupNo.isNotEmpty) ...[const SizedBox(width: 4), _chip(it.shipGroupNo, const Color(0xFFA21CAF), icon: Icons.layers)],
            ]),
            const SizedBox(height: 2),
            Text(it.customerName, style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
            const SizedBox(height: 6),
            Text('${it.itemCount} item • ${totalWeightText(it.totalWeight, it.weightMissing)}${it.firstRack.isNotEmpty ? ' • mulai rak ${it.firstRack}' : ''}',
                style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            if (it.isRework)
              const Padding(
                padding: EdgeInsets.only(top: 6),
                child: Text('Checker menolak sebagian item. Perbaiki hanya item bertanda merah.',
                    style: TextStyle(fontSize: 12, color: AppTheme.error, fontWeight: FontWeight.w600)),
              ),
            if (unprinted)
              Container(
                margin: const EdgeInsets.only(top: 8),
                padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                decoration: BoxDecoration(color: const Color(0xFFFEF2F2), borderRadius: BorderRadius.circular(8)),
                child: Row(children: [
                  const Icon(Icons.print_disabled, color: AppTheme.error, size: 18),
                  const SizedBox(width: 6),
                  Expanded(
                    child: Text(it.printRequested ? 'Faktur sedang dicetak di Stasiun Cetak' : 'Faktur Belum Dicetak — order tertahan, belum masuk Pengiriman',
                        style: const TextStyle(color: AppTheme.error, fontWeight: FontWeight.bold, fontSize: 12)),
                  ),
                ]),
              ),
            if (toHandover)
              const Padding(
                padding: EdgeInsets.only(top: 6),
                child: Text('Faktur sudah dicetak. Scan barcode faktur untuk menyelesaikan pengecekan.',
                    style: TextStyle(fontSize: 12, color: AppTheme.secondary, fontWeight: FontWeight.w600)),
              ),
            if (it.pendingCancels > 0)
              const Padding(
                padding: EdgeInsets.only(top: 6),
                child: Text('Ada item dibatalkan Admin di nota ini', style: TextStyle(fontSize: 12, color: AppTheme.error, fontWeight: FontWeight.w600)),
              ),
            if (left != null) ...[
              const SizedBox(height: 10),
              ClipRRect(
                borderRadius: BorderRadius.circular(4),
                child: LinearProgressIndicator(
                  value: progress,
                  minHeight: 6,
                  backgroundColor: const Color(0xFFE2E8F0),
                  valueColor: AlwaysStoppedAnimation(late ? AppTheme.error : (progress > 0.75 ? AppTheme.warning : AppTheme.success)),
                ),
              ),
              const SizedBox(height: 4),
              Text(late ? 'Lewat batas ${-left} menit — Admin sudah diberi tahu' : 'Sisa waktu $left menit dari ${it.pickLimitMin}',
                  style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600, color: late ? AppTheme.error : AppTheme.textSecondary)),
            ],
            const SizedBox(height: 12),
            SizedBox(
              width: double.infinity,
              height: 46,
              child: ElevatedButton.icon(
                style: ElevatedButton.styleFrom(
                  backgroundColor: accent,
                  foregroundColor: Colors.white,
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
                ),
                onPressed: () => _openScan(it.id),
                icon: Icon(unprinted ? Icons.print : (toHandover ? Icons.local_shipping : Icons.qr_code_scanner)),
                label: Text(unprinted ? 'CETAK FAKTUR' : (toHandover ? 'LIHAT' : (it.isRework ? 'PERBAIKI ITEM' : 'LANJUTKAN')),
                    style: const TextStyle(fontWeight: FontWeight.bold, letterSpacing: 0.5)),
              ),
            ),
          ]),
        ),
      ),
    );
  }

  /// Tugas yang ditunjuk Admin: hitung mundur batas ambil; habis → kembali ke antrian umum.
  Widget _assignedCard(FulfillmentQueueItem it, {required bool busy}) {
    final left = it.assignLeftNow;
    final mm = left ~/ 60, ss = (left % 60).toString().padLeft(2, '0');
    const c = Color(0xFF4F46E5);
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 10),
      color: const Color(0xFFEEF2FF),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14), side: const BorderSide(color: c, width: 1.6)),
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(child: Text(it.invoiceNo, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15))),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
              decoration: BoxDecoration(color: left <= 30 ? AppTheme.error : c, borderRadius: BorderRadius.circular(8)),
              child: Row(mainAxisSize: MainAxisSize.min, children: [
                const Icon(Icons.timer_outlined, size: 14, color: Colors.white),
                const SizedBox(width: 4),
                Text('$mm:$ss', style: const TextStyle(color: Colors.white, fontWeight: FontWeight.bold, fontFeatures: [FontFeature.tabularFigures()])),
              ]),
            ),
          ]),
          Text(it.customerName, style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
          const SizedBox(height: 4),
          Text('${it.itemCount} item • ${totalWeightText(it.totalWeight, it.weightMissing)}${it.firstRack.isNotEmpty ? ' • mulai rak ${it.firstRack}' : ''}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
          const SizedBox(height: 6),
          Text(
            busy ? 'Selesaikan tugas aktif dulu, lalu ambil tugas ini.' : 'Ambil sebelum waktu habis. Lewat dari itu tugas kembali ke antrian umum.',
            style: const TextStyle(fontSize: 12, color: c, fontWeight: FontWeight.w600),
          ),
          const SizedBox(height: 10),
          SizedBox(
            width: double.infinity,
            height: 48,
            child: ElevatedButton.icon(
              style: ElevatedButton.styleFrom(backgroundColor: c, foregroundColor: Colors.white, shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10))),
              onPressed: left <= 0 || busy ? null : () => _claim(it),
              icon: const Icon(Icons.play_arrow_rounded),
              label: Text(left <= 0 ? 'WAKTU HABIS' : 'MULAI TUGAS', style: const TextStyle(fontWeight: FontWeight.bold, letterSpacing: 0.5)),
            ),
          ),
        ]),
      ),
    );
  }

  Widget _waitingCard(FulfillmentQueueItem it, {required bool ready, required bool busy}) {
    final wait = it.createdAt == null ? null : DateTime.now().difference(it.createdAt!).inMinutes;
    final canTake = ready && !busy;
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 10),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 10, 12),
        child: Row(children: [
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Flexible(child: Text(it.invoiceNo, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14))),
                if (it.shipGroupNo.isNotEmpty) ...[const SizedBox(width: 6), _chip(it.shipGroupNo, const Color(0xFFA21CAF), icon: Icons.layers)],
              ]),
              const SizedBox(height: 2),
              Text(it.customerName, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
              const SizedBox(height: 4),
              Text(
                [
                  '${it.itemCount} item',
                  totalWeightText(it.totalWeight, it.weightMissing),
                  if (it.firstRack.isNotEmpty) 'rak ${it.firstRack}',
                  if (!_isPick && it.pickerName.isNotEmpty) 'picker ${it.pickerName}',
                  if (wait != null) wait < 1 ? 'baru masuk' : 'antri $wait mnt',
                  if (it.date != null) DateFormat('dd/MM').format(it.date!),
                ].join(' • '),
                style: TextStyle(fontSize: 11.5, color: (wait ?? 0) >= 5 ? AppTheme.warning : AppTheme.textMuted),
              ),
            ]),
          ),
          const SizedBox(width: 8),
          SizedBox(
            height: 42,
            child: ElevatedButton(
              style: ElevatedButton.styleFrom(
                backgroundColor: canTake ? AppTheme.primaryDark : const Color(0xFFCBD5E1),
                foregroundColor: Colors.white,
                padding: const EdgeInsets.symmetric(horizontal: 16),
                shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
              ),
              onPressed: () {
                if (!ready) return _snack('Aktifkan READY dulu');
                if (busy) return _snack('Selesaikan atau Serahkan tugas aktif Anda dulu');
                _claim(it);
              },
              child: const Text('AMBIL', style: TextStyle(fontWeight: FontWeight.bold)),
            ),
          ),
        ]),
      ),
    );
  }
}
