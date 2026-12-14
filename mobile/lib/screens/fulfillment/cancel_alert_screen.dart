import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:intl/intl.dart';

import '../../config/app_theme.dart';
import '../../models/fulfillment_model.dart';
import '../../services/fulfillment_service.dart';
import '../../services/notification_service.dart';
import 'camera_scanner_screen.dart';

/// Pengendali global peringatan "Item Dibatalkan" untuk HP picker (Gudang).
/// Muncul di atas layar apa pun (antrian / sedang scan) begitu Admin membatalkan item,
/// dan saat aplikasi dibuka bila masih ada pembatalan yang belum dikonfirmasi.
class CancelAlert {
  static final navigatorKey = GlobalKey<NavigatorState>();
  static StreamSubscription<FulfillmentEvent>? _sub;
  static bool _showing = false;

  static void start() {
    _sub ??= NotificationService.events.listen((e) {
      if (e.event == 'items_cancelled') check(force: true);
    });
    check();
  }

  static void stop() {
    _sub?.cancel();
    _sub = null;
  }

  /// force: tampilkan walau hanya ada item "kembalikan ke rak" (bukan hanya yang belum dibaca).
  static Future<void> check({bool force = false, bool returnsToo = false}) async {
    if (_showing) return;
    List<CancelItem> list;
    try {
      list = await FulfillmentService.myCancellations();
    } catch (_) {
      return;
    }
    final unread = list.where((c) => c.unread).toList();
    if (unread.isEmpty && !(returnsToo && list.any((c) => c.mustReturn))) return;
    final nav = navigatorKey.currentState;
    if (nav == null) return;
    _showing = true;
    try {
      await nav.push(MaterialPageRoute(fullscreenDialog: true, builder: (_) => CancelAlertScreen(initial: list)));
    } finally {
      _showing = false;
    }
  }

  /// Buka langsung daftar "Kembalikan ke Rak" (dari banner antrian / nota).
  static Future<void> openReturns() => check(returnsToo: true);
}

/// Peringatan untuk HP Checker: Admin membatalkan item / seluruh invoice yang sedang/akan dicek.
/// Pop-up merah + bunyi & getar sampai checker menekan MENGERTI.
class CheckerCancelAlert {
  static StreamSubscription<FulfillmentEvent>? _sub;
  static bool _showing = false;

  static void start() {
    _sub ??= NotificationService.events.listen((e) {
      if (e.event == 'items_cancelled_check') _show(e);
    });
  }

  static void stop() {
    _sub?.cancel();
    _sub = null;
  }

  static Future<void> _show(FulfillmentEvent e) async {
    final ctx = CancelAlert.navigatorKey.currentContext;
    if (ctx == null || _showing) return;
    _showing = true;
    void ring() {
      HapticFeedback.heavyImpact();
      NotificationService.alarmBeep(e.title);
    }

    ring();
    final alarm = Timer.periodic(const Duration(milliseconds: 3000), (_) => ring());
    final full = e.title.contains('DIBATALKAN Pelanggan');
    try {
      await showDialog<void>(
        context: ctx,
        barrierDismissible: false,
        builder: (dctx) => PopScope(
          canPop: false,
          child: AlertDialog(
            backgroundColor: const Color(0xFFFEF2F2),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18), side: const BorderSide(color: AppTheme.error, width: 2)),
            titlePadding: EdgeInsets.zero,
            title: Container(
              padding: const EdgeInsets.fromLTRB(18, 16, 18, 14),
              decoration: const BoxDecoration(color: AppTheme.error, borderRadius: BorderRadius.vertical(top: Radius.circular(16))),
              child: Row(children: [
                Icon(full ? Icons.block_rounded : Icons.remove_shopping_cart_outlined, color: Colors.white, size: 28),
                const SizedBox(width: 10),
                Expanded(child: Text(e.title.replaceAll(RegExp(r'^[⚠⛔]s*'), ''), style: const TextStyle(color: Colors.white, fontWeight: FontWeight.bold, fontSize: 16))),
              ]),
            ),
            content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
              if (e.body.isNotEmpty) Text(e.body, style: const TextStyle(fontSize: 14, color: Color(0xFF7F1D1D), fontWeight: FontWeight.w600)),
              const SizedBox(height: 12),
              Text(
                full
                    ? 'Jangan dikemas / dikirim. Pisahkan barangnya dan serahkan ke gudang untuk dikembalikan ke rak.'
                    : 'Keluarkan item tersebut dari paket, lalu tekan KONFIRMASI di layar cek nota. Item baru hilang dari daftar setelah dikonfirmasi.',
                style: const TextStyle(fontSize: 13, color: AppTheme.textPrimary),
              ),
            ]),
            actions: [
              SizedBox(
                width: double.infinity,
                height: 50,
                child: ElevatedButton(
                  style: ElevatedButton.styleFrom(backgroundColor: AppTheme.error, foregroundColor: Colors.white, shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
                  onPressed: () => Navigator.of(dctx).pop(),
                  child: const Text('MENGERTI', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 16, letterSpacing: 1)),
                ),
              ),
            ],
          ),
        ),
      );
    } finally {
      alarm.cancel();
      NotificationService.stopAlarm();
      _showing = false;
    }
  }
}

