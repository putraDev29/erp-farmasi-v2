import 'package:flutter/material.dart';
import '../../config/app_theme.dart';
import '../../services/scan_feedback.dart';
import '../../services/stock_app_service.dart';
import 'barcode_input.dart';
import 'stock_toast.dart';

/// Checker / Admin: periksa usulan barcode dengan men-scan ulang barang fisiknya.
/// Barcode hasil scan harus sama dengan usulan; baru bisa disetujui. Pengusul tidak boleh menyetujui usulannya sendiri (server).
class BarcodeVerifyScreen extends StatefulWidget {
  const BarcodeVerifyScreen({super.key});

  @override
  State<BarcodeVerifyScreen> createState() => _BarcodeVerifyScreenState();
}

class _BarcodeVerifyScreenState extends State<BarcodeVerifyScreen> {
  List<Map<String, dynamic>> _rows = [];
  bool _loading = true;
  String _msg = '';
  bool _ok = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final r = await StockAppService.claims();
      if (!mounted) return;
      setState(() {
        _rows = r;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _msg = e.toString().replaceFirst('Exception: ', '');
        _ok = false;
      });
    }
  }

  Future<void> _check(Map<String, dynamic> c) async {
    final scanned = await askBarcode(context, title: '${c['product_name']}', subtitle: 'Scan atau ketik barcode yang tertera di barang fisik (${c['unit_name']}).', okLabel: 'Cocokkan');
    if (scanned == null || !mounted) return;
    if (scanned.trim().toUpperCase() != '${c['barcode']}'.trim().toUpperCase()) {
      ScanFeedback.error();
      stockToast(context, 'Barcode di barang ($scanned) tidak sama dengan usulan', ok: false);
      setState(() {
        _msg = 'Barcode di barang ($scanned) TIDAK sama dengan usulan (${c['barcode']}). Jangan disetujui.';
        _ok = false;
      });
      return;
    }
    if (!mounted) return;
    final approve = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Barcode cocok'),
        content: Text('${c['barcode']}\n= ${c['product_name']} (${c['unit_name']})\n\nNama dan satuan di barang sudah benar?'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, null), child: const Text('Tutup')),
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Salah', style: TextStyle(color: AppTheme.error))),
          ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Benar')),
        ],
      ),
    );
    if (approve == null || !mounted) return;
    try {
      final m = await StockAppService.verify('${c['id']}', approve);
      ScanFeedback.ok();
      stockToast(context, m, ok: true);
      setState(() {
        _msg = m;
        _ok = true;
      });
      _load();
    } catch (e) {
      ScanFeedback.error();
      stockToast(context, e.toString().replaceFirst('Exception: ', ''), ok: false);
      setState(() {
        _msg = e.toString().replaceFirst('Exception: ', '');
        _ok = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(title: const Text('Verifikasi Barcode'), backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle, foregroundColor: AppTheme.textPrimary, elevation: 0, actions: [
        IconButton(icon: const Icon(Icons.refresh_rounded), onPressed: _load),
      ]),
      body: Column(children: [
        if (_msg.isNotEmpty)
          Container(
            width: double.infinity,
            color: _ok ? const Color(0xFFDCFCE7) : const Color(0xFFFFE4E6),
            padding: const EdgeInsets.all(10),
            child: Text(_msg, style: TextStyle(fontSize: 13, color: _ok ? AppTheme.success : AppTheme.error, fontWeight: FontWeight.w600)),
          ),
        Expanded(
          child: _loading
              ? const Center(child: CircularProgressIndicator())
              : _rows.isEmpty
                  ? const Center(child: Text('Tidak ada usulan yang menunggu.'))
                  : ListView.separated(
                      itemCount: _rows.length,
                      separatorBuilder: (_, __) => const Divider(height: 1),
                      itemBuilder: (_, i) {
                        final c = _rows[i];
                        return ListTile(
                          tileColor: Colors.white,
                          title: Text('${c['product_name']}', style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
                          subtitle: Text('${c['unit_name']} • ${c['barcode']}\nDiusulkan ${c['set_by']}', style: const TextStyle(fontSize: 12)),
                          isThreeLine: true,
                          trailing: const Icon(Icons.qr_code_scanner_rounded, color: AppTheme.primaryDark),
                          onTap: () => _check(c),
                        );
                      },
                    ),
        ),
      ]),
    );
  }
}
