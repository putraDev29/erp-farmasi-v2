import 'dart:io';
import 'package:flutter_test/flutter_test.dart';

// Aturan tampilan: setiap AppBar di aplikasi HP wajib punya judul (title) di samping tombol kembali.
// Tes ini membaca kode layar dan gagal bila ada AppBar tanpa title, supaya halaman baru tidak lupa judulnya.
void main() {
  test('semua AppBar punya title', () {
    final tanpaTitle = <String>[];
    for (final f in Directory('lib/screens').listSync(recursive: true).whereType<File>().where((f) => f.path.endsWith('.dart'))) {
      final s = f.readAsStringSync();
      for (final m in RegExp(r'\b(?:Sliver)?AppBar\(').allMatches(s)) {
        var i = m.end, d = 1;
        while (i < s.length && d > 0) {
          if (s[i] == '(') d++;
          if (s[i] == ')') d--;
          i++;
        }
        if (!RegExp(r'\btitle:').hasMatch(s.substring(m.start, i))) {
          tanpaTitle.add('${f.path}:${s.substring(0, m.start).split('\n').length}');
        }
      }
    }
    expect(tanpaTitle, isEmpty, reason: 'AppBar tanpa title: $tanpaTitle');
  });

  test('AppBar berlatar putih wajib titleTextStyle gelap (judul tidak boleh putih di atas putih)', () {
    final salah = <String>[];
    for (final f in Directory('lib/screens').listSync(recursive: true).whereType<File>().where((f) => f.path.endsWith('.dart'))) {
      final s = f.readAsStringSync();
      for (final m in RegExp(r'\bAppBar\(').allMatches(s)) {
        var i = m.end, d = 1;
        while (i < s.length && d > 0) {
          if (s[i] == '(') d++;
          if (s[i] == ')') d--;
          i++;
        }
        final blk = s.substring(m.start, i);
        if (RegExp(r'backgroundColor:\s*Colors\.white\b').hasMatch(blk) && !blk.contains('titleTextStyle:')) {
          salah.add('${f.path}:${s.substring(0, m.start).split('\n').length}');
        }
      }
    }
    expect(salah, isEmpty, reason: 'AppBar putih tanpa titleTextStyle: $salah');
  });

  test('judul AppBar tidak ditengah (di samping tombol kembali)', () {
    final tema = File('lib/config/app_theme.dart').readAsStringSync();
    expect(tema.contains('centerTitle: false'), true);
    for (final f in Directory('lib/screens').listSync(recursive: true).whereType<File>().where((f) => f.path.endsWith('.dart'))) {
      expect(f.readAsStringSync().contains('centerTitle: true'), false, reason: '${f.path} menengahkan judul');
    }
  });
}