class CancelAlertScreen extends StatefulWidget {
  final List<CancelItem> initial;
  const CancelAlertScreen({super.key, required this.initial});

  @override
  State<CancelAlertScreen> createState() => _CancelAlertScreenState();
}

class _CancelAlertScreenState extends State<CancelAlertScreen> {
  late List<CancelItem> _items = widget.initial;
  Timer? _alarm;
  bool _busy = false;

  // Kembalikan ke rak
  String? _selected;
  String? _productBarcode;
  String? _msg;
  bool _msgOk = true;
  final _input = TextEditingController();
  final _focus = FocusNode();

  List<CancelItem> get _unread => _items.where((c) => c.unread).toList();
  List<CancelItem> get _returns => _items.where((c) => c.mustReturn).toList();

  @override
  void initState() {
    super.initState();
    if (_unread.isNotEmpty) _startAlarm();
    _pickDefault();
  }

  @override
  void dispose() {
    _alarm?.cancel();
    NotificationService.stopAlarm();
    _input.dispose();
    _focus.dispose();
    super.dispose();
  }

  void _startAlarm() {
    void ring() {
      HapticFeedback.heavyImpact();
      NotificationService.alarmBeep('Item DIBATALKAN Admin');
      Future.delayed(const Duration(milliseconds: 250), HapticFeedback.heavyImpact);
    }

    ring();
    _alarm = Timer.periodic(const Duration(milliseconds: 3000), (_) => ring());
  }

  void _pickDefault() {
    final r = _returns;
    if (r.isEmpty) {
      _selected = null;
    } else if (_selected == null || !r.any((c) => c.id == _selected)) {
      _selected = r.first.id;
    }
  }

  String _err(Object e) => e.toString().replaceAll('Exception: ', '');
  String _q(double q) => q == q.roundToDouble() ? q.toStringAsFixed(0) : q.toStringAsFixed(2);

  Future<void> _reload() async {
    try {
      final list = await FulfillmentService.myCancellations();
      if (!mounted) return;
      setState(() {
        _items = list;
        _pickDefault();
      });
    } catch (_) {}
  }

