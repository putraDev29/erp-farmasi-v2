import '../config/api_config.dart';
import 'api_client.dart';

double _d(dynamic v) => v == null ? 0 : (v is num ? v.toDouble() : double.tryParse('$v') ?? 0);
DateTime? _dt(dynamic v) => v == null ? null : DateTime.tryParse('$v')?.toLocal();

class SalesCustomer {
  final String id, code, name, address, city, phone, pharmacyType, apjName, apjSipaNo;
  final double creditLimit, outstanding;
  final int unshippedNota;

  SalesCustomer.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        code = j['code'] ?? '',
        name = j['name'] ?? '',
        address = j['address'] ?? '',
        city = j['city'] ?? '',
        phone = j['phone'] ?? '',
        pharmacyType = j['pharmacy_type'] ?? '',
        apjName = j['apj_name'] ?? '',
        apjSipaNo = j['apj_sipa_no'] ?? '',
        creditLimit = _d(j['credit_limit']),
        outstanding = _d(j['outstanding']),
        unshippedNota = (j['unshipped_nota'] as num?)?.toInt() ?? 0;
}

class SalesProduct {
  final String id, code, name, unitId, unitName, category, drugClass, brand, rack;
  final double price, stock, minPrice;
  final double weight; // gram per satuan terkecil, 0 = belum diisi

  SalesProduct.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        code = j['code'] ?? '',
        name = j['name'] ?? '',
        unitId = j['unit_id'] ?? '',
        unitName = j['unit_name'] ?? '',
        category = j['category'] ?? '',
        drugClass = j['drug_class'] ?? '',
        brand = j['brand'] ?? '',
        rack = j['rack'] ?? '',
        minPrice = _d(j['min_price']),
        weight = _d(j['weight']),
        price = _d(j['price']),
        stock = _d(j['stock']);
}

class SalesOrderRow {
  final String id, orderNo, customerName, status, notes, invoiceNo, fulfillmentStatus, saleStatus;
  final String pickerName, checkerName, courier, stage, stageLabel, source, salesName;
  final DateTime? date, shippedAt, receivedDate;
  final double total;
  final int itemCount;
  final bool canEdit; // buatan sendiri & belum diproses Admin

  SalesOrderRow.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        orderNo = j['order_no'] ?? '',
        customerName = j['customer_name'] ?? '',
        status = j['status'] ?? '',
        notes = j['notes'] ?? '',
        invoiceNo = j['invoice_no'] ?? '',
        fulfillmentStatus = j['fulfillment_status'] ?? '',
        saleStatus = j['sale_status'] ?? '',
        pickerName = j['picker_name'] ?? '',
        checkerName = j['checker_name'] ?? '',
        courier = j['courier'] ?? '',
        stage = j['stage'] ?? '',
        stageLabel = j['stage_label'] ?? '',
        source = j['source'] ?? '',
        salesName = j['sales_name'] ?? '',
        date = _dt(j['date']),
        shippedAt = _dt(j['shipped_at']),
        receivedDate = _dt(j['received_date']),
        total = _d(j['total_amount']),
        itemCount = (j['item_count'] as num?)?.toInt() ?? 0,
        canEdit = j['can_edit'] == true;
}

class SalesOrderLine {
  final String productName, unitName;
  final double qty, price, subtotal, unitWeight;

  SalesOrderLine.fromJson(Map<String, dynamic> j)
      : productName = (j['product'] as Map?)?['name'] ?? '',
        unitName = (j['unit'] as Map?)?['name'] ?? '',
        qty = _d(j['qty']),
        unitWeight = _d(j['unit_weight']),
        price = _d(j['unit_price']),
        subtotal = _d(j['total_amount']);
}

class SalesOrderDetail {
  final SalesOrderRow progress;
  final List<SalesOrderLine> lines;
  final String customerAddress;
  final List<Map<String, dynamic>> cancellations;
  final Map<String, dynamic> order; // data SO lengkap, dipakai saat diubah

  SalesOrderDetail.fromJson(Map<String, dynamic> j)
      : progress = SalesOrderRow.fromJson(Map<String, dynamic>.from(j['progress'] ?? {})),
        lines = (((j['order'] ?? {})['items'] as List?) ?? []).map((e) => SalesOrderLine.fromJson(Map<String, dynamic>.from(e))).toList(),
        order = Map<String, dynamic>.from(j['order'] ?? {}),
        customerAddress = ((j['order'] ?? {})['customer'] as Map?)?['address'] ?? '',
        cancellations = ((j['cancellations'] as List?) ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
}

class CartLine {
  final SalesProduct product;
  double qty, price, discPercent;
  String batchNumber; // kosong = otomatis FEFO
  DateTime? batchExpired;
  CartLine(this.product, this.qty)
      : price = product.price,
        discPercent = 0,
        batchNumber = '';
  double get discount => price * discPercent / 100 * qty;
  double get total => price * qty - discount;
  bool get belowMin => product.minPrice > 0 && price < product.minPrice;
}

class SalesBatch {
  final String number;
  final DateTime? expired;
  final double qty;
  SalesBatch.fromJson(Map<String, dynamic> j)
      : number = j['batch_number'] ?? '',
        expired = DateTime.tryParse('${j['expired_date']}'),
        qty = _d(j['current_qty']);
}

class SalesSpType {
  final String code, name, drugClass;
  const SalesSpType(this.code, this.name, this.drugClass);
}

/// Pilihan form pesanan: gudang, jenis SP, dan nama sales dari akun login.
class SalesFormOptions {
  final List<({String id, String name})> warehouses;
  final List<SalesSpType> spTypes;
  final String salesName;
  const SalesFormOptions(this.warehouses, this.spTypes, this.salesName);
}

/// API aplikasi Sales lapangan.
class SalesAppService {
  static String get _base => '${ApiConfig.baseUrl}/sales-app';

