import '../config/api_config.dart';
import 'api_client.dart';

/// API HP gudang: pendaftaran barcode & stock opname scan (hitung buta: server tidak pernah mengirim stok sistem).
class StockAppService {
  static String get _b => ApiConfig.stockApp;

  // ---------- Barcode ----------
  static Future<Map<String, dynamic>> lookup(String code) async {
    final r = await ApiClient.get('$_b/barcode/lookup?code=${Uri.encodeQueryComponent(code)}');
    return Map<String, dynamic>.from(r['data'] ?? {});
  }

  /// status: BELUM (belum punya barcode), SUDAH (sudah punya), SEMUA.
  static Future<({List<Map<String, dynamic>> rows, int total})> missing({String q = '', int offset = 0, String status = 'BELUM'}) async {
    final r = await ApiClient.get('$_b/barcode/missing?limit=40&offset=$offset&status=$status&q=${Uri.encodeQueryComponent(q)}');
    final d = Map<String, dynamic>.from(r['data'] ?? {});
    final rows = ((d['rows'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
    return (rows: rows, total: (d['total_missing'] as num?)?.toInt() ?? 0);
  }

  /// Mengembalikan pesan hasil (menunggu / aktif / konflik).
  static Future<String> assign({required String barcode, required String productId, required String unitId, bool fromOpname = false}) async {
    final r = await ApiClient.post('$_b/barcode/assign', body: {
      'barcode': barcode,
      'product_id': productId,
      'unit_id': unitId,
      if (fromOpname) 'source': 'OPNAME',
    });
    return (r['data']?['message'] ?? r['message'] ?? '').toString();
  }

  static Future<List<Map<String, dynamic>>> claims({String status = 'MENUNGGU'}) async {
    final r = await ApiClient.get('$_b/barcode/claims?status=$status');
    return ((r['data'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  }

  static Future<String> verify(String claimId, bool approve, {String note = ''}) async {
    final r = await ApiClient.post('$_b/barcode/claims/$claimId/verify', body: {'approve': approve, 'note': note});
    return (r['message'] ?? '').toString();
  }

  // ---------- Opname ----------
  static Future<List<Map<String, dynamic>>> sheets() async {
    final r = await ApiClient.get('$_b/opname-sheets');
    return ((r['data'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  }

  /// Daftar obat di lembar. filter: BELUM (belum dihitung), SUDAH (sudah dihitung), SEMUA.
  static Future<({List<Map<String, dynamic>> rows, int total, int counted})> items(String opnameId, {String q = '', String filter = 'BELUM', String rack = '', int offset = 0}) async {
    final r = await ApiClient.get('$_b/opname/$opnameId/items?limit=40&offset=$offset&only_uncounted=${filter == 'BELUM' ? 1 : 0}&only_counted=${filter == 'SUDAH' ? 1 : 0}&rack=${Uri.encodeQueryComponent(rack)}&q=${Uri.encodeQueryComponent(q)}');
    final d = Map<String, dynamic>.from(r['data'] ?? {});
    final rows = ((d['rows'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
    return (rows: rows, total: (d['total_rows'] as num?)?.toInt() ?? 0, counted: (d['counted_rows'] as num?)?.toInt() ?? 0);
  }

  /// Daftar rak di lembar beserta progres: [{rack, total, counted}] (rack kosong = tanpa rak).
  static Future<List<Map<String, dynamic>>> racks(String opnameId) async {
    final r = await ApiClient.get('$_b/opname/$opnameId/racks');
    return ((r['data'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  }

  static Future<Map<String, dynamic>> resolve(String opnameId, String code) async {
    final r = await ApiClient.post('$_b/opname/$opnameId/resolve', body: {'code': code});
    return Map<String, dynamic>.from(r['data'] ?? {});
  }

  /// Satu hitungan. itemId (baris lembar) atau productId + label ED / batch+ED (batch baru).
  static Future<Map<String, dynamic>> count(
    String opnameId, {
    String? itemId,
    String? productId,
    String label = '',
    String batch = '',
    String expiredDate = '',
    String? unitId,
    required double qty,
    String barcode = '',
    bool zero = false,
    bool set = false, // true: jumlah ini MENGGANTI hitungan batch itu (input terakhir berlaku)
  }) async {
    final r = await ApiClient.post('$_b/opname/$opnameId/count', body: {
      if (itemId != null) 'item_id': itemId,
      if (productId != null) 'product_id': productId,
      if (label.isNotEmpty) 'label': label,
      if (batch.isNotEmpty) 'batch': batch,
      if (expiredDate.isNotEmpty) 'expired_date': expiredDate,
      if (unitId != null) 'unit_id': unitId,
      'qty': qty,
      if (zero) 'zero': true,
      if (set) 'set': true,
      if (barcode.isNotEmpty) 'barcode': barcode,
    }, timeout: const Duration(seconds: 15));
    return Map<String, dynamic>.from(r['data'] ?? {});
  }

  /// "Stok pas": fisik = stok sistem untuk baris yang belum dihitung. Angka stok sistem tidak dikirim balik (hitung buta).
  static Future<String> pas(String opnameId, String itemId) async {
    final r = await ApiClient.post('$_b/opname/$opnameId/pas', body: {'item_id': itemId}, timeout: const Duration(seconds: 15));
    return '${r['message'] ?? 'Dicatat stok pas'}';
  }

  static Future<List<Map<String, dynamic>>> myCounts(String opnameId) async {
    final r = await ApiClient.get('$_b/opname/$opnameId/my-counts');
    return ((r['data'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  }

  static Future<void> voidCount(String opnameId, String countId, {String reason = ''}) async {
    await ApiClient.post('$_b/opname/$opnameId/counts/$countId/void', body: {'reason': reason});
  }

  static Future<List<Map<String, dynamic>>> searchProducts(String q) async {
    final r = await ApiClient.get('$_b/products?q=${Uri.encodeQueryComponent(q)}');
    return ((r['data'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  }

  static Future<Map<String, dynamic>> resolveProduct(String opnameId, String productId) async {
    final r = await ApiClient.post('$_b/opname/$opnameId/resolve', body: {'product_id': productId});
    return Map<String, dynamic>.from(r['data'] ?? {});
  }
}
