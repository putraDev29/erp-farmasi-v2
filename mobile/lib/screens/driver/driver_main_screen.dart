import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../config/api_config.dart';
import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../services/api_client.dart';
import '../../services/checkin_place.dart';
import '../../services/notification_service.dart';
import '../../services/scan_feedback.dart';
import '../../widgets/weight.dart';
import '../auth/login_screen.dart';
import '../fulfillment/label_camera_screen.dart';

/// Satu tujuan antar = satu surat jalan (bisa beberapa faktur).
class DeliveryStop {
  final String deliveryNo, customer, address, phone;
  String customerId = '';
  double? lat, lng; // titik lokasi pelanggan
  final DateTime? receivedAt;
  final DateTime? pickedUpAt; // sopir scan Ambil Barang
  final bool done; // foto bukti sudah diupload
  final List<String> invoices;
  final double weighed; // hasil timbang surat jalan (gram), 0 = tidak ditimbang
  double totalWeight = 0;
  int weightMissing = 0;

  DeliveryStop._(this.deliveryNo, this.customer, this.address, this.phone, this.receivedAt, this.pickedUpAt, this.done, this.invoices, this.weighed);

  String get weightText => weighed > 0 ? 'Berat timbang ${fmtWeight(weighed)}' : 'Berat ${totalWeightText(totalWeight, weightMissing)}';

  static List<DeliveryStop> fromRows(List rows) {
    final m = <String, DeliveryStop>{};
    for (final r in rows) {
      final no = '${r['delivery_order_no'] ?? ''}';
      final stop = m.putIfAbsent(
          no,
          () => DeliveryStop._(no, '${r['customer_name'] ?? ''}', '${r['customer_address'] ?? ''}', '${r['customer_phone'] ?? ''}',
              DateTime.tryParse('${r['received_date'] ?? ''}')?.toLocal(), DateTime.tryParse('${r['picked_up_at'] ?? ''}')?.toLocal(),
              '${r['proof_urls'] ?? ''}'.isNotEmpty, [], weightNum(r['actual_weight'])));
      stop.customerId = '${r['customer_id'] ?? ''}';
      stop.lat = (r['customer_lat'] as num?)?.toDouble();
      stop.lng = (r['customer_lng'] as num?)?.toDouble();
      stop.invoices.add('${r['invoice_no'] ?? ''}');
      stop.totalWeight += weightNum(r['total_weight']);
      stop.weightMissing += weightNum(r['weight_missing']).toInt();
    }
    return m.values.toList();
  }
}

String _err(Object e) {
  if (e is TimeoutException || e is SocketException) return 'Sinyal lemah atau server tidak terjangkau. Coba lagi.';
  return e.toString().replaceAll('Exception: ', '');
}

/// Beranda sopir: Daftar Kiriman Hari Ini, Scan Ambil Barang, Upload Bukti Antar. Tidak ada menu lain.
class DriverMainScreen extends StatelessWidget {
  const DriverMainScreen({super.key});

  Future<void> _logout(BuildContext context, AuthProvider auth) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Keluar dari akun?'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Keluar')),
        ],
      ),
    );
    if (ok != true || !context.mounted) return;
    final nav = Navigator.of(context);
    await auth.logout();
    nav.pushAndRemoveUntil(MaterialPageRoute(builder: (_) => const LoginScreen()), (r) => false);
  }

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);
    NotificationService.start(); // idempoten
    return Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(
          backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle,
          foregroundColor: AppTheme.textPrimary,
          elevation: 0,
          title: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(auth.user?.fullName ?? 'Sopir',
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
            const Text('SOPIR', style: TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
          ]),
          actions: [IconButton(icon: const Icon(Icons.logout_rounded, size: 22), tooltip: 'Keluar Akun', onPressed: () => _logout(context, auth))],
        ),
        body: const DriverHome(),
    );
  }
}

/// Daftar kiriman hari ini, Scan Ambil Barang, Upload Bukti Antar.
/// Dipakai HP sopir, dan petugas gudang yang ditunjuk sebagai pengantar.
class DriverHome extends StatefulWidget {
  const DriverHome({super.key});

  @override
  State<DriverHome> createState() => _DriverHomeState();
}

