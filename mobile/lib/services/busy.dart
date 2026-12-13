import 'dart:async';
import 'package:flutter/material.dart';
import '../config/app_theme.dart';

/// Pengunci layar saat proses simpan/unggah berjalan. Dipakai otomatis oleh ApiClient (post, put, delete, unggah),
/// jadi layar tidak perlu mengaturnya sendiri. Memuat data (get) dan scan beruntun tidak mengunci layar.
class Busy {
  Busy._();

  /// Teks proses yang sedang berjalan; null = layar bebas.
  static final ValueNotifier<String?> label = ValueNotifier(null);

  static const _linger = Duration(milliseconds: 350); // menutup celah antar proses beruntun & saat layar berpindah
  static const _minShow = Duration(milliseconds: 450);
  static int _running = 0;
  static DateTime _since = DateTime.now();
  static Timer? _timer;
  static final Map<String, Future<dynamic>> _inFlight = {};

  /// Permintaan dengan [key] sama yang belum selesai tidak dikirim lagi; pemanggil kedua menerima hasil yang pertama.
  static Future<dynamic> run(String key, String text, Future<dynamic> Function() send) {
    final same = _inFlight[key];
    if (same != null) return same;
    _timer?.cancel();
    if (label.value == null) _since = DateTime.now();
    _running++;
    label.value = text;
    final f = Future.sync(send).whenComplete(() {
      _inFlight.remove(key);
      _release();
    });
    _inFlight[key] = f;
    return f;
  }

  static void _release() {
    if (--_running > 0) return;
    final left = _minShow - DateTime.now().difference(_since);
    _timer?.cancel();
    _timer = Timer(left > _linger ? left : _linger, () => label.value = null);
  }
}

/// Menahan tombol kembali HP selama proses berjalan. Harus didaftarkan sebelum runApp agar dipanggil lebih dulu.
class BusyBackGuard with WidgetsBindingObserver {
  @override
  Future<bool> didPopRoute() async => Busy.label.value != null;
}

/// Layar tunggu di atas semua halaman & dialog (dipasang di MaterialApp.builder).
class BusyOverlay extends StatelessWidget {
  final Widget child;
  const BusyOverlay({super.key, required this.child});

  @override
  Widget build(BuildContext context) => Stack(children: [
        child,
        ValueListenableBuilder<String?>(
          valueListenable: Busy.label,
          builder: (_, text, __) => text == null
              ? const SizedBox.shrink()
              : Positioned.fill(
                  child: Stack(children: [
                    const ModalBarrier(dismissible: false, color: Color(0x66000000)),
                    Center(
                      child: Material(
                        color: Colors.white,
                        elevation: 8,
                        borderRadius: BorderRadius.circular(12),
                        child: Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 20),
                          child: Row(mainAxisSize: MainAxisSize.min, children: [
                            const SizedBox(width: 28, height: 28, child: CircularProgressIndicator(strokeWidth: 3, color: AppTheme.primaryDark)),
                            const SizedBox(width: 16),
                            Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
                              Text(text, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600, color: AppTheme.textPrimary)),
                              const SizedBox(height: 2),
                              const Text('Mohon tunggu sampai selesai', style: TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
                            ]),
                          ]),
                        ),
                      ),
                    ),
                  ]),
                ),
        ),
      ]);
}
