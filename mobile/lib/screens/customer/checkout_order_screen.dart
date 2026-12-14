import 'dart:math';
import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';
import '../../config/app_theme.dart';
import '../../models/cart_item_model.dart';
import '../../providers/auth_provider.dart';
import '../../providers/cart_provider.dart';
import '../../providers/catalog_provider.dart';
import '../../services/order_service.dart';
import '../../widgets/custom_button.dart';
import '../../widgets/custom_text_field.dart';
import 'customer_main_screen.dart';

final _rp = NumberFormat.currency(locale: 'id_ID', symbol: 'Rp ', decimalDigits: 0);

String _uuid() {
  final r = Random.secure();
  final b = List.generate(16, (_) => r.nextInt(256));
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  final h = b.map((x) => x.toRadixString(16).padLeft(2, '0')).join();
  return '${h.substring(0, 8)}-${h.substring(8, 12)}-${h.substring(12, 16)}-${h.substring(16, 20)}-${h.substring(20)}';
}

/// Isian Surat Pesanan untuk satu kelompok obat. Golongan khusus (OOT, Prekursor, dll.) wajib SP asli yang diunggah.
class _SpForm {
  final String type;
  final String orderId = _uuid(); // tetap sama saat dikirim ulang agar pesanan tidak ganda
  final number = TextEditingController();
  DateTime date = DateTime.now();
  bool upload;
  final List<({String path, String name})> files = [];
  _SpForm(this.type) : upload = type != 'REGULER';

  bool get special => type != 'REGULER';
}

class CheckoutOrderScreen extends StatefulWidget {
  const CheckoutOrderScreen({super.key});

  @override
  State<CheckoutOrderScreen> createState() => _CheckoutOrderScreenState();
}

class _CheckoutOrderScreenState extends State<CheckoutOrderScreen> {
  final _notes = TextEditingController();
  final _address = TextEditingController();
  final _rx = _SpForm('REGULER'); // pelanggan umum: berkas resep & id pesanan
  final Map<String, _SpForm> _forms = {};
  final List<String> _sent = [];
  bool _sending = false;

  @override
  void initState() {
    super.initState();
    _address.text = context.read<AuthProvider>().customer?.address ?? '';
  }

  @override
  void dispose() {
    _notes.dispose();
    _address.dispose();
    _rx.number.dispose();
    for (final f in _forms.values) {
      f.number.dispose();
    }
    super.dispose();
  }

  Map<String, List<CartItemModel>> _groups(CartProvider cart) {
    final g = <String, List<CartItemModel>>{};
    for (final i in cart.items.values) {
      g.putIfAbsent(i.product.spType, () => []).add(i);
    }
    return g;
  }