class _DriverHomeState extends State<DriverHome> with WidgetsBindingObserver {
  List<DeliveryStop>? _stops;
  String _error = '';
  StreamSubscription? _sub;
  final _view = ValueNotifier<ScanView?>(null);

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _sub = NotificationService.events.listen((_) => _load());
    _load();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _sub?.cancel();
    _view.dispose();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _load();
  }

  Future<void> _load() async {
    try {
      final res = await ApiClient.get('${ApiConfig.fulfillment}/my-deliveries?tab=today').timeout(const Duration(seconds: 20));
      if (!mounted) return;
      setState(() {
        _stops = DeliveryStop.fromRows((res['data'] as List?) ?? []);
        _error = '';
      });
    } catch (e) {
      if (mounted) setState(() => _error = _err(e));
    }
  }

  void _snack(String text, {bool ok = false}) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text), backgroundColor: ok ? AppTheme.success : AppTheme.error));
  }

  static String _norm(String v) => v.toUpperCase().replaceAll(RegExp(r'\s'), '');

  Future<bool> _post(String code) async {
    try {
      final res = await ApiClient.post('${ApiConfig.fulfillment}/ship/pickup', body: {'barcode': code}, timeout: const Duration(seconds: 15));
      ScanFeedback.ok();
      if (mounted) _snack('${res['message'] ?? 'Diambil'}', ok: true);
      _load();
      return true;
    } catch (e) {
      ScanFeedback.error();
      if (mounted) _snack(_err(e));
      return false;
    }
  }

  // 2. Ambil Barang: scan barcode invoice kiriman ini
  Future<void> _scanFor(DeliveryStop s) async {
    _view.value = null;
    final nav = Navigator.of(context);
    var busy = false, closed = false;
    await nav.push(MaterialPageRoute(
        builder: (_) => LabelCameraScreen(
              view: _view,
              title: 'Ambil Barang • ${s.customer}',
              hint: 'Scan barcode invoice ${s.invoices.join(', ')}',
              onCode: (code) async {
                if (busy || closed) return;
                final c = _norm(code);
                if (!s.invoices.any((i) => _norm(i) == c) && _norm(s.deliveryNo) != c) {
                  ScanFeedback.error();
                  _view.value = ScanView(ok: false, message: 'Bukan invoice ${s.customer}. Scan invoice ${s.invoices.join(', ')}');
                  return;
                }
                busy = true;
                try {
                  final res = await ApiClient.post('${ApiConfig.fulfillment}/ship/pickup', body: {'barcode': code}, timeout: const Duration(seconds: 15), silent: true);
                  ScanFeedback.ok();
                  _view.value = ScanView(ok: true, complete: true, count: '✓', title: '${res['message'] ?? 'Diambil'}');
                  await Future.delayed(const Duration(milliseconds: 900));
                  if (!closed && mounted) {
                    closed = true;
                    nav.maybePop();
                  }
                } catch (e) {
                  ScanFeedback.error();
                  _view.value = ScanView(ok: false, message: _err(e));
                } finally {
                  busy = false;
                }
              },
            )));
    closed = true;
    _load();
  }

  // Ketik nomor invoice bila barcode tidak terbaca
  Future<void> _typeFor(DeliveryStop s) async {
    final ctrl = TextEditingController();
    final code = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('Ambil Barang • ${s.customer}', style: const TextStyle(fontSize: 16)),
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('Invoice: ${s.invoices.join(', ')}', style: const TextStyle(fontSize: 13, color: AppTheme.textSecondary)),
          const SizedBox(height: 10),
          TextField(
            controller: ctrl,
            autofocus: true,
            textCapitalization: TextCapitalization.characters,
            onSubmitted: (v) => Navigator.pop(ctx, v.trim()),
            decoration: const InputDecoration(labelText: 'Nomor invoice', hintText: 'mis. 44', border: OutlineInputBorder()),
          ),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Batal')),
          ElevatedButton(onPressed: () => Navigator.pop(ctx, ctrl.text.trim()), child: const Text('AMBIL')),
        ],
      ),
    );
    if (code == null || code.isEmpty || !mounted) return;
    final c = _norm(code);
    final digits = c.replaceFirst(RegExp(r'^0+'), '');
    final mine = s.invoices.any((i) {
      final n = _norm(i);
      final tail = RegExp(r'(\d+)$').firstMatch(n)?.group(1)?.replaceFirst(RegExp(r'^0+'), '');
      return n == c || (RegExp(r'^\d+$').hasMatch(c) && tail == digits);
    });
    if (!mine) {
      ScanFeedback.error();
      _snack('${code.toUpperCase()} bukan invoice ${s.customer}');
      return;
    }
    await _post(code);
  }

  // 3. Upload Bukti Antar: foto surat jalan bertanda tangan
  Future<void> _proof(DeliveryStop s) async {
    final msg = await Navigator.of(context).push<String>(MaterialPageRoute(builder: (_) => DeliveryConfirmScreen(stop: s, driver: true)));
    if (!mounted) return;
    if (msg != null) _snack(msg, ok: true);
    _load();
  }

  Future<void> _open(Uri uri) async {
    var ok = false;
    try {
      ok = await launchUrl(uri, mode: LaunchMode.externalApplication);
    } catch (_) {}
    if (!ok && mounted) _snack('Tidak bisa dibuka di HP ini');
  }

  Future<void> _failed(DeliveryStop s) async {
    final reason = await showDialog<String>(context: context, builder: (_) => _FailDialog(customer: s.customer));
    if (reason == null || !mounted) return;
    try {
      final res = await ApiClient.post('${ApiConfig.fulfillment}/ship/cancel', body: {'delivery_no': s.deliveryNo, 'reason': reason}, timeout: const Duration(seconds: 20));
      if (mounted) _snack('${res['message'] ?? 'Tersimpan'}', ok: true);
    } catch (e) {
      if (mounted) _snack(_err(e));
    }
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final stops = _stops ?? const <DeliveryStop>[];
    final wait = stops.where((s) => !s.done && s.pickedUpAt == null).toList();
    final going = stops.where((s) => !s.done && s.pickedUpAt != null).toList();
    final done = stops.where((s) => s.done).toList();
    Tab tab(String t, int n) => Tab(text: _stops == null ? t : '$t ($n)');
    return DefaultTabController(
      length: 3,
      child: Column(children: [
        Material(
          color: Colors.white,
          child: TabBar(
            labelColor: AppTheme.primaryDark,
            unselectedLabelColor: AppTheme.textSecondary,
            indicatorColor: AppTheme.primaryDark,
            labelStyle: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.bold),
            tabs: [tab('Menunggu', wait.length), tab('Proses Kirim', going.length), tab('Selesai', done.length)],
          ),
        ),
        Expanded(
          child: _stops == null && _error.isEmpty
              ? const Center(child: CircularProgressIndicator())
              : TabBarView(children: [
                  _list(wait, 'Tidak ada barang yang menunggu diambil', 'Tekan AMBIL BARANG lalu scan barcode invoice di gudang.'),
                  _list(going, 'Tidak ada barang dalam pengiriman', 'Setelah diantar, tekan UPLOAD BUKTI ANTAR.'),
                  _list(done, 'Belum ada antaran selesai hari ini', ''),
                ]),
        ),
      ]),
    );
  }

  Widget _list(List<DeliveryStop> items, String empty, String hint) {
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: EdgeInsets.fromLTRB(14, 14, 14, 24 + MediaQuery.of(context).padding.bottom),
        children: [
          if (_error.isNotEmpty)
            Column(children: [
              Text(_error, textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.error, fontSize: 14)),
              TextButton(onPressed: _load, child: const Text('Coba lagi')),
            ]),
          if (items.isEmpty && _error.isEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 90),
              child: Column(children: [
                const Icon(Icons.local_shipping_outlined, size: 56, color: AppTheme.textMuted),
                const SizedBox(height: 12),
                Text(empty, textAlign: TextAlign.center, style: const TextStyle(fontSize: 16, color: AppTheme.textSecondary)),
                if (hint.isNotEmpty) ...[
                  const SizedBox(height: 6),
                  Text(hint, textAlign: TextAlign.center, style: const TextStyle(fontSize: 13, color: AppTheme.textMuted)),
                ],
              ]),
            ),
          for (final s in items) _card(s),
        ],
      ),
    );
  }

  Widget _card(DeliveryStop s) {
    String hm(DateTime t) => DateFormat('HH:mm').format(t);
    final (String label, Color color) = s.done
        ? ('Selesai${s.receivedAt == null ? '' : ' ${hm(s.receivedAt!)}'}', AppTheme.success)
        : s.pickedUpAt != null
            ? ('Dalam Pengiriman • diambil ${hm(s.pickedUpAt!)}', AppTheme.secondary)
            : ('Belum diambil', AppTheme.warning);
    return Opacity(
      opacity: s.done ? 0.65 : 1,
      child: Container(
        margin: const EdgeInsets.only(bottom: 14),
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(14), border: Border.all(color: AppTheme.borderLight)),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Row(children: [
            Expanded(child: Text(s.customer, style: const TextStyle(fontSize: 18, fontWeight: FontWeight.bold, color: AppTheme.textPrimary))),
            if (!s.done && s.phone.isNotEmpty)
              IconButton(
                  tooltip: 'Telepon',
                  onPressed: () => _open(Uri(scheme: 'tel', path: s.phone.replaceAll(RegExp(r'[^0-9+]'), ''))),
                  icon: const Icon(Icons.phone_outlined, color: AppTheme.primaryDark)),
          ]),
          Text(s.address.isEmpty ? 'Alamat belum diisi' : s.address, style: const TextStyle(fontSize: 14, color: AppTheme.textSecondary)),
          if (!s.done) DestinationButtons(stop: s, onSaved: _load),
          const SizedBox(height: 4),
          Text('Invoice: ${s.invoices.join(', ')}\n${s.deliveryNo}\n${s.weightText}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
          const SizedBox(height: 8),
          Row(children: [
            Icon(s.done ? Icons.check_circle_rounded : (s.pickedUpAt != null ? Icons.local_shipping_rounded : Icons.inventory_2_outlined), size: 18, color: color),
            const SizedBox(width: 6),
            Expanded(child: Text(label, style: TextStyle(fontSize: 13.5, fontWeight: FontWeight.w700, color: color))),
          ]),
          if (!s.done && s.pickedUpAt == null) ...[
            const SizedBox(height: 10),
            SizedBox(
              height: 56,
              child: ElevatedButton.icon(
                style: ElevatedButton.styleFrom(
                    backgroundColor: AppTheme.secondary, foregroundColor: Colors.white, shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
                onPressed: () => _scanFor(s),
                icon: const Icon(Icons.qr_code_scanner_rounded, size: 26),
                label: const Text('AMBIL BARANG (SCAN INVOICE)', style: TextStyle(fontSize: 15.5, fontWeight: FontWeight.bold)),
              ),
            ),
            Align(
              alignment: Alignment.center,
              child: TextButton.icon(
                onPressed: () => _typeFor(s),
                icon: const Icon(Icons.keyboard_outlined, size: 18),
                label: const Text('Barcode tidak terbaca? Ketik nomor invoice'),
              ),
            ),
          ],
          // 3. Upload Bukti Antar
          if (!s.done && s.pickedUpAt != null) ...[
            const SizedBox(height: 10),
            SizedBox(
              height: 56,
              child: ElevatedButton.icon(
                style: ElevatedButton.styleFrom(
                    backgroundColor: AppTheme.primaryDark, foregroundColor: Colors.white, shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
                onPressed: () => _proof(s),
                icon: const Icon(Icons.photo_camera_rounded, size: 24),
                label: const Text('UPLOAD BUKTI ANTAR', style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
              ),
            ),
          ],
          if (!s.done)
            Align(
              alignment: Alignment.centerRight,
              child: TextButton(onPressed: () => _failed(s), child: const Text('Gagal antar', style: TextStyle(color: AppTheme.error))),
            ),
        ]),
      ),
    );
  }
}

