import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../../config/app_theme.dart';
import '../../services/scan_feedback.dart';
import '../../services/stock_app_service.dart';
import '../fulfillment/camera_scanner_screen.dart';
import 'barcode_register_screen.dart';
import 'stock_dialogs.dart';
import 'stock_toast.dart';

/// Hitung stok fisik dengan scan. HITUNG BUTA: stok sistem tidak pernah tampil.
///   1. Scan barcode obat (atau cari namanya).
///   2. Scan LABEL ED tiap barang (+1 per scan) atau ketik jumlah untuk tumpukan besar.
/// Hitungan beberapa orang saling menambah; salah hitung bisa dibatalkan lewat "Hitungan saya".
class OpnameCountScreen extends StatefulWidget {
  final Map<String, dynamic> sheet;
  /// Hanya untuk pengujian: hasil scan obat yang sudah dikenali (melewati panggilan ke server).
  final Map<String, dynamic>? debugResolved;
  /// Hanya untuk pengujian: daftar obat dan rak yang sudah dimuat (melewati panggilan ke server).
  final List<Map<String, dynamic>>? debugList;
  final List<Map<String, dynamic>>? debugRacks;
  const OpnameCountScreen({super.key, required this.sheet, this.debugResolved, this.debugList, this.debugRacks});

  @override
  State<OpnameCountScreen> createState() => _OpnameCountScreenState();
}

class _OpnameCountScreenState extends State<OpnameCountScreen> {
  String get _id => '${widget.sheet['id']}';
  Map<String, dynamic>? _res; // hasil resolve: product, units, rows
  String? _unitId;
  String _msg = '';
  bool _ok = true;
  String _lastBarcode = '';
  // Daftar obat di lembar: dicek satu per satu
  List<Map<String, dynamic>> _list = [];
  bool _listLoading = true;
  bool _listMore = false;
  String _listFilter = 'BELUM'; // BELUM | SUDAH | SEMUA
  static const _noRack = '__NONE__';
  String _rackFilter = ''; // '' = semua rak, _noRack = obat tanpa rak, selain itu kode rak
  List<Map<String, dynamic>> _racks = [];
  int _total = 0, _counted = 0;
  final _listSearch = TextEditingController();
  final _barcodeIn = TextEditingController();
  final _qtyIn = TextEditingController();
  String? _selectedItem; // batch yang dipilih untuk input jumlah fisik
  final _label = TextEditingController();
  final _labelFocus = FocusNode();

  @override
  void initState() {
    super.initState();
    if (widget.debugResolved != null) _setResolved(widget.debugResolved!);
    if (widget.debugList != null) {
      _list = widget.debugList!;
      _racks = widget.debugRacks ?? [];
      _listLoading = false;
      return;
    }
    _loadList();
  }

