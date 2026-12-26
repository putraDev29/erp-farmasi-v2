import 'dart:async';

import 'package:flutter/material.dart';

import '../../config/app_theme.dart';
import '../../services/notification_service.dart';
import '../../services/rack_task_service.dart';
import '../../services/scan_feedback.dart';
import '../fulfillment/camera_scanner_screen.dart';
import '../fulfillment/label_camera_screen.dart';

String _n(num v) => v == v.roundToDouble() ? v.toInt().toString() : v.toString();
String _ed(dynamic v) => v == null ? '-' : v.toString().substring(0, 10);

/// Daftar tugas isi ulang rak eceran. Muncul otomatis saat sisa rak ≤ batas; tugas diambil satu orang.
class RackTaskTab extends StatefulWidget {
  const RackTaskTab({super.key});

  @override
  State<RackTaskTab> createState() => _RackTaskTabState();
}

class _RackTaskTabState extends State<RackTaskTab> with AutomaticKeepAliveClientMixin {
  List<Map<String, dynamic>> _rows = [];
  bool _loading = true;
  String? _error;
  StreamSubscription<FulfillmentEvent>? _sub;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _load();
    _sub = NotificationService.events.listen((e) {
      if (e.event == 'rack_task' || e.event == 'rack_claimed' || e.event == 'rack_done' || e.event == 'rack_cancelled') _load(silent: true);
    });
  }

  @override
  void dispose() {
    _sub?.cancel();
    super.dispose();
  }

  Future<void> _load({bool silent = false}) async {
    if (!silent) setState(() => _loading = true);
    try {
      final rows = await RackTaskService.list();
      if (mounted) setState(() { _rows = rows; _error = null; _loading = false; });
    } catch (e) {
      if (mounted) setState(() { _error = e.toString().replaceFirst('Exception: ', ''); _loading = false; });
    }
  }

  Future<void> _open(Map<String, dynamic> t) async {
    final done = await Navigator.of(context).push<bool>(MaterialPageRoute(builder: (_) => RackTaskScreen(task: t)));
    if (done == true || mounted) _load(silent: true);
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    if (_loading) return const Center(child: CircularProgressIndicator());
    return RefreshIndicator(
      onRefresh: _load,
      child: _error != null
          ? ListView(children: [Padding(padding: const EdgeInsets.all(24), child: Text(_error!, style: const TextStyle(color: AppTheme.error)))])
          : _rows.isEmpty
              ? ListView(children: const [
                  SizedBox(height: 120),
                  Icon(Icons.check_circle_outline, size: 56, color: AppTheme.success),
                  SizedBox(height: 12),
                  Center(child: Text('Semua rak eceran aman', style: TextStyle(fontSize: 15))),
                ])
              : ListView.builder(
                  padding: const EdgeInsets.all(12),
                  itemCount: _rows.length,
                  itemBuilder: (_, i) => _card(_rows[i]),
                ),
    );
  }

  Widget _card(Map<String, dynamic> t) {
    final mine = t['mine'] == true;
    final taken = t['status'] == 'DIAMBIL';
    final other = taken && !mine;
    final detail = 'Sisa rak ${_n(t['rack_qty'] as num)} ${t['to_unit']} • buka ${_n(t['from_qty'] as num)} ${t['from_unit']} (+${_n(t['to_qty'] as num)} ${t['to_unit']})'
        '${t['max_from_qty'] == null ? '' : ' • ${t['from_unit']} tersedia ${_n(t['max_from_qty'] as num)}'}'
        '${(t['open_qty'] as num? ?? 0) > 0 ? '\nSisa dus terbuka: ${_n(t['open_qty'] as num)} ${t['to_unit']}' : ''}'
        '${t['started'] == true ? '\nProgres ${t['scanned_count']}/${_n(t['target_qty'] as num)}' : ''}'
        '${(t['to_rack'] ?? '').toString().isEmpty ? '' : '\nRak: ${t['to_rack']}'}';
    return Card(
      margin: const EdgeInsets.only(bottom: 10),
      child: ListTile(
        onTap: other ? null : () => _open(t),
        leading: CircleAvatar(
          backgroundColor: other ? Colors.grey.shade300 : AppTheme.primaryLight,
          child: Icon(mine ? Icons.play_arrow_rounded : Icons.move_down_rounded, color: other ? Colors.grey : AppTheme.primaryDark),
        ),
        title: Text('${t['product_name']}', style: const TextStyle(fontWeight: FontWeight.w600)),
        subtitle: Text(
          '$detail'
          '${other ? '\nDikerjakan ${t['claimed_by_name']}' : ''}',
          style: const TextStyle(fontSize: 12),
        ),
        isThreeLine: true,
        trailing: mine ? const Chip(label: Text('Saya', style: TextStyle(fontSize: 11))) : null,
      ),
    );
  }
}