/// Navigasi ke tujuan (titik lokasi, atau alamat bila titik belum ada) + simpan titik saat berada di lokasi.
class DestinationButtons extends StatefulWidget {
  final DeliveryStop stop;
  final VoidCallback onSaved;
  const DestinationButtons({super.key, required this.stop, required this.onSaved});

  @override
  State<DestinationButtons> createState() => _DestinationButtonsState();
}

class _DestinationButtonsState extends State<DestinationButtons> {
  bool _busy = false;

  void _snack(String text, {bool ok = false}) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text), backgroundColor: ok ? AppTheme.success : AppTheme.error));
  }

  Future<void> _navigate() async {
    final s = widget.stop;
    final to = s.lat != null && s.lng != null ? '${s.lat},${s.lng}' : s.address;
    var ok = false;
    try {
      ok = await launchUrl(Uri.https('www.google.com', '/maps/dir/', {'api': '1', 'destination': to}), mode: LaunchMode.externalApplication);
    } catch (_) {}
    if (!ok && mounted) _snack('Peta tidak bisa dibuka di HP ini');
  }

  Future<void> _save() async {
    final s = widget.stop;
    setState(() => _busy = true);
    try {
      final p = await CheckInPlace.current();
      if (!mounted) return;
      final yes = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: Text('Simpan titik ${s.customer}?', style: const TextStyle(fontSize: 16)),
          content: Text('Pastikan Anda sedang berada di tempat tujuan.\n\n'
              '${p.address.isEmpty ? '${p.latitude}, ${p.longitude}' : p.address}\nKetelitian sekitar ${p.accuracy.round()} meter'),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
            ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Simpan')),
          ],
        ),
      );
      if (yes != true || !mounted) return;
      final res = await ApiClient.post('${ApiConfig.fulfillment}/ship/location',
          body: {'customer_id': s.customerId, 'latitude': p.latitude, 'longitude': p.longitude}, timeout: const Duration(seconds: 20));
      if (mounted) _snack('${res['message'] ?? 'Tersimpan'}', ok: true);
      widget.onSaved();
    } catch (e) {
      if (mounted) _snack(_err(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.stop;
    final pinned = s.lat != null && s.lng != null;
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      if (pinned || s.address.isNotEmpty) ...[
        const SizedBox(height: 8),
        OutlinedButton.icon(
          onPressed: _navigate,
          icon: const Icon(Icons.navigation_rounded, size: 20),
          label: Text(pinned ? 'Navigasi ke lokasi' : 'Cari alamat di Maps'),
        ),
      ],
      TextButton.icon(
        onPressed: _busy ? null : _save,
        icon: const Icon(Icons.my_location_rounded, size: 18),
        label: Text(_busy ? 'Mencari lokasi...' : (pinned ? 'Perbarui titik (saya di lokasi)' : 'Simpan titik lokasi (saya di lokasi)')),
      ),
    ]);
  }
}

