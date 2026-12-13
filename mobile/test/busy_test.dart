import 'dart:async';
import 'package:erp_farmasi_mobile/services/api_client.dart';
import 'package:erp_farmasi_mobile/services/busy.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  late int hits;
  late Completer<http.Response> reply;
  setUp(() {
    SharedPreferences.setMockInitialValues({});
    hits = 0;
  });
  final client = MockClient((_) {
    hits++;
    return reply.future;
  });
  Future<dynamic> send({bool silent = false, int qty = 1}) =>
      http.runWithClient(() => ApiClient.post('http://x/simpan', body: {'qty': qty}, silent: silent), () => client);

  testWidgets('ketuk berkali-kali hanya mengirim sekali, layar & tombol kembali terkunci', (t) async {
    reply = Completer();
    final guard = BusyBackGuard();
    var other = 0;
    await t.pumpWidget(MaterialApp(
      builder: (_, c) => BusyOverlay(child: c!),
      home: Column(children: [
        ElevatedButton(onPressed: () => send(), child: const Text('Simpan')),
        ElevatedButton(onPressed: () => other++, child: const Text('Lain')),
      ]),
    ));
    final at = t.getCenter(find.text('Simpan')), lain = t.getCenter(find.text('Lain'));
    await t.tapAt(at); // dua ketukan sebelum layar sempat digambar ulang
    await t.tapAt(at);
    await t.pump();
    expect(find.text('Memproses...'), findsOneWidget);
    await t.tapAt(at);
    await t.tapAt(lain);
    await t.pump(const Duration(milliseconds: 50));
    expect(hits, 1);
    expect(other, 0);
    expect(await guard.didPopRoute(), true);

    reply.complete(http.Response('{"message":"ok"}', 200));
    await t.pump();
    await t.tapAt(lain); // masih ditahan sesaat setelah selesai
    expect(other, 0);
    await t.pump(const Duration(milliseconds: 600));
    expect(find.text('Memproses...'), findsNothing);
    expect(await guard.didPopRoute(), false);
    await t.tapAt(lain);
    expect(other, 1);
  });

  testWidgets('gagal & tidak ada jawaban: kunci dilepas', (t) async {
    reply = Completer();
    await t.pumpWidget(MaterialApp(builder: (_, c) => BusyOverlay(child: c!), home: const SizedBox()));
    Object? err;
    unawaited(send().catchError((e) => err = e));
    await t.pump(const Duration(seconds: 46));
    expect('$err', contains('Server tidak merespons'));
    await t.pump(const Duration(seconds: 1));
    expect(Busy.label.value, isNull);

    reply = Completer();
    unawaited(send().catchError((e) => err = e));
    await t.pump();
    reply.complete(http.Response('{"message":"stok kurang"}', 400));
    await t.pump(const Duration(milliseconds: 10));
    expect('$err', contains('stok kurang'));
    await t.pump(const Duration(seconds: 1));
    expect(Busy.label.value, isNull);
  });

  testWidgets('scan beruntun: tidak mengunci & scan yang sama tetap dihitung', (t) async {
    reply = Completer();
    unawaited(send(silent: true));
    unawaited(send(silent: true));
    await t.pump();
    expect(Busy.label.value, isNull);
    expect(hits, 2);
    reply.complete(http.Response('{}', 200));
    await t.pump();
  });
}