  Future<void> _loadList({bool more = false}) async {
    if (!more) setState(() => _listLoading = true);
    try {
      final r = await StockAppService.items(_id, q: _listSearch.text.trim(), filter: _listFilter, rack: _rackFilter, offset: more ? _list.length : 0);
      if (!more) _loadRacks(); // progres per rak ikut diperbarui
      if (!mounted) return;
      setState(() {
        _list = more ? [..._list, ...r.rows] : r.rows;
        _listMore = r.rows.length >= 40;
        _total = r.total;
        _counted = r.counted;
        _listLoading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() => _listLoading = false);
      _say(_err(e), false);
    }
  }

  Future<void> _loadRacks() async {
    try {
      final r = await StockAppService.racks(_id);
      if (mounted) setState(() => _racks = r);
    } catch (_) {
      // daftar rak hanya pelengkap; kegagalannya tidak mengganggu penghitungan
    }
  }

  /// Progres rak yang sedang dipilih (null = semua rak).
  Map<String, dynamic>? get _rackProgress {
    if (_rackFilter.isEmpty) return null;
    final key = _rackFilter == _noRack ? '' : _rackFilter;
    for (final r in _racks) {
      if ('${r['rack']}' == key) return r;
    }
    return null;
  }

  String _rackLabel(Map<String, dynamic> r) {
    final name = '${r['rack']}'.isEmpty ? 'Tanpa rak' : 'Rak ${r['rack']}';
    return '$name  (${r['counted']}/${r['total']})';
  }

  /// Ketuk satu baris: isi jumlah fisik batch itu, atau tandai TIDAK ADA (0).
  Future<void> _quickCount(Map<String, dynamic> row) async {
    final already = (row['counted_total'] as num).toDouble();
    final ed = row['expired_date'] == null ? '-' : row['expired_date'].toString().substring(0, 10);
    final res = await showQtyDialog(
      context,
      title: '${row['name']}',
      unitLabel: '${row['unit_name']}',
      allowZero: row['uncounted'] == true,
      allowPas: row['uncounted'] == true,
      info: [
        Text('${row['code']}${(row['rack'] ?? '').toString().isNotEmpty ? ' • Rak ${row['rack']}' : ''}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
        Text(row['batch_number'].toString().isEmpty ? 'Tanpa batch' : 'Batch ${row['batch_number']} • ED $ed', style: const TextStyle(fontSize: 12)),
        if (row['uncounted'] != true) Padding(padding: const EdgeInsets.only(top: 6), child: Text(row['pas'] == true ? 'Sudah ditandai stok pas. Jumlah yang Anda isi MENGGANTI tanda itu.' : 'Sudah terhitung ${_fmt(already)}. Jumlah yang Anda isi MENGGANTI hitungan itu.', style: const TextStyle(fontSize: 12, color: AppTheme.warning))),
      ],
    );
    if (res == null) return;
    if (res['pas'] == true) {
      await _markPas(row);
      return;
    }
    final zero = res['zero'] == true;
    final qty = (res['qty'] as double?) ?? 0;
    if (!zero && qty <= 0) {
      _say('Isi jumlah lebih dari 0, atau tekan Tidak ada (0).', false);
      return;
    }
    try {
      await StockAppService.count(_id, itemId: '${row['item_id']}', unitId: row['unit_id'] == null ? null : '${row['unit_id']}', qty: qty, zero: zero, set: true);
      _say(zero ? '${row['name']}: dicatat TIDAK ADA (0)' : '${row['name']}: diset menjadi ${_fmt(qty)} ${row['unit_name']}', true);
      _loadList();
    } catch (e) {
      _say(_err(e), false);
    }
  }

  /// Stok pas: fisik dicatat sama dengan stok sistem. Angkanya tidak ditampilkan (hitung buta).
  Future<void> _markPas(Map<String, dynamic> row) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Stok pas?', style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold)),
        content: Text('${row['name']}${'${row['batch_number']}'.isEmpty ? '' : ' • batch ${row['batch_number']}'}\n\nGunakan HANYA bila jumlah fisik di rak sama dengan stok sistem. Hitungan akan tercatat sebagai "stok pas" atas nama Anda.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Ya, stok pas')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      final msg = await StockAppService.pas(_id, '${row['item_id']}');
      _say(msg, true);
      if (_res != null) await _resolveProductAgain();
      _loadList();
    } catch (e) {
      _say(_err(e), false);
    }
  }

