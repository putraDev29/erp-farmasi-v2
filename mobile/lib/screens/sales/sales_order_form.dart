import 'dart:async';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:image_picker/image_picker.dart';
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';

import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../services/document_service.dart';
import '../../services/sales_app_service.dart';
import '../../widgets/weight.dart';

final _rp = NumberFormat.currency(locale: 'id_ID', symbol: 'Rp ', decimalDigits: 0);
String _q(double v) => v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toStringAsFixed(2);
String _err(Object e) => e.toString().replaceAll('Exception: ', '');
String _tgl(DateTime d) => DateFormat('dd/MM/yyyy').format(d);
double _num(String t) => double.tryParse(t.replaceAll(',', '.')) ?? 0;

/// Tanggal tanpa jam, dikirim sebagai tengah malam UTC (sama dengan form web).
String _dateOnly(DateTime d) => DateTime.utc(d.year, d.month, d.day).toIso8601String();

const _specialClasses = {'NARKOTIKA', 'PSIKOTROPIKA', 'PREKURSOR', 'OOT'};

/// Form Pesanan Penjualan untuk Sales. Isi sama dengan form web, dibagi 4 langkah:
/// 1 Pelanggan → 2 Data SP & kirim → 3 Obat → 4 Periksa & Kirim
class NewOrderTab extends StatefulWidget {
  final bool active; // tab ini sedang tampil (tombol kembali HP mundur satu langkah)
  final VoidCallback onSubmitted;
  final SalesOrderDetail? edit; // pesanan sendiri yang diubah (belum diproses Admin)
  const NewOrderTab({super.key, this.active = true, required this.onSubmitted, this.edit});

  @override
  State<NewOrderTab> createState() => _NewOrderTabState();
}

class _NewOrderTabState extends State<NewOrderTab> {
  int _step = 0;
  bool _sending = false;
  SalesFormOptions? _opt;
  String? _optError;

  SalesCustomer? _customer;
  final List<CartLine> _cart = [];
  String _warehouseId = '', _spCode = 'REGULER', _delivery = 'DIKIRIM';
  DateTime _date = DateTime.now(), _deliveryDate = DateTime.now();
  final List<({String path, String name})> _spFiles = [];
  double _tax = 0;
  bool _taxInclude = false; // harga sudah termasuk PPN
  final _spNo = TextEditingController(), _notes = TextEditingController();
  final _pot = TextEditingController(), _potNota = TextEditingController(), _nominal = TextEditingController(), _fee = TextEditingController();

  // ── Hitungan sama dengan form web ──
  String get _weight => totalWeightText(
      _cart.fold(0, (s, l) => s + l.qty * l.product.weight), _cart.where((l) => l.product.weight <= 0).length);
  double get _subtotal => _cart.fold(0, (s, l) => s + l.total);
  bool get _usePercent => _num(_pot.text) > 0 || _num(_potNota.text) > 0;
  double get _discount {
    if (!_usePercent) return _num(_nominal.text);
    final pot1 = _subtotal * _num(_pot.text) / 100;
    return (pot1 + (_subtotal - pot1) * _num(_potNota.text) / 100).roundToDouble();
  }

  double get _afterDiscount => (_subtotal - _discount).clamp(0, double.infinity).toDouble();
  double get _taxAmount => _taxInclude ? _afterDiscount * _tax / (100 + _tax) : _afterDiscount * _tax / 100;
  double get _total => _afterDiscount + (_taxInclude ? 0 : _taxAmount) + _num(_fee.text);

  SalesSpType get _sp => _opt?.spTypes.where((t) => t.code == _spCode).firstOrNull ?? const SalesSpType('REGULER', 'SP REGULER', '');
  bool get _specialSp => _specialClasses.contains(_sp.drugClass);

  @override
  void initState() {
    super.initState();
    _loadOptions();
  }