/// Tombol "Antaran Saya" di aplikasi Gudang, dengan jumlah antaran yang belum selesai.
class MyDeliveryButton extends StatefulWidget {
  const MyDeliveryButton({super.key});

  @override
  State<MyDeliveryButton> createState() => _MyDeliveryButtonState();
}

class _MyDeliveryButtonState extends State<MyDeliveryButton> with WidgetsBindingObserver {
  int _count = 0;
  StreamSubscription? _sub;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _sub = NotificationService.events.listen((_) => _load());
    _load();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _sub?.cancel();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _load();
  }

  Future<void> _load() async {
    try {
      final res = await ApiClient.get('${ApiConfig.fulfillment}/my-deliveries?tab=shipping').timeout(const Duration(seconds: 20));
      final n = DeliveryStop.fromRows((res['data'] as List?) ?? []).where((s) => !s.done).length;
      if (mounted) setState(() => _count = n);
    } catch (_) {} // angka lama dibiarkan; layar antaran menampilkan pesan salahnya
  }

  Future<void> _open() async {
    await Navigator.of(context).push(MaterialPageRoute(
        builder: (_) => Scaffold(
              backgroundColor: AppTheme.background,
              appBar: AppBar(
                backgroundColor: Colors.white,
                titleTextStyle: AppTheme.darkTitle,
                foregroundColor: AppTheme.textPrimary,
                title: const Text('Antaran Saya'),
              ),
              body: const DriverHome(),
            )));
    if (mounted) _load();
  }

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: 'Antaran Saya',
      onPressed: _open,
      icon: Badge(
        isLabelVisible: _count > 0,
        label: Text('$_count'),
        child: const Icon(Icons.local_shipping_outlined, size: 23, color: AppTheme.textSecondary),
      ),
    );
  }
}