/// Alur satu tugas: ambil → scan barcode obat (sekali) → isi jumlah dus → scan label tiap item (progres n/target,
/// tiap scan divalidasi server dan tersimpan) → selesai (penuh atau sebagian; sisa tetap di dus yang sudah terbuka).
class RackTaskScreen extends StatefulWidget {
  final Map<String, dynamic> task;
  const RackTaskScreen({super.key, required this.task});

  @override
  State<RackTaskScreen> createState() => _RackTaskScreenState();
}

class _RackTaskScreenState extends State<RackTaskScreen> {
  late final Map<String, dynamic> t = widget.task;
  Map<String, dynamic> _st = {};
  String _productBarcode = '';
  int _boxes = 1;
  bool _busy = false;
  bool _claimed = false;
  bool _loaded = false;
  final _view = ValueNotifier<ScanView?>(null);

  String get _id => '${t['id']}';
  bool get _started => _st['started'] == true;
  num get _target => (_st['target'] as num?) ?? 0;
  int get _scanned => ((_st['scanned'] as num?) ?? 0).toInt();
  int get _typed => ((_st['typed'] as num?) ?? 0).toInt();
  int get _input => ((_st['input_total'] as num?) ?? 0).toInt(); // item yang jumlahnya diinput, bukan di-scan
  int get _boxScanned => ((_st['boxes_scanned'] as num?) ?? 0).toInt();
  int get _boxesOpened => ((_st['boxes'] as num?) ?? 0).toInt();
  num get _perBox => (_st['per_box'] as num?) ?? ((t['to_qty'] as num) / (t['from_qty'] as num));
  int get _maxBoxes => ((_st['max_boxes'] as num?) ?? 0).toInt();
  num get _remTotal => (_st['remainder_total'] as num?) ?? 0;
  int get _minBoxes => _remTotal >= 1 ? 0 : 1;
  num get _previewTarget => _remTotal + _boxes * _perBox;
  List<Map<String, dynamic>> get _batches => ((_st['batches'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  List<Map<String, dynamic>> get _cands => ((_st['candidates'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  Map<String, dynamic> get _skips => Map<String, dynamic>.from((_st['skips'] as Map?) ?? {});

  @override
  void initState() {
    super.initState();
    _claimed = t['mine'] == true;
    if (_claimed) _loadState();
  }

  @override
  void dispose() {
    _view.dispose();
    super.dispose();
  }

  void _msg(String m, {bool err = false}) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(m), backgroundColor: err ? AppTheme.error : null));
  }

  String _clean(Object e) => e.toString().replaceFirst('Exception: ', '');

  void _apply(Map<String, dynamic> s) {
    _st = s;
    if (_started) {
      _boxes = ((s['boxes'] as num?) ?? _boxes).toInt();
    } else {
      _boxes = _boxes.clamp(_minBoxes, _maxBoxes < _minBoxes ? _minBoxes : _maxBoxes);
    }
  }

  Future<void> _loadState() async {
    try {
      final s = await RackTaskService.state(_id);
      if (mounted) setState(() { _apply(s); _loaded = true; });
    } catch (e) {
      _msg(_clean(e), err: true);
      if (mounted) Navigator.of(context).pop(true);
    }
  }

  Future<void> _claim() async {
    setState(() => _busy = true);
    try {
      await RackTaskService.claim(_id);
      _claimed = true;
      await _loadState();
    } catch (e) {
      _msg(_clean(e), err: true);
      if (mounted) Navigator.of(context).pop(true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _release() async {
    try {
      await RackTaskService.release(_id);
    } catch (_) {}
    if (mounted) Navigator.of(context).pop(true);
  }

  Future<void> _scanProduct() async {
    final c = await CameraScannerScreen.open(context, 'Scan barcode obat');
    if (c != null && c.isNotEmpty && mounted) setState(() => _productBarcode = c);
  }

  /// Kode diketik (atau dari scanner Bluetooth/keyboard) sebagai pengganti kamera. Divalidasi server sama seperti hasil scan.
  Future<String?> _askCode(String title, {String hint = 'Ketik atau tempel kode'}) {
    final ctl = TextEditingController();
    return showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(title),
        content: TextField(
          controller: ctl,
          autofocus: true,
          decoration: InputDecoration(hintText: hint),
          textInputAction: TextInputAction.done,
          onSubmitted: (v) => Navigator.pop(ctx, v.trim()),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Batal')),
          FilledButton(onPressed: () => Navigator.pop(ctx, ctl.text.trim()), child: const Text('OK')),
        ],
      ),
    );
  }

  Future<void> _typeProduct() async {
    final c = await _askCode('Barcode / kode obat');
    if (c != null && c.isNotEmpty && mounted) setState(() => _productBarcode = c);
  }

  Future<void> _start() async {
    setState(() => _busy = true);
    try {
      final s = await RackTaskService.start(_id, productBarcode: _productBarcode, boxes: _boxes);
      ScanFeedback.ok();
      if (mounted) setState(() => _apply(s));
    } catch (e) {
      ScanFeedback.error();
      _msg(_clean(e), err: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  /// Satu scan label item → server memvalidasi dan menyimpan; hasilnya progres n/target.
  Future<void> _doScan(String code, {bool typed = false, bool box = false}) async {
    String count() => box ? '$_boxScanned/$_boxesOpened dus' : '$_scanned/${_n(_target)}';
    try {
      final s = await RackTaskService.scan(_id, code, typed: typed, box: box);
      if (!mounted) return;
      setState(() => _apply(s));
      final done = box ? _boxScanned >= _boxesOpened : _scanned >= _target;
      ScanFeedback.ok(complete: done);
      _view.value = ScanView(ok: true, complete: done, count: count(), title: t['product_name'].toString());
    } catch (e) {
      ScanFeedback.error();
      _view.value = ScanView(ok: false, message: _clean(e), count: count(), title: t['product_name'].toString());
    }
  }

  /// Scan label ED tiap dus yang dibuka (wajib bila jumlah item diinput, bukan di-scan satu per satu).
  Future<void> _scanBoxes() async {
    _view.value = ScanView(ok: true, count: '$_boxScanned/$_boxesOpened dus', title: t['product_name'].toString());
    await Navigator.of(context).push(MaterialPageRoute(
      builder: (_) => LabelCameraScreen(view: _view, title: 'Scan label tiap dus', onCode: (code) => _doScan(code, box: true)),
    ));
    if (mounted) setState(() {});
  }

  Future<void> _typeBox() async {
    if (_boxScanned >= _boxesOpened) return;
    final c = await _askCode('Kode label dus', hint: 'Kode label ED pada dus');
    if (c == null || c.isEmpty || !mounted) return;
    await _doScan(c, typed: true, box: true);
    final v = _view.value;
    if (v != null && !v.ok) _msg(v.message, err: true);
  }

  /// Jumlah item diisi langsung (tanpa scan tiap item), per batch yang label dusnya sudah di-scan.
  Future<void> _inputQty() async {
    final opts = _batches.where((b) => ((b['box_scanned'] as num?) ?? 0) > 0 || ((b['remainder'] as num?) ?? 0) > 0).toList();
    if (opts.isEmpty) {
      _msg('Scan label dus dulu sebelum mengisi jumlah item', err: true);
      return;
    }
    String batch = '${opts.first['batch']}';
    final ctl = TextEditingController();
    final cur = opts.firstWhere((b) => '${b['batch']}' == batch);
    ctl.text = ((cur['input'] as num?) ?? 0) > 0 ? '${cur['input']}' : '';
    final r = await showDialog<Map<String, dynamic>>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setD) => AlertDialog(
          title: const Text('Isi jumlah item'),
          content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            if (opts.length > 1)
              DropdownButton<String>(
                isExpanded: true,
                value: batch,
                items: [for (final b in opts) DropdownMenuItem(value: '${b['batch']}', child: Text('Batch ${b['batch']} • ED ${_ed(b['expired_date'])}'))],
                onChanged: (v) => setD(() {
                  batch = v ?? batch;
                  final x = opts.firstWhere((b) => '${b['batch']}' == batch);
                  ctl.text = ((x['input'] as num?) ?? 0) > 0 ? '${x['input']}' : '';
                }),
              )
            else
              Text('Batch $batch • ED ${_ed(opts.first['expired_date'])}', style: const TextStyle(fontWeight: FontWeight.w600)),
            const SizedBox(height: 8),
            TextField(
              controller: ctl,
              autofocus: true,
              keyboardType: TextInputType.number,
              decoration: InputDecoration(labelText: 'Jumlah ${t['to_unit']} yang dipindah ke rak'),
            ),
            const SizedBox(height: 8),
            const Text('Item ini tidak di-scan satu per satu. Pastikan jumlahnya benar.', style: TextStyle(fontSize: 12, color: AppTheme.warning)),
          ]),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Batal')),
            FilledButton(onPressed: () => Navigator.pop(ctx, {'batch': batch, 'qty': int.tryParse(ctl.text.trim()) ?? -1}), child: const Text('Simpan')),
          ],
        ),
      ),
    );
    if (r == null || !mounted) return;
    if ((r['qty'] as int) < 0) {
      _msg('Jumlah harus berupa angka', err: true);
      return;
    }
    try {
      final s = await RackTaskService.input(_id, r['batch'] as String, r['qty'] as int);
      ScanFeedback.ok();
      if (mounted) setState(() => _apply(s));
    } catch (e) {
      ScanFeedback.error();
      _msg(_clean(e), err: true);
    }
  }

  Future<void> _scanItems() async {
    _view.value = ScanView(ok: true, count: '$_scanned/${_n(_target)}', title: t['product_name'].toString());
    await Navigator.of(context).push(MaterialPageRoute(
      builder: (_) => LabelCameraScreen(view: _view, title: 'Scan label tiap item', onCode: (code) => _doScan(code)),
    ));
    if (mounted) setState(() {});
  }

  Future<void> _typeItem() async {
    if (_scanned >= _target) return;
    final c = await _askCode('Kode label item', hint: 'Kode label ED barang');
    if (c == null || c.isEmpty || !mounted) return;
    await _doScan(c, typed: true);
    final v = _view.value;
    if (v != null && !v.ok) _msg(v.message, err: true);
  }

  Future<void> _undo() async {
    try {
      final s = await RackTaskService.undo(_id);
      if (mounted) setState(() => _apply(s));
    } catch (e) {
      _msg(_clean(e), err: true);
    }
  }

  Future<void> _skipDialog(String batch) async {
    final ctl = TextEditingController(text: '${_skips[batch.toUpperCase()] ?? ''}');
    final r = await showDialog<String>(
      context: context,
      builder: (_) => AlertDialog(
        title: Text('Dus batch $batch tidak ada?'),
        content: TextField(controller: ctl, decoration: const InputDecoration(labelText: 'Alasan (wajib)'), autofocus: true),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('Batal')),
          if (_skips.containsKey(batch.toUpperCase())) TextButton(onPressed: () => Navigator.pop(context, ''), child: const Text('Hapus')),
          FilledButton(onPressed: () => Navigator.pop(context, ctl.text.trim()), child: const Text('Simpan')),
        ],
      ),
    );
    if (r == null) return;
    try {
      final s = await RackTaskService.skip(_id, batch, r);
      if (mounted) setState(() => _apply(s));
    } catch (e) {
      _msg(_clean(e), err: true);
    }
  }

  Future<void> _complete() async {
    final partial = _scanned < _target;
    if (_input > 0) {
      final ok = await showDialog<bool>(
        context: context,
        builder: (_) => AlertDialog(
          title: const Text('Ada item yang tidak di-scan'),
          content: Text('$_input dari $_scanned item jumlahnya diinput, bukan di-scan satu per satu. '
              'Ada kemungkinan terjadi kesalahan. Pastikan jumlah yang dipindah ke rak sama dengan barang yang diambil dari dus.'),
          actions: [
            TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Periksa lagi')),
            FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('Jumlah sudah benar')),
          ],
        ),
      );
      if (ok != true) return;
    }
    if (partial) {
      final ok = await showDialog<bool>(
        context: context,
        builder: (_) => AlertDialog(
          title: const Text('Selesai sebagian?'),
          content: Text('Hanya $_scanned dari ${_n(_target)} item yang dipindah ke rak eceran. Sisanya tetap di dus yang sudah terbuka dan muncul lagi di tugas berikutnya.'),
          actions: [
            TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Lanjut scan')),
            FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('Selesai sebagian')),
          ],
        ),
      );
      if (ok != true) return;
    }
    setState(() => _busy = true);
    try {
      final m = await RackTaskService.complete(_id);
      ScanFeedback.ok(complete: true);
      _msg(m);
      if (mounted) Navigator.of(context).pop(true);
    } catch (e) {
      ScanFeedback.error();
      _msg(_clean(e), err: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _step(int no, String title, String done, VoidCallback? onTap, {String? sub, VoidCallback? onType}) {
    final ok = done.isNotEmpty;
    return Card(
      child: ListTile(
        leading: CircleAvatar(
          backgroundColor: ok ? AppTheme.success : AppTheme.primaryLight,
          child: ok ? const Icon(Icons.check, color: Colors.white) : Text('$no'),
        ),
        title: Text(title, style: const TextStyle(fontWeight: FontWeight.w600)),
        subtitle: Text(ok ? done : (sub ?? 'Belum'), style: const TextStyle(fontSize: 12)),
        trailing: onTap == null
            ? null
            : Row(mainAxisSize: MainAxisSize.min, children: [
                if (onType != null) IconButton(tooltip: 'Ketik kode', icon: const Icon(Icons.keyboard_alt_outlined), onPressed: onType),
                IconButton(tooltip: 'Scan kamera', icon: const Icon(Icons.qr_code_scanner_rounded), onPressed: onTap),
              ]),
        onTap: onTap,
      ),
    );
  }

  Widget _boxesCard({required bool locked}) {
    final unit = '${t['from_unit']}';
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (_remTotal >= 1)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Text('Sisa dus terbuka: ${_n(_remTotal)} ${t['to_unit']} (dihabiskan lebih dulu)',
                  style: const TextStyle(fontWeight: FontWeight.w600, color: AppTheme.primaryDark)),
            ),
          Row(children: [
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text('2. Jumlah $unit baru yang dibuka', style: const TextStyle(fontWeight: FontWeight.w600)),
                Text('Tersedia $_maxBoxes $unit • tiap $unit = ${_n(_perBox)} ${t['to_unit']}', style: const TextStyle(fontSize: 12)),
              ]),
            ),
            IconButton(onPressed: _boxes > _minBoxes && !_busy ? () => setState(() => _boxes--) : null, icon: const Icon(Icons.remove_circle_outline)),
            Text('$_boxes', style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
            IconButton(onPressed: _boxes < _maxBoxes && !_busy ? () => setState(() => _boxes++) : null, icon: const Icon(Icons.add_circle_outline)),
          ]),
          Text('Target: ${_n(_previewTarget)} ${t['to_unit']}', style: const TextStyle(fontSize: 12)),
          const SizedBox(height: 8),
          FilledButton(
            onPressed: !_busy && _productBarcode.isNotEmpty && (_previewTarget > 0) ? _start : null,
            child: Text(locked ? 'Terapkan jumlah dus' : 'Mulai scan item'),
          ),
        ]),
      ),
    );
  }

  Widget _progressCard() {
    final complete = _scanned >= _target && _target > 0;
    return Card(
      color: complete ? AppTheme.success.withOpacity(0.12) : null,
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            const Expanded(child: Text('3. Scan label tiap item', style: TextStyle(fontWeight: FontWeight.w600))),
            Text('$_scanned/${_n(_target)}', style: const TextStyle(fontSize: 28, fontWeight: FontWeight.bold)),
          ]),
          const SizedBox(height: 6),
          LinearProgressIndicator(value: _target > 0 ? (_scanned / _target).clamp(0, 1).toDouble() : 0, minHeight: 6),
          if (_typed > 0) Padding(padding: const EdgeInsets.only(top: 4), child: Text('$_typed kode diketik', style: const TextStyle(fontSize: 11, color: AppTheme.warning))),
          for (final b in _batches)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                'Batch ${b['batch']} • ED ${_ed(b['expired_date'])} • di-scan ${b['scanned']}'
                '${(b['input'] as num? ?? 0) > 0 ? ' • diinput ${b['input']}' : ''}'
                '${(b['box_scanned'] as num? ?? 0) > 0 ? ' • dus ${b['box_scanned']}' : ''}'
                '${(b['remainder'] as num? ?? 0) > 0 ? ' • sisa dus terbuka ${_n(b['remainder'] as num)}' : ''}',
                style: const TextStyle(fontSize: 12),
              ),
            ),
          if (_input > 0)
            Container(
              margin: const EdgeInsets.only(top: 8),
              padding: const EdgeInsets.all(8),
              decoration: BoxDecoration(color: AppTheme.warning.withOpacity(0.12), borderRadius: BorderRadius.circular(8)),
              child: Text('$_input item jumlahnya diinput, tidak di-scan satu per satu. Ada kemungkinan terjadi kesalahan, pastikan jumlahnya sesuai dengan barang di dus.',
                  style: const TextStyle(fontSize: 12, color: AppTheme.warning, fontWeight: FontWeight.w600)),
            ),
          const SizedBox(height: 8),
          const Text('Label dus', style: TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
          Row(children: [
            IconButton(tooltip: 'Ketik kode dus', icon: const Icon(Icons.keyboard_alt_outlined), onPressed: _boxScanned >= _boxesOpened ? null : _typeBox),
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _boxScanned >= _boxesOpened ? null : _scanBoxes,
                icon: const Icon(Icons.inventory_2_outlined),
                label: Text('Scan dus $_boxScanned/$_boxesOpened'),
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: OutlinedButton.icon(
                onPressed: _scanned >= _target ? null : _inputQty,
                icon: const Icon(Icons.pin_outlined),
                label: const Text('Isi jumlah'),
              ),
            ),
          ]),
          const Padding(
            padding: EdgeInsets.only(top: 4),
            child: Text('Item tanpa barcode: scan dus lalu isi jumlah. Scan dus tetap wajib saat jumlah diinput.', style: TextStyle(fontSize: 11)),
          ),
          const SizedBox(height: 8),
          Row(children: [
            IconButton(tooltip: 'Ketik kode', icon: const Icon(Icons.keyboard_alt_outlined), onPressed: _scanned >= _target ? null : _typeItem),
            Expanded(
              child: FilledButton.icon(onPressed: _scanned >= _target ? null : _scanItems, icon: const Icon(Icons.qr_code_scanner_rounded), label: const Text('Scan item')),
            ),
            IconButton(tooltip: 'Batalkan scan terakhir', icon: const Icon(Icons.undo_rounded), onPressed: _scanned > 0 ? _undo : null),
          ]),
        ]),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final reqBatch = '${_st['required_batch'] ?? ''}';
    return Scaffold(
      appBar: AppBar(title: Text('${t['product_name']}', style: const TextStyle(fontSize: 15))),
      body: ListView(
        padding: const EdgeInsets.all(12),
        children: [
          Card(
            color: AppTheme.primaryLight,
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text('Isi ulang rak ${t['to_rack'] ?? ''} (${t['to_unit']})', style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
                const SizedBox(height: 4),
                Text('Sisa rak sekarang ${_n(t['rack_qty'] as num)} ${t['to_unit']}${(t['from_rack'] ?? '').toString().isEmpty ? '' : ' • ${t['from_unit']} di rak ${t['from_rack']}'}',
                    style: const TextStyle(fontSize: 12)),
                if (reqBatch.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  Text('Ambil batch $reqBatch • ED ${_ed(_st['required_expiry'])} (${_st['required_reason'] ?? ''})',
                      style: const TextStyle(fontWeight: FontWeight.w600, color: AppTheme.primaryDark)),
                ],
              ]),
            ),
          ),
          if (!_claimed)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 12),
              child: FilledButton(onPressed: _busy ? null : _claim, child: const Text('Ambil tugas ini')),
            )
          else if (!_loaded)
            const Padding(padding: EdgeInsets.all(24), child: Center(child: CircularProgressIndicator()))
          else ...[
            _step(1, 'Scan barcode obat', _started ? 'Sudah' : _productBarcode, _started ? null : _scanProduct, sub: 'Cukup sekali', onType: _started ? null : _typeProduct),
            if (!_started) _boxesCard(locked: false),
            if (_started) ...[
              _progressCard(),
              _boxesCard(locked: true),
              if (_cands.length > 1)
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(12),
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      const Text('Urutan ED (FEFO)', style: TextStyle(fontWeight: FontWeight.w600)),
                      const Text('Jika dus ber-ED lebih dekat tidak ditemukan, tandai dengan alasan.', style: TextStyle(fontSize: 12)),
                      for (final c in _cands.take(5))
                        ListTile(
                          dense: true,
                          contentPadding: EdgeInsets.zero,
                          title: Text('Batch ${c['batch_number']} • ED ${_ed(c['expired_date'])}'),
                          subtitle: _skips.containsKey('${c['batch_number']}'.toUpperCase())
                              ? Text('Tidak ada: ${_skips['${c['batch_number']}'.toUpperCase()]}', style: const TextStyle(color: AppTheme.warning))
                              : null,
                          onTap: () => _skipDialog('${c['batch_number']}'),
                        ),
                    ]),
                  ),
                ),
              const SizedBox(height: 8),
              FilledButton(
                onPressed: _scanned > 0 && !_busy ? _complete : null,
                child: Text(_scanned >= _target && _target > 0 ? 'Selesai — rak terisi' : 'Selesai sebagian ($_scanned/${_n(_target)})'),
              ),
            ],
            TextButton(onPressed: _busy ? null : _release, child: const Text('Kembalikan ke antrian')),
          ],
        ],
      ),
    );
  }
}