  @override
  void dispose() {
    for (final c in [_spNo, _notes, _pot, _potNota, _nominal, _fee]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _loadOptions() async {
    if (_optError != null) setState(() => _optError = null);
    try {
      final o = await SalesAppService.formOptions();
      if (!mounted) return;
      setState(() {
        _opt = o;
        if (_warehouseId.isEmpty && o.warehouses.isNotEmpty) _warehouseId = o.warehouses.first.id;
        if (!o.spTypes.any((t) => t.code == _spCode)) _spCode = o.spTypes.first.code;
      });
      if (widget.edit != null && _customer == null) await _fillFromOrder(widget.edit!.order);
    } catch (e) {
      if (mounted) setState(() => _optError = _err(e));
    }
  }

  /// Isi form dari pesanan yang diubah. Stok & batas harga diambil ulang dari server.
  Future<void> _fillFromOrder(Map<String, dynamic> so) async {
    double n(dynamic v) => v is num ? v.toDouble() : double.tryParse('${v ?? ''}') ?? 0;
    Map<String, dynamic> m(dynamic v) => v is Map ? Map<String, dynamic>.from(v) : {};
    final cust = m(so['customer']);
    final wh = '${so['warehouse_id'] ?? ''}', sp = '${so['customer_sp_type'] ?? ''}';
    if (wh.isNotEmpty && _opt!.warehouses.any((w) => w.id == wh)) _warehouseId = wh;
    if (_opt!.spTypes.any((t) => t.code == sp)) _spCode = sp;
    final lines = <CartLine>[];
    for (final raw in (so['items'] as List? ?? [])) {
      final it = m(raw), p = m(it['product']);
      final unitId = '${it['unit_id']}', price = n(it['unit_price']), qty = n(it['qty']);
      final now = (await SalesAppService.products('${p['code'] ?? ''}', warehouseId: _warehouseId)).where((x) => x.id == '${it['product_id']}').firstOrNull;
      final sameUnit = now != null && now.unitId == unitId;
      lines.add(CartLine(
        SalesProduct.fromJson({
          'id': it['product_id'],
          'code': p['code'],
          'name': p['name'],
          'unit_id': unitId,
          'unit_name': m(it['unit'])['name'],
          'drug_class': p['drug_classification'],
          'price': price,
          // satuan lain (mis. box dari web): stok & batas harga per satuan dasar tidak bisa dibandingkan, server yang memeriksa
          'stock': sameUnit ? now.stock : (now == null ? 0 : double.infinity),
          'min_price': sameUnit ? now.minPrice : 0,
        }),
        qty,
      )
        ..discPercent = price * qty > 0 ? n(it['discount']) / (price * qty) * 100 : 0
        ..batchNumber = '${it['batch_number'] ?? ''}'
        ..batchExpired = DateTime.tryParse('${it['expired_date']}'));
    }
    if (!mounted) return;
    String t(dynamic v) => n(v) > 0 ? _q(n(v)) : '';
    setState(() {
      _cart.addAll(lines);
      _customer = SalesCustomer.fromJson({...cust, 'apj_sipa_no': cust['apj_sipa_number']});
      _delivery = so['delivery_method'] == 'DIAMBIL' ? 'DIAMBIL' : 'DIKIRIM';
      _date = DateTime.tryParse('${so['date']}')?.toLocal() ?? _date;
      _deliveryDate = DateTime.tryParse('${so['delivery_date'] ?? so['customer_sp_date']}')?.toLocal() ?? _deliveryDate;
      _tax = n(so['tax_percent']);
      _taxInclude = so['tax_include'] == true;
      _spNo.text = '${so['customer_sp_number'] ?? ''}';
      _notes.text = '${so['notes'] ?? ''}';
      _pot.text = t(so['discount_percent']);
      _potNota.text = t(so['nota_discount_percent']);
      if (!_usePercent) _nominal.text = t(so['discount']);
      _fee.text = t(so['shipping_fee']);
      _step = 3;
    });
  }

  void _snack(String m) => ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(backgroundColor: AppTheme.error, content: Text(m)));

  Future<bool> _ask(String title, String body, String yes) async =>
      await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: Text(title),
          content: SingleChildScrollView(child: Text(body)),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
            ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: Text(yes)),
          ],
        ),
      ) ??
      false;

  CartLine? _lineOf(SalesProduct p) => _cart.where((l) => l.product.id == p.id).firstOrNull;

  void _setQty(SalesProduct p, double qty, [CartLine? line]) {
    final l = line ?? _lineOf(p);
    final cls = p.drugClass.toUpperCase();
    if (l == null && _specialClasses.contains(cls) && _sp.drugClass != cls) {
      _snack('${p.name} termasuk $cls. Pilih Jenis SP $cls di langkah 2, dan buat pesanan terpisah dari obat lain.');
      return;
    }
    // Tidak boleh melebihi stok yang bisa dijual (mengurangi jumlah tetap boleh)
    if (qty > p.stock && qty > (l?.qty ?? 0)) {
      _snack(p.stock <= 0 ? 'Stok ${p.name} habis.' : 'Stok ${p.name} hanya ${_q(p.stock)} ${p.unitName}.');
      if (p.stock <= 0 || (l != null && l.qty >= p.stock)) return;
      qty = p.stock;
    }
    setState(() {
      if (qty <= 0) {
        _cart.remove(l);
      } else if (l == null) {
        _cart.add(CartLine(p, qty));
      } else {
        l.qty = qty;
      }
    });
    HapticFeedback.selectionClick();
  }

  /// Gudang & jenis SP menentukan stok / obat yang boleh dipilih, jadi daftar obat dikosongkan bila diganti.
  Future<void> _changeBasis(VoidCallback apply) async {
    if (_cart.isNotEmpty && !await _ask('Ganti pilihan?', 'Daftar obat yang sudah dipilih (${_cart.length}) akan dikosongkan.', 'Ganti')) {
      if (mounted) setState(() => _resetTick++);
      return;
    }
    if (!mounted) return;
    setState(() {
      apply();
      _cart.clear();
    });
  }

  int _resetTick = 0; // dropdown kembali ke nilai lama bila penggantian dibatalkan

  Future<void> _pickDate(DateTime cur, ValueChanged<DateTime> set) async {
    final now = DateTime.now();
    final d = await showDatePicker(context: context, initialDate: cur, firstDate: DateTime(now.year - 1), lastDate: DateTime(now.year + 1, 12, 31));
    if (d != null && mounted) setState(() => set(DateTime(d.year, d.month, d.day, now.hour, now.minute, now.second)));
  }

  Future<void> _addSpFile() async {
    final src = await showModalBottomSheet<String>(
      context: context,
      builder: (ctx) => SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          ListTile(leading: const Icon(Icons.photo_camera), title: const Text('Foto dengan kamera'), onTap: () => Navigator.pop(ctx, 'cam')),
          ListTile(leading: const Icon(Icons.attach_file), title: const Text('Pilih foto / PDF dari HP'), onTap: () => Navigator.pop(ctx, 'file')),
        ]),
      ),
    );
    if (src == null) return;
    try {
      if (src == 'cam') {
        final x = await ImagePicker().pickImage(source: ImageSource.camera, imageQuality: 70, maxWidth: 1600, maxHeight: 1600);
        if (x != null && mounted) setState(() => _spFiles.add((path: x.path, name: 'Foto SP ${_spFiles.length + 1}')));
      } else {
        final r = await FilePicker.platform.pickFiles(type: FileType.custom, allowedExtensions: ['jpg', 'jpeg', 'png', 'pdf']);
        final f = r?.files.single;
        if (f?.path != null && mounted) setState(() => _spFiles.add((path: f!.path!, name: f.name)));
      }
    } catch (e) {
      if (mounted) _snack('Gagal mengambil file: ${_err(e)}');
    }
  }

  void _next() {
    FocusScope.of(context).unfocus();
    if (_step == 1) {
      if (_warehouseId.isEmpty) return _snack('Pilih gudang dulu.');
      if (_specialSp && _spNo.text.trim().isEmpty) return _snack('No. SP wajib diisi untuk ${_sp.name}.');
    }
    setState(() => _step++);
  }

  Future<void> _submit() async {
    FocusScope.of(context).unfocus();
    final zero = _cart.where((l) => l.price <= 0).map((l) => l.product.name);
    if (zero.isNotEmpty) return _snack('Harga masih 0: ${zero.join(', ')}');
    final over = _cart.where((l) => l.qty > l.product.stock).map((l) => '${l.product.name} (stok ${_q(l.product.stock)})');
    if (over.isNotEmpty) return _snack('Melebihi stok: ${over.join(', ')}');
    if (_num(_pot.text) > 100 || _num(_potNota.text) > 100) return _snack('Potongan maksimal 100%.');
    if (_discount > _subtotal) return _snack('Potongan melebihi subtotal.');
    final low = _cart.where((l) => l.belowMin).toList();
    if (low.isNotEmpty &&
        !await _ask(
            'Harga di bawah batas',
            '${low.map((l) => '• ${l.product.name}: ${_rp.format(l.price)}').join('\n')}\n\nHarga ini di bawah batas minimum perusahaan. Tetap kirim?',
            'Tetap kirim')) {
      return;
    }
    if (!mounted) return;
    setState(() => _sending = true);
    try {
      final so = await SalesAppService.submit({
        'customer_id': _customer!.id,
        'warehouse_id': _warehouseId,
        'date': _date.toUtc().toIso8601String(),
        'customer_sp_type': _spCode,
        'customer_sp_number': _spNo.text.trim(),
        'customer_sp_date': _dateOnly(_deliveryDate),
        'delivery_date': _dateOnly(_deliveryDate),
        'delivery_method': _delivery,
        'notes': _notes.text.trim(),
        'tax_percent': _tax,
        'tax_include': _tax > 0 && _taxInclude,
        'discount': _discount,
        'discount_percent': _num(_pot.text),
        'nota_discount_percent': _num(_potNota.text),
        'shipping_fee': _num(_fee.text),
        if (widget.edit != null) 'pbf_origin_invoice_no': widget.edit!.order['pbf_origin_invoice_no'] ?? '',
      }, _cart, editId: widget.edit?.progress.id);
      // Pesanan sudah tersimpan: kegagalan unggah foto tidak boleh membuat pesanan terkirim dua kali.
      while (_spFiles.isNotEmpty) {
        try {
          await DocumentService.uploadDocument(
              entityType: 'sales_order', entityId: so.id, documentType: 'SURAT_PESANAN', filePath: _spFiles.first.path);
          _spFiles.removeAt(0);
        } catch (e) {
          if (!mounted) return;
          if (!await _ask(
              'Scan SP gagal diunggah',
              'Pesanan ${so.orderNo} sudah terkirim, tetapi ${_spFiles.first.name} gagal diunggah.\n${_err(e)}\n\nBila dibatalkan, serahkan scan SP ke Admin.',
              'Coba lagi')) {
            break;
          }
        }
      }
      if (!mounted) return;
      HapticFeedback.mediumImpact();
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          icon: const Icon(Icons.check_circle, color: AppTheme.primaryDark, size: 54),
          title: Text(widget.edit == null ? 'Pesanan terkirim' : 'Perubahan tersimpan'),
          content: Text('${so.orderNo} untuk ${_customer!.name}.\nAdmin akan memproses. Pantau di menu Pesanan.', textAlign: TextAlign.center),
          actions: [ElevatedButton(onPressed: () => Navigator.pop(ctx), child: const Text('OK'))],
        ),
      );
      if (!mounted) return;
      setState(() {
        _cart.clear();
        _spFiles.clear();
        for (final c in [_spNo, _notes, _pot, _potNota, _nominal, _fee]) {
          c.clear();
        }
        _customer = null;
        _step = 0;
        _delivery = 'DIKIRIM';
        _tax = 0;
        _taxInclude = false;
        _date = _deliveryDate = DateTime.now();
        _spCode = _opt!.spTypes.any((t) => t.code == 'REGULER') ? 'REGULER' : _opt!.spTypes.first.code;
      });
      widget.onSubmitted();
    } catch (e) {
      if (mounted) _snack(_err(e));
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (widget.edit != null && _customer == null && !_sending) {
      return Center(
        child: _optError == null
            ? const CircularProgressIndicator()
            : Column(mainAxisSize: MainAxisSize.min, children: [
                Text(_optError!, textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.error)),
                TextButton(onPressed: _loadOptions, child: const Text('Coba lagi')),
              ]),
      );
    }
    return PopScope(
      canPop: !widget.active || (_step == 0 && _cart.isEmpty),
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop || _sending) return;
        if (_step > 0 && widget.edit == null) return setState(() => _step--);
        final nav = Navigator.of(context);
        final yes = widget.edit == null
            ? await _ask('Tutup pesanan?', 'Daftar obat yang sudah dipilih (${_cart.length}) akan hilang.', 'Tutup')
            : await _ask('Tutup tanpa menyimpan?', 'Perubahan yang belum disimpan akan hilang.', 'Tutup');
        if (yes && mounted) {
          setState(() {
            _cart.clear();
            _step = 0;
          });
          WidgetsBinding.instance.addPostFrameCallback((_) => nav.maybePop());
        }
      },
      child: Column(children: [
        _stepper(),
        Expanded(
          child: switch (_step) {
            0 => _CustomerPicker(
                selected: _customer,
                onPick: (c) => setState(() {
                  _customer = c;
                  _step = 1;
                }),
              ),
            1 => _header(),
            2 => _ProductPicker(lineOf: _lineOf, setQty: _setQty, warehouseId: _warehouseId, drugClass: _sp.drugClass),
            _ => AbsorbPointer(absorbing: _sending, child: _review()),
          },
        ),
        if (_step > 0) _bottomBar(),
      ]),
    );
  }

  Widget _stepper() {
    const labels = ['Pelanggan', 'Data SP', 'Obat', 'Kirim'];
    return Container(
      color: Colors.white,
      padding: const EdgeInsets.fromLTRB(8, 10, 8, 10),
      child: Column(children: [
        Row(children: [
          const SizedBox(width: 8),
          Expanded(
            child: Text(_step > 0 ? _customer?.name ?? '' : 'Pilih pelanggan',
                overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold)),
          ),
          const SizedBox(width: 8),
        ]),
        const SizedBox(height: 6),
        Row(
          children: List.generate(labels.length, (i) {
            final active = i == _step, done = i < _step;
            final c = done ? AppTheme.primary : (active ? AppTheme.primaryDark : AppTheme.textMuted);
            return Expanded(
              child: InkWell(
                onTap: done && !_sending ? () => setState(() => _step = i) : null,
                child: Column(children: [
                  Container(
                      height: 4,
                      margin: const EdgeInsets.symmetric(horizontal: 4),
                      decoration: BoxDecoration(color: c, borderRadius: BorderRadius.circular(2))),
                  const SizedBox(height: 4),
                  Text('${i + 1}. ${labels[i]}', style: TextStyle(fontSize: 11, color: c, fontWeight: active ? FontWeight.bold : FontWeight.w500)),
                ]),
              ),
            );
          }),
        ),
      ]),
    );
  }

  Widget _bottomBar() {
    final last = _step == 3;
    final enabled = !_sending && (_step == 1 ? _opt != null : _cart.isNotEmpty);
    return Container(
      padding: const EdgeInsets.fromLTRB(16, 10, 12, 10),
      decoration: const BoxDecoration(color: Colors.white, border: Border(top: BorderSide(color: AppTheme.borderLight))),
      child: Row(children: [
        Expanded(
          child: _step == 1
              ? const SizedBox()
              : Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
                  Text(last ? 'Total akhir' : '${_cart.length} obat${_cart.isEmpty ? '' : ' • $_weight'}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                  Text(_rp.format(last ? _total : _subtotal), style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w900)),
                ]),
        ),
        SizedBox(
          height: 50,
          child: ElevatedButton.icon(
            style: ElevatedButton.styleFrom(
              backgroundColor: AppTheme.primary,
              foregroundColor: Colors.white,
              shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
            ),
            onPressed: !enabled ? null : (last ? _submit : _next),
            icon: _sending
                ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white))
                : Icon(last ? Icons.send : Icons.arrow_forward),
            label: Text(last ? (widget.edit == null ? 'Kirim Pesanan' : 'Simpan') : (_step == 1 ? 'Pilih Obat' : 'Periksa'),
                style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15)),
          ),
        ),
      ]),
    );
  }

  Widget _card(String title, List<Widget> children) => Container(
        margin: const EdgeInsets.only(bottom: 12),
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(12), border: Border.all(color: AppTheme.borderLight)),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Text(title, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14)),
          const SizedBox(height: 12),
          ...children,
        ]),
      );

  InputDecoration _dec(String label, {String? hint, String? prefix, String? suffix, IconData? icon}) => InputDecoration(
        labelText: label,
        hintText: hint,
        prefixText: prefix,
        suffixText: suffix,
        suffixIcon: icon == null ? null : Icon(icon, size: 20),
        isDense: true,
        border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
      );

  Widget _dateField(String label, DateTime v, ValueChanged<DateTime> set) => InkWell(
        onTap: () => _pickDate(v, set),
        child: InputDecorator(decoration: _dec(label, icon: Icons.calendar_today), child: Text(_tgl(v))),
      );

  // ───────── Langkah 2: data pesanan & SP ─────────
  Widget _header() {
    final o = _opt;
    if (o == null) {
      return Center(
        child: _optError == null
            ? const CircularProgressIndicator()
            : Column(mainAxisSize: MainAxisSize.min, children: [
                Text(_optError!, textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.error)),
                TextButton(onPressed: _loadOptions, child: const Text('Coba lagi')),
              ]),
      );
    }
    final c = _customer!;
    final me = Provider.of<AuthProvider>(context, listen: false).user?.fullName ?? '';
    return ListView(padding: const EdgeInsets.all(14), children: [
      _card('Surat Pesanan (SP)', [
        Wrap(
          spacing: 8,
          children: o.spTypes
              .map((t) => ChoiceChip(
                    label: Text(t.name),
                    selected: t.code == _spCode,
                    selectedColor: AppTheme.primary,
                    checkmarkColor: Colors.white,
                    labelStyle: TextStyle(color: t.code == _spCode ? Colors.white : AppTheme.textSecondary),
                    onSelected: (_) {
                      if (t.code != _spCode) _changeBasis(() => _spCode = t.code);
                    },
                  ))
              .toList(),
        ),
        const SizedBox(height: 10),
        TextField(
            controller: _spNo,
            decoration: _dec(_specialSp ? 'No. SP (wajib)' : 'No. SP', hint: _specialSp ? null : 'Kosongkan bila nomor otomatis')),
        const SizedBox(height: 10),
        Text('Apoteker (APJ): ${c.apjName.isEmpty ? '-' : c.apjName}\nNo. SIPA: ${c.apjSipaNo.isEmpty ? '-' : c.apjSipaNo}',
            style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary, height: 1.4)),
        const SizedBox(height: 10),
        for (final f in _spFiles)
          Row(children: [
            const Icon(Icons.description_outlined, size: 18, color: AppTheme.primaryDark),
            const SizedBox(width: 6),
            Expanded(child: Text(f.name, overflow: TextOverflow.ellipsis)),
            IconButton(
                visualDensity: VisualDensity.compact, icon: const Icon(Icons.close, size: 18), onPressed: () => setState(() => _spFiles.remove(f))),
          ]),
        OutlinedButton.icon(
            onPressed: _addSpFile,
            icon: const Icon(Icons.photo_camera_outlined),
            label: Text(_spFiles.isEmpty ? 'Foto / Upload Scan SP' : 'Tambah scan SP')),
      ]),
      _card('Pengiriman', [
        SegmentedButton<String>(
          showSelectedIcon: false,
          segments: const [
            ButtonSegment(value: 'DIKIRIM', icon: Icon(Icons.local_shipping_outlined), label: Text('Dikirim')),
            ButtonSegment(value: 'DIAMBIL', icon: Icon(Icons.storefront_outlined), label: Text('Diambil')),
          ],
          selected: {_delivery},
          onSelectionChanged: (s) => setState(() => _delivery = s.first),
        ),
        const SizedBox(height: 12),
        _dateField('Tanggal kirim', _deliveryDate, (d) => _deliveryDate = d),
      ]),
      _card('Data pesanan', [
        if (widget.edit == null)
          _dateField('Tanggal pesanan', _date, (d) => _date = d)
        else
          InputDecorator(decoration: _dec('Tanggal pesanan', icon: Icons.lock_outline), child: Text(_tgl(_date))),
        const SizedBox(height: 12),
        DropdownButtonFormField<String>(
          key: ValueKey('$_warehouseId$_resetTick'),
          initialValue: _warehouseId.isEmpty ? null : _warehouseId,
          isExpanded: true,
          decoration: _dec('Gudang'),
          items: o.warehouses.map((w) => DropdownMenuItem(value: w.id, child: Text(w.name, overflow: TextOverflow.ellipsis))).toList(),
          onChanged: (v) {
            if (v != null && v != _warehouseId) _changeBasis(() => _warehouseId = v);
          },
        ),
        const SizedBox(height: 12),
        InputDecorator(decoration: _dec('Salesman', icon: Icons.lock_outline), child: Text(o.salesName.isNotEmpty ? o.salesName : me)),
      ]),
    ]);
  }

  // ───────── Langkah 4: periksa & kirim ─────────
  Widget _numField(TextEditingController c, String label, {String? prefix, String? suffix, bool decimal = false, VoidCallback? onEdit}) => TextField(
        controller: c,
        keyboardType: TextInputType.numberWithOptions(decimal: decimal),
        inputFormatters: [FilteringTextInputFormatter.allow(RegExp(decimal ? r'[0-9.,]' : r'[0-9]'))],
        decoration: _dec(label, hint: '0', prefix: prefix, suffix: suffix),
        onChanged: (_) => setState(() => onEdit?.call()),
      );

  Widget _sumRow(String l, double v, {bool bold = false}) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 3),
        child: Row(children: [
          Expanded(
              child: Text(l,
                  style: TextStyle(color: bold ? AppTheme.textPrimary : AppTheme.textSecondary, fontWeight: bold ? FontWeight.bold : FontWeight.normal))),
          Text(_rp.format(v), style: TextStyle(fontWeight: bold ? FontWeight.w900 : FontWeight.w600, fontSize: bold ? 17 : 14)),
        ]),
      );

  Widget _review() {
    final c = _customer!;
    final wh = _opt?.warehouses.where((w) => w.id == _warehouseId).firstOrNull?.name ?? '-';
    return ListView(padding: const EdgeInsets.all(14), children: [
      _card(c.name, [
        Text(
          [
            if (c.address.isNotEmpty || c.city.isNotEmpty) [c.address, c.city].where((s) => s.isNotEmpty).join(', '),
            '${_sp.name} • ${_spNo.text.trim().isEmpty ? 'No. SP otomatis' : _spNo.text.trim()}',
            '${_delivery == 'DIKIRIM' ? 'Dikirim' : 'Diambil sendiri'} ${_tgl(_deliveryDate)} • $wh',
            if (_spFiles.isNotEmpty) '${_spFiles.length} scan SP terlampir',
          ].join('\n'),
          style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary, height: 1.5),
        ),
        if (c.unshippedNota > 0)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text('Masih ada ${c.unshippedNota} nota belum dikirim. Admin bisa menggabungkan pengirimannya.',
                style: const TextStyle(fontSize: 12, color: Color(0xFF86198F))),
          ),
        Align(alignment: Alignment.centerLeft, child: TextButton(onPressed: () => setState(() => _step = 1), child: const Text('Ubah data'))),
      ]),
      Row(children: [
        Expanded(child: Text('Daftar obat (${_cart.length})', style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14))),
        TextButton.icon(onPressed: () => setState(() => _step = 2), icon: const Icon(Icons.add, size: 18), label: const Text('Tambah')),
      ]),
      ..._cart.map(_lineCard),
      const SizedBox(height: 6),
      _card('Potongan, pajak & biaya', [
        Row(children: [
          Expanded(child: _numField(_pot, 'Pot', suffix: '%', decimal: true, onEdit: _nominal.clear)),
          const SizedBox(width: 10),
          Expanded(child: _numField(_potNota, 'Pot Nota', suffix: '%', decimal: true, onEdit: _nominal.clear)),
        ]),
        const SizedBox(height: 12),
        _numField(_nominal, 'Atau potongan nominal', prefix: 'Rp ', onEdit: () {
          _pot.clear();
          _potNota.clear();
        }),
        const SizedBox(height: 12),
        SegmentedButton<double>(
          showSelectedIcon: false,
          segments: const [
            ButtonSegment(value: 0, label: Text('Non PPN')),
            ButtonSegment(value: 11, label: Text('PPN 11%')),
            ButtonSegment(value: 12, label: Text('PPN 12%')),
          ],
          selected: {_tax},
          onSelectionChanged: (s) => setState(() => _tax = s.first),
        ),
        if (_tax > 0) ...[
          const SizedBox(height: 10),
          SegmentedButton<bool>(
            showSelectedIcon: false,
            segments: const [
              ButtonSegment(value: false, label: Text('Exclude')),
              ButtonSegment(value: true, label: Text('Include')),
            ],
            selected: {_taxInclude},
            onSelectionChanged: (s) => setState(() => _taxInclude = s.first),
          ),
          const SizedBox(height: 4),
          Text(_taxInclude ? 'Harga sudah termasuk PPN, total tidak bertambah.' : 'PPN ditambahkan ke total.',
              style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
        ],
        const SizedBox(height: 12),
        _numField(_fee, 'Biaya lain / ongkir', prefix: 'Rp '),
        const SizedBox(height: 12),
        TextField(controller: _notes, maxLines: 2, decoration: _dec('Keterangan', hint: 'mis. kirim sebelum jam 12')),
      ]),
      _card('Ringkasan', [
        _sumRow('Subtotal', _subtotal),
        if (_discount > 0) _sumRow('Potongan', -_discount),
        if (_tax > 0) _sumRow('PPN ${_q(_tax)}%${_taxInclude ? ' (sudah termasuk)' : ''}', _taxAmount),
        if (_num(_fee.text) > 0) _sumRow('Biaya', _num(_fee.text)),
        const Divider(),
        _sumRow('Total akhir', _total, bold: true),
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 3),
          child: Text('Total berat: $_weight', style: const TextStyle(fontSize: 13, color: AppTheme.textSecondary)),
        ),
      ]),
    ]);
  }

  Widget _lineCard(CartLine l) => Card(
        elevation: 0,
        margin: const EdgeInsets.only(bottom: 8),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
        child: InkWell(
          borderRadius: BorderRadius.circular(12),
          onTap: () => _editLine(l),
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Row(children: [
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text(l.product.name, style: const TextStyle(fontWeight: FontWeight.bold)),
                  Text('${_rp.format(l.price)} / ${l.product.unitName}${l.discPercent > 0 ? ' • Pot ${_q(l.discPercent)}%' : ''}',
                      style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                  Text(
                      l.batchNumber.isEmpty
                          ? 'Batch otomatis (FEFO)'
                          : 'Batch ${l.batchNumber}${l.batchExpired != null ? ' • ED ${_tgl(l.batchExpired!)}' : ''}',
                      style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                  Text(_rp.format(l.total), style: const TextStyle(fontWeight: FontWeight.w700, color: AppTheme.primaryDark)),
                  Text('Berat: ${lineWeightText(l.qty, l.product.weight)}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                  if (l.belowMin) const Text('Harga di bawah batas minimum', style: TextStyle(fontSize: 11, color: AppTheme.error)),
                  if (l.qty > l.product.stock)
                    Text('Melebihi stok (${_q(l.product.stock)})', style: const TextStyle(fontSize: 11, color: AppTheme.warning)),
                  const Text('Ubah harga / potongan / batch',
                      style: TextStyle(fontSize: 11.5, color: AppTheme.primaryDark, fontWeight: FontWeight.w600)),
                ]),
              ),
              _QtyStepper(qty: l.qty, onChanged: (v) => _setQty(l.product, v, l)),
            ]),
          ),
        ),
      );

  Future<void> _editLine(CartLine l) async {
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.white,
      builder: (_) => _LineEditor(line: l, warehouseId: _warehouseId),
    );
    if (mounted) setState(() {});
  }
}

