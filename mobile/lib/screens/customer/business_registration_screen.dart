import 'package:flutter/foundation.dart' show mapEquals;
import 'package:flutter/material.dart';
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';
import '../../config/app_theme.dart';
import '../../models/customer_model.dart';
import '../../providers/auth_provider.dart';
import '../../services/customer_service.dart';
import '../../widgets/custom_button.dart';
import '../../widgets/custom_text_field.dart';
import 'document_upload_screen.dart';

/// Data usaha pelanggan: kolomnya sama dengan Master Pelanggan di web dan memakai data yang sama di server.
class BusinessRegistrationScreen extends StatefulWidget {
  const BusinessRegistrationScreen({super.key});

  @override
  State<BusinessRegistrationScreen> createState() => _BusinessRegistrationScreenState();
}

class _BusinessRegistrationScreenState extends State<BusinessRegistrationScreen> {
  static const _keys = [
    'name', 'contact_person', 'phone', 'email', 'fax', 'address', 'city', 'province', 'zip_code', 'country', //
    'nib', 'operational_license_number', //
    'apj_name', 'apj_stra_number', 'apj_sipa_number', 'apj_phone', 'apj_email', //
    'npwp', 'tax_name', 'tax_email', 'tax_address', 'nik', 'nitku', //
    'bank_name', 'account_number', 'account_name',
  ];
  static const _dateKeys = ['sia_expiry_date', 'apj_sipa_expiry_date'];

  final _formKey = GlobalKey<FormState>();
  final Map<String, TextEditingController> _ctl = {for (final k in _keys) k: TextEditingController()};
  final Map<String, DateTime?> _dates = {for (final k in _dateKeys) k: null};
  String _type = 'APOTEK';

