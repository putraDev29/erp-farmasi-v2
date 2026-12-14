part of 'incentive_screen.dart';

// Detail, tambah, dan ubah pelanggan (menu web: Pelanggan).

const _custTypes = {
  'APOTEK': 'Apotek',
  'RUMAH_SAKIT': 'Rumah Sakit',
  'KLINIK': 'Klinik',
  'PBF': 'PBF',
  'TOKO_OBAT': 'Toko Obat',
  'UMUM': 'Umum',
};
const _custDocs = {
  'NIB': 'NIB',
  'SIA': 'Izin Operasional / SIA',
  'NPWP': 'NPWP',
  'SIPA': 'SIPA Apoteker',
  'STRA': 'STRA Apoteker',
  'SK_APJ': 'SK Penunjukan APJ',
  'DOKUMEN_TAMBAHAN': 'Dokumen Tambahan',
};

String _errMsg(Object e) => '$e'.replaceFirst('Exception: ', '');

class _CustomerScreen extends StatefulWidget {
  final String id, name;
  const _CustomerScreen({required this.id, required this.name});

  @override
  State<_CustomerScreen> createState() => _CustomerScreenState();
}

class _CustomerScreenState extends State<_CustomerScreen> {
  Map<String, dynamic>? _c;
  List<DocumentModel> _docs = [];
  List<Map<String, dynamic>> _visits = [];
  Object? _err;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final c = await IncentiveService.customer(widget.id);
      final docs = await DocumentService.getDocuments(entityType: 'customer', entityId: widget.id);
      final visits = await IncentiveService.visits(widget.id).catchError((_) => <Map<String, dynamic>>[]);
      if (!mounted) return;
      setState(() {
        _c = c;
        _docs = docs;
        _visits = visits;
        _err = null;
      });
    } catch (e) {
      if (mounted) setState(() => _err = e);
    }
  }

  void _snack(String m, {bool ok = false}) =>
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: ok ? AppTheme.success : AppTheme.error, content: Text(m)));

  Future<void> _edit() async {
    final ok = await Navigator.of(context).push<bool>(MaterialPageRoute(builder: (_) => CustomerFormScreen(customer: _c)));
    if (ok == true) _load();
  }

  Future<void> _checkIn() async {
    final r = await showDialog<(String, CheckInPlace?)>(context: context, builder: (_) => _CheckInDialog(name: widget.name));
    if (r == null) return;
    try {
      final msg = await IncentiveService.checkIn(widget.id, r.$1, r.$2);
      if (mounted) _snack(msg, ok: true);
      _load();
    } catch (e) {
      if (mounted) _snack(_errMsg(e));
    }
  }

  Future<void> _upload() async {
    final type = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const ListTile(title: Text('Jenis dokumen', style: TextStyle(fontWeight: FontWeight.bold))),
          for (final e in _custDocs.entries) ListTile(dense: true, title: Text(e.value), onTap: () => Navigator.pop(ctx, e.key)),
        ]),
      ),
    );
    if (type == null) return;
    try {
      final r = await FilePicker.platform.pickFiles(type: FileType.custom, allowedExtensions: ['jpg', 'jpeg', 'png', 'pdf']);
      final path = r?.files.single.path;
      if (path == null) return;
      await DocumentService.uploadDocument(entityType: 'customer', entityId: widget.id, documentType: type, filePath: path);
      if (mounted) _snack('Dokumen terkirim, menunggu diperiksa Admin.', ok: true);
      _load();
    } catch (e) {
      if (mounted) _snack(_errMsg(e));
    }
  }

  void _openList(String title, Widget list) =>
      _push(context, Scaffold(backgroundColor: AppTheme.background, appBar: AppBar(title: Text(title)), body: SafeArea(child: list)));

  @override
  Widget build(BuildContext context) {
    final c = _c;
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(
        title: Text(widget.name),
        actions: [if (c != null) IconButton(tooltip: 'Ubah pelanggan', onPressed: _edit, icon: const Icon(Icons.edit))],
      ),
      body: SafeArea(
        child: c == null
            ? (_err != null ? _errorBox(_err!, _load) : const Center(child: CircularProgressIndicator()))
            : RefreshIndicator(
                onRefresh: _load,
                child: ListView(padding: const EdgeInsets.all(12), children: [
                  _card(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                      FilledButton.icon(onPressed: _checkIn, icon: const Icon(Icons.where_to_vote), label: const Text('Check-in kunjungan')),
                      const SizedBox(height: 8),
                      if (_visits.isEmpty) const Text('Belum ada kunjungan', style: TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
                      for (final v in _visits.take(3))
                        Padding(
                          padding: const EdgeInsets.symmetric(vertical: 2),
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Text('${_fmtTime(v['visited_at'])} • ${_str(v['sales_name'])}${_str(v['note']).isEmpty ? '' : '\n${_str(v['note'])}'}',
                                style: const TextStyle(fontSize: 12.5)),
                            _visitPlace(v),
                          ]),
                        ),
                    ]),
                  ),
                  _card(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(_str(c['name']), style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 16)),
                      const SizedBox(height: 6),
                      _infoRow('Kode', c['code']),
                      _infoRow('Jenis', _custTypes[c['pharmacy_type']] ?? c['pharmacy_type']),
                      _infoRow('Status', c['is_verified'] == true ? 'Terverifikasi' : c['customer_status']),
                      _infoRow('Alamat', [c['address'], c['city'], c['province']].map(_str).where((s) => s.isNotEmpty).join(', ')),
                      _infoRow('Telepon', c['phone']),
                      _infoRow('Email', c['email']),
                      _infoRow('Kontak', c['contact_person']),
                      _infoRow('Sales', incMap(c['sales_rep'])['name']),
                      _infoRow('Batas piutang', incD(c['credit_limit']) > 0 ? _money(c['credit_limit']) : ''),
                      _infoRow('Tempo', incD(c['term_of_payment_days']) > 0 ? '${c['term_of_payment_days']} hari' : ''),
                      _infoRow('Catatan', c['notes']),
                    ]),
                  ),
                  _card(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      const Text('Legalitas', style: TextStyle(fontWeight: FontWeight.bold)),
                      const SizedBox(height: 4),
                      _infoRow('NIB', c['nib']),
                      _infoRow('NPWP', c['npwp']),
                      _infoRow('No. SIA', c['sia_number']),
                      _infoRow('SIA berlaku', _fmtDate(c['sia_expiry_date'])),
                      _infoRow('Apoteker', c['apj_name']),
                      _infoRow('No. SIPA', c['apj_sipa_number']),
                      _infoRow('SIPA berlaku', _fmtDate(c['apj_sipa_expiry_date'])),
                      const Divider(),
                      Row(children: [
                        Expanded(child: Text('Dokumen (${_docs.length})', style: const TextStyle(fontWeight: FontWeight.bold))),
                        TextButton.icon(onPressed: _upload, icon: const Icon(Icons.upload_file, size: 18), label: const Text('Unggah')),
                      ]),
                      if (_docs.isEmpty) const Text('Belum ada dokumen', style: TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
                      for (final d in _docs) _docRow(d),
                    ]),
                  ),
                  _card(
                    padding: EdgeInsets.zero,
                    child: Column(children: [
                      ListTile(
                          leading: const Icon(Icons.receipt_outlined, color: AppTheme.primaryDark),
                          title: const Text('Penjualan ke pelanggan ini'),
                          trailing: const Icon(Icons.chevron_right),
                          onTap: () => _openList('Penjualan ${widget.name}', SalesInvoicesList(customerId: widget.id))),
                      const Divider(height: 1),
                      ListTile(
                          leading: const Icon(Icons.history, color: AppTheme.primaryDark),
                          title: const Text('History harga jual'),
                          trailing: const Icon(Icons.chevron_right),
                          onTap: () => _openList('History harga ${widget.name}', SalesPriceHistoryList(customerId: widget.id))),
                    ]),
                  ),
                ]),
              ),
      ),
    );
  }

  /// Alamat check-in; ditekan = buka peta.
  Widget _visitPlace(Map<String, dynamic> v) {
    if (v['latitude'] == null) return const Text('Tanpa lokasi', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary));
    final at = '${v['latitude']},${v['longitude']}';
    return InkWell(
      onTap: () => launchUrl(Uri.https('www.google.com', '/maps/search/', {'api': '1', 'query': at}), mode: LaunchMode.externalApplication),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 4),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          const Icon(Icons.place, size: 16, color: AppTheme.secondary),
          const SizedBox(width: 4),
          Expanded(child: Text(_str(v['address']).isEmpty ? at : _str(v['address']), style: const TextStyle(fontSize: 12.5, color: AppTheme.secondary))),
        ]),
      ),
    );
  }

  Widget _docRow(DocumentModel d) {
    final (text, color) = switch (d.approvalStatus) {
      'APPROVED' => ('Disetujui', AppTheme.success),
      'REJECTED' => ('Ditolak', AppTheme.error),
      _ => ('Menunggu diperiksa', AppTheme.warning),
    };
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Row(children: [
        const Icon(Icons.description_outlined, size: 18, color: AppTheme.primaryDark),
        const SizedBox(width: 8),
        Expanded(child: Text(_custDocs[d.documentType.toUpperCase()] ?? d.documentType.replaceAll('_', ' '), style: const TextStyle(fontSize: 13))),
        _chip(text, color),
      ]),
    );
  }
}