  Widget _itemTile(Map<String, dynamic> r) {
    return Card(
      margin: const EdgeInsets.only(bottom: 6),
      child: ListTile(
        dense: true,
        leading: Icon(r['uncounted'] == true ? Icons.radio_button_unchecked_rounded : Icons.check_circle_rounded, color: r['uncounted'] == true ? AppTheme.textMuted : AppTheme.success),
        title: Text('${r['name']}', style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
        subtitle: Text('${r['code']} • ${r['batch_number'].toString().isEmpty ? 'tanpa batch' : 'batch ${r['batch_number']}'}${r['expired_date'] == null ? '' : ' • ED ${r['expired_date'].toString().substring(0, 10)}'}${r['uncounted'] == true ? '' : (r['pas'] == true ? '\nStok pas' : '\nTerhitung ${_fmt((r['counted_total'] as num).toDouble())} ${r['unit_name']}')}', style: const TextStyle(fontSize: 12)),
        isThreeLine: r['uncounted'] != true,
        trailing: const Icon(Icons.edit_rounded, size: 18),
        onTap: () => _quickCount(r),
      ),
    );
  }

  List<Widget> _checklist() {
    Widget chip(String v, String l) => ChoiceChip(label: Text(l, style: const TextStyle(fontSize: 12)), selected: _listFilter == v, onSelected: (_) { setState(() => _listFilter = v); _loadList(); });
    return [
      const SizedBox(height: 18),
      Row(children: [
        Expanded(child: Text('Daftar obat di lembar  ($_counted dari $_total dihitung)', style: const TextStyle(fontWeight: FontWeight.bold))),
        IconButton(icon: const Icon(Icons.refresh_rounded), tooltip: 'Muat ulang', onPressed: _loadList),
      ]),
      LinearProgressIndicator(value: _total > 0 ? _counted / _total : 0, minHeight: 6, backgroundColor: const Color(0xFFE2E8F0), color: AppTheme.primary),
      const SizedBox(height: 8),
      Wrap(spacing: 8, children: [chip('BELUM', 'Belum dihitung'), chip('SUDAH', 'Sudah dihitung'), chip('SEMUA', 'Semua')]),
      if (_racks.length > 1 || _rackFilter.isNotEmpty) ...[
        const SizedBox(height: 8),
        DropdownButtonFormField<String>(
          initialValue: _rackFilter,
          isExpanded: true,
          decoration: const InputDecoration(isDense: true, prefixIcon: Icon(Icons.shelves, size: 20), labelText: 'Rak'),
          items: [
            const DropdownMenuItem(value: '', child: Text('Semua rak')),
            for (final r in _racks) DropdownMenuItem(value: '${r['rack']}'.isEmpty ? _noRack : '${r['rack']}', child: Text(_rackLabel(r), overflow: TextOverflow.ellipsis)),
          ],
          onChanged: (v) {
            setState(() => _rackFilter = v ?? '');
            _loadList();
          },
        ),
        if (_rackProgress != null)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Row(children: [
              Expanded(child: LinearProgressIndicator(value: (_rackProgress!['total'] as num) > 0 ? (_rackProgress!['counted'] as num) / (_rackProgress!['total'] as num) : 0, minHeight: 6, backgroundColor: const Color(0xFFE2E8F0), color: AppTheme.success)),
              const SizedBox(width: 8),
              Text('${_rackProgress!['counted']} dari ${_rackProgress!['total']} di rak ini', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            ]),
          ),
      ],
      const SizedBox(height: 8),
      TextField(
        controller: _listSearch,
        textInputAction: TextInputAction.search,
        onSubmitted: (_) => _loadList(),
        decoration: InputDecoration(isDense: true, hintText: 'Cari nama / kode / batch di daftar', prefixIcon: const Icon(Icons.search), suffixIcon: IconButton(icon: const Icon(Icons.arrow_forward_rounded), onPressed: _loadList)),
      ),
      const SizedBox(height: 6),
      if (_listLoading) const Padding(padding: EdgeInsets.all(20), child: Center(child: CircularProgressIndicator())),
      if (!_listLoading && _list.isEmpty) const Padding(padding: EdgeInsets.all(16), child: Center(child: Text('Tidak ada baris yang cocok.', style: TextStyle(color: AppTheme.textSecondary)))),
      if (!_listLoading)
        for (var i = 0; i < _list.length; i++) ...[
          if (_rackFilter.isEmpty && (i == 0 || '${_list[i]['rack'] ?? ''}' != '${_list[i - 1]['rack'] ?? ''}'))
            Padding(
              padding: const EdgeInsets.fromLTRB(4, 10, 4, 4),
              child: Row(children: [
                const Icon(Icons.shelves, size: 16, color: AppTheme.primaryDark),
                const SizedBox(width: 6),
                Text('${_list[i]['rack'] ?? ''}'.isEmpty ? 'Tanpa rak' : 'Rak ${_list[i]['rack']}', style: const TextStyle(fontWeight: FontWeight.bold, color: AppTheme.primaryDark)),
              ]),
            ),
          _itemTile(_list[i]),
        ],
      if (_listMore && !_listLoading) OutlinedButton(onPressed: () => _loadList(more: true), child: const Text('Muat lagi')),
      const SizedBox(height: 40),
    ];
  }

  @override
  void dispose() {
    _listSearch.dispose();
    _barcodeIn.dispose();
    _qtyIn.dispose();
    _label.dispose();
    _labelFocus.dispose();
    super.dispose();
  }

  void _say(String m, bool ok) {
    ok ? ScanFeedback.ok() : ScanFeedback.error();
    if (mounted) {
      stockToast(context, m, ok: ok);
      setState(() {
        _msg = m;
        _ok = ok;
      });
    }
  }

  String _err(Object e) => e.toString().replaceFirst('Exception: ', '');

  Map<String, dynamic> get _product => Map<String, dynamic>.from(_res?['product'] ?? {});
  List<Map<String, dynamic>> get _units => ((_res?['units'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  List<Map<String, dynamic>> get _rows => ((_res?['rows'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();

  void _setResolved(Map<String, dynamic> r) {
    _selectedItem = null;
    _qtyIn.clear();
    setState(() {
      _res = r;
      final scanned = '${r['scanned_unit_id'] ?? ''}';
      _unitId = scanned.isNotEmpty && scanned != '00000000-0000-0000-0000-000000000000' ? scanned : (_units.isNotEmpty ? '${_units.first['unit_id']}' : null);
    });
  }

  /// Kolom input + tombol scan kamera di sebelahnya (tombol selalu setinggi kolom). Dipakai untuk barcode obat dan label ED.
  Widget _scanRow({required TextEditingController controller, FocusNode? focus, required String label, required String hint, required void Function(String) onSubmit, required VoidCallback onScan}) {
    // Judul di atas kolom (bukan label mengambang): label mengambang membuat kotak border lebih pendek dari tinggi kolom,
    // sehingga tombol tampak lebih tinggi. Tanpa label, kotak border = tinggi kolom = tinggi tombol.
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Padding(padding: const EdgeInsets.only(bottom: 4), child: Text(label, style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: AppTheme.textSecondary))),
      IntrinsicHeight(
        child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Expanded(
            child: TextField(
              controller: controller,
              focusNode: focus,
              textCapitalization: TextCapitalization.characters,
              textInputAction: TextInputAction.done,
              onSubmitted: onSubmit,
              decoration: InputDecoration(hintText: hint),
            ),
          ),
          const SizedBox(width: 8),
          // Lebar tetap; tinggi mengikuti kolom input (bukan sebaliknya)
          SizedBox(
            width: 56,
            child: ElevatedButton(
              onPressed: onScan,
              style: ElevatedButton.styleFrom(padding: EdgeInsets.zero, minimumSize: const Size(56, 0), backgroundColor: AppTheme.primary, foregroundColor: Colors.white),
              child: const Icon(Icons.qr_code_scanner_rounded, size: 26),
            ),
          ),
        ]),
      ),
    ]);
  }

  /// Baris batch yang sedang dipilih untuk input jumlah (satu-satunya batch otomatis terpilih).
  Map<String, dynamic>? get _selectedRow {
    for (final r in _rows) {
      if ('${r['item_id']}' == _selectedItem) return r;
    }
    return _rows.length == 1 ? _rows.first : null;
  }

  Future<void> _saveTypedQty() async {
    final row = _selectedRow;
    if (row == null) {
      _say('Pilih batch dulu, atau scan label ED / tambah batch baru.', false);
      return;
    }
    final q = double.tryParse(_qtyIn.text.trim().replaceAll(',', '.'));
    if (q == null || q <= 0) {
      _say('Isi jumlah fisik lebih dari 0, atau tekan "Tidak ada di rak (0)".', false);
      return;
    }
    await _count(itemId: '${row['item_id']}', qty: q, set: true);
    _qtyIn.clear();
  }

  Future<void> _saveZero() async {
    final row = _selectedRow;
    if (row == null) {
      _say('Pilih batch dulu.', false);
      return;
    }
    try {
      await StockAppService.count(_id, itemId: '${row['item_id']}', unitId: _unitId, qty: 0, zero: true);
      await _resolveProductAgain();
      _loadList();
      _say('${_product['name']}: dicatat TIDAK ADA (0)', true);
    } catch (e) {
      _say(_err(e), false);
    }
  }

  /// Barcode dari kolom input (ketik atau alat scan + Enter).
  void _submitBarcode(String v) {
    final c = v.trim();
    _barcodeIn.clear();
    if (c.isEmpty) return;
    _resolve(c.toUpperCase());
  }

  Future<void> _scanProduct() async {
    final code = await CameraScannerScreen.open(context, 'Scan barcode obat');
    if (code != null) await _resolve(code);
  }

  Future<void> _resolve(String code) async {
    try {
      final r = await StockAppService.resolve(_id, code);
      if (r['kind'] == 'UNKNOWN') {
        ScanFeedback.error();
        if (!mounted) return;
        final act = await showModalBottomSheet<String>(
          context: context,
          builder: (ctx) => SafeArea(
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              ListTile(title: Text('Barcode $code belum dikenal', style: const TextStyle(fontWeight: FontWeight.bold))),
              ListTile(leading: const Icon(Icons.qr_code_2_rounded), title: const Text('Daftarkan barcode ini ke obat'), onTap: () => Navigator.pop(ctx, 'daftar')),
              ListTile(leading: const Icon(Icons.search_rounded), title: const Text('Cari obat lewat nama (tanpa barcode)'), onTap: () => Navigator.pop(ctx, 'cari')),
            ]),
          ),
        );
        if (act == 'daftar' && mounted) {
          final done = await Navigator.push<bool>(context, MaterialPageRoute(builder: (_) => BarcodeRegisterScreen(initialBarcode: code, fromOpname: true)));
          if (done == true) _say('Barcode diusulkan. Sampai aktif, cari obatnya lewat nama untuk dihitung.', true);
          await _searchByName();
        } else if (act == 'cari') {
          await _searchByName();
        }
        return;
      }
      _lastBarcode = code;
      _setResolved(r);
      _say('${_product['name']}: scan label ED tiap barang.', true);
    } catch (e) {
      _say(_err(e), false);
    }
  }

