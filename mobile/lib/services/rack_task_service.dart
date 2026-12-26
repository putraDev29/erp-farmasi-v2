import '../config/api_config.dart';
import 'api_client.dart';

/// API tugas isi ulang rak eceran (HP gudang). Progres scan tersimpan di server; stok baru pindah saat selesai.
class RackTaskService {
  static String get _b => '${ApiConfig.baseUrl}/rack-tasks';

  static Map<String, dynamic> _data(dynamic r) => Map<String, dynamic>.from((r['data'] as Map?) ?? {});

  static Future<List<Map<String, dynamic>>> list() async {
    final r = await ApiClient.get(_b);
    return ((r['data'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
  }

  static Future<void> claim(String id) => ApiClient.post('$_b/$id/claim');

  static Future<void> release(String id) => ApiClient.post('$_b/$id/release');

  /// Keadaan pengerjaan (untuk melanjutkan tugas yang sudah diambil).
  static Future<Map<String, dynamic>> state(String id) async => _data(await ApiClient.get('$_b/$id/state'));

  /// Scan barcode obat sekali + jumlah dus baru yang dibuka. Target item dihitung server.
  static Future<Map<String, dynamic>> start(String id, {required String productBarcode, required int boxes}) async =>
      _data(await ApiClient.post('$_b/$id/start', body: {'product_barcode': productBarcode, 'boxes': boxes}));

  /// Satu scan label item. source: SCAN (kamera) atau KETIK. Tanpa layar terkunci: scan beruntun.
  /// box: true = label dus yang dibuka (wajib bila jumlah item diinput, bukan di-scan satu per satu).
  static Future<Map<String, dynamic>> scan(String id, String code, {bool typed = false, bool box = false}) async =>
      _data(await ApiClient.post('$_b/$id/scan', body: {'code': code, 'source': typed ? 'KETIK' : 'SCAN', 'kind': box ? 'BOX' : 'ITEM'}, silent: true));

  /// Jumlah item yang dipindah untuk satu batch diisi langsung (tanpa scan tiap item). 0 = hapus isian batch itu.
  static Future<Map<String, dynamic>> input(String id, String batch, int qty) async =>
      _data(await ApiClient.post('$_b/$id/input', body: {'batch': batch, 'qty': qty}));

  static Future<Map<String, dynamic>> undo(String id) async => _data(await ApiClient.post('$_b/$id/undo', silent: true));

  /// Laporkan dus / sisa dus batch tertentu tidak ada fisiknya (alasan kosong = batalkan laporan).
  static Future<Map<String, dynamic>> skip(String id, String batch, String reason) async =>
      _data(await ApiClient.post('$_b/$id/skip', body: {'batch': batch, 'reason': reason}));

  /// Selesai (penuh atau sebagian): hanya item yang sudah di-scan pindah ke rak eceran.
  static Future<String> complete(String id) async {
    final r = await ApiClient.post('$_b/$id/complete', body: {});
    return (r['message'] ?? 'Rak terisi').toString();
  }
}