  static Future<List<SalesCustomer>> customers(String q) async {
    final res = await ApiClient.get('$_base/customers?search=${Uri.encodeQueryComponent(q)}');
    return ((res['data'] as List?) ?? []).map((e) => SalesCustomer.fromJson(Map<String, dynamic>.from(e))).toList();
  }

  static Future<List<SalesProduct>> products(String q, {String warehouseId = '', String drugClass = ''}) async {
    final res = await ApiClient.get('$_base/products?search=${Uri.encodeQueryComponent(q)}&warehouse_id=$warehouseId&drug_class=$drugClass');
    return ((res['data'] as List?) ?? []).map((e) => SalesProduct.fromJson(Map<String, dynamic>.from(e))).toList();
  }

  /// Level (SALES / SPV / MANAGER) dan apakah punya bawahan, dari Master Sales.
  static Future<({String level, bool hasTeam})> profile() async {
    final d = (await ApiClient.get('$_base/form'))['data'] ?? {};
    return (level: '${d['level'] ?? ''}', hasTeam: d['has_team'] == true);
  }

  static Future<List<SalesOrderRow>> myOrders({bool team = true}) async {
    final res = await ApiClient.get('$_base/orders${team ? '' : '?scope=me'}');
    return ((res['data'] as List?) ?? []).map((e) => SalesOrderRow.fromJson(Map<String, dynamic>.from(e))).toList();
  }

  static Future<SalesOrderDetail> orderDetail(String id) async {
    final res = await ApiClient.get('$_base/orders/$id');
    return SalesOrderDetail.fromJson(Map<String, dynamic>.from(res['data'] ?? {}));
  }

  static Future<SalesFormOptions> formOptions() async {
    final r = await Future.wait<dynamic>([
      ApiClient.get('${ApiConfig.baseUrl}/warehouses'),
      ApiClient.get('${ApiConfig.baseUrl}/sp-types'),
      ApiClient.get('$_base/form'),
    ]);
    final sp = ((r[1]['data'] as List?) ?? [])
        .where((t) => t['is_active'] == true && t['for_sales'] == true)
        .map((t) => SalesSpType('${t['code']}', '${t['name']}', '${t['drug_classification'] ?? ''}'.toUpperCase()))
        .toList();
    final me = r[2]['data'] ?? {};
    return SalesFormOptions(
      ((r[0]['data'] as List?) ?? []).map((w) => (id: '${w['id']}', name: '${w['name']}')).toList(),
      sp.isEmpty ? const [SalesSpType('REGULER', 'SP REGULER', '')] : sp,
      [if ('${me['sales_code'] ?? ''}'.isNotEmpty) '[${me['sales_code']}]', '${me['sales_name'] ?? ''}'].join(' ').trim(),
    );
  }

  static Future<List<SalesBatch>> batches(String productId, String warehouseId) async {
    final res = await ApiClient.get('${ApiConfig.baseUrl}/sales/product-batches?product_id=$productId&warehouse_id=$warehouseId');
    return ((res['data'] as List?) ?? []).map((e) => SalesBatch.fromJson(Map<String, dynamic>.from(e))).toList();
  }

  static Future<void> deleteOrder(String id) => ApiClient.delete('${ApiConfig.salesOrders}/$id');

  /// Kirim SO ke Admin (sumber SALES_APP, status PENDING — dipaksa server untuk akun Sales). editId = simpan perubahan SO itu.
  static Future<({String id, String orderNo})> submit(Map<String, dynamic> header, List<CartLine> lines, {String? editId}) async {
    final body = {
      ...header,
      if (editId == null) 'source': 'SALES_APP',
      'computer_name': 'HP Sales',
      'items': lines
          .map((l) => {
                'product_id': l.product.id,
                'unit_id': l.product.unitId,
                'qty': l.qty,
                'unit_price': l.price,
                'discount': l.discount,
                if (l.batchNumber.isNotEmpty) 'batch_number': l.batchNumber,
                if (l.batchNumber.isNotEmpty && l.batchExpired != null) 'expired_date': l.batchExpired!.toUtc().toIso8601String(),
              })
          .toList(),
    };
    final res = editId == null ? await ApiClient.post(ApiConfig.salesOrders, body: body) : await ApiClient.put('${ApiConfig.salesOrders}/$editId', body: body);
    final data = res['data'] as Map? ?? {};
    return (id: '${data['id'] ?? ''}', orderNo: '${data['order_no'] ?? ''}');
  }
}
