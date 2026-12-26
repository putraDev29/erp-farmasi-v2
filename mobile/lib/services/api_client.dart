import 'dart:async';
import 'dart:convert';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';
import 'busy.dart';

/// Server menolak sesi login (kedaluwarsa, dicabut, atau HP tidak dipakai lebih dari 24 jam).
class SessionExpiredException implements Exception {
  final String message;
  const SessionExpiredException([this.message = 'Sesi berakhir. Silakan login lagi.']);
  @override
  String toString() => message;
}

class ApiClient {
  static const String _tokenKey = 'jwt_auth_token';
  static const String _activeKey = 'last_active_ms';
  static const String _userKey = 'cached_user_json';

  /// Dipanggil sekali bila server menjawab 401 untuk permintaan yang membawa token.
  static void Function()? onUnauthorized;

  static int _lastTouch = 0;

  /// Catat bahwa aplikasi sedang dipakai. Dibatasi 1x per menit kecuali force.
  static Future<void> touchActive({bool force = false}) async {
    final now = DateTime.now().millisecondsSinceEpoch;
    if (!force && now - _lastTouch < 60000) return;
    _lastTouch = now;
    final prefs = await SharedPreferences.getInstance();
    await prefs.setInt(_activeKey, now);
  }

  /// True bila aplikasi terakhir dipakai lebih lama dari [limit]. Belum pernah dicatat = false.
  static Future<bool> idleLongerThan(Duration limit) async {
    final prefs = await SharedPreferences.getInstance();
    final last = prefs.getInt(_activeKey);
    if (last == null) return false;
    return DateTime.now().millisecondsSinceEpoch - last > limit.inMilliseconds;
  }

  static Future<void> saveCachedUser(Map<String, dynamic> json) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_userKey, jsonEncode(json));
  }

  static Future<Map<String, dynamic>?> getCachedUser() async {
    final prefs = await SharedPreferences.getInstance();
    final s = prefs.getString(_userKey);
    if (s == null || s.isEmpty) return null;
    try {
      return Map<String, dynamic>.from(jsonDecode(s) as Map);
    } catch (_) {
      return null;
    }
  }

  static Future<String?> getToken() async {
    final prefs = await SharedPreferences.getInstance();
    return prefs.getString(_tokenKey);
  }

  static Future<void> saveToken(String token) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_tokenKey, token);
  }

  static Future<void> clearToken() async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.remove(_tokenKey);
    await prefs.remove(_activeKey);
    await prefs.remove(_userKey);
    _lastTouch = 0;
  }

  static Future<Map<String, String>> _getHeaders({bool isMultipart = false}) async {
    final token = await getToken();
    final headers = <String, String>{
      'Accept': 'application/json',
      // Server membedakan aplikasi HP dan web (tiap peran punya akses web / HP sendiri)
      'X-Client': 'mobile',
    };
    if (!isMultipart) {
      headers['Content-Type'] = 'application/json';
    }
    if (token != null && token.isNotEmpty) {
      headers['Authorization'] = 'Bearer $token';
    }
    return headers;
  }

  static Future<dynamic> get(String url) async {
    final headers = await _getHeaders();
    final response = await http.get(Uri.parse(url), headers: headers);
    return _handleResponse(response);
  }

  /// Semua proses simpan lewat sini: layar dikunci, kiriman ganda dicegah, dan selalu ada batas waktu agar layar tidak terkunci terus.
  /// silent = proses latar belakang / scan beruntun (scan yang sama dua kali berarti dua barang).
  static Future<dynamic> _locked(String key, String label, Future<dynamic> Function() send, {Duration? timeout, bool silent = false, int seconds = 45}) {
    Future<dynamic> go() => timeout != null
        ? send().timeout(timeout)
        : send().timeout(Duration(seconds: seconds),
            onTimeout: () => throw Exception('Server tidak merespons. Cek dulu apakah data sudah tersimpan sebelum mencoba lagi.'));
    return silent ? go() : Busy.run(key, label, go);
  }

  static Future<dynamic> post(String url, {Map<String, dynamic>? body, Duration? timeout, bool silent = false}) =>
      _locked('POST $url ${jsonEncode(body)}', 'Memproses...', timeout: timeout, silent: silent, () async {
        final headers = await _getHeaders();
        final response = await http.post(
          Uri.parse(url),
          headers: headers,
          body: body != null ? jsonEncode(body) : null,
        );
        return _handleResponse(response);
      });

  static Future<dynamic> put(String url, {Map<String, dynamic>? body}) => _locked('PUT $url ${jsonEncode(body)}', 'Menyimpan...', () async {
        final headers = await _getHeaders();
        final response = await http.put(
          Uri.parse(url),
          headers: headers,
          body: body != null ? jsonEncode(body) : null,
        );
        return _handleResponse(response);
      });

  static Future<dynamic> delete(String url) => _locked('DELETE $url', 'Menghapus...', () async {
        final headers = await _getHeaders();
        final response = await http.delete(Uri.parse(url), headers: headers);
        return _handleResponse(response);
      });

  static Future<dynamic> uploadMultipart(
    String url, {
    required String filePath,
    required String fieldName,
    Map<String, String>? fields,
  }) =>
      _locked('UPLOAD $url $filePath ${jsonEncode(fields)}', 'Mengunggah file...', seconds: 120, () async {
        final token = await getToken();
        final request = http.MultipartRequest('POST', Uri.parse(url));
        if (token != null && token.isNotEmpty) {
          request.headers['Authorization'] = 'Bearer $token';
        }
        request.headers['Accept'] = 'application/json';
        request.headers['X-Client'] = 'mobile';
        if (fields != null) {
          request.fields.addAll(fields);
        }
        request.files.add(await http.MultipartFile.fromPath(fieldName, filePath));
        final streamedResponse = await request.send();
        final response = await http.Response.fromStream(streamedResponse);
        return _handleResponse(response);
      });

  static Future<dynamic> postFiles(String url,
          {required Map<String, String> fields, required List<String> filePaths, String fieldName = 'files', Duration? timeout}) =>
      _locked('FILES $url ${jsonEncode(fields)} $filePaths', filePaths.isEmpty ? 'Memproses...' : 'Mengunggah file...', timeout: timeout, seconds: 120,
          () async {
        final request = http.MultipartRequest('POST', Uri.parse(url))
          ..headers.addAll(await _getHeaders(isMultipart: true))
          ..fields.addAll(fields);
        for (final p in filePaths) {
          request.files.add(await http.MultipartFile.fromPath(fieldName, p));
        }
        return _handleResponse(await http.Response.fromStream(await request.send()));
      });

  static dynamic _handleResponse(http.Response response) {
    dynamic body;
    try {
      body = jsonDecode(response.body);
    } catch (_) {
      body = {'message': response.body};
    }

    if (response.statusCode >= 200 && response.statusCode < 300) {
      if (response.request?.headers.containsKey('Authorization') ?? false) touchActive();
      return body;
    } else {
      // 401 pada permintaan bertoken = sesi sudah tidak berlaku (kedaluwarsa / dicabut / HP tidak dipakai 24 jam).
      // Login yang salah juga 401, tetapi permintaannya tidak membawa token.
      if (response.statusCode == 401 && (response.request?.headers.containsKey('Authorization') ?? false)) {
        clearToken();
        onUnauthorized?.call();
        throw const SessionExpiredException();
      }
      final msg = body is Map && body['message'] != null ? body['message'] : 'Terjadi kesalahan (${response.statusCode})';
      throw Exception(msg);
    }
  }
}
