import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:erp_farmasi_mobile/screens/stock/stock_dialogs.dart';
import 'package:erp_farmasi_mobile/screens/stock/barcode_input.dart';
import 'package:erp_farmasi_mobile/screens/stock/opname_count_screen.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:erp_farmasi_mobile/config/app_theme.dart';

// Dialog stok memiliki controller sendiri: menutup dialog tidak boleh memicu
// "TextEditingController was used after being disposed" maupun error layout.
Widget _host(Future<void> Function(BuildContext) onTap) => MaterialApp(
      home: Scaffold(body: Builder(builder: (c) => Center(child: ElevatedButton(onPressed: () => onTap(c), child: const Text('buka'))))),
    );

void main() {
  layarOpname();
  tinggiTombolScan();
  tinggiDenganTema();
  detailObat();
  rakDiOpname();
  testWidgets('dialog jumlah: isi lalu simpan', (t) async {
    Map<String, dynamic>? out;
    await t.pumpWidget(_host((c) async => out = await showQtyDialog(c, title: 'Obat A', unitLabel: 'TAB', allowZero: true)));
    await t.tap(find.text('buka'));
    await t.pumpAndSettle();
    await t.enterText(find.byType(TextField), '12,5');
    await t.tap(find.text('Simpan'));
    await t.pumpAndSettle();
    expect(out?['qty'], 12.5);
    expect(t.takeException(), isNull);
  });

  testWidgets('dialog jumlah: Tidak ada (0) dan batal', (t) async {
    Map<String, dynamic>? out;
    await t.pumpWidget(_host((c) async => out = await showQtyDialog(c, title: 'Obat A', unitLabel: 'TAB', allowZero: true)));
    await t.tap(find.text('buka'));
    await t.pumpAndSettle();
    await t.tap(find.text('Tidak ada (0)'));
    await t.pumpAndSettle();
    expect(out?['zero'], true);
    await t.tap(find.text('buka'));
    await t.pumpAndSettle();
    await t.tap(find.text('Batal'));
    await t.pumpAndSettle();
    expect(out, isNull);
    expect(t.takeException(), isNull);
  });

  testWidgets('dialog barcode: ketik lalu Enter', (t) async {
    String? out;
    await t.pumpWidget(_host((c) async => out = await askBarcode(c, title: 'Barcode')));
    await t.tap(find.text('buka'));
    await t.pumpAndSettle();
    await t.enterText(find.byType(TextField), '8991111000012');
    await t.testTextInput.receiveAction(TextInputAction.done);
    await t.pumpAndSettle();
    expect(out, '8991111000012');
    expect(t.takeException(), isNull);
  });

  testWidgets('dialog batch baru: tombol Lanjut mati sebelum lengkap', (t) async {
    await t.pumpWidget(_host((c) async => await showNewBatchDialog(c)));
    await t.tap(find.text('buka'));
    await t.pumpAndSettle();
    final btn = t.widget<ElevatedButton>(find.widgetWithText(ElevatedButton, 'Lanjut'));
    expect(btn.onPressed, isNull);
    await t.tap(find.text('Batal'));
    await t.pumpAndSettle();
    expect(t.takeException(), isNull);
  });

  testWidgets('pencarian obat: buka, keyboard muncul, tutup tanpa overflow', (t) async {
    await t.binding.setSurfaceSize(const Size(360, 640));
    t.view.viewInsets = const FakeViewPadding(bottom: 300);
    addTearDown(() {
      t.view.resetViewInsets();
      t.binding.setSurfaceSize(null);
    });
    await t.pumpWidget(_host((c) async => await showProductSearch(c)));
    await t.tap(find.text('buka'));
    await t.pumpAndSettle();
    expect(find.byType(TextField), findsOneWidget);
    expect(t.takeException(), isNull);
    await t.tapAt(const Offset(10, 10)); // tutup dengan ketuk di luar
    await t.pumpAndSettle();
    expect(t.takeException(), isNull);
  });
}

// Layar opname dirender dengan keyboard & layar kecil: tidak boleh ada error layout (overflow) atau controller yang sudah dibuang.
void layarOpname() {
  testWidgets('layar opname: render, ketik di kolom, tidak ada error layout', (t) async {
    SharedPreferences.setMockInitialValues({});
    await t.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => t.binding.setSurfaceSize(null));
    await t.pumpWidget(MaterialApp(home: OpnameCountScreen(sheet: const {'id': 'x', 'opname_no': 'OP/1', 'kind': 'BIASA'})));
    await t.pump(const Duration(milliseconds: 300));
    final fields = find.byType(TextField);
    expect(fields, findsWidgets);
    await t.enterText(fields.first, '8991111000012');
    await t.pump();
    expect(t.takeException(), isNull);
  });
}

void tinggiTombolScan() {
  testWidgets('tombol scan barcode setinggi kolom barcode, tanpa ikon keyboard/panah', (t) async {
    SharedPreferences.setMockInitialValues({});
    await t.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => t.binding.setSurfaceSize(null));
    await t.pumpWidget(MaterialApp(home: OpnameCountScreen(sheet: const {'id': 'x', 'opname_no': 'OP/1', 'kind': 'BIASA'})));
    await t.pump(const Duration(milliseconds: 300));
    final field = t.getRect(find.byType(TextField).first);
    final button = t.getRect(find.widgetWithIcon(ElevatedButton, Icons.qr_code_scanner_rounded).first);
    expect((field.height - button.height).abs() < 1, true, reason: 'tinggi kolom ${field.height} vs tombol ${button.height}');
        final top = find.byType(TextField).first;
    expect(find.descendant(of: top, matching: find.byIcon(Icons.keyboard_rounded)), findsNothing);
    expect(find.descendant(of: top, matching: find.byIcon(Icons.arrow_forward_rounded)), findsNothing);
    expect(t.takeException(), isNull);
  });
}