/// Ubah harga, potongan %, dan batch satu obat.
class _LineEditor extends StatefulWidget {
  final CartLine line;
  final String warehouseId;
  const _LineEditor({required this.line, required this.warehouseId});

  @override
  State<_LineEditor> createState() => _LineEditorState();
}

class _LineEditorState extends State<_LineEditor> {
  late final _price = TextEditingController(text: _q(widget.line.price));
  late final _disc = TextEditingController(text: widget.line.discPercent > 0 ? _q(widget.line.discPercent) : '');
  late String _batch = widget.line.batchNumber;
  late DateTime? _exp = widget.line.batchExpired;
  late final Future<List<SalesBatch>> _batches = SalesAppService.batches(widget.line.product.id, widget.warehouseId);
  String? _error;

  @override
  void dispose() {
    _price.dispose();
    _disc.dispose();
    super.dispose();
  }

  void _save() {
    // "15.000" = lima belas ribu: titik yang diikuti tepat 3 angka dibaca sebagai pemisah ribuan.
    final p = _num(_price.text.replaceAll(RegExp(r'\.(?=\d{3}(\D|$))'), '')), d = _num(_disc.text);
    if (p <= 0) return setState(() => _error = 'Harga harus lebih dari 0');
    if (d > 100) return setState(() => _error = 'Potongan maksimal 100%');
    widget.line
      ..price = p
      ..discPercent = d
      ..batchNumber = _batch
      ..batchExpired = _exp;
    Navigator.pop(context);
  }