/// Tab Antar / Selesai tanpa AppBar sendiri (dipakai di aplikasi Sales).
class DeliveryTabs extends StatelessWidget {
  const DeliveryTabs({super.key});

  @override
  Widget build(BuildContext context) {
    return DefaultTabController(
      length: 2,
      child: Column(children: [
        const Material(
          color: Colors.white,
          child: TabBar(
            labelColor: AppTheme.primaryDark,
            unselectedLabelColor: AppTheme.textSecondary,
            indicatorColor: AppTheme.primary,
            labelStyle: TextStyle(fontWeight: FontWeight.bold, fontSize: 15),
            tabs: [Tab(text: 'Antar'), Tab(text: 'Selesai')],
          ),
        ),
        const Expanded(child: TabBarView(children: [DeliveryListView(done: false), DeliveryListView(done: true)])),
      ]),
    );
  }
}

/// Antaran milik akun yang login (sopir, atau sales untuk "Dibawa Sales").
class DeliveryListView extends StatefulWidget {
  final bool done;
  const DeliveryListView({super.key, required this.done});

  @override
  State<DeliveryListView> createState() => _DeliveryListViewState();
}

class _DeliveryListViewState extends State<DeliveryListView> with WidgetsBindingObserver {
  List<DeliveryStop>? _stops;
  String _error = '';
  StreamSubscription? _sub;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _sub = NotificationService.events.listen((_) => _load());
    _load();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _sub?.cancel();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _load();
  }

  Future<void> _load() async {
    try {
      final res = await ApiClient.get('${ApiConfig.fulfillment}/my-deliveries?tab=${widget.done ? 'done' : 'shipping'}')
          .timeout(const Duration(seconds: 20));
      if (!mounted) return;
      setState(() {
        _stops = DeliveryStop.fromRows((res['data'] as List?) ?? []);
        _error = '';
      });
    } catch (e) {
      if (mounted) setState(() => _error = _err(e));
    }
  }

  void _snack(String text, {bool ok = false}) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text), backgroundColor: ok ? AppTheme.success : AppTheme.error));
  }

  Future<void> _open(Uri uri) async {
    var ok = false;
    try {
      ok = await launchUrl(uri, mode: LaunchMode.externalApplication);
    } catch (_) {}
    if (!ok && mounted) _snack('Tidak bisa dibuka di HP ini');
  }

  Future<void> _confirm(DeliveryStop s) async {
    final msg = await Navigator.of(context).push<String>(MaterialPageRoute(builder: (_) => DeliveryConfirmScreen(stop: s)));
    if (!mounted) return;
    if (msg != null) _snack(msg, ok: true);
    _load();
  }

  Future<void> _failed(DeliveryStop s) async {
    final reason = await showDialog<String>(context: context, builder: (_) => _FailDialog(customer: s.customer));
    if (reason == null || !mounted) return;
    try {
      final res = await ApiClient.post('${ApiConfig.fulfillment}/ship/cancel', body: {'delivery_no': s.deliveryNo, 'reason': reason}, timeout: const Duration(seconds: 20));
      if (mounted) _snack('${res['message'] ?? 'Tersimpan'}', ok: true);
    } catch (e) {
      if (mounted) _snack(_err(e));
    }
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final stops = _stops;
    if (stops == null && _error.isEmpty) return const Center(child: CircularProgressIndicator());
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: EdgeInsets.fromLTRB(14, 14, 14, 24 + MediaQuery.of(context).padding.bottom),
        children: [
          if (_error.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(bottom: 12),
              child: Column(children: [
                Text(_error, textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.error, fontSize: 14)),
                TextButton(onPressed: _load, child: const Text('Coba lagi')),
              ]),
            ),
          if (stops != null && stops.isEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 120),
              child: Column(children: [
                Icon(widget.done ? Icons.history_rounded : Icons.local_shipping_outlined, size: 56, color: AppTheme.textMuted),
                const SizedBox(height: 12),
                Text(widget.done ? 'Belum ada antaran selesai' : 'Tidak ada antaran',
                    style: const TextStyle(fontSize: 16, color: AppTheme.textSecondary)),
              ]),
            ),
          for (final s in stops ?? const <DeliveryStop>[]) _card(s),
        ],
      ),
    );
  }

  Widget _card(DeliveryStop s) {
    return Container(
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(14), border: Border.all(color: AppTheme.borderLight)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Text(s.customer, style: const TextStyle(fontSize: 18, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
        const SizedBox(height: 2),
        Text(s.address.isEmpty ? 'Alamat belum diisi' : s.address, style: const TextStyle(fontSize: 14, color: AppTheme.textSecondary)),
        const SizedBox(height: 6),
        Text('${s.deliveryNo}\n${s.invoices.join(', ')}\n${s.weightText}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
        if (widget.done) ...[
          const SizedBox(height: 8),
          Row(children: [
            const Icon(Icons.check_circle_rounded, size: 18, color: AppTheme.success),
            const SizedBox(width: 6),
            Text(s.receivedAt == null ? 'Selesai' : 'Selesai ${DateFormat('dd/MM/yyyy HH:mm').format(s.receivedAt!)}',
                style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600, color: AppTheme.success)),
          ]),
        ] else ...[
          DestinationButtons(stop: s, onSaved: _load),
          if (s.phone.isNotEmpty)
            OutlinedButton.icon(
              onPressed: () => _open(Uri(scheme: 'tel', path: s.phone.replaceAll(RegExp(r'[^0-9+]'), ''))),
              icon: const Icon(Icons.phone_outlined, size: 20),
              label: const Text('Telepon'),
            ),
          const SizedBox(height: 10),
          SizedBox(
            height: 56,
            child: ElevatedButton.icon(
              style: ElevatedButton.styleFrom(
                  backgroundColor: AppTheme.primaryDark,
                  foregroundColor: Colors.white,
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
              onPressed: () => _confirm(s),
              icon: const Icon(Icons.check_circle_rounded, size: 24),
              label: const Text('SUDAH DITERIMA', style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
            ),
          ),
          TextButton(onPressed: () => _failed(s), child: const Text('Gagal antar', style: TextStyle(color: AppTheme.error))),
        ],
      ]),
    );
  }
}

class _FailDialog extends StatefulWidget {
  final String customer;
  const _FailDialog({required this.customer});

  @override
  State<_FailDialog> createState() => _FailDialogState();
}

class _FailDialogState extends State<_FailDialog> {
  final _c = TextEditingController();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      scrollable: true,
      title: const Text('Gagal antar'),
      content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text('${widget.customer}. Bawa barangnya kembali ke gudang.'),
        const SizedBox(height: 10),
        Wrap(spacing: 8, children: [
          for (final r in const ['Tutup', 'Alamat tidak ketemu', 'Ditolak'])
            ActionChip(label: Text(r), onPressed: () => setState(() => _c.text = r)),
        ]),
        TextField(controller: _c, maxLength: 255, onChanged: (_) => setState(() {}), decoration: const InputDecoration(labelText: 'Alasan')),
      ]),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('Tutup')),
        TextButton(
          onPressed: _c.text.trim().isEmpty ? null : () => Navigator.pop(context, _c.text.trim()),
          child: const Text('Simpan'),
        ),
      ],
    );
  }
}