  Future<void> _searchByName() async {
    if (!mounted) return;
    final picked = await showProductSearch(context);
    if (picked == null) return;
    try {
      final r = await StockAppService.resolveProduct(_id, '${picked['id']}');
      _lastBarcode = '';
      _setResolved(r);
      _say('${_product['name']}: scan label ED tiap barang.', true);
    } catch (e) {
      _say(_err(e), false);
    }
  }

  /// Satu hitungan ke server, lalu perbarui daftar batch.
  Future<void> _count({String? itemId, String label = '', String batch = '', String ed = '', required double qty, bool set = false}) async {
    try {
      final r = await StockAppService.count(_id,
          itemId: itemId, productId: itemId == null ? '${_product['id']}' : null, label: label, batch: batch, expiredDate: ed, unitId: _unitId, qty: qty, barcode: _lastBarcode, set: set);
      final fresh = await StockAppService.resolveProduct(_id, '${_product['id']}');
      setState(() => _res = {...fresh, 'scanned_unit_id': _unitId});
      _loadList();
      _say(set ? 'Batch ${r['batch_number'] ?? ''} diset menjadi ${_fmt((r['counted_total'] as num?)?.toDouble() ?? 0)} (satuan dasar)' : 'Tercatat +${_fmt(qty)}. Total batch ${r['batch_number'] ?? ''}: ${_fmt((r['counted_total'] as num?)?.toDouble() ?? 0)} (satuan dasar)', true);
    } catch (e) {
      _say(_err(e), false);
    }
  }