  Map<String, dynamic> _loaded = {}; // isi form saat terakhir dimuat dari server
  CustomerModel? _source;
  bool _outdated = false; // server berubah saat form sedang diisi
  bool _saving = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final cust = context.watch<AuthProvider>().customer;
    if (cust == null || identical(cust, _source)) return;
    if (_source != null && _source!.id == cust.id && _sameVersion(_source!, cust)) return;
    if (_source == null || !_dirty) {
      _fill(cust);
    } else {
      _outdated = true; // jangan menimpa isian yang belum dikirim
    }
  }

  /// Server membulatkan waktu simpan, jadi selisih di bawah 1 milidetik dianggap sama.
  static bool _sameVersion(CustomerModel a, CustomerModel b) {
    final x = DateTime.tryParse(a.updatedAt ?? ''), y = DateTime.tryParse(b.updatedAt ?? '');
    return x == null || y == null ? x == y : x.difference(y).inMilliseconds == 0;
  }

  @override
  void dispose() {
    for (final c in _ctl.values) {
      c.dispose();
    }
    super.dispose();
  }

  void _fill(CustomerModel cust) {
    final r = cust.raw;
    for (final k in _keys) {
      _ctl[k]!.text = '${r[k] ?? ''}';
    }
    if (_ctl['operational_license_number']!.text.isEmpty) {
      _ctl['operational_license_number']!.text = cust.siaNumber ?? '';
    }
    for (final k in _dateKeys) {
      final s = '${r[k] ?? ''}';
      _dates[k] = s.length < 10 ? null : DateTime.tryParse(s.substring(0, 10));
    }
    _type = cust.pharmacyType;
    _source = cust;
    _outdated = false;
    _loaded = _values();
  }

  Map<String, dynamic> _values() => {
        for (final k in _keys) k: _ctl[k]!.text.trim(),
        for (final k in _dateKeys) k: _dates[k] == null ? null : DateFormat('yyyy-MM-dd').format(_dates[k]!),
        'pharmacy_type': _type,
      };

  bool get _dirty => !mapEquals(_values(), _loaded);

  Future<void> _refresh() => context.read<AuthProvider>().refreshProfile();

  Future<void> _save() async {
    FocusScope.of(context).unfocus();
    final messenger = ScaffoldMessenger.of(context);
    if (!_formKey.currentState!.validate()) {
      messenger.showSnackBar(const SnackBar(content: Text('Masih ada data wajib yang belum diisi'), backgroundColor: AppTheme.error));
      return;
    }
    final auth = context.read<AuthProvider>();
    final source = _source;
    if (source == null) return;
    if (!_dirty && auth.customer?.isRejected != true) {
      messenger.showSnackBar(const SnackBar(content: Text('Belum ada data yang diubah')));
      return;
    }
    setState(() => _saving = true);
    try {
      final res = await CustomerService.updateBusiness(source.id, {..._values(), 'updated_at': source.updatedAt});
      if (!mounted) return;
      setState(() => _fill(res.customer));
      auth.updateCustomerProfile(res.customer);
      messenger.showSnackBar(SnackBar(content: Text(res.message), backgroundColor: AppTheme.success));
    } catch (e) {
      await auth.refreshProfile(); // bila data berubah di web, tawarkan muat ulang
      messenger.showSnackBar(SnackBar(content: Text('$e'.replaceAll('Exception: ', '')), backgroundColor: AppTheme.error));
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final cust = context.watch<AuthProvider>().customer;
    if (cust == null) {
      return Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Text('Akun ini belum terhubung ke data pelanggan.\nHubungi Admin PBF.', textAlign: TextAlign.center),
          const SizedBox(height: 12),
          OutlinedButton(onPressed: _refresh, child: const Text('Muat ulang')),
        ]),
      );
    }
    return Scaffold(
      backgroundColor: const Color(0xFFF8FAFC),
      body: RefreshIndicator(
        onRefresh: _refresh,
        child: SingleChildScrollView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.all(14),
          child: Form(
            key: _formKey,
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              _StatusCard(cust),
              if (_outdated) ...[
                const SizedBox(height: 10),
                Card(
                  margin: EdgeInsets.zero,
                  color: const Color(0xFFE0F2FE),
                  child: ListTile(
                    title: const Text('Data usaha baru saja diubah Admin', style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold)),
                    subtitle: const Text('Muat ulang untuk melihat data terbaru. Isian yang belum dikirim akan diganti.', style: TextStyle(fontSize: 12)),
                    trailing: TextButton(onPressed: () => setState(() => _fill(cust)), child: const Text('Muat ulang')),
                  ),
                ),
              ],
              _section('1. Data Umum', [
                _text('name', 'Nama Usaha', required: true),
                _typeField(),
                _text('contact_person', 'Nama Kontak'),
                _pair(_text('phone', 'Telepon', required: true, type: TextInputType.phone), _text('fax', 'Fax', type: TextInputType.phone)),
                _text('email', 'E-mail', type: TextInputType.emailAddress),
                _text('address', 'Alamat', required: true, lines: 2),
                _pair(_text('city', 'Kota', required: true), _text('province', 'Provinsi', required: true)),
                _pair(_text('zip_code', 'Kode Pos', type: TextInputType.number), _text('country', 'Negara')),
              ]),
              _section('2. Izin Usaha', [
                _text('nib', 'NIB', required: true),
                _text('operational_license_number', 'No. Izin Operasional / SIA', required: true),
                _date('sia_expiry_date', 'Masa Berlaku Izin'),
              ]),
              _section('3. Apoteker Penanggung Jawab (APJ)', [
                _text('apj_name', 'Nama Apoteker', required: true),
                _text('apj_stra_number', 'No. STRA'),
                _text('apj_sipa_number', 'No. SIPA', required: true),
                _date('apj_sipa_expiry_date', 'Masa Berlaku SIPA'),
                _text('apj_phone', 'Telepon APJ', type: TextInputType.phone),
                _text('apj_email', 'Email APJ', type: TextInputType.emailAddress),
              ]),
              _section('4. Pajak', [
                _text('npwp', 'NPWP', required: true),
                _text('tax_name', 'Nama NPWP'),
                _text('tax_address', 'Alamat NPWP', lines: 2),
                _text('tax_email', 'E-mail Pajak', type: TextInputType.emailAddress),
                _pair(_text('nik', 'NIK', type: TextInputType.number), _text('nitku', 'NITKU', type: TextInputType.number)),
              ]),
              _section('5. Rekening', [
                _text('bank_name', 'Bank'),
                _pair(_text('account_number', 'No. Rekening', type: TextInputType.number), _text('account_name', 'Atas Nama')),
              ]),
              const SizedBox(height: 14),
              OutlinedButton.icon(
                icon: const Icon(Icons.cloud_upload_outlined, size: 18),
                label: const Text('Unggah & Lihat Dokumen'),
                style: OutlinedButton.styleFrom(
                  foregroundColor: AppTheme.primaryDark,
                  side: const BorderSide(color: AppTheme.primary),
                  padding: const EdgeInsets.symmetric(vertical: 12),
                ),
                onPressed: () => Navigator.push(context, MaterialPageRoute(builder: (_) => const DocumentUploadScreen())),
              ),
              const SizedBox(height: 14),
              if (cust.isVerified)
                const Padding(
                  padding: EdgeInsets.only(bottom: 8),
                  child: Text(
                    'Mengubah nama, alamat, izin, data apoteker (selain telepon dan email), atau pajak membuat status kembali Menunggu Verifikasi.',
                    style: TextStyle(fontSize: 12, color: AppTheme.textSecondary),
                  ),
                ),
              CustomButton(
                text: cust.isVerified ? 'Simpan Perubahan' : 'Kirim untuk Verifikasi',
                icon: Icons.send_outlined,
                isLoading: _saving,
                onPressed: _save,
              ),
              const SizedBox(height: 20),
            ]),
          ),
        ),
      ),
    );
  }

  Widget _section(String title, List<Widget> children) => Padding(
        padding: const EdgeInsets.only(top: 14),
        child: Card(
          margin: EdgeInsets.zero,
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Text(title, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
              const Divider(height: 18),
              for (final (i, w) in children.indexed) Padding(padding: EdgeInsets.only(top: i == 0 ? 0 : 10), child: w),
            ]),
          ),
        ),
      );

  Widget _pair(Widget a, Widget b) =>
      Row(crossAxisAlignment: CrossAxisAlignment.start, children: [Expanded(child: a), const SizedBox(width: 10), Expanded(child: b)]);

  Widget _text(String key, String label, {bool required = false, int lines = 1, TextInputType type = TextInputType.text}) => CustomTextField(
        label: required ? '$label *' : label,
        controller: _ctl[key],
        maxLines: lines,
        keyboardType: lines > 1 ? TextInputType.multiline : type,
        validator: required ? (v) => (v == null || v.trim().isEmpty) ? 'Wajib diisi' : null : null,
      );

  Widget _label(String s) => Padding(
        padding: const EdgeInsets.only(bottom: 4),
        child: Text(s, style: const TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600, color: AppTheme.textSecondary)),
      );

  Widget _typeField() => Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        _label('Jenis Fasilitas *'),
        DropdownButtonFormField<String>(
          key: ValueKey(_type),
          initialValue: _type,
          isExpanded: true,
          decoration: const InputDecoration(contentPadding: EdgeInsets.symmetric(horizontal: 12, vertical: 8)),
          items: [
            for (final t in pharmacyTypes.entries) DropdownMenuItem(value: t.key, child: Text(t.value)),
            if (!pharmacyTypes.containsKey(_type)) DropdownMenuItem(value: _type, child: Text(_type)),
          ],
          onChanged: (v) => setState(() => _type = v ?? _type),
        ),
      ]);

  Widget _date(String key, String label) {
    final d = _dates[key];
    final expired = d != null && d.isBefore(DateUtils.dateOnly(DateTime.now()));
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      _label(label),
      InkWell(
        onTap: () async {
          final now = DateTime.now();
          final picked = await showDatePicker(
            context: context,
            initialDate: d ?? now,
            firstDate: DateTime(2000),
            lastDate: DateTime(now.year + 50),
          );
          if (picked != null && mounted) setState(() => _dates[key] = picked);
        },
        child: InputDecorator(
          decoration: InputDecoration(
            suffixIcon: d == null
                ? const Icon(Icons.calendar_today_outlined, size: 18)
                : IconButton(icon: const Icon(Icons.close, size: 18), tooltip: 'Kosongkan', onPressed: () => setState(() => _dates[key] = null)),
            errorText: expired ? 'Masa berlaku sudah habis' : null,
          ),
          child: Text(d == null ? 'Pilih tanggal' : DateFormat('dd/MM/yyyy').format(d),
              style: TextStyle(fontSize: 12.5, color: d == null ? AppTheme.textMuted : AppTheme.textPrimary)),
        ),
      ),
    ]);
  }
}

