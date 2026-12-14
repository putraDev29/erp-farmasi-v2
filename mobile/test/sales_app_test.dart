import 'dart:convert';

import 'package:erp_farmasi_mobile/providers/auth_provider.dart';
import 'package:erp_farmasi_mobile/screens/sales/incentive_screen.dart';
import 'package:erp_farmasi_mobile/screens/sales/sales_main_screen.dart';
import 'package:erp_farmasi_mobile/services/checkin_place.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

// Aplikasi Sales / SPV / Manager: 4 menu bawah, satu menu Pesanan, dan dashboard berisi pencapaian.

final _order = {
  'id': 'so1', 'order_no': 'SO/1', 'customer_name': 'Apotek A', 'stage': 'SO_MASUK', 'stage_label': 'SO masuk', 'total_amount': 5000, 'item_count': 1, //
  'can_edit': true, 'sales_name': 'SEKAR',
};

final _data = <String, dynamic>{
  '/sales-app/form': {'level': 'SPV', 'has_team': true},
  '/sales-app/orders': [
    _order,
    {..._order, 'id': 'so2', 'order_no': 'SO/2', 'can_edit': false, 'sales_name': 'YOPITA'}
  ],
  '/sales-app/orders/so1': {'progress': _order, 'order': {'items': []}},
  '/sales-app/orders/so2': {
    'progress': {..._order, 'id': 'so2', 'can_edit': false},
    'order': {'items': []}
  },
  '/sales-incentive/me': {
    'period': '${DateTime.now().year}-${DateTime.now().month.toString().padLeft(2, '0')}', 'status': 'PERKIRAAN', 'month_ended': false, //
    'rep': {'name': 'WINDI', 'level': 'SALES'}, 'lines': [], 'trend': [],
    'payout': {'level': 'SALES', 'sales_amount': 9280000, 'bonus_amount': 464000, 'total_amount': 9744000},
    'goal': {
      'team': false, 'target': 580000000, 'base': 464000000, 'pct': 80, 'remaining': 116000000, 'rate': 1, 'bonus': 0, //
      'tiers': [
        {'min_pct': 60, 'rate': 1, 'bonus': 0},
        {'min_pct': 80, 'rate': 2, 'bonus': 0.1},
        {'min_pct': 100, 'rate': 2.5, 'bonus': 0.35}
      ],
      'outlet_count': 2, 'outlet_target': 3, 'outlet_names': ['Apotek A', 'Apotek B'], //
      'outlet_bonus': [
        {'count': 3, 'amount': 300000}
      ],
    },
  },
  '/dashboard/summary': {
    'mode': 'SALES', 'has_team': true, //
    'achievement': {'target': 0, 'base': 0, 'pct': 0, 'remaining': 0},
    'team_achievement': {'target': 100000000, 'base': 2974480, 'pct': 2.97, 'remaining': 97025520},
    'sales': {'amount': 5731572, 'count': 6}, 'prev_sales': {'amount': 1945062, 'count': 6}, 'orders': {'amount': 39972, 'count': 1}, //
    'receivables': {'total': 2053782, 'count': 8, 'overdue': 513610, 'overdue_count': 4}, 'customers': {'total': 7, 'active': 5}, //
    'chart': [
      for (var m = 7; m <= 12; m++) {'period': '2026-${m.toString().padLeft(2, '0')}', 'sales': m * 100000, 'paid': m * 50000}
    ],
  },
};

Future<void> _run(WidgetTester tester, Future<void> Function() body) async {
  SharedPreferences.setMockInitialValues({});
  tester.view
    ..physicalSize = const Size(720, 1520) // layar HP kecil: 360 x 760
    ..devicePixelRatio = 2;
  addTearDown(tester.view.reset);
  await http.runWithClient(() async {
    await tester.pumpWidget(ChangeNotifierProvider(create: (_) => AuthProvider(), child: const MaterialApp(home: SalesMainScreen())));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    await body();
    await tester.pumpWidget(const SizedBox()); // hentikan pembaruan berkala
  }, () => MockClient((r) async => http.Response(jsonEncode({'data': _data[r.url.path.replaceFirst('/api/v1', '')] ?? []}), 200)));
}

Future<void> _tap(WidgetTester tester, Finder f) async {
  await tester.tap(f);
  for (var i = 0; i < 4; i++) {
    await tester.pump(const Duration(milliseconds: 400));
  }
}

