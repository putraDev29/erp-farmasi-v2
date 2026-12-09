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
import '../../services/notification_service.dart';
import '../auth/login_screen.dart';

/// Satu tujuan antar = satu surat jalan (bisa beberapa faktur).
class DeliveryStop {
  final String deliveryNo, customer, address, phone;
  final DateTime? receivedAt;
  final List<String> invoices;

  DeliveryStop._(this.deliveryNo, this.customer, this.address, this.phone, this.receivedAt, this.invoices);

  static List<DeliveryStop> fromRows(List rows) {
    final m = <String, DeliveryStop>{};
    for (final r in rows) {
      final no = '${r['delivery_order_no'] ?? ''}';
      m
          .putIfAbsent(
              no,
              () => DeliveryStop._(no, '${r['customer_name'] ?? ''}', '${r['customer_address'] ?? ''}', '${r['customer_phone'] ?? ''}',
                  DateTime.tryParse('${r['received_date'] ?? ''}')?.toLocal(), []))
          .invoices
          .add('${r['invoice_no'] ?? ''}');
    }
    return m.values.toList();
  }
}

String _err(Object e) {
  if (e is TimeoutException || e is SocketException) return 'Sinyal lemah atau server tidak terjangkau. Coba lagi.';
  return e.toString().replaceAll('Exception: ', '');
}

/// Beranda sopir: daftar antaran. Foto surat jalan bertanda tangan = antaran selesai.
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
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(
          backgroundColor: Colors.white,
          foregroundColor: AppTheme.textPrimary,
          elevation: 0,
          title: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(auth.user?.fullName ?? 'Sopir',
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
            const Text('SOPIR', style: TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
          ]),
          actions: [IconButton(icon: const Icon(Icons.logout_rounded, size: 22), tooltip: 'Keluar Akun', onPressed: () => _logout(context, auth))],
          bottom: const TabBar(
            labelColor: AppTheme.primaryDark,
            unselectedLabelColor: AppTheme.textSecondary,
            indicatorColor: AppTheme.primary,
            labelStyle: TextStyle(fontWeight: FontWeight.bold, fontSize: 15),
            tabs: [Tab(text: 'Antar'), Tab(text: 'Selesai')],
          ),
        ),
        body: const TabBarView(children: [_DeliveryList(done: false), _DeliveryList(done: true)]),
      ),
    );
  }
}

class _DeliveryList extends StatefulWidget {
  final bool done;
  const _DeliveryList({required this.done});

  @override
  State<_DeliveryList> createState() => _DeliveryListState();
}

class _DeliveryListState extends State<_DeliveryList> with WidgetsBindingObserver {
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

  Future<void> _photo(DeliveryStop s) async {
    final first = await takeDeliveryPhoto(context);
    if (first == null || !mounted) return;
    final msg = await Navigator.of(context).push<String>(MaterialPageRoute(builder: (_) => DeliveryPhotoScreen(stop: s, firstPhoto: first)));
    if (!mounted) return;
    if (msg != null) _snack(msg, ok: true);
    _load();
  }

  Future<void> _failed(DeliveryStop s) async {
    final reason = await showDialog<String>(context: context, builder: (_) => _FailDialog(customer: s.customer));
    if (reason == null || !mounted) return;
    try {
      final res = await ApiClient.post('${ApiConfig.fulfillment}/ship/cancel', body: {'delivery_no': s.deliveryNo, 'reason': reason})
          .timeout(const Duration(seconds: 20));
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
        Text('${s.deliveryNo}\n${s.invoices.join(', ')}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
        if (widget.done) ...[
          const SizedBox(height: 8),
          Row(children: [
            const Icon(Icons.check_circle_rounded, size: 18, color: AppTheme.success),
            const SizedBox(width: 6),
            Text(s.receivedAt == null ? 'Selesai' : 'Selesai ${DateFormat('dd/MM/yyyy HH:mm').format(s.receivedAt!)}',
                style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600, color: AppTheme.success)),
          ]),
        ] else ...[
          if (s.address.isNotEmpty || s.phone.isNotEmpty) ...[
            const SizedBox(height: 10),
            Row(children: [
              if (s.address.isNotEmpty)
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: () => _open(Uri.https('www.google.com', '/maps/search/', {'api': '1', 'query': s.address})),
                    icon: const Icon(Icons.map_outlined, size: 20),
                    label: const Text('Peta'),
                  ),
                ),
              if (s.address.isNotEmpty && s.phone.isNotEmpty) const SizedBox(width: 10),
              if (s.phone.isNotEmpty)
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: () => _open(Uri(scheme: 'tel', path: s.phone.replaceAll(RegExp(r'[^0-9+]'), ''))),
                    icon: const Icon(Icons.phone_outlined, size: 20),
                    label: const Text('Telepon'),
                  ),
                ),
            ]),
          ],
          const SizedBox(height: 10),
          SizedBox(
            height: 56,
            child: ElevatedButton.icon(
              style: ElevatedButton.styleFrom(
                  backgroundColor: AppTheme.primaryDark,
                  foregroundColor: Colors.white,
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
              onPressed: () => _photo(s),
              icon: const Icon(Icons.photo_camera_rounded, size: 24),
              label: const Text('FOTO SURAT JALAN', style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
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
    final x = await ImagePicker().pickImage(source: ImageSource.camera, imageQuality: 75, maxWidth: 2000);
    return x?.path;
  } catch (_) {
    if (context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Kamera tidak bisa dibuka. Cek izin kamera di pengaturan HP.'), backgroundColor: AppTheme.error));
    }
    return null;
  }
}

/// Periksa foto lalu kirim. Bila upload gagal, foto tetap ada untuk dicoba lagi.
class DeliveryPhotoScreen extends StatefulWidget {
  final DeliveryStop stop;
  final String firstPhoto;
  const DeliveryPhotoScreen({super.key, required this.stop, required this.firstPhoto});

  @override
  State<DeliveryPhotoScreen> createState() => _DeliveryPhotoScreenState();
}

class _DeliveryPhotoScreenState extends State<DeliveryPhotoScreen> {
  late final List<String> _photos = [widget.firstPhoto];
  bool _busy = false;
  String _error = '';

  Future<void> _add() async {
    final p = await takeDeliveryPhoto(context);
    if (p != null && mounted) setState(() => _photos.add(p));
  }

  Future<void> _send() async {
    setState(() {
      _busy = true;
      _error = '';
    });
    try {
      final res = await ApiClient.postFiles('${ApiConfig.fulfillment}/ship/proof',
              fields: {'data': jsonEncode({'delivery_no': widget.stop.deliveryNo})}, filePaths: _photos)
          .timeout(const Duration(seconds: 90));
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
      canPop: !_busy,
      child: Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(
          backgroundColor: Colors.white,
          foregroundColor: AppTheme.textPrimary,
          title: Text(widget.stop.customer, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
        ),
        body: ListView(padding: const EdgeInsets.all(14), children: [
          const Text('Pastikan tanda tangan terbaca jelas.', style: TextStyle(fontSize: 15, color: AppTheme.textPrimary)),
          const SizedBox(height: 10),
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
              label: Text(_photos.isEmpty ? 'Ambil foto' : 'Tambah foto'),
            ),
        ]),
        bottomNavigationBar: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(14),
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
                  onPressed: _busy || _photos.isEmpty ? null : _send,
                  child: Text(_busy ? 'MENGIRIM FOTO...' : (_error.isEmpty ? 'KIRIM, ANTARAN SELESAI' : 'COBA KIRIM LAGI'),
                      style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
                ),
              ),
            ]),
          ),
        ),
      ),
    );
  }
}