void tinggiDenganTema() {
  testWidgets('dengan tema aplikasi: tombol scan setinggi kolom (kotak border)', (t) async {
    SharedPreferences.setMockInitialValues({});
    await t.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => t.binding.setSurfaceSize(null));
    await t.pumpWidget(MaterialApp(theme: AppTheme.lightTheme, home: OpnameCountScreen(sheet: const {'id': 'x', 'opname_no': 'OP/1', 'kind': 'BIASA'})));
    await t.pump(const Duration(milliseconds: 300));
    final deco = t.getRect(find.byType(InputDecorator).first);
    final field = t.getRect(find.byType(TextField).first);
    final button = t.getRect(find.widgetWithIcon(ElevatedButton, Icons.qr_code_scanner_rounded).first);
    // ignore: avoid_print
    print('TEMA: decorator=${deco.height} field=${field.height} tombol=${button.height}x${button.width}');
    expect((deco.height - button.height).abs() < 1, true, reason: 'kotak border ${deco.height} vs tombol ${button.height}');
    expect(deco.height < 56, true, reason: 'kolom tidak boleh membengkak oleh tombol: ${deco.height}');
    expect(t.takeException(), isNull);
  });
}

void detailObat() {
  testWidgets('detail obat: scan label ED + input jumlah fisik + batch baru, tanpa overflow', (t) async {
    SharedPreferences.setMockInitialValues({});
    await t.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => t.binding.setSurfaceSize(null));
    final resolved = {
      'kind': 'BARCODE',
      'product': {'id': 'p1', 'code': 'OBT-1', 'name': 'ACARBOSE 100MG', 'rack': 'A1'},
      'scanned_unit_id': 'u1',
      'units': [
        {'unit_id': 'u1', 'name': 'TAB', 'multiplier': 1, 'is_base': true},
        {'unit_id': 'u2', 'name': 'BOX', 'multiplier': 100, 'is_base': false},
      ],
      'rows': [
        {'item_id': 'i1', 'batch_number': 'LOT1', 'expired_date': '2027-06-30T00:00:00Z', 'counted_total': 5},
        {'item_id': 'i2', 'batch_number': 'LOT2', 'expired_date': '2028-01-31T00:00:00Z', 'counted_total': 0},
      ],
    };
    await t.pumpWidget(MaterialApp(theme: AppTheme.lightTheme, home: OpnameCountScreen(sheet: const {'id': 'x', 'opname_no': 'OP/1', 'kind': 'BIASA'}, debugResolved: resolved)));
    await t.pump(const Duration(milliseconds: 300));
    expect(find.text('Input jumlah fisik'), findsOneWidget);
    expect(find.textContaining('mengganti hitungan batch ini'), findsOneWidget);
    expect(find.textContaining('Label ED'), findsWidgets);
    await t.scrollUntilVisible(find.text('Simpan'), 200, scrollable: find.byType(Scrollable).first);
    await t.tap(find.textContaining('LOT2').first);
    await t.pump();
    final qtyField = find.byWidgetPredicate((w) => w is TextField && (w.decoration?.hintText ?? '').startsWith('ketik jumlah'));
    expect(qtyField, findsOneWidget);
    await t.enterText(qtyField, '12');
    final field = t.getRect(find.descendant(of: qtyField, matching: find.byType(InputDecorator)).first);
    final btn = t.getRect(find.widgetWithText(ElevatedButton, 'Simpan'));
    expect((field.height - btn.height).abs() < 1, true, reason: 'tinggi kolom ${field.height} vs tombol ${btn.height}');
    expect(find.text('Batch baru (ketik)'), findsOneWidget);
    expect(t.takeException(), isNull);
  });
}

void rakDiOpname() {
  testWidgets('daftar opname: judul per rak, pilihan rak dengan progres, tanpa overflow', (t) async {
    SharedPreferences.setMockInitialValues({});
    await t.binding.setSurfaceSize(const Size(360, 640));
    addTearDown(() => t.binding.setSurfaceSize(null));
    Map<String, dynamic> row(String n, String rack, bool unc) => {'item_id': n, 'code': 'K-$n', 'name': 'OBAT $n', 'rack': rack, 'unit_name': 'TAB', 'unit_id': 'u', 'batch_number': 'B1', 'expired_date': '2027-01-31T00:00:00Z', 'uncounted': unc, 'counted_total': unc ? 0 : 3};
    await t.pumpWidget(MaterialApp(
      theme: AppTheme.lightTheme,
      home: OpnameCountScreen(
        sheet: const {'id': 'x', 'opname_no': 'OP/1', 'kind': 'BIASA'},
        debugList: [row('A', '2Y3', true), row('B', '2Y3', false), row('C', '2Z1', true), row('D', '', true)],
        debugRacks: const [
          {'rack': '2Y3', 'total': 36, 'counted': 12},
          {'rack': '2Z1', 'total': 10, 'counted': 0},
          {'rack': '', 'total': 4, 'counted': 0},
        ],
      ),
    ));
    await t.pump(const Duration(milliseconds: 300));
    await t.scrollUntilVisible(find.text('Rak 2Z1'), 300, scrollable: find.byType(Scrollable).first);
    expect(find.text('Rak 2Y3'), findsWidgets);
    expect(find.text('Rak 2Z1'), findsWidgets);
    expect(find.text('Tanpa rak'), findsWidgets);
    expect(find.text('Semua rak'), findsOneWidget);
    expect(t.takeException(), isNull);
  });
}