  void _snack(String text) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text), backgroundColor: AppTheme.error));
  }

  Future<void> _pick(_SpForm f, {required bool camera}) async {
    try {
      if (camera) {
        final x = await ImagePicker().pickImage(source: ImageSource.camera, imageQuality: 70, maxWidth: 1600, maxHeight: 1600);
        if (x != null) f.files.add((path: x.path, name: x.name));
      } else {
        final r = await FilePicker.platform.pickFiles(
          type: FileType.custom,
          allowedExtensions: ['pdf', 'jpg', 'jpeg', 'png'],
          allowMultiple: true,
        );
        for (final x in r?.files ?? const <PlatformFile>[]) {
          if (x.path != null) f.files.add((path: x.path!, name: x.name));
        }
      }
      if (mounted) setState(() {});
    } catch (_) {
      _snack('Kamera atau berkas tidak bisa dibuka. Periksa izin aplikasi.');
    }
  }

  /// Pelanggan umum: satu pesanan ke cabang apotek yang dipilih.
  Future<void> _submitRetail() async {
    final cart = context.read<CartProvider>();
    final branch = context.read<CatalogProvider>().branch;
    final items = cart.items.values.toList();
    if (items.isEmpty) return;
    if (branch == null) return _snack('Pilih cabang apotek di Katalog Obat');
    if (_address.text.trim().isEmpty) return _snack('Isi alamat pengiriman');
    final needRx = items.any((i) => i.product.isPrescriptionRequired);
    if (needRx && _rx.files.isEmpty) return _snack('Unggah foto atau PDF resep dokter');
    setState(() => _sending = true);
    try {
      final no = await OrderService.createRetailOrder(
        id: _rx.orderId,
        branchId: branch.id,
        address: _address.text.trim(),
        notes: _notes.text.trim(),
        items: items,
        filePaths: needRx ? _rx.files.map((x) => x.path).toList() : const [],
      );
      _sent.add('$no\nCabang: ${branch.name}');
      cart.clear();
    } catch (e) {
      if (mounted) setState(() => _sending = false);
      return _snack(e.toString().replaceAll('Exception: ', ''));
    }
    if (!mounted) return;
    context.read<AuthProvider>().refreshProfile(); // alamat terbaru
    await _finish();
  }

  Future<void> _submit() async {
    final cart = context.read<CartProvider>();
    final groups = _groups(cart);
    if (groups.isEmpty) return;
    for (final type in groups.keys) {
      final f = _forms[type]!;
      if (!f.upload) continue;
      if (f.number.text.trim().isEmpty) return _snack('Isi Nomor SP${f.special ? ' $type' : ''}');
      if (f.files.isEmpty) return _snack('Unggah foto atau PDF SP${f.special ? ' $type' : ''}');
    }
    setState(() => _sending = true);
    try {
      for (final e in groups.entries) {
        final f = _forms[e.key]!;
        final r = await OrderService.createOrder(
          id: f.orderId,
          upload: f.upload,
          spNumber: f.number.text.trim(),
          spDate: f.date,
          notes: _notes.text.trim(),
          items: e.value,
          filePaths: f.upload ? f.files.map((x) => x.path).toList() : const [],
        );
        _sent.add('${r.orderNo}\nSP: ${r.spNumber}');
        for (final i in e.value) {
          cart.removeItem(i.product.id);
        }
      }
    } catch (e) {
      if (mounted) setState(() => _sending = false);
      final done = _sent.isEmpty ? '' : '${_sent.length} pesanan sudah terkirim, sisanya belum. ';
      return _snack('$done${e.toString().replaceAll('Exception: ', '')}');
    }
    if (!mounted) return;
    await _finish();
  }

  Future<void> _finish() async {
    setState(() => _sending = false);
    await showDialog<void>(
      context: context,
      barrierDismissible: false,
      builder: (ctx) => AlertDialog(
        icon: const Icon(Icons.check_circle, color: AppTheme.success, size: 48),
        title: const Text('Pesanan Terkirim', style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
        content: SingleChildScrollView(
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            for (final s in _sent)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Text(s, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 13, color: AppTheme.primaryDark)),
              ),
            const Text('Status: Order Baru. Kami memberi kabar di aplikasi saat pesanan diproses dan dikirim.',
                style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
          ]),
        ),
        actions: [ElevatedButton(onPressed: () => Navigator.pop(ctx), child: const Text('Lihat Pesanan Saya'))],
      ),
    );
    if (!mounted) return;
    Navigator.of(context).pushAndRemoveUntil(
      MaterialPageRoute(builder: (_) => const CustomerMainScreen(initialIndex: 2)),
      (_) => false,
    );
  }

  Widget _card(List<Widget> children) => Card(
        margin: const EdgeInsets.only(bottom: 12),
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: children),
        ),
      );

  Widget _choice(_SpForm f, bool upload, IconData icon, String title, String desc) {
    final on = f.upload == upload;
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: InkWell(
        onTap: _sending ? null : () => setState(() => f.upload = upload),
        borderRadius: BorderRadius.circular(8),
        child: Container(
          padding: const EdgeInsets.all(10),
          decoration: BoxDecoration(
            color: on ? AppTheme.primaryLight : Colors.white,
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: on ? AppTheme.primary : AppTheme.border),
          ),
          child: Row(children: [
            Icon(icon, size: 20, color: on ? AppTheme.primaryDark : AppTheme.textSecondary),
            const SizedBox(width: 10),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(title, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.bold)),
                Text(desc, style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
              ]),
            ),
            Icon(on ? Icons.radio_button_checked : Icons.radio_button_off, size: 18, color: on ? AppTheme.primaryDark : AppTheme.textMuted),
          ]),
        ),
      ),
    );
  }

  List<Widget> _filePicker(_SpForm f, String what) => [
        Wrap(spacing: 8, children: [
          OutlinedButton.icon(icon: const Icon(Icons.photo_camera_outlined, size: 16), label: Text('Foto $what'), onPressed: () => _pick(f, camera: true)),
          OutlinedButton.icon(icon: const Icon(Icons.attach_file, size: 16), label: const Text('Pilih Berkas'), onPressed: () => _pick(f, camera: false)),
        ]),
        for (final x in List.of(f.files))
          Row(children: [
            const Icon(Icons.description_outlined, size: 16, color: AppTheme.success),
            const SizedBox(width: 6),
            Expanded(child: Text(x.name, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12))),
            IconButton(icon: const Icon(Icons.close, size: 16), tooltip: 'Hapus berkas', onPressed: () => setState(() => f.files.remove(x))),
          ]),
      ];

  Widget _itemRow(CartItemModel i) => Padding(
          padding: const EdgeInsets.symmetric(vertical: 3),
          child: Row(children: [
            Expanded(
              child: Text('${i.product.name} (${i.quantity.toInt()} ${i.product.unitName})', maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12)),
            ),
            const SizedBox(width: 8),
            Text(_rp.format(i.total), style: const TextStyle(fontSize: 12, fontWeight: FontWeight.bold)),
          ]),
        );

  Widget _group(String type, List<CartItemModel> items) {
    final f = _forms.putIfAbsent(type, () => _SpForm(type));
    return _card([
      Text(f.special ? 'Surat Pesanan $type' : 'Surat Pesanan', style: const TextStyle(fontSize: 13, fontWeight: FontWeight.bold)),
      const Divider(height: 14),
      for (final i in items) _itemRow(i),
      const SizedBox(height: 10),
      if (f.special)
        Padding(
          padding: const EdgeInsets.only(bottom: 10),
          child: Text('Obat $type wajib memakai SP $type asli yang ditandatangani Apoteker, dan dikirim sebagai pesanan tersendiri.',
              style: const TextStyle(fontSize: 11.5, color: AppTheme.warning, fontWeight: FontWeight.w600)),
        )
      else ...[
        _choice(f, false, Icons.auto_awesome_outlined, 'Buat SP otomatis', 'Nomor dan isi SP dibuat dari pesanan ini'),
        _choice(f, true, Icons.upload_file_outlined, 'Upload SP sendiri', 'Foto atau PDF SP dari usaha Anda'),
      ],
      if (f.upload) ...[
        CustomTextField(label: 'Nomor SP *', hint: 'Sesuai yang tertulis di SP', controller: f.number),
        const SizedBox(height: 10),
        const Text('Tanggal SP *', style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600, color: AppTheme.textSecondary)),
        const SizedBox(height: 4),
        OutlinedButton.icon(
          icon: const Icon(Icons.calendar_today, size: 14),
          label: Text(DateFormat('dd/MM/yyyy').format(f.date)),
          onPressed: () async {
            final now = DateTime.now();
            final d = await showDatePicker(context: context, initialDate: f.date, firstDate: DateTime(now.year - 1), lastDate: now);
            if (d != null && mounted) setState(() => f.date = d);
          },
        ),
        const SizedBox(height: 6),
        ..._filePicker(f, 'SP'),
      ],
    ]);
  }

  /// Isi checkout pelanggan umum: cabang, alamat, dan resep bila ada obat keras.
  List<Widget> _retailCards(List<CartItemModel> items) {
    final branch = context.watch<CatalogProvider>().branch;
    final rx = items.where((i) => i.product.isPrescriptionRequired).toList();
    return [
      _card([
        const Text('Cabang Apotek', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
        Text(branch?.name ?? 'Belum dipilih', style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold)),
        if ((branch?.address ?? '').isNotEmpty) Text(branch!.address, style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
        const SizedBox(height: 10),
        CustomTextField(label: 'Alamat Pengiriman *', hint: 'Jalan, nomor rumah, kelurahan, kota', controller: _address, maxLines: 2),
      ]),
      if (items.isNotEmpty)
        _card([
          const Text('Obat Dipesan', style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold)),
          const Divider(height: 14),
          for (final i in items) _itemRow(i),
        ]),
      if (rx.isNotEmpty)
        _card([
          const Text('Resep Dokter *', style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold)),
          const SizedBox(height: 6),
          Text('Obat keras (label merah) wajib resep: ${rx.map((i) => i.product.name).join(', ')}. Apoteker memeriksa resep sebelum pesanan diproses.',
              style: const TextStyle(fontSize: 12, color: AppTheme.error, fontWeight: FontWeight.w600)),
          const SizedBox(height: 8),
          ..._filePicker(_rx, 'Resep'),
        ]),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final cust = context.watch<AuthProvider>().customer;
    final cart = context.watch<CartProvider>();
    final public = cust?.isPublic ?? false;
    final groups = _groups(cart);
    final noApj = (cust?.apjName ?? '').isEmpty || (cust?.apjSipaNumber ?? '').isEmpty;

    return PopScope(
      canPop: !_sending,
      child: Scaffold(
        backgroundColor: const Color(0xFFF8FAFC),
        appBar: AppBar(title: const Text('Checkout Pesanan')),
        body: SafeArea(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(14),
            child: AbsorbPointer(
              absorbing: _sending,
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                if (public) ..._retailCards(cart.items.values.toList()) else _card([
                  Text(cust?.name ?? 'Data usaha belum diisi', style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold)),
                  if ((cust?.address ?? '').isNotEmpty)
                    Text([cust!.address, cust.city].where((s) => (s ?? '').isNotEmpty).join(', '), style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                  Text(noApj ? 'Nama Apoteker atau nomor SIPA belum diisi. Lengkapi di Registrasi Usaha agar tercantum di SP.' : 'Apoteker: ${cust?.apjName} (SIPA ${cust?.apjSipaNumber})',
                      style: TextStyle(fontSize: 12, color: noApj ? AppTheme.warning : AppTheme.textSecondary)),
                  if (cust != null && !cust.isVerified)
                    const Text('Data usaha belum terverifikasi. Admin memeriksanya sebelum pesanan diproses.', style: TextStyle(fontSize: 12, color: AppTheme.warning)),
                ]),
                if (!public) for (final e in groups.entries) _group(e.key, e.value),
                _card([
                  CustomTextField(label: 'Catatan (opsional)', hint: 'Misalnya jam penerimaan barang', controller: _notes, maxLines: 2),
                  const SizedBox(height: 12),
                  Row(children: [
                    const Expanded(child: Text('Total', style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold))),
                    Text(_rp.format(cart.grandTotal), style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold, color: AppTheme.primaryDark)),
                  ]),
                  if (public) const Text('Dibayar saat obat diterima.', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                ]),
                CustomButton(
                  text: groups.length > 1 && !public ? 'Kirim ${groups.length} Pesanan' : 'Kirim Pesanan',
                  isLoading: _sending,
                  onPressed: groups.isEmpty ? null : public ? _submitRetail : _submit,
                ),
              ]),
            ),
          ),
        ),
      ),
    );
  }
}