  Future<void> _ack() async {
    setState(() => _busy = true);
    try {
      await FulfillmentService.ackCancellations(_unread.map((c) => c.id).toList());
      _alarm?.cancel();
      NotificationService.stopAlarm();
      await _reload();
      if (!mounted) return;
      if (_returns.isEmpty) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(const SnackBar(
          backgroundColor: AppTheme.success,
          content: Text('Pembatalan dikonfirmasi. Item sudah hilang dari daftar ambil.'),
        ));
      } else {
        _focus.requestFocus();
      }
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: AppTheme.error, content: Text(_err(e))));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  /// Label ED: YYMMDDBATCH, atau label lama yang diakhiri /YYMMDD. Angka sepanjang barcode pabrik (EAN/UPC) bukan label.
  bool _isEdLabel(String code) {
    if (RegExp(r'/\d{6}$').hasMatch(code)) return true;
    if (RegExp(r'^(\d{8}|\d{12,14})$').hasMatch(code)) return false;
    return RegExp(r'^\d{2}(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])[A-Za-z0-9.-]+$').hasMatch(code);
  }

  Future<void> _onCode(String raw) async {
    final code = raw.trim();
    _input.clear();
    if (code.isEmpty || _busy || _selected == null) return;
    if (_productBarcode == null) {
      if (_isEdLabel(code)) {
        _feedback(false, 'Itu label ED. Scan barcode OBAT dulu.');
        return;
      }
      HapticFeedback.selectionClick();
      setState(() {
        _productBarcode = code;
        _msg = null;
      });
      _focus.requestFocus();
      return;
    }
    setState(() => _busy = true);
    try {
      final m = await FulfillmentService.returnToRack(_selected!, _productBarcode!, code);
      _feedback(true, m);
      await _reload();
      if (mounted && _returns.isEmpty) {
        Navigator.of(context).pop();
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: AppTheme.success, content: Text(m)));
        return;
      }
    } catch (e) {
      _feedback(false, _err(e));
    } finally {
      if (mounted) {
        setState(() {
          _busy = false;
          _productBarcode = null;
        });
        _focus.requestFocus();
      }
    }
  }

  void _feedback(bool ok, String m) {
    ok ? HapticFeedback.lightImpact() : HapticFeedback.vibrate();
    if (!ok) SystemSound.play(SystemSoundType.alert);
    setState(() {
      _msgOk = ok;
      _msg = m;
    });
  }

  Future<void> _camera() async {
    final v = await CameraScannerScreen.open(context, _productBarcode == null ? 'Scan barcode obat' : 'Scan barcode ED');
    if (v != null) await _onCode(v);
  }

  List<String> _batches(CancelItem c) {
    try {
      final l = jsonDecode(c.pickedInfo) as List;
      return l.map((e) {
        final m = Map<String, dynamic>.from(e);
        final ed = DateTime.tryParse('${m['expired_date'] ?? ''}');
        return '${m['returned'] == true ? '✓ sudah kembali — ' : ''}Batch ${m['batch'] ?? '-'}${ed != null ? ' • ED ${DateFormat('dd/MM/yy').format(ed)}' : ''} • ${_q((m['qty'] as num?)?.toDouble() ?? 0)}';
      }).toList();
    } catch (_) {
      return [];
    }
  }

  @override
  Widget build(BuildContext context) {
    final unread = _unread;
    return PopScope(
      canPop: unread.isEmpty,
      child: unread.isNotEmpty ? _alertView(unread) : _returnView(),
    );
  }

  // ── Layar merah: wajib MENGERTI ──
  Widget _alertView(List<CancelItem> unread) {
    final byInvoice = <String, List<CancelItem>>{};
    for (final c in unread) {
      byInvoice.putIfAbsent(c.invoiceNo, () => []).add(c);
    }
    return Scaffold(
      backgroundColor: const Color(0xFFB91C1C),
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(18, 24, 18, 18),
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            const Icon(Icons.warning_amber_rounded, color: Colors.white, size: 72),
            const SizedBox(height: 6),
            const Text('ITEM DIBATALKAN', textAlign: TextAlign.center, style: TextStyle(color: Colors.white, fontSize: 26, fontWeight: FontWeight.w900, letterSpacing: 1)),
            const SizedBox(height: 4),
            Text(unread.any((c) => c.pickedQty > 0) ? 'Ada item yang sudah Anda ambil: kembalikan ke rak.' : 'Jangan diambil. Item akan hilang dari daftar tugas.',
                textAlign: TextAlign.center, style: TextStyle(color: Colors.white, fontSize: 14, fontWeight: FontWeight.w600)),
            const SizedBox(height: 18),
            Expanded(
              child: ListView(
                children: byInvoice.entries
                    .map((g) => Container(
                          margin: const EdgeInsets.only(bottom: 12),
                          padding: const EdgeInsets.all(14),
                          decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(14)),
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            if (g.value.any((c) => c.pickedQty <= 0))
                              Text('Invoice ${g.key} - ${g.value.where((c) => c.pickedQty <= 0).length} Item Dibatalkan, Jangan Diambil',
                                  style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 15, color: Color(0xFFB91C1C))),
                            if (g.value.any((c) => c.pickedQty > 0))
                              Padding(
                                padding: const EdgeInsets.only(top: 4),
                                child:
                                    Text('Invoice ${g.key} - Item Sudah Diambil, Harap Kembalikan ke Rak', style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 15, color: Color(0xFFB45309))),
                              ),
                            const Divider(height: 14),
                            ...g.value.map((c) => Padding(
                                  padding: const EdgeInsets.only(bottom: 10),
                                  child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                                    const Icon(Icons.cancel, color: Color(0xFFDC2626), size: 26),
                                    const SizedBox(width: 10),
                                    Expanded(
                                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                                        Text(c.productName, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold, decoration: TextDecoration.lineThrough)),
                                        Text('${_q(c.qty)} ${c.unitName}', style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
                                        if (c.pickedQty > 0)
                                          Text('Sudah Anda ambil ${_q(c.pickedQty)} → wajib kembalikan ke rak',
                                              style: const TextStyle(fontSize: 12.5, color: Color(0xFFB45309), fontWeight: FontWeight.bold)),
                                        if (c.reason.isNotEmpty) Text('Alasan: ${c.reason}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                                        Text('oleh ${c.cancelledByName}', style: const TextStyle(fontSize: 11, color: AppTheme.textMuted)),
                                      ]),
                                    ),
                                  ]),
                                )),
                          ]),
                        ))
                    .toList(),
              ),
            ),
            SizedBox(
              height: 62,
              child: ElevatedButton(
                style: ElevatedButton.styleFrom(
                  backgroundColor: Colors.white,
                  foregroundColor: const Color(0xFFB91C1C),
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
                ),
                onPressed: _busy ? null : _ack,
                child: _busy ? const CircularProgressIndicator() : const Text('MENGERTI', style: TextStyle(fontSize: 22, fontWeight: FontWeight.w900, letterSpacing: 2)),
              ),
            ),
          ]),
        ),
      ),
    );
  }

  // ── Kembalikan ke rak: scan barcode obat + ED per item ──
  Widget _returnView() {
    final list = _returns;
    final step2 = _productBarcode != null;
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(
        backgroundColor: const Color(0xFFB45309),
        foregroundColor: Colors.white,
        title: const Text('Kembalikan ke Rak', style: TextStyle(fontWeight: FontWeight.bold)),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('Nanti', style: TextStyle(color: Colors.white)),
          ),
        ],
      ),
      body: Column(children: [
        Container(
          width: double.infinity,
          color: const Color(0xFFFFFBEB),
          padding: const EdgeInsets.all(12),
          child: Text(
            'Barang yang dibatalkan sudah terlanjur diambil. Bawa ke raknya, lalu scan barcode OBAT kemudian barcode ED. '
            'Stok kembali tercatat setelah scan.',
            style: const TextStyle(fontSize: 12.5, color: Color(0xFF92400E)),
          ),
        ),
        Container(
          color: Colors.white,
          padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
          child: Column(children: [
            Row(children: [
              Expanded(
                child: TextField(
                  controller: _input,
                  focusNode: _focus,
                  autofocus: true,
                  enabled: !_busy && list.isNotEmpty,
                  onSubmitted: _onCode,
                  decoration: InputDecoration(
                    isDense: true,
                    hintText: step2 ? 'Langkah 2: scan barcode ED' : 'Langkah 1: scan barcode obat',
                    prefixIcon: Icon(step2 ? Icons.event_available : Icons.qr_code_2),
                    suffixIcon: step2 ? IconButton(icon: const Icon(Icons.close), onPressed: () => setState(() => _productBarcode = null)) : null,
                    border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
                  ),
                ),
              ),
              const SizedBox(width: 8),
              SizedBox(
                height: 48,
                child: ElevatedButton(
                  style: ElevatedButton.styleFrom(backgroundColor: const Color(0xFFB45309), foregroundColor: Colors.white),
                  onPressed: _busy || list.isEmpty ? null : _camera,
                  child: const Icon(Icons.photo_camera_outlined),
                ),
              ),
            ]),
            if (_msg != null)
              Container(
                width: double.infinity,
                margin: const EdgeInsets.only(top: 8),
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: _msgOk ? const Color(0xFFECFDF5) : const Color(0xFFFFF1F2),
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Text(_msg!, style: TextStyle(fontWeight: FontWeight.w600, color: _msgOk ? AppTheme.success : AppTheme.error)),
              ),
          ]),
        ),
        Expanded(
          child: list.isEmpty
              ? const Center(child: Text('Semua barang sudah kembali ke rak'))
              : ListView(
                  padding: const EdgeInsets.all(12),
                  children: list.map((c) {
                    final sel = c.id == _selected;
                    return Card(
                      elevation: 0,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(12),
                        side: BorderSide(color: sel ? const Color(0xFFB45309) : AppTheme.borderLight, width: sel ? 2 : 1),
                      ),
                      child: InkWell(
                        borderRadius: BorderRadius.circular(12),
                        onTap: () => setState(() {
                          _selected = c.id;
                          _productBarcode = null;
                        }),
                        child: Padding(
                          padding: const EdgeInsets.all(12),
                          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Icon(sel ? Icons.radio_button_checked : Icons.radio_button_off, color: const Color(0xFFB45309)),
                            const SizedBox(width: 10),
                            Expanded(
                              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                                Text(c.productName, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14.5)),
                                Text('Kembalikan ${_q(c.pickedQty)} ${c.unitName} • Nota ${c.invoiceNo}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                                ..._batches(c).map((b) => Text(b, style: const TextStyle(fontSize: 12, color: Color(0xFF92400E)))),
                              ]),
                            ),
                          ]),
                        ),
                      ),
                    );
                  }).toList(),
                ),
        ),
      ]),
    );
  }
}