Future<String?> takeDeliveryPhoto(BuildContext context) async {
  try {
    final x = await ImagePicker().pickImage(source: ImageSource.camera, imageQuality: 70, maxWidth: 1600, maxHeight: 1600);
    return x?.path;
  } catch (_) {
    if (context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Kamera tidak bisa dibuka. Cek izin kamera di pengaturan HP.'), backgroundColor: AppTheme.error));
    }
    return null;
  }
}

/// Barang sudah sampai: isi nama penerima, foto boleh ditambahkan (tidak wajib).
/// Bila kirim gagal, isian & foto tetap ada untuk dicoba lagi.
class DeliveryConfirmScreen extends StatefulWidget {
  final DeliveryStop stop;
  final bool driver; // sopir: bukti = foto surat jalan (wajib), nama penerima tidak wajib
  const DeliveryConfirmScreen({super.key, required this.stop, this.driver = false});

  @override
  State<DeliveryConfirmScreen> createState() => _DeliveryConfirmScreenState();
}

class _DeliveryConfirmScreenState extends State<DeliveryConfirmScreen> {
  final _name = TextEditingController();
  final List<String> _photos = [];
  bool _busy = false;
  String _error = '';

  @override
  void initState() {
    super.initState();
    _name.addListener(() {
      // canPop bergantung pada isi nama; bangun ulang hanya saat status kosong/terisi berubah
      final filled = _name.text.trim().isNotEmpty;
      if (filled != _nameFilled && mounted) setState(() => _nameFilled = filled);
    });
    if (widget.driver) WidgetsBinding.instance.addPostFrameCallback((_) => _add());
  }

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  bool _nameFilled = false;