String _fmtTime(dynamic v) {
  final d = DateTime.tryParse(_str(v))?.toLocal();
  return d == null ? '-' : '${_fmtDate(v)} ${d.hour.toString().padLeft(2, '0')}.${d.minute.toString().padLeft(2, '0')}';
}

class _CheckInDialog extends StatefulWidget {
  final String name;
  const _CheckInDialog({required this.name});

  @override
  State<_CheckInDialog> createState() => _CheckInDialogState();
}

class _CheckInDialogState extends State<_CheckInDialog> {
  final _note = TextEditingController();
  CheckInPlace? _place;
  PlaceError? _placeErr;

  @override
  void initState() {
    super.initState();
    _locate();
  }

  @override
  void dispose() {
    _note.dispose();
    super.dispose();
  }

  Future<void> _locate() async {
    try {
      final p = await CheckInPlace.current();
      if (mounted) setState(() => _place = p);
    } on PlaceError catch (e) {
      if (mounted) setState(() => _placeErr = e);
    }
  }

  Widget _placeBox() {
    final p = _place, e = _placeErr;
    if (p != null) {
      return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        const Icon(Icons.place, size: 18, color: AppTheme.success),
        const SizedBox(width: 6),
        Expanded(
            child: Text('${p.address.isEmpty ? '${p.latitude}, ${p.longitude}' : p.address}\nKetelitian sekitar ${p.accuracy.round()} meter',
                style: const TextStyle(fontSize: 13))),
      ]);
    }
    if (e != null) {
      return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(e.message, style: const TextStyle(fontSize: 13, color: AppTheme.error)),
        Wrap(spacing: 8, children: [
          TextButton(
              onPressed: () {
                setState(() => _placeErr = null);
                _locate();
              },
              child: const Text('Coba lagi')),
          if (e.openSettings != null) TextButton(onPressed: () => e.openSettings!(), child: const Text('Buka pengaturan')),
        ]),
      ]);
    }
    return const Row(children: [
      SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2)),
      SizedBox(width: 8),
      Expanded(child: Text('Mencari lokasi...', style: TextStyle(fontSize: 13))),
    ]);
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
        title: Text('Check-in di ${widget.name}'),
        content: SingleChildScrollView(
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            _placeBox(),
            const SizedBox(height: 12),
            TextField(
                controller: _note,
                maxLines: 3,
                maxLength: 500,
                decoration: const InputDecoration(labelText: 'Hasil kunjungan (boleh kosong)', border: OutlineInputBorder())),
          ]),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('Batal')),
          FilledButton(
              onPressed: _place == null && _placeErr == null ? null : () => Navigator.pop(context, (_note.text.trim(), _place)),
              child: Text(_placeErr != null ? 'Check-in tanpa lokasi' : 'Check-in')),
        ],
      );
}

