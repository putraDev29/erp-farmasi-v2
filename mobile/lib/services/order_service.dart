import 'dart:convert';
import 'package:intl/intl.dart';
import '../config/api_config.dart';
import '../models/cart_item_model.dart';
import '../models/sales_order_model.dart';
import 'api_client.dart';

/// Pesanan dari aplikasi pelanggan. Masuk ke menu Pesanan Marketplace di web dengan status Order Baru.
class OrderService {
  static String get _orders => '${ApiConfig.customerApp}/orders';

  /// SP otomatis dibuat server; SP sendiri dikirim sebagai berkas. Harga dan gudang ditentukan server.
  static Future<({String orderNo, String spNumber})> createOrder({
    required String id,
    required bool upload,
    required String spNumber,
    required DateTime spDate,
    required String notes,
    required List<CartItemModel> items,
    required List<String> filePaths,
  }) async {
    final res = await ApiClient.postFiles(
      _orders,
      fields: {
        'data': jsonEncode({
          'id': id,
          'sp_source': upload ? 'UPLOAD' : 'AUTO',
          'sp_number': upload ? spNumber : '',
          'sp_date': DateFormat('yyyy-MM-dd').format(spDate),
          'notes': notes,
          'items': items.map((i) => {'product_id': i.product.id, 'qty': i.quantity}).toList(),
        }),
      },
      filePaths: filePaths,
    );
    final d = res['data'] as Map? ?? {};
    return (orderNo: '${d['order_no'] ?? ''}', spNumber: '${d['customer_sp_number'] ?? ''}');
  }

  /// Pesanan pelanggan umum ke cabang apotek. filePaths = resep dokter (wajib bila ada obat bertanda wajib resep).
  static Future<String> createRetailOrder({
    required String id,
    required String branchId,
    required String address,
    required String notes,
    required List<CartItemModel> items,
    required List<String> filePaths,
  }) async {
    final res = await ApiClient.postFiles(
      _orders,
      fields: {
        'data': jsonEncode({
          'id': id,
          'branch_id': branchId,
          'address': address,
          'notes': notes,
          'items': items.map((i) => {'product_id': i.product.id, 'qty': i.quantity}).toList(),
        }),
      },
      filePaths: filePaths,
    );
    return '${(res['data'] as Map? ?? {})['order_no'] ?? ''}';
  }

  static Future<List<SalesOrderModel>> getCustomerOrders() async {
    final res = await ApiClient.get(_orders);
    return ((res['data'] as List?) ?? []).map((e) => SalesOrderModel.fromJson(Map<String, dynamic>.from(e))).toList();
  }

  static Future<SalesOrderModel> getOrderDetail(String orderId) async {
    final res = await ApiClient.get('$_orders/$orderId');
    return SalesOrderModel.fromJson(Map<String, dynamic>.from(res['data']));
  }

  static Future<void> confirmReceivedOrder({required String orderId, required String receivedBy, String? notes}) async {
    await ApiClient.post('$_orders/$orderId/receive', body: {'received_by': receivedBy, 'notes': notes ?? ''});
  }
}