  Widget _option(String title, String sub, bool selected, VoidCallback onTap) => ListTile(
        contentPadding: EdgeInsets.zero,
        dense: true,
        leading: Icon(selected ? Icons.radio_button_checked : Icons.radio_button_off, color: selected ? AppTheme.primaryDark : AppTheme.textMuted),
        title: Text(title, style: const TextStyle(fontWeight: FontWeight.w600)),
        subtitle: Text(sub),
        onTap: onTap,
      );

  @override
  Widget build(BuildContext context) {
    InputDecoration dec(String l, {String? prefix, String? suffix}) => InputDecoration(
        labelText: l, prefixText: prefix, suffixText: suffix, isDense: true, border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)));
    final fmt = [FilteringTextInputFormatter.allow(RegExp(r'[0-9.,]'))];
    const kb = TextInputType.numberWithOptions(decimal: true);
    return SafeArea(
      child: Padding(
        padding: EdgeInsets.fromLTRB(16, 16, 16, 16 + MediaQuery.of(context).viewInsets.bottom),
        child: ConstrainedBox(
          constraints: BoxConstraints(maxHeight: MediaQuery.of(context).size.height * 0.7),
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Text(widget.line.product.name, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
            const SizedBox(height: 14),
            Row(children: [
              Expanded(
                  flex: 2,
                  child: TextField(
                      controller: _price, keyboardType: kb, inputFormatters: fmt, decoration: dec('Harga / ${widget.line.product.unitName}', prefix: 'Rp '))),
              const SizedBox(width: 10),
              Expanded(child: TextField(controller: _disc, keyboardType: kb, inputFormatters: fmt, decoration: dec('Pot', suffix: '%'))),
            ]),
            if (_error != null) Text(_error!, style: const TextStyle(color: AppTheme.error)),
            const SizedBox(height: 12),
            const Text('Batch & ED', style: TextStyle(fontWeight: FontWeight.bold)),
            Flexible(
              child: SingleChildScrollView(
                child: Column(children: [
                  _option(
                      'Otomatis (FEFO)',
                      'Batch dengan ED terdekat keluar dulu',
                      _batch.isEmpty,
                      () => setState(() {
                            _batch = '';
                            _exp = null;
                          })),
                  FutureBuilder<List<SalesBatch>>(
                    future: _batches,
                    builder: (_, s) {
                      if (s.hasError) return Text('Gagal memuat batch: ${_err(s.error!)}', style: const TextStyle(color: AppTheme.error));
                      if (!s.hasData) return const Padding(padding: EdgeInsets.all(12), child: CircularProgressIndicator());
                      final now = DateTime.now();
                      return Column(
                        children: s.data!
                            .where((b) => b.number.isNotEmpty && (b.expired == null || b.expired!.isAfter(now)))
                            .map((b) => _option(
                                'Batch ${b.number}',
                                'ED ${b.expired == null ? '-' : _tgl(b.expired!)} • Stok ${_q(b.qty)}',
                                _batch == b.number,
                                () => setState(() {
                                      _batch = b.number;
                                      _exp = b.expired;
                                    })))
                            .toList(),
                      );
                    },
                  ),
                ]),
              ),
            ),
            const SizedBox(height: 10),
            SizedBox(
              height: 48,
              child: ElevatedButton(
                style: ElevatedButton.styleFrom(backgroundColor: AppTheme.primary, foregroundColor: Colors.white),
                onPressed: _save,
                child: const Text('Simpan', style: TextStyle(fontWeight: FontWeight.bold)),
              ),
            ),
          ]),
        ),
      ),
    );
  }
}

