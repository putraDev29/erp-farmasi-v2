import 'package:flutter/material.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../../config/app_theme.dart';
import '../../services/scan_feedback.dart';

/// Hasil scan terakhir yang ditampilkan besar di layar scan & kamera.
class ScanView {
  final bool ok;
  final bool complete;
  final String count; // "3/10"
  final String title;
  final String message;
  final String warning;
  const ScanView({required this.ok, this.complete = false, this.count = '', this.title = '', this.message = '', this.warning = ''});
}

/// Kamera tetap menyala: setiap label ED yang terbaca langsung dihitung satu barang.
class LabelCameraScreen extends StatefulWidget {
  final ValueNotifier<ScanView?> view;
  final Future<void> Function(String code) onCode;
  final String title;
  final String hint;
  const LabelCameraScreen({
    super.key,
    required this.view,
    required this.onCode,
    this.title = 'Scan label ED',
    this.hint = 'Satu label = satu barang. Jauhkan barang dari kamera, lalu scan barang berikutnya.',
  });

  @override
  State<LabelCameraScreen> createState() => _LabelCameraScreenState();
}

class _LabelCameraScreenState extends State<LabelCameraScreen> {
  final _controller = MobileScannerController(detectionSpeed: DetectionSpeed.normal, detectionTimeoutMs: 200);
  final _gate = LabelGate();
  bool _busy = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _onDetect(BarcodeCapture capture) async {
    final codes = capture.barcodes.map((b) => b.rawValue?.trim() ?? '').where((v) => v.isNotEmpty);
    final code = _gate.offer(codes, DateTime.now(), busy: _busy);
    if (code == null) return;
    setState(() => _busy = true);
    await widget.onCode(code);
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Colors.black,
      appBar: AppBar(
        backgroundColor: Colors.black,
        foregroundColor: Colors.white,
        title: Text(widget.title, style: const TextStyle(fontSize: 15)),
        actions: [
          IconButton(icon: const Icon(Icons.flash_on_rounded), tooltip: 'Senter', onPressed: () => _controller.toggleTorch()),
        ],
      ),
      body: Column(children: [
        Expanded(
          child: Stack(children: [
            MobileScanner(controller: _controller, onDetect: _onDetect),
            Center(
              child: Container(
                width: 280,
                height: 140,
                decoration: BoxDecoration(
                  border: Border.all(color: _busy ? AppTheme.warning : Colors.white, width: 2),
                  borderRadius: BorderRadius.circular(12),
                ),
              ),
            ),
          ]),
        ),
        SafeArea(
          top: false,
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              ValueListenableBuilder<ScanView?>(
                valueListenable: widget.view,
                builder: (_, v, __) => ScanResultPanel(view: v),
              ),
              const SizedBox(height: 8),
              Text(widget.hint, textAlign: TextAlign.center, style: const TextStyle(color: Colors.white70, fontSize: 12)),
              const SizedBox(height: 8),
              SizedBox(
                width: double.infinity,
                height: 48,
                child: OutlinedButton(
                  style: OutlinedButton.styleFrom(foregroundColor: Colors.white, side: const BorderSide(color: Colors.white54)),
                  onPressed: () => Navigator.of(context).pop(),
                  child: const Text('Tutup kamera'),
                ),
              ),
            ]),
          ),
        ),
      ]),
    );
  }
}

/// Angka besar 3/10: hijau bila berhasil, merah penuh bila salah.
class ScanResultPanel extends StatelessWidget {
  final ScanView? view;
  const ScanResultPanel({super.key, required this.view});

  @override
  Widget build(BuildContext context) {
    final v = view;
    if (v == null) {
      return _box(const Color(0xFFF1F5F9), const Row(children: [
        Icon(Icons.qr_code_scanner, color: AppTheme.textSecondary),
        SizedBox(width: 10),
        Expanded(child: Text('Scan label ED di setiap barang', style: TextStyle(fontSize: 13, color: AppTheme.textSecondary))),
      ]));
    }
    if (!v.ok) {
      return _box(AppTheme.error, Row(children: [
        const Icon(Icons.cancel, color: Colors.white, size: 34),
        const SizedBox(width: 10),
        Expanded(child: Text(v.message, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold, color: Colors.white))),
      ]));
    }
    return Column(mainAxisSize: MainAxisSize.min, children: [
      _box(v.complete ? AppTheme.success : const Color(0xFFECFDF5), Row(children: [
        ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 150),
          child: FittedBox(
            fit: BoxFit.scaleDown,
            child: Text(v.count, style: TextStyle(fontSize: 38, height: 1.1, fontWeight: FontWeight.w900, color: v.complete ? Colors.white : AppTheme.success)),
          ),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(v.title,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold, color: v.complete ? Colors.white : AppTheme.textPrimary)),
            Text(v.message, style: TextStyle(fontSize: 12, color: v.complete ? Colors.white : AppTheme.textSecondary)),
          ]),
        ),
        if (v.complete) const Icon(Icons.check_circle, color: Colors.white, size: 30),
      ])),
      if (v.warning.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(top: 6),
          child: _box(const Color(0xFFFFFBEB), Row(children: [
            const Icon(Icons.warning_amber_rounded, color: AppTheme.warning),
            const SizedBox(width: 8),
            Expanded(child: Text(v.warning, style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600, color: Color(0xFF92400E)))),
          ])),
        ),
    ]);
  }

  Widget _box(Color bg, Widget child) => Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
        decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(10)),
        child: child,
      );
}
