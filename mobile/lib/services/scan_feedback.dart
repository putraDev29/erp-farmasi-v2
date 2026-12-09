import 'package:flutter/services.dart';

/// Bunyi & getar hasil scan: berhasil = pendek, item lengkap = dua kali, salah = panjang.
class ScanFeedback {
  static const _ch = MethodChannel('erp/alarm');

  static void ok({bool complete = false}) {
    complete ? HapticFeedback.mediumImpact() : HapticFeedback.lightImpact();
    _tone(complete ? 'tone_complete' : 'tone_ok', SystemSoundType.click);
  }

  static void error() {
    HapticFeedback.vibrate();
    _tone('tone_error', SystemSoundType.alert);
  }

  static void _tone(String method, SystemSoundType fallback) {
    _ch.invokeMethod(method).catchError((_) => SystemSound.play(fallback));
  }
}

/// Mencegah satu barang terhitung dua kali oleh kamera yang terus menyala: label yang sudah dihitung
/// baru bisa dihitung lagi setelah hilang dari kamera, dan antar hitungan ada jeda minimal.
class LabelGate {
  static const gone = Duration(milliseconds: 800);
  static const pause = Duration(seconds: 1);

  final Map<String, DateTime> _seen = {};
  final Set<String> _counted = {};
  DateTime? _next;

  static bool isLabel(String v) => '/'.allMatches(v).length >= 2;

  /// Dipanggil untuk setiap tangkapan kamera. Mengembalikan label yang boleh dihitung, atau null.
  String? offer(Iterable<String> codes, DateTime now, {bool busy = false}) {
    final labels = codes.where(isLabel).toList();
    for (final c in labels) {
      final last = _seen[c];
      if (last == null || now.difference(last) >= gone) _counted.remove(c);
      _seen[c] = now;
    }
    if (busy || (_next != null && now.isBefore(_next!))) return null;
    for (final c in labels) {
      if (_counted.add(c)) {
        _next = now.add(pause);
        return c;
      }
    }
    return null;
  }
}