class _CustomerPicker extends StatefulWidget {
  final SalesCustomer? selected;
  final ValueChanged<SalesCustomer> onPick;
  const _CustomerPicker({required this.selected, required this.onPick});

  @override
  State<_CustomerPicker> createState() => _CustomerPickerState();
}

class _CustomerPickerState extends State<_CustomerPicker> {
  List<SalesCustomer> _list = [];
  bool _loading = true;
  String? _error;
  Timer? _debounce;

  @override
  void initState() {
    super.initState();
    _load('');
  }

  @override
  void dispose() {
    _debounce?.cancel();
    super.dispose();
  }

  Future<void> _load(String q) async {
    setState(() => _loading = true);
    try {
      final l = await SalesAppService.customers(q);
      if (mounted) setState(() { _list = l; _error = null; _loading = false; });
    } catch (e) {
      if (mounted) setState(() { _error = _err(e); _loading = false; });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 6),
        child: TextField(
          decoration: InputDecoration(
            hintText: 'Cari apotek / RS / klinik',
            prefixIcon: const Icon(Icons.search),
            filled: true,
            fillColor: Colors.white,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(12), borderSide: BorderSide.none),
          ),
          onChanged: (v) {
            _debounce?.cancel();
            _debounce = Timer(const Duration(milliseconds: 350), () => _load(v.trim()));
          },
        ),
      ),
      Expanded(
        child: _loading
            ? const Center(child: CircularProgressIndicator())
            : _error != null
                ? Center(child: Text(_error!, style: const TextStyle(color: AppTheme.error)))
                : _list.isEmpty
                    ? const Center(child: Text('Pelanggan tidak ditemukan'))
                    : ListView.builder(
                        padding: const EdgeInsets.fromLTRB(14, 4, 14, 14),
                        itemCount: _list.length,
                        itemBuilder: (_, i) {
                          final c = _list[i];
                          final sel = widget.selected?.id == c.id;
                          final overLimit = c.creditLimit > 0 && c.outstanding >= c.creditLimit;
                          return Card(
                            elevation: 0,
                            margin: const EdgeInsets.only(bottom: 8),
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(12),
                              side: BorderSide(color: sel ? AppTheme.primaryDark : AppTheme.borderLight, width: sel ? 1.6 : 1),
                            ),
                            child: InkWell(
                              borderRadius: BorderRadius.circular(12),
                              onTap: () => widget.onPick(c),
                              child: Padding(
                                padding: const EdgeInsets.all(12),
                                child: Row(children: [
                                  CircleAvatar(
                                    backgroundColor: AppTheme.primaryLight,
                                    child: Text(c.name.isEmpty ? '?' : c.name[0].toUpperCase(),
                                        style: const TextStyle(color: AppTheme.primaryDark, fontWeight: FontWeight.bold)),
                                  ),
                                  const SizedBox(width: 12),
                                  Expanded(
                                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                                      Text(c.name, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14)),
                                      Text([c.city, c.pharmacyType].where((s) => s.isNotEmpty).join(' • '),
                                          style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                                      if (c.outstanding > 0)
                                        Text('Piutang ${_rp.format(c.outstanding)}${c.creditLimit > 0 ? ' / limit ${_rp.format(c.creditLimit)}' : ''}',
                                            style: TextStyle(fontSize: 11.5, color: overLimit ? AppTheme.error : AppTheme.warning, fontWeight: FontWeight.w600)),
                                    ]),
                                  ),
                                  const Icon(Icons.chevron_right, color: AppTheme.textMuted),
                                ]),
                              ),
                            ),
                          );
                        },
                      ),
      ),
    ]);
  }
}

