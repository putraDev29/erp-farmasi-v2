import 'package:flutter/widgets.dart' show Locale;
import 'package:geocoding/geocoding.dart';
import 'package:geolocator/geolocator.dart';

/// Lokasi HP saat check-in kunjungan. Alamat kosong = HP tidak bisa mencari nama jalannya (mis. internet lambat); titik petanya tetap ada.
class CheckInPlace {
  final double latitude, longitude, accuracy;
  final String address;
  const CheckInPlace({required this.latitude, required this.longitude, this.accuracy = 0, this.address = ''});

  Map<String, dynamic> toJson() => {'latitude': latitude, 'longitude': longitude, 'accuracy': accuracy, 'address': address};

  /// Posisi HP sekarang beserta alamatnya. Gagal = [PlaceError] dengan pesan siap tampil.
  static Future<CheckInPlace> current() async {
    final Position p;
    try {
      if (!await Geolocator.isLocationServiceEnabled()) {
        throw const PlaceError('Lokasi (GPS) di HP ini mati. Nyalakan dulu, lalu tekan Coba lagi.', Geolocator.openLocationSettings);
      }
      var izin = await Geolocator.checkPermission();
      if (izin == LocationPermission.denied) izin = await Geolocator.requestPermission();
      if (izin == LocationPermission.deniedForever) {
        throw const PlaceError('Izin lokasi ditolak. Izinkan lokasi di pengaturan aplikasi, lalu tekan Coba lagi.', Geolocator.openAppSettings);
      }
      if (izin == LocationPermission.denied) throw const PlaceError('Izin lokasi belum diberikan.');
      p = await Geolocator.getCurrentPosition(
          locationSettings: const LocationSettings(accuracy: LocationAccuracy.high, timeLimit: Duration(seconds: 20)));
    } on LocationServiceDisabledException {
      throw const PlaceError('Akurasi lokasi belum diaktifkan. Tekan Coba lagi, lalu pilih Aktifkan.');
    } on PlaceError {
      rethrow;
    } catch (_) {
      throw const PlaceError('Lokasi belum ditemukan. Coba di dekat jendela atau di luar ruangan.');
    }
    return CheckInPlace(latitude: p.latitude, longitude: p.longitude, accuracy: p.accuracy, address: await _address(p));
  }

  static Future<String> _address(Position p) async {
    try {
      final list = await Geocoding(locale: const Locale('id', 'ID'))
          .placemarkFromCoordinates(p.latitude, p.longitude)
          .timeout(const Duration(seconds: 8));
      if (list.isEmpty) return '';
      final m = list.first;
      return joinAddress([m.street, m.subLocality, m.locality, m.subAdministrativeArea, m.administrativeArea, m.postalCode]);
    } catch (_) {
      return '';
    }
  }

  /// Gabung bagian alamat; bagian kosong atau yang sudah tertulis di depannya dilewati.
  static String joinAddress(List<String?> parts) {
    final out = <String>[];
    for (final s in parts.map((e) => (e ?? '').trim())) {
      final inti = s.toLowerCase().replaceFirst(RegExp(r'^(kecamatan|kec\.|kabupaten|kab\.|kota|kelurahan|desa) '), ''); // 'Kec. X' = 'Kecamatan X'
      if (s.isNotEmpty && !out.any((o) => o.toLowerCase().contains(inti))) out.add(s);
    }
    return out.join(', ');
  }
}

class PlaceError implements Exception {
  final String message;
  final Future<bool> Function()? openSettings;
  const PlaceError(this.message, [this.openSettings]);

  @override
  String toString() => message;
}