/// Tambah / ubah pelanggan. Pelanggan baru otomatis menjadi milik sales yang membuatnya.
class CustomerFormScreen extends StatefulWidget {
  final Map<String, dynamic>? customer;
  const CustomerFormScreen({super.key, this.customer});

  @override
  State<CustomerFormScreen> createState() => _CustomerFormScreenState();
}

class _CustomerFormScreenState extends State<CustomerFormScreen> {
  static const _fields = [
    'name', 'phone', 'email', 'address', 'city', 'province', 'contact_person', 'notes', //
    'nib', 'npwp', 'sia_number', 'apj_name', 'apj_stra_number', 'apj_sipa_number', 'apj_phone',
  ];
  late final Map<String, TextEditingController> _t = {for (final f in _fields) f: TextEditingController(text: _str(widget.customer?[f]))};
  late String _type = _custTypes.containsKey(widget.customer?['pharmacy_type'])
      ? '${widget.customer!['pharmacy_type']}'
      : (widget.customer == null ? 'APOTEK' : 'UMUM');
  late DateTime? _sia = DateTime.tryParse(_str(widget.customer?['sia_expiry_date']))?.toLocal();
  late DateTime? _sipa = DateTime.tryParse(_str(widget.customer?['apj_sipa_expiry_date']))?.toLocal();
  bool _saving = false;

  @override
  void dispose() {
    for (final c in _t.values) {
      c.dispose();
    }
    super.dispose();
  }

  void _snack(String m) => ScaffoldMessenger.of(context).showSnackBar(SnackBar(backgroundColor: AppTheme.error, content: Text(m)));