void main() {
  testWidgets('menu bawah 4 dan dashboard berisi pencapaian', (tester) async {
    await _run(tester, () async {
      expect(find.byType(NavigationDestination), findsNWidgets(4));
      for (final t in ['Ringkasan', 'Pencapaian', 'Tim Saya', 'Slip']) {
        expect(find.widgetWithText(Tab, t), findsOneWidget);
      }
      expect(tester.getCenter(find.widgetWithText(Tab, 'Pencapaian')).dx, lessThan(tester.getCenter(find.widgetWithText(Tab, 'Ringkasan')).dx));
      await _tap(tester, find.widgetWithText(Tab, 'Ringkasan'));
      expect(find.text('Pencapaian tim (termasuk saya)'), findsOneWidget);
      expect(find.textContaining('2,97%'), findsOneWidget);
    });
  });

  testWidgets('pencapaian: target, kurang berapa, level, dan outlet baru', (tester) async {
    await _run(tester, () async {
      expect(find.text('Rp 116.000.000'), findsOneWidget); // kurang
      expect(find.text('2/3'), findsOneWidget);
      expect(find.textContaining('1 outlet lagi dapat bonus Rp 300.000'), findsOneWidget);
      expect(find.text('Level Perunggu'), findsOneWidget); // tepat 80% belum naik ke level berikutnya
      for (final t in ['Menuju level Perak', '2% + 0,1%']) {
        await tester.dragUntilVisible(find.text(t), find.byType(ListView).first, const Offset(0, -150));
        expect(find.text(t), findsOneWidget);
      }
    });
  });

  testWidgets('satu menu Pesanan; pesanan orang lain hanya bisa dilihat', (tester) async {
    await _run(tester, () async {
      await _tap(tester, find.descendant(of: find.byType(NavigationBar), matching: find.text('Pesanan')));
      for (final t in ['Pesanan', 'Penjualan', 'Antar', 'Retur']) {
        expect(find.widgetWithText(Tab, t), findsOneWidget);
      }
      expect(find.text('Buat Pesanan'), findsOneWidget);
      await _tap(tester, find.textContaining('SO/1'));
      expect(find.byTooltip('Ubah pesanan'), findsOneWidget);
      await _tap(tester, find.byType(BackButton));
      await _tap(tester, find.textContaining('SO/2'));
      expect(find.byTooltip('Ubah pesanan'), findsNothing);
      expect(find.byTooltip('Hapus pesanan'), findsNothing);
    });
  });

  testWidgets('menu Pelanggan dan Akun tampil tanpa galat', (tester) async {
    await _run(tester, () async {
      await _tap(tester, find.descendant(of: find.byType(NavigationBar), matching: find.text('Pelanggan')));
      expect(find.byType(SalesCustomersList), findsOneWidget);
      await _tap(tester, find.widgetWithText(Tab, 'Pembayaran'));
      expect(find.byType(SalesPaymentsList), findsOneWidget);
      await _tap(tester, find.text('Akun'));
      expect(find.textContaining('SPV Sales'), findsWidgets);
    });
  });

  testWidgets('check-in: alamat kunjungan tampil, dan tanpa GPS tetap bisa disimpan', (tester) async {
    tester.binding.defaultBinaryMessenger
        .setMockMethodCallHandler(const MethodChannel('flutter.baseflow.com/geolocator'), (call) async => false); // GPS mati
    _data['/sales-incentive/me/customers'] = [
      {'id': 'c1', 'name': 'Apotek A', 'code': 'P1', 'city': 'Solo', 'address': 'Jl. A', 'last_visit_place': 'Jl. Slamet Riyadi 1, Solo'}
    ];
    _data['/customers/c1'] = {'id': 'c1', 'name': 'Apotek A'};
    _data['/sales-incentive/me/visits'] = [
      {'visited_at': '2026-12-14T03:00:00Z', 'sales_name': 'YOPITA', 'note': '', 'latitude': -7.56, 'longitude': 110.82, 'address': 'Jl. Slamet Riyadi 1, Solo'},
      {'visited_at': '2026-12-13T03:00:00Z', 'sales_name': 'YOPITA', 'note': '', 'latitude': null, 'longitude': null, 'address': ''},
    ];
    await _run(tester, () async {
      await _tap(tester, find.descendant(of: find.byType(NavigationBar), matching: find.text('Pelanggan')));
      expect(find.text('Check-in di Jl. Slamet Riyadi 1, Solo'), findsOneWidget);
      await _tap(tester, find.text('Apotek A'));
      expect(find.text('Jl. Slamet Riyadi 1, Solo'), findsOneWidget);
      expect(find.text('Tanpa lokasi'), findsOneWidget);
      await _tap(tester, find.text('Check-in kunjungan'));
      expect(find.textContaining('(GPS) di HP ini mati'), findsOneWidget);
      expect(find.text('Coba lagi'), findsOneWidget);
      await _tap(tester, find.text('Check-in tanpa lokasi'));
      expect(find.byType(AlertDialog), findsNothing);
    });
  });

  test('alamat check-in: bagian kosong dan berulang dilewati', () {
    expect(CheckInPlace.joinAddress(['Jl. Slamet Riyadi 1, Solo', '', null, 'Solo', 'Jawa Tengah', '57141']), 'Jl. Slamet Riyadi 1, Solo, Jawa Tengah, 57141');
    expect(CheckInPlace.joinAddress(['Jl. Maluku No.12, Kec. Banjarsari, Kota Surakarta', 'Kecamatan Banjarsari']), 'Jl. Maluku No.12, Kec. Banjarsari, Kota Surakarta');
  });
}