  String _fmt(double v) => v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toString();

  Future<void> _scanLabel() async {
    final lbl = await CameraScannerScreen.open(context, 'Scan LABEL ED');
    if (lbl != null) await _count(label: lbl, qty: 1);
  }

  Future<void> _typedLabel(String v) async {
    v = v.trim();
    _label.clear();
    if (v.isEmpty) return;
    await _count(label: v, qty: 1);
    _labelFocus.requestFocus();
  }

  Future<double?> _askQty(String title, {String? note}) async {
    final r = await showQtyDialog(context, title: title, info: note == null ? const [] : [Text(note, style: const TextStyle(fontSize: 12, color: AppTheme.warning))], unitLabel: _units.where((u) => '${u['unit_id']}' == _unitId).map((u) => u['name']).join());
    final v = r?['qty'] as double?;
    return (v == null || v <= 0) ? null : v;
  }

  Future<void> _typeQtyFor(Map<String, dynamic> row) async {
    final already = (row['counted_total'] as num).toDouble();
    final q = await _askQty('Jumlah batch ${row['batch_number'].toString().isEmpty ? '(tanpa batch)' : row['batch_number']}', note: already > 0 ? 'Sudah terhitung ${_fmt(already)}. Jumlah yang Anda isi MENGGANTI hitungan itu.' : null);
    if (q != null) await _count(itemId: '${row['item_id']}', qty: q, set: true);
  }

