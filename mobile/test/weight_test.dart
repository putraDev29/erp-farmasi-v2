import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:erp_farmasi_mobile/screens/driver/driver_main_screen.dart';
import 'package:erp_farmasi_mobile/widgets/weight.dart';

void main() {
  test('tulisan berat', () {
    expect(fmtWeight(750), '750 g');
    expect(fmtWeight(1250), '1,25 kg');
    expect(lineWeightText(3, 500), '1,5 kg');
    expect(lineWeightText(3, 0), 'berat belum diisi');
    expect(totalWeightText(2000, 1), '2 kg (1 item berat belum diisi)');
    expect(totalWeightText(0, 2), 'berat belum diisi');
    expect(parseKg('2,5'), 2.5);
    expect(parseKg(''), null);
    expect(parseKg('0'), null);
  });

  test('berat satu surat jalan = jumlah semua fakturnya, hasil timbang dipakai bila ada', () {
    Map row(String inv, num w, num actual) =>
        {'delivery_order_no': 'SJ1', 'invoice_no': inv, 'total_weight': w, 'weight_missing': 0, 'actual_weight': actual};
    expect(DeliveryStop.fromRows([row('A', 1000, 0), row('B', 500, 0)]).single.weightText, 'Berat 1,5 kg');
    expect(DeliveryStop.fromRows([row('A', 1000, 1600), row('B', 500, 1600)]).single.weightText, 'Berat timbang 1,6 kg');
  });

  testWidgets('isian timbang membandingkan dengan hitungan', (t) async {
    final c = TextEditingController();
    await t.pumpWidget(MaterialApp(home: Scaffold(body: WeighField(controller: c, expected: 2000, missing: 0))));
    await t.enterText(find.byType(TextField), '2,2');
    await t.pump();
    expect(find.text('Timbangan lebih 200 g dari hitungan'), findsOneWidget);
  });
}