  Future<void> _save() async {
    if (_t['name']!.text.trim().isEmpty) return _snack('Nama pelanggan wajib diisi.');
    setState(() => _saving = true);
    final old = widget.customer;
    // Data lain (batas piutang, rekening, pajak, dst.) dikirim apa adanya supaya tidak terhapus
    final body = <String, dynamic>{
      ...?old,
      for (final f in _fields) f: _t[f]!.text.trim(),
      'pharmacy_type': _type,
      'is_pharmacy_facility': old != null && old['pharmacy_type'] == _type ? old['is_pharmacy_facility'] == true : _type != 'UMUM',
      'sia_expiry_date': _sia == null ? null : _isoDay(_sia!),
      'apj_sipa_expiry_date': _sipa == null ? null : _isoDay(_sipa!),
    };
    for (final k in ['customer_group', 'territory', 'sales_rep', 'user', 'customer_status']) {
      body.remove(k); // status verifikasi hanya diubah Admin
    }
    if (old == null) body['customer_status'] = 'Menunggu Verifikasi';
    try {
      await IncentiveService.saveCustomer(old == null ? null : '${old['id']}', body);
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (mounted) _snack(_errMsg(e));
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  static String _isoDay(DateTime d) => '${d.year}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';

  InputDecoration _dec(String l, {Widget? suffix}) =>
      InputDecoration(labelText: l, isDense: true, suffixIcon: suffix, border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)));

  Widget _field(String k, String label, {TextInputType? type, int lines = 1}) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: TextField(controller: _t[k], keyboardType: type, maxLines: lines, decoration: _dec(label)),
      );

  Widget _date(String label, DateTime? v, ValueChanged<DateTime?> set) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: InkWell(
          onTap: () async {
            final d = await showDatePicker(context: context, initialDate: v ?? DateTime.now(), firstDate: DateTime(1990), lastDate: DateTime(2100));
            if (d != null && mounted) setState(() => set(d));
          },
          child: InputDecorator(
            decoration: _dec(label,
                suffix: v == null
                    ? const Icon(Icons.calendar_today, size: 18)
                    : IconButton(tooltip: 'Kosongkan', icon: const Icon(Icons.close, size: 18), onPressed: () => setState(() => set(null)))),
            child: Text(v == null ? 'Belum diisi' : _fmtDate(_isoDay(v))),
          ),
        ),
      );

  @override
  Widget build(BuildContext context) => Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(title: Text(widget.customer == null ? 'Tambah Pelanggan' : 'Ubah Pelanggan')),
        body: SafeArea(
          child: ListView(padding: const EdgeInsets.all(12), children: [
            _card(
              child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                _field('name', 'Nama pelanggan (wajib)'),
                DropdownButtonFormField<String>(
                  initialValue: _type,
                  decoration: _dec('Jenis'),
                  items: [for (final e in _custTypes.entries) DropdownMenuItem(value: e.key, child: Text(e.value))],
                  onChanged: (v) => setState(() => _type = v ?? _type),
                ),
                const SizedBox(height: 12),
                _field('phone', 'Telepon', type: TextInputType.phone),
                _field('email', 'Email', type: TextInputType.emailAddress),
                _field('address', 'Alamat', lines: 2),
                _field('city', 'Kota'),
                _field('province', 'Provinsi'),
                _field('contact_person', 'Nama kontak'),
                _field('notes', 'Catatan', lines: 2),
              ]),
            ),
            _card(
              child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                const Text('Legalitas', style: TextStyle(fontWeight: FontWeight.bold)),
                const SizedBox(height: 12),
                _field('nib', 'NIB'),
                _field('npwp', 'NPWP'),
                _field('sia_number', 'No. SIA / izin operasional'),
                _date('SIA berlaku sampai', _sia, (d) => _sia = d),
                _field('apj_name', 'Nama apoteker (APJ)'),
                _field('apj_stra_number', 'No. STRA'),
                _field('apj_sipa_number', 'No. SIPA'),
                _date('SIPA berlaku sampai', _sipa, (d) => _sipa = d),
                _field('apj_phone', 'Telepon apoteker', type: TextInputType.phone),
              ]),
            ),
            SizedBox(
              height: 50,
              child: ElevatedButton(
                style: ElevatedButton.styleFrom(
                    backgroundColor: AppTheme.primary, foregroundColor: Colors.white, shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
                onPressed: _saving ? null : _save,
                child: Text(_saving ? 'Menyimpan...' : 'Simpan', style: const TextStyle(fontWeight: FontWeight.bold)),
              ),
            ),
          ]),
        ),
      );
}