  Future<void> _newBatch() async {
    final nb = await showNewBatchDialog(context);
    if (nb == null || !mounted) return;
    final batch = nb['batch'] as String;
    final d = nb['ed'] as DateTime;
    final q = await _askQty('Jumlah batch $batch');
    if (q == null) return;
    await _count(batch: batch, ed: '${d.year}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}', qty: q, set: true);
  }

  @override
  Widget build(BuildContext context) {
    final awal = widget.sheet['kind'] == 'SALDO_AWAL';
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(
        backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle,
        foregroundColor: AppTheme.textPrimary,
        elevation: 0,
        title: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('${widget.sheet['opname_no']}', style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold)),
          Text(awal ? 'Saldo awal • hitung buta' : 'Hitung buta • stok sistem tidak ditampilkan', style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
        ]),
        actions: [
          IconButton(
            icon: const Icon(Icons.history_rounded),
            tooltip: 'Hitungan saya',
            onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => _MyCountsScreen(opnameId: _id))).then((_) {
              if (_res != null) _resolveProductAgain();
            }),
          ),
        ],
      ),
      body: ListView(padding: const EdgeInsets.all(12), children: [
        _scanRow(controller: _barcodeIn, label: 'Barcode obat', hint: 'ketik / scan alat, lalu Enter', onSubmit: _submitBarcode, onScan: _scanProduct),
        if (awal)
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(onPressed: _searchByName, icon: const Icon(Icons.search_rounded, size: 18), label: const Text('Obat belum ada di daftar? Cari lewat nama')),
          ),
        if (_msg.isNotEmpty)
          Container(
            margin: const EdgeInsets.only(top: 10),
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(color: _ok ? const Color(0xFFDCFCE7) : const Color(0xFFFFE4E6), borderRadius: BorderRadius.circular(8)),
            child: Text(_msg, style: TextStyle(fontSize: 13, fontWeight: FontWeight.w600, color: _ok ? AppTheme.success : AppTheme.error)),
          ),
        if (_res != null) ..._productCard(),
        ..._checklist(),
      ]),
    );
  }

  Future<void> _resolveProductAgain() async {
    try {
      final fresh = await StockAppService.resolveProduct(_id, '${_product['id']}');
      if (mounted) setState(() => _res = {...fresh, 'scanned_unit_id': _unitId});
    } catch (_) {}
  }

  List<Widget> _productCard() {
    return [
      Card(
        margin: const EdgeInsets.only(top: 12),
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('${_product['name']}', style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
            Text('${_product['code']}${(_product['rack'] ?? '').toString().isNotEmpty ? ' • Rak ${_product['rack']}' : ''}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            const SizedBox(height: 10),
            const Text('Satuan yang dihitung:', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            Wrap(spacing: 8, children: [
              for (final u in _units)
                ChoiceChip(
                  label: Text('${u['name']}${(u['multiplier'] as num) > 1 ? ' (isi ${_fmt((u['multiplier'] as num).toDouble())})' : ''}'),
                  selected: '${u['unit_id']}' == _unitId,
                  onSelected: (_) => setState(() => _unitId = '${u['unit_id']}'),
                ),
            ]),
            const SizedBox(height: 12),
            _scanRow(controller: _label, focus: _labelFocus, label: 'Label ED (+1 ${_units.where((u) => '${u['unit_id']}' == _unitId).map((u) => u['name']).join()})', hint: 'ketik / scan alat, lalu Enter', onSubmit: _typedLabel, onScan: _scanLabel),
            const SizedBox(height: 14),
            const Divider(height: 1),
            const SizedBox(height: 10),
            const Text('Input jumlah fisik', style: TextStyle(fontWeight: FontWeight.bold)),
            if (_rows.isEmpty)
              const Padding(padding: EdgeInsets.only(top: 4), child: Text('Belum ada batch di lembar ini. Scan label ED atau tambah batch baru.', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)))
            else ...[
              const Padding(padding: EdgeInsets.only(top: 4, bottom: 4), child: Text('Pilih batch:', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary))),
              Wrap(spacing: 8, runSpacing: 4, children: [
                for (final r in _rows)
                  ChoiceChip(
                    label: Text('${r['batch_number'].toString().isEmpty ? 'tanpa batch' : r['batch_number']}${r['expired_date'] == null ? '' : ' • ED ${r['expired_date'].toString().substring(0, 10)}'} • ${r['pas'] == true ? 'stok pas' : 'terhitung ${_fmt((r['counted_total'] as num).toDouble())}'}', style: const TextStyle(fontSize: 12)),
                    selected: _selectedItem == '${r['item_id']}',
                    onSelected: (_) => setState(() => _selectedItem = '${r['item_id']}'),
                  ),
              ]),
              const SizedBox(height: 10),
              Padding(padding: const EdgeInsets.only(bottom: 4), child: Text('Jumlah fisik (${_units.where((u) => '${u['unit_id']}' == _unitId).map((u) => u['name']).join()}) — mengganti hitungan batch ini', style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: AppTheme.textSecondary))),
              IntrinsicHeight(
                child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                  Expanded(
                    child: TextField(
                      controller: _qtyIn,
                      keyboardType: const TextInputType.numberWithOptions(decimal: true),
                      inputFormatters: [FilteringTextInputFormatter.allow(RegExp(r'[0-9.,]'))],
                      textInputAction: TextInputAction.done,
                      onSubmitted: (_) => _saveTypedQty(),
                      decoration: const InputDecoration(hintText: 'ketik jumlah (mengganti hitungan sebelumnya)'),
                    ),
                  ),
                  const SizedBox(width: 8),
                  ElevatedButton(onPressed: _saveTypedQty, style: ElevatedButton.styleFrom(padding: const EdgeInsets.symmetric(horizontal: 18)), child: const Text('Simpan')),
                ]),
              ),
              Align(
                alignment: Alignment.centerLeft,
                child: Wrap(children: [
                  TextButton(onPressed: _saveZero, child: const Text('Tidak ada di rak (0)', style: TextStyle(color: AppTheme.error))),
                  if (_selectedRow != null && _selectedRow!['uncounted'] == true) TextButton(onPressed: () => _markPas(_selectedRow!), child: const Text('Stok pas', style: TextStyle(color: AppTheme.success))),
                ]),
              ),
            ],
          ]),
        ),
      ),
      const Padding(padding: EdgeInsets.fromLTRB(4, 12, 4, 4), child: Text('Batch di lembar ini', style: TextStyle(fontWeight: FontWeight.bold))),
      if (_rows.isEmpty) const Padding(padding: EdgeInsets.all(8), child: Text('Belum ada batch. Scan label ED untuk menambah.', style: TextStyle(color: AppTheme.textSecondary))),
      for (final r in _rows)
        Card(
          child: ListTile(
            title: Text(r['batch_number'].toString().isEmpty ? '(tanpa batch)' : 'Batch ${r['batch_number']}', style: const TextStyle(fontWeight: FontWeight.w600)),
            subtitle: Text('ED ${r['expired_date'] == null ? '-' : r['expired_date'].toString().substring(0, 10)}  •  ${r['pas'] == true ? 'Stok pas' : 'Terhitung ${_fmt((r['counted_total'] as num).toDouble())}'}'),
            trailing: const Icon(Icons.edit_rounded, size: 20),
            onTap: () => _typeQtyFor(r),
          ),
        ),
      OutlinedButton.icon(onPressed: _newBatch, icon: const Icon(Icons.add_rounded), label: const Text('Batch baru (ketik)')),
    ];
  }
}