  /// Foto atau nama yang sudah diisi tidak boleh hilang karena tombol Back tersentuh.
  Future<void> _confirmLeave(bool didPop) async {
    if (didPop || _busy) return;
    final nav = Navigator.of(context);
    final yes = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Keluar tanpa mengirim bukti?'),
        content: Text(_photos.isEmpty
            ? 'Nama penerima yang sudah diisi akan hilang.'
            : 'Foto yang sudah diambil (${_photos.length}) akan hilang dan belum terkirim.'),
        actions: [
          TextButton(onPressed: () => Navigator.of(ctx).pop(false), child: const Text('Tetap di sini')),
          TextButton(onPressed: () => Navigator.of(ctx).pop(true), child: const Text('Keluar')),
        ],
      ),
    );
    if (yes == true && mounted) {
      _name.clear(); // listener memperbarui _nameFilled
      setState(() => _photos.clear());
      WidgetsBinding.instance.addPostFrameCallback((_) => nav.maybePop());
    }
  }

  Future<void> _add() async {
    final p = await takeDeliveryPhoto(context);
    if (p != null && mounted) setState(() => _photos.add(p));
  }

  Future<void> _send() async {
    final name = _name.text.trim();
    if (widget.driver && _photos.isEmpty) {
      setState(() => _error = 'Foto surat jalan yang sudah ditandatangani dulu');
      return;
    }
    if (!widget.driver && name.isEmpty) {
      setState(() => _error = 'Isi nama penerima');
      return;
    }
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = true;
      _error = '';
    });
    try {
      final url = '${ApiConfig.fulfillment}/ship/proof';
      final data = {'delivery_no': widget.stop.deliveryNo, 'received_by': name};
      final res = _photos.isEmpty
          ? await ApiClient.post(url, body: data, timeout: const Duration(seconds: 20))
          : await ApiClient.postFiles(url, fields: {'data': jsonEncode(data)}, filePaths: _photos, timeout: const Duration(seconds: 90));
      if (mounted) Navigator.of(context).pop('${res['message'] ?? 'Antaran selesai'}');
    } catch (e) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = _err(e);
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return PopScope(
      canPop: !_busy && _photos.isEmpty && !_nameFilled,
      onPopInvokedWithResult: (didPop, _) => _confirmLeave(didPop),
      child: Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(
          backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle,
          foregroundColor: AppTheme.textPrimary,
          title: Text(widget.stop.customer, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
        ),
        body: ListView(padding: const EdgeInsets.all(14), children: [
          Text('${widget.stop.deliveryNo}\n${widget.stop.invoices.join(', ')}\n${widget.stop.weightText}', style: const TextStyle(fontSize: 13, color: AppTheme.textSecondary)),
          const SizedBox(height: 14),
          TextField(
            controller: _name,
            enabled: !_busy,
            autofocus: !widget.driver,
            maxLength: 100,
            textCapitalization: TextCapitalization.words,
            style: const TextStyle(fontSize: 17),
            decoration: InputDecoration(
                labelText: widget.driver ? 'Nama penerima (tidak wajib)' : 'Nama penerima', hintText: 'Yang tanda tangan surat jalan', border: const OutlineInputBorder()),
            onSubmitted: (_) => _send(),
          ),
          const SizedBox(height: 6),
          for (var i = 0; i < _photos.length; i++)
            Padding(
              padding: const EdgeInsets.only(bottom: 12),
              child: Stack(children: [
                ClipRRect(
                  borderRadius: BorderRadius.circular(12),
                  child: kIsWeb
                      ? Image.network(_photos[i], width: double.infinity, fit: BoxFit.fitWidth)
                      : Image.file(File(_photos[i]), width: double.infinity, fit: BoxFit.fitWidth),
                ),
                if (!_busy)
                  Positioned(
                    top: 8,
                    right: 8,
                    child: IconButton.filled(
                      style: IconButton.styleFrom(backgroundColor: Colors.black54, foregroundColor: Colors.white),
                      tooltip: 'Hapus foto',
                      onPressed: () => setState(() => _photos.removeAt(i)),
                      icon: const Icon(Icons.close_rounded),
                    ),
                  ),
              ]),
            ),
          if (_photos.length < 5)
            OutlinedButton.icon(
              onPressed: _busy ? null : _add,
              icon: const Icon(Icons.add_a_photo_outlined),
              label: Text(_photos.isEmpty ? (widget.driver ? 'Foto surat jalan' : 'Tambah foto (tidak wajib)') : 'Tambah foto lagi'),
            ),
        ]),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: EdgeInsets.fromLTRB(14, 14, 14, 14 + MediaQuery.of(context).viewInsets.bottom),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              if (_error.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Text(_error, textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.error, fontWeight: FontWeight.w600)),
                ),
              SizedBox(
                height: 56,
                child: ElevatedButton(
                  style: ElevatedButton.styleFrom(
                      backgroundColor: AppTheme.primaryDark,
                      foregroundColor: Colors.white,
                      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
                  onPressed: _busy ? null : _send,
                  child: Text(_busy ? 'MENYIMPAN...' : (widget.driver ? 'UPLOAD BUKTI ANTAR' : 'SIMPAN, ANTARAN SELESAI'), style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
                ),
              ),
            ]),
          ),
        ),
      ),
    );
  }
}
