import 'package:erp_farmasi_mobile/services/scan_feedback.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  const a = 'ITM-1/B1/270101', b = 'ITM-1/B2/270101';
  final t0 = DateTime(2026);
  DateTime at(int ms) => t0.add(Duration(milliseconds: ms));

  test('barang yang diam di depan kamera hanya dihitung sekali', () {
    final g = LabelGate();
    var n = 0;
    for (var ms = 0; ms <= 5000; ms += 200) {
      if (g.offer([a], at(ms)) != null) n++;
    }
    expect(n, 1);
  });

  test('label sama dihitung lagi setelah barang diganti', () {
    final g = LabelGate();
    expect(g.offer([a], at(0)), a);
    expect(g.offer([a], at(200)), null);
    expect(g.offer([a], at(1200)), a);
  });

  test('batch lain menunggu jeda dan permintaan yang berjalan, tidak hilang', () {
    final g = LabelGate();
    expect(g.offer([a], at(0)), a);
    expect(g.offer([b], at(400)), null);
    expect(g.offer([b], at(1000), busy: true), null);
    expect(g.offer([b], at(1200)), b);
  });

  test('barcode pabrik diabaikan', () {
    expect(LabelGate().offer(['8991234567890'], at(0)), null);
    expect(LabelGate().offer(['8991234567890', a], at(0)), a);
  });
}