/// Hitungan saya (30 terakhir): salah hitung dibatalkan di sini, tidak dihapus.
class _MyCountsScreen extends StatefulWidget {
  final String opnameId;
  const _MyCountsScreen({required this.opnameId});

  @override
  State<_MyCountsScreen> createState() => _MyCountsScreenState();
}

class _MyCountsScreenState extends State<_MyCountsScreen> {
  List<Map<String, dynamic>> _rows = [];
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final r = await StockAppService.myCounts(widget.opnameId);
      if (mounted) {
        setState(() {
          _rows = r;
          _loading = false;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Hitungan saya')),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _rows.isEmpty
              ? const Center(child: Text('Belum ada hitungan.'))
              : ListView.separated(
                  itemCount: _rows.length,
                  separatorBuilder: (_, __) => const Divider(height: 1),
                  itemBuilder: (_, i) {
                    final r = _rows[i];
                    return ListTile(
                      title: Text('${r['product_name']}', style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
                      subtitle: Text('Batch ${r['batch_number']} • +${r['qty']} • ${r['source']}'),
                      trailing: IconButton(
                        icon: const Icon(Icons.undo_rounded, color: AppTheme.error),
                        tooltip: 'Batalkan hitungan ini',
                        onPressed: () async {
                          final ok = await showDialog<bool>(
                            context: context,
                            builder: (ctx) => AlertDialog(
                              title: const Text('Batalkan hitungan ini?'),
                              content: Text('${r['product_name']}  +${r['qty']}'),
                              actions: [
                                TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Tidak')),
                                ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Batalkan')),
                              ],
                            ),
                          );
                          if (ok != true) return;
                          try {
                            await StockAppService.voidCount(widget.opnameId, '${r['id']}', reason: 'Salah hitung');
                            if (context.mounted) stockToast(context, 'Hitungan ${r['product_name']} dibatalkan', ok: true);
                          } catch (e) {
                            if (context.mounted) stockToast(context, e.toString().replaceFirst('Exception: ', ''), ok: false);
                          }
                          _load();
                        },
                      ),
                    );
                  },
                ),
    );
  }
}
