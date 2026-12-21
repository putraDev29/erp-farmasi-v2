import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:erp_farmasi_mobile/config/app_theme.dart';
import 'package:erp_farmasi_mobile/screens/stock/barcode_register_screen.dart';
import 'package:erp_farmasi_mobile/screens/stock/barcode_verify_screen.dart';
import 'package:erp_farmasi_mobile/screens/stock/opname_count_screen.dart';
import 'package:erp_farmasi_mobile/screens/stock/opname_list_screen.dart';
import 'package:shared_preferences/shared_preferences.dart';

// Judul AppBar harus terbaca: warnanya tidak boleh sama dengan latar header.
// Penyebab lama: tema memberi judul warna putih dan itu mengalahkan foregroundColor, jadi judul di header putih tidak terlihat.
Color _titleColor(WidgetTester t, String text) => DefaultTextStyle.of(t.element(find.text(text).first)).style.color ?? Colors.black;

Future<void> _tampil(WidgetTester t, Widget w) async {
  SharedPreferences.setMockInitialValues({});
  await t.binding.setSurfaceSize(const Size(360, 640));
  addTearDown(() => t.binding.setSurfaceSize(null));
  await t.pumpWidget(MaterialApp(theme: AppTheme.lightTheme, home: w));
  await t.pump(const Duration(milliseconds: 300));
}

void main() {
  testWidgets('Stock Opname (daftar lembar): judul terlihat di header', (t) async {
    await _tampil(t, const OpnameListScreen());
    expect(find.text('Stock Opname'), findsWidgets);
    expect(_titleColor(t, 'Stock Opname') == Colors.white, false, reason: 'judul putih di header putih');
  });

  testWidgets('Daftar Barcode: judul terlihat di header', (t) async {
    await _tampil(t, const BarcodeRegisterScreen());
    expect(_titleColor(t, 'Daftar Barcode') == Colors.white, false);
  });

  testWidgets('Verifikasi Barcode: judul terlihat di header', (t) async {
    await _tampil(t, const BarcodeVerifyScreen());
    expect(_titleColor(t, 'Verifikasi Barcode') == Colors.white, false);
  });

  testWidgets('Lembar opname: nomor lembar di header terlihat', (t) async {
    await _tampil(t, const OpnameCountScreen(sheet: {'id': 'x', 'opname_no': 'OP/2026/12/00002', 'kind': 'BIASA'}));
    expect(_titleColor(t, 'OP/2026/12/00002') == Colors.white, false);
  });

  testWidgets('AppBar bawaan tema (hijau): judul tetap putih', (t) async {
    await _tampil(t, Scaffold(appBar: AppBar(title: const Text('Judul Hijau'))));
    expect(_titleColor(t, 'Judul Hijau'), Colors.white);
  });
}
