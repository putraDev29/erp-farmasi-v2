import 'package:flutter/material.dart';
import '../../config/app_theme.dart';
import '../../services/scan_feedback.dart';
import '../../services/stock_app_service.dart';
import 'barcode_input.dart';
import 'stock_toast.dart';

/// Daftar barcode pabrik. Alurnya: PILIH OBAT dulu, lalu scan (atau ketik) barcode di kemasannya.
/// Barcode baru berstatus MENUNGGU sampai orang kedua men-scan hal yang sama atau checker menyetujui.
/// Tombol "Cek barcode" hanya untuk memeriksa sebuah barcode sudah milik obat apa (tanpa mengubah apa pun).
class BarcodeRegisterScreen extends StatefulWidget {
  /// Dari opname: barcode yang baru discan dan belum dikenal.
  final String? initialBarcode;
  final bool fromOpname;
  const BarcodeRegisterScreen({super.key, this.initialBarcode, this.fromOpname = false});

  @override
  State<BarcodeRegisterScreen> createState() => _BarcodeRegisterScreenState();
}

class _BarcodeRegisterScreenState extends State<BarcodeRegisterScreen> {
  final _search = TextEditingController();
  List<Map<String, dynamic>> _rows = [];
  int _totalMissing = 0;
  bool _loading = true;
  String _status = 'BELUM'; // BELUM | SUDAH | SEMUA
  String? _pending; // barcode yang sudah discan dan menunggu dipasangkan ke obat
  String _msg = '';
  bool _msgOk = true;