class _ProductPicker extends StatefulWidget {
  final CartLine? Function(SalesProduct) lineOf;
  final void Function(SalesProduct, double) setQty;
  final String warehouseId, drugClass;
  const _ProductPicker({required this.lineOf, required this.setQty, required this.warehouseId, required this.drugClass});

  @override
  State<_ProductPicker> createState() => _ProductPickerState();
}

class _ProductPickerState extends State<_ProductPicker> {
  List<SalesProduct> _list = [];
  bool _loading = true;
  String? _error;
  Timer? _debounce;

  @override
  void initState() {
    super.initState();
    _load('');
  }

  @override
  void dispose() {
    _debounce?.cancel();
    super.dispose();
  }

  Future<void> _load(String q) async {
    setState(() => _loading = true);
    try {
      final l = await SalesAppService.products(q, warehouseId: widget.warehouseId, drugClass: widget.drugClass);
      if (mounted) setState(() { _list = l; _error = null; _loading = false; });
    } catch (e) {
      if (mounted) setState(() { _error = _err(e); _loading = false; });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 6),
        child: TextField(
          decoration: InputDecoration(
            hintText: 'Cari nama / kode obat',
            prefixIcon: const Icon(Icons.search),
            filled: true,
            fillColor: Colors.white,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(12), borderSide: BorderSide.none),
          ),
          onChanged: (v) {
            _debounce?.cancel();
            _debounce = Timer(const Duration(milliseconds: 350), () => _load(v.trim()));
          },
        ),
      ),
      Expanded(
        child: _loading
            ? const Center(child: CircularProgressIndicator())
            : _error != null
                ? Center(child: Text(_error!, style: const TextStyle(color: AppTheme.error)))
                : _list.isEmpty
                    ? const Center(child: Text('Obat tidak ditemukan'))
                    : ListView.builder(
                        padding: const EdgeInsets.fromLTRB(14, 4, 14, 14),
                        itemCount: _list.length,
                        itemBuilder: (_, i) {
                          final p = _list[i];
                          final line = widget.lineOf(p);
                          final empty = p.stock <= 0;
                          final over = line != null && line.qty > p.stock;
                          return Card(
                            elevation: 0,
                            margin: const EdgeInsets.only(bottom: 8),
                            color: line != null ? const Color(0xFFF0FDF4) : Colors.white,
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(12),
                              side: BorderSide(color: line != null ? AppTheme.primaryDark.withValues(alpha: 0.5) : AppTheme.borderLight),
                            ),
                            child: Padding(
                              padding: const EdgeInsets.all(12),
                              child: Row(children: [
                                Expanded(
                                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                                    Text(p.name, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14)),
                                    Text([p.code, p.brand, p.drugClass.replaceAll('_', ' '), if (p.rack.isNotEmpty) 'Rak ${p.rack}'].where((s) => s.isNotEmpty).join(' • '),
                                        style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
                                    const SizedBox(height: 4),
                                    Wrap(spacing: 8, runSpacing: 2, crossAxisAlignment: WrapCrossAlignment.center, children: [
                                      Text('${_rp.format(p.price)}/${p.unitName}', style: const TextStyle(fontWeight: FontWeight.w700, color: AppTheme.primaryDark)),
                                      Container(
                                        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
                                        decoration: BoxDecoration(
                                          color: (empty ? AppTheme.error : AppTheme.primaryDark).withValues(alpha: 0.1),
                                          borderRadius: BorderRadius.circular(4),
                                        ),
                                        child: Text(empty ? 'Stok habis' : 'Stok ${_q(p.stock)}',
                                            style: TextStyle(fontSize: 11, fontWeight: FontWeight.bold, color: empty ? AppTheme.error : AppTheme.primaryDark)),
                                      ),
                                    ]),
                                    if (over)
                                      const Text('Melebihi stok, kurangi jumlahnya', style: TextStyle(fontSize: 11, color: AppTheme.error)),
                                  ]),
                                ),
                                line == null
                                    ? SizedBox(
                                        height: 40,
                                        child: OutlinedButton.icon(
                                          style: OutlinedButton.styleFrom(shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10))),
                                          onPressed: empty ? null : () => widget.setQty(p, 1),
                                          icon: const Icon(Icons.add, size: 18),
                                          label: const Text('Tambah'),
                                        ),
                                      )
                                    : _QtyStepper(qty: line.qty, onChanged: (v) => widget.setQty(p, v)),
                              ]),
                            ),
                          );
                        },
                      ),
      ),
    ]);
  }
}