class _StatusCard extends StatelessWidget {
  final CustomerModel cust;
  const _StatusCard(this.cust);

  @override
  Widget build(BuildContext context) {
    final at = DateTime.tryParse(cust.verifiedAt ?? '')?.toLocal();
    final notes = (cust.verifiedNotes ?? '').trim();
    final (bg, color, icon, info) = cust.isVerified
        ? (
            const Color(0xFFF0FDF4),
            AppTheme.success,
            Icons.verified,
            'Usaha Anda sudah disetujui Admin${at == null ? '' : ' pada ${DateFormat('dd/MM/yyyy HH:mm').format(at)}'}.'
          )
        : cust.isRejected
            ? (
                const Color(0xFFFFF1F2),
                AppTheme.error,
                Icons.cancel,
                '${notes.isEmpty ? 'Data atau dokumen belum memenuhi syarat' : notes}\nPerbaiki data atau dokumen, lalu kirim ulang.'
              )
            : (
                const Color(0xFFFFFBEB),
                AppTheme.warning,
                Icons.schedule,
                notes.isEmpty ? 'Lengkapi data dan dokumen. Admin akan memeriksanya.' : notes
              );
    return Card(
      margin: EdgeInsets.zero,
      color: bg,
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Row(children: [
          Icon(icon, color: color, size: 32),
          const SizedBox(width: 12),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(cust.verificationStatus, style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: color)),
              const SizedBox(height: 2),
              Text(info, style: const TextStyle(fontSize: 12.5, color: AppTheme.textPrimary, height: 1.35)),
              const SizedBox(height: 2),
              Text('Kode pelanggan: ${cust.code}', style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
            ]),
          ),
        ]),
      ),
    );
  }
}