  @override
  void initState() {
    super.initState();
    _pending = widget.initialBarcode;
    _load();
  }

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final r = await StockAppService.missing(q: _search.text.trim(), status: _status);
      if (!mounted) return;
      setState(() {
        _rows = r.rows;
        _totalMissing = r.total;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _msg = e.toString().replaceFirst('Exception: ', '');
        _msgOk = false;
      });
    }
  }

  void _say(String m, bool ok) {
    ok ? ScanFeedback.ok() : ScanFeedback.error();
    stockToast(context, m, ok: ok);
    setState(() {
      _msg = m;
      _msgOk = ok;
    });
  }

  /// "Cek barcode": barcode ini milik obat apa? Bila belum terdaftar, simpan untuk dipasangkan ke obat yang dipilih berikutnya.
  Future<void> _check() async {
    final code = await askBarcode(context, title: 'Cek barcode', subtitle: 'Scan atau ketik barcode untuk melihat milik obat apa.', okLabel: 'Cek');
    if (code == null || !mounted) return;
    try {
      final r = await StockAppService.lookup(code);
      final st = r['status'];
      if (st == 'AKTIF') {
        final t = Map<String, dynamic>.from(r['target'] ?? {});
        _say('Barcode $code milik: ${t['ProductName']} (${t['UnitName']}).', true);
      } else {
        setState(() => _pending = code);
        _say(st == 'MENUNGGU' ? 'Barcode $code sudah diusulkan. Pilih obat yang sama untuk mengonfirmasi.' : 'Barcode $code belum terdaftar. Pilih obatnya di daftar.', true);
      }
    } catch (e) {
      _say(e.toString().replaceFirst('Exception: ', ''), false);
    }
  }

  Future<void> _pick(Map<String, dynamic> row) async {
    if (row['has_barcode'] == true) {
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('Sudah punya barcode'),
          content: Text('${row['name']} (${row['unit_name']})\n\nBarcode: ${row['barcode']}\n\nBarcode yang sudah aktif hanya bisa diubah Admin di Master Item.'),
          actions: [TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Tutup'))],
        ),
      );
      return;
    }
    final code = _pending ??
        await askBarcode(context,
            title: '${row['name']}',
            subtitle: 'Satuan ${row['unit_name']}. Scan atau ketik barcode yang tertera di kemasan ${row['unit_name']} ini.',
            okLabel: 'Lanjut');
    if (code == null || !mounted) return;
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Pasang barcode ini?'),
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(code, style: const TextStyle(fontSize: 18, fontWeight: FontWeight.bold, letterSpacing: 1)),
          const SizedBox(height: 10),
          const Text('akan dipasang ke:', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
          Text('${row['name']}', style: const TextStyle(fontWeight: FontWeight.w700)),
          Text('Satuan ${row['unit_name']}${(row['multiplier'] as num) > 1 ? ' (isi ${(row['multiplier'] as num).toStringAsFixed(0)})' : ''}'),
          const SizedBox(height: 8),
          const Text('Pastikan nama dan satuan sama dengan barang di tangan Anda.', style: TextStyle(fontSize: 12, color: AppTheme.warning)),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Ya, pasang')),
        ],
      ),
    );
    if (ok != true || !mounted) return;
    try {
      final m = await StockAppService.assign(barcode: code, productId: row['product_id'], unitId: row['unit_id'], fromOpname: widget.fromOpname);
      _pending = null;
      _say(m, true);
      if (widget.fromOpname && mounted) {
        Navigator.pop(context, true);
        return;
      }
      // Berhasil: pindah otomatis ke tab "Sudah ada barcode" dan tampilkan obat yang baru dipasang
      setState(() {
        _status = 'SUDAH';
        _search.text = '${row['code']}';
      });
      _load();
    } catch (e) {
      _say(e.toString().replaceFirst('Exception: ', ''), false);
    }
  }

  Widget _chip(String value, String label) => ChoiceChip(
        label: Text(label, style: const TextStyle(fontSize: 12)),
        selected: _status == value,
        onSelected: (_) {
          setState(() => _status = value);
          _load();
        },
      );

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(title: const Text('Daftar Barcode'), backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle, foregroundColor: AppTheme.textPrimary, elevation: 0),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: _check,
        icon: const Icon(Icons.manage_search_rounded),
        label: const Text('Cek barcode'),
        backgroundColor: AppTheme.secondary,
        foregroundColor: Colors.white,
      ),
      body: Column(children: [
        if (_pending != null)
          Container(
            width: double.infinity,
            color: AppTheme.primaryLight,
            padding: const EdgeInsets.all(12),
            child: Row(children: [
              const Icon(Icons.qr_code_2_rounded, color: AppTheme.primaryDark),
              const SizedBox(width: 8),
              Expanded(child: Text('Barcode $_pending\nPilih obat pemiliknya di bawah.', style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13))),
              TextButton(onPressed: () => setState(() => _pending = null), child: const Text('Batal')),
            ]),
          ),
        if (_msg.isNotEmpty)
          Container(
            width: double.infinity,
            color: _msgOk ? const Color(0xFFDCFCE7) : const Color(0xFFFFE4E6),
            padding: const EdgeInsets.all(10),
            child: Text(_msg, style: TextStyle(fontSize: 13, color: _msgOk ? AppTheme.success : AppTheme.error, fontWeight: FontWeight.w600)),
          ),
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 10, 12, 4),
          child: TextField(
            controller: _search,
            textInputAction: TextInputAction.search,
            onSubmitted: (_) => _load(),
            decoration: InputDecoration(
              hintText: 'Cari nama / kode obat',
              prefixIcon: const Icon(Icons.search),
              suffixIcon: IconButton(icon: const Icon(Icons.arrow_forward_rounded), onPressed: _load),
              isDense: true,
              filled: true,
              fillColor: Colors.white,
              border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
            ),
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12),
          child: Wrap(spacing: 8, children: [_chip('BELUM', 'Belum ada barcode'), _chip('SUDAH', 'Sudah ada barcode'), _chip('SEMUA', 'Semua')]),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 4),
          child: Align(alignment: Alignment.centerLeft, child: Text('Seluruhnya belum punya barcode: $_totalMissing satuan', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary))),
        ),
        Expanded(
          child: _loading
              ? const Center(child: CircularProgressIndicator())
              : _rows.isEmpty
                  ? const Center(child: Text('Tidak ada obat yang cocok.'))
                  : ListView.separated(
                      padding: const EdgeInsets.only(bottom: 90),
                      itemCount: _rows.length,
                      separatorBuilder: (_, __) => const Divider(height: 1),
                      itemBuilder: (_, i) {
                        final r = _rows[i];
                        final has = r['has_barcode'] == true;
                        final pending = (r['pending'] as num?)?.toInt() ?? 0;
                        final rack = (r['rack'] ?? '').toString();
                        return ListTile(
                          tileColor: Colors.white,
                          title: Text('${r['name']}', style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
                          subtitle: Text('${r['code']} • ${r['unit_name']}${rack.isNotEmpty ? ' • Rak $rack' : ''}${has ? '\nBarcode: ${r['barcode']}' : ''}', style: const TextStyle(fontSize: 12)),
                          isThreeLine: has,
                          trailing: Column(mainAxisAlignment: MainAxisAlignment.center, crossAxisAlignment: CrossAxisAlignment.end, children: [
                            Container(
                              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                              decoration: BoxDecoration(color: has ? const Color(0xFFDCFCE7) : const Color(0xFFFFEDD5), borderRadius: BorderRadius.circular(10)),
                              child: Text(has ? 'Ada barcode' : 'Belum ada', style: TextStyle(fontSize: 11, fontWeight: FontWeight.w700, color: has ? AppTheme.success : AppTheme.warning)),
                            ),
                            if (!has && pending > 0)
                              Padding(padding: const EdgeInsets.only(top: 3), child: Text(r['mine'] == true ? 'Usulan Anda' : 'Ada usulan', style: const TextStyle(fontSize: 10, color: AppTheme.textSecondary))),
                          ]),
                          onTap: () => _pick(r),
                        );
                      },
                    ),
        ),
      ]),
    );
  }
}