/// − qty + ; ketuk angka untuk mengetik qty.
class _QtyStepper extends StatelessWidget {
  final double qty;
  final ValueChanged<double> onChanged;
  const _QtyStepper({required this.qty, required this.onChanged});

  Future<void> _type(BuildContext context) async {
    final c = TextEditingController(text: _q(qty));
    final v = await showDialog<double>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Jumlah'),
        content: TextField(
          controller: c,
          autofocus: true,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          onSubmitted: (t) => Navigator.pop(ctx, double.tryParse(t.replaceAll(',', '.'))),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Batal')),
          ElevatedButton(onPressed: () => Navigator.pop(ctx, double.tryParse(c.text.replaceAll(',', '.'))), child: const Text('OK')),
        ],
      ),
    );
    if (v != null && v >= 0) onChanged(v);
  }

  @override
  Widget build(BuildContext context) {
    Widget btn(IconData i, VoidCallback f) => InkWell(
          borderRadius: BorderRadius.circular(10),
          onTap: f,
          child: Container(
            width: 38,
            height: 38,
            decoration: BoxDecoration(color: AppTheme.primaryLight, borderRadius: BorderRadius.circular(10)),
            child: Icon(i, color: AppTheme.primaryDark, size: 20),
          ),
        );
    return Row(mainAxisSize: MainAxisSize.min, children: [
      btn(qty <= 1 ? Icons.delete_outline : Icons.remove, () => onChanged(qty - 1)),
      InkWell(
        onTap: () => _type(context),
        child: SizedBox(
          width: 46,
          child: Text(_q(qty), textAlign: TextAlign.center, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w900)),
        ),
      ),
      btn(Icons.add, () => onChanged(qty + 1)),
    ]);
  }
}
