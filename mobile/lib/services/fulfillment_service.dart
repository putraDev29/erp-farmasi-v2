import '../config/api_config.dart';
import '../models/fulfillment_model.dart';
import 'api_client.dart';

/// API alur Picking & Pengecekan. stage = 'PICK' (picker/Gudang) atau 'CHECK' (Checker).
class FulfillmentService {
  static String get _base => ApiConfig.fulfillment;

  static Future<List<FulfillmentQueueItem>> queue(String stage) async {
    final res = await ApiClient.get('$_base/queue?stage=$stage');
    final list = (res['data'] as List?) ?? [];
    return list.map((e) => FulfillmentQueueItem.fromJson(e)).toList();
  }

  /// Riwayat invoice yang sudah saya selesaikan (days: 1 = hari ini, 7, 30).
  static Future<FulfillmentHistory> history({int days = 1, String q = ''}) async {
    final res = await ApiClient.get('$_base/history?days=$days&q=${Uri.encodeQueryComponent(q)}');
    return FulfillmentHistory.fromJson(Map<String, dynamic>.from(res['data'] ?? {}));
  }

  static Future<FulfillmentDetail> detail(String id) async {
    final res = await ApiClient.get('$_base/$id');
    return FulfillmentDetail.fromJson(res['data']);
  }

  static Future<FulfillmentDetail> claim(String id, String stage) async {
    final res = await ApiClient.post('$_base/$id/claim', body: {'stage': stage});
    return FulfillmentDetail.fromJson(res['data']);
  }

  /// Satu scan label ED = satu barang.
  static Future<ScanResult> scan(String id, String stage, {required String label, String? saleItemId}) async {
    final res = await ApiClient.post('$_base/$id/scan', body: {
      'stage': stage,
      'expiry_barcode': label,
      if (saleItemId != null) 'sale_item_id': saleItemId,
    }, timeout: const Duration(seconds: 10), silent: true);
    final data = res['data'] as Map<String, dynamic>;
    return ScanResult(
      FulfillmentDetail.fromJson(data['detail']),
      res['message'] ?? '',
      data['warning'] ?? '',
      data['sale_item_id'] ?? '',
    );
  }

  static Future<FulfillmentDetail> undo(String id, String pickId, {bool one = false}) async {
    final res = await ApiClient.delete('$_base/$id/picks/$pickId${one ? '?qty=1' : ''}');
    return FulfillmentDetail.fromJson(res['data']);
  }

  // ── Status petugas (READY) ──
  static Future<WorkerStatus> me() async {
    final res = await ApiClient.get('$_base/me');
    return WorkerStatus.fromJson(Map<String, dynamic>.from(res['data'] ?? {}));
  }

  static Future<String> setReady(bool ready) async {
    final res = await ApiClient.put('$_base/me/ready', body: {'ready': ready});
    return res['message'] ?? '';
  }

  // ── Checker: tolak per item ──
  static Future<FulfillmentDetail> rejectItem(String id, String saleItemId, String note) async {
    final res = await ApiClient.post('$_base/$id/reject-item', body: {'sale_item_id': saleItemId, 'note': note});
    return FulfillmentDetail.fromJson(res['data']);
  }

  static Future<FulfillmentDetail> unrejectItem(String id, String saleItemId) async {
    final res = await ApiClient.delete('$_base/$id/reject-item/$saleItemId');
    return FulfillmentDetail.fromJson(res['data']);
  }

  /// Catatan Masalah (tidak mengubah status; Admin mendapat notifikasi).
  static Future<String> problem(String id, String stage, String note, {String? saleItemId}) async {
    final res = await ApiClient.post('$_base/$id/problem', body: {
      'stage': stage,
      'note': note,
      if (saleItemId != null) 'sale_item_id': saleItemId,
    });
    return res['message'] ?? 'Catatan terkirim';
  }

  // ── Item dibatalkan Admin ──
  static Future<List<CancelItem>> myCancellations() async {
    final res = await ApiClient.get('$_base/cancellations?mine=1');
    return ((res['data'] as List?) ?? []).map((e) => CancelItem.fromJson(e)).toList();
  }

  static Future<void> checkerAckCancellations(String saleId) async {
    await ApiClient.post('$_base/$saleId/cancellations/checker-ack', body: {});
  }

  static Future<void> ackCancellations(List<String> ids) async {
    await ApiClient.post('$_base/cancellations/ack', body: {'ids': ids});
  }

  static Future<String> returnToRack(String cancelId, String productBarcode, String expiryBarcode) async {
    final res = await ApiClient.post('$_base/cancellations/$cancelId/return', body: {
      'product_barcode': productBarcode,
      'expiry_barcode': expiryBarcode,
    });
    return res['message'] ?? 'Dikembalikan ke rak';
  }

  /// action: finish | release | short (PICK) | reject (CHECK). Mengembalikan pesan server.
  /// Checker: kirim faktur ke antrean Stasiun Cetak.
  static Future<String> printFaktur(String id) async {
    final res = await ApiClient.post('$_base/$id/print', body: {});
    return res['message'] ?? 'Faktur dikirim ke Stasiun Cetak';
  }

  /// Checker: scan barcode faktur fisik → nota masuk menu Pengiriman.
  static Future<String> handover(String id, String barcode) async {
    final res = await ApiClient.post('$_base/$id/handover', body: {'barcode': barcode});
    return res['message'] ?? 'Masuk Pengiriman';
  }

  static Future<String> transition(String id, String stage, String action, {String? note}) async {
    final res = await ApiClient.post('$_base/$id/$action', body: {
      'stage': stage,
      if (note != null) 'note': note,
    });
    return res['message'] ?? 'Berhasil';
  }
}
