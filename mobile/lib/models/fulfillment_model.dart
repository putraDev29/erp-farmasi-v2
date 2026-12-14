// Model alur Picking & Pengecekan nota PBF.

double _d(dynamic v) => v == null ? 0 : (v is num ? v.toDouble() : double.tryParse('$v') ?? 0);
DateTime? _dt(dynamic v) => v == null ? null : DateTime.tryParse('$v')?.toLocal();

const fulfillmentStatusLabel = {
  'MENUNGGU_PICKING': 'Menunggu Picker',
  'PICKING': 'Sedang Picking',
  'PERLU_REVISI': 'Stok kurang — menunggu Admin',
  'MENUNGGU_CEK': 'Menunggu Checker',
  'CEK': 'Sedang Dicek',
  'MENUNGGU_CETAK': 'Lulus cek • Cetak & scan faktur',
  'SIAP_KIRIM': 'Siap Kirim',
  'BATAL': 'Dibatalkan pelanggan',
};

class FulfillmentQueueItem {
  final String id;
  final String invoiceNo;
  final DateTime? date;
  final String customerName;
  final String fulfillmentStatus;
  final String note;
  final String pickerName;
  final String checkerName;
  final int itemCount;
  final double totalWeight; // gram
  final int weightMissing; // item yang beratnya belum diisi
  final bool mine;
  final bool isPrinted;
  final bool printRequested;
  final DateTime? createdAt;
  final DateTime? pickStartedAt;
  final int pickLimitMin;
  final bool overdue;
  final int rejectedCount;
  final int pendingCancels;
  final String shipGroupNo;
  final String firstRack;
  final String assignedPickerName;
  final bool assignedToMe;
  final int assignLeftSec;
  final DateTime loadedAt;

  FulfillmentQueueItem.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        invoiceNo = j['invoice_no'] ?? '',
        date = _dt(j['date']),
        customerName = j['customer_name'] ?? '',
        fulfillmentStatus = j['fulfillment_status'] ?? '',
        note = j['fulfillment_note'] ?? '',
        pickerName = j['picker_name'] ?? '',
        checkerName = j['checker_name'] ?? '',
        itemCount = (j['item_count'] as num?)?.toInt() ?? 0,
        totalWeight = _d(j['total_weight']),
        weightMissing = _d(j['weight_missing']).toInt(),
        mine = j['mine'] == true,
        isPrinted = j['is_printed'] == true,
        printRequested = j['print_requested'] == true,
        createdAt = _dt(j['created_at']),
        pickStartedAt = _dt(j['pick_started_at']),
        pickLimitMin = (j['pick_limit_min'] as num?)?.toInt() ?? 0,
        overdue = j['overdue'] == true,
        rejectedCount = (j['rejected_count'] as num?)?.toInt() ?? 0,
        pendingCancels = (j['pending_cancels'] as num?)?.toInt() ?? 0,
        shipGroupNo = j['ship_group_no'] ?? '',
        firstRack = j['first_rack'] ?? '',
        assignedPickerName = j['assigned_picker_name'] ?? '',
        assignedToMe = j['assigned_to_me'] == true,
        assignLeftSec = (j['assign_left_sec'] as num?)?.toInt() ?? 0,
        loadedAt = DateTime.now();

  /// Sisa detik untuk mengambil tugas yang ditunjuk Admin (dihitung dari saat data dimuat).
  int get assignLeftNow => (assignLeftSec - DateTime.now().difference(loadedAt).inSeconds).clamp(0, 1 << 30);

  /// Nota revisi dari checker (sebagian item ditolak) — picker hanya memperbaiki item itu.
  bool get isRework => fulfillmentStatus == 'PICKING' && rejectedCount > 0;
}

class FulfillmentPick {
  final String id;
  final String batchNumber;
  final DateTime? expiredDate;
  final double qty;
  final String userName;

  FulfillmentPick.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        batchNumber = j['batch_number'] ?? '',
        expiredDate = _dt(j['expired_date']),
        qty = _d(j['qty']),
        userName = j['user_name'] ?? '';
}

class BatchSuggestion {
  final String batchNumber;
  final DateTime? expiredDate;
  final double availableQty;

  BatchSuggestion.fromJson(Map<String, dynamic> j)
      : batchNumber = j['batch_number'] ?? '',
        expiredDate = _dt(j['expired_date']),
        availableQty = _d(j['available_qty']);
}

class FulfillmentLine {
  final String saleItemId;
  final String productCode;
  final String productName;
  final String rack;
  final String unitName;
  final double unitWeight; // gram per satuan, 0 = belum diisi
  final double qty;
  final double pickedQty;
  final double checkedQty;
  final String checkStatus; // DITOLAK | REVISI | ''
  final String checkNote;
  final List<FulfillmentPick> picks;
  final List<FulfillmentPick> checks;
  final List<BatchSuggestion> suggestions;

  FulfillmentLine.fromJson(Map<String, dynamic> j)
      : saleItemId = j['sale_item_id'] ?? '',
        productCode = j['product_code'] ?? '',
        productName = j['product_name'] ?? '',
        rack = j['rack'] ?? '',
        unitName = j['unit_name'] ?? '',
        unitWeight = _d(j['unit_weight']),
        qty = _d(j['qty']),
        pickedQty = _d(j['picked_qty']),
        checkedQty = _d(j['checked_qty']),
        checkStatus = j['check_status'] ?? '',
        checkNote = j['check_note'] ?? '',
        picks = ((j['picks'] as List?) ?? []).map((e) => FulfillmentPick.fromJson(e)).toList(),
        checks = ((j['checks'] as List?) ?? []).map((e) => FulfillmentPick.fromJson(e)).toList(),
        suggestions = ((j['suggestions'] as List?) ?? []).map((e) => BatchSuggestion.fromJson(e)).toList();

  /// Target & progres tahap: PICK = qty nota, CHECK = qty hasil picking.
  double target(String stage) => stage == 'PICK' ? qty : pickedQty;
  double done(String stage) => stage == 'PICK' ? pickedQty : checkedQty;
  bool complete(String stage) => (target(stage) - done(stage)).abs() < 0.0001 && target(stage) > 0;
  List<FulfillmentPick> scans(String stage) => stage == 'PICK' ? picks : checks;
  bool get rejected => checkStatus == 'DITOLAK';
  bool get revised => checkStatus == 'REVISI';
}

class GroupSale {
  final String id;
  final String invoiceNo;
  final String fulfillmentStatus;
  final String? pickerId;
  final String pickerName;
  final String? checkerId;
  final String checkerName;
  final int itemCount;

  GroupSale.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        invoiceNo = j['invoice_no'] ?? '',
        fulfillmentStatus = j['fulfillment_status'] ?? '',
        pickerId = j['picker_id'],
        pickerName = j['picker_name'] ?? '',
        checkerId = j['checker_id'],
        checkerName = j['checker_name'] ?? '',
        itemCount = (j['item_count'] as num?)?.toInt() ?? 0;
}

/// Item yang dibatalkan Admin. MENUNGGU_BACA → (Mengerti) → KEMBALI_RAK (bila sudah diambil) → SELESAI.
class CancelItem {
  final String id;
  final String saleId;
  final String invoiceNo;
  final String productCode;
  final String productName;
  final String unitName;
  final double qty;
  final double pickedQty;
  final String pickedInfo;
  final String reason;
  final String status;
  final bool posted;
  final String cancelledByName;
  final DateTime? createdAt;

  CancelItem.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        saleId = j['sale_id'] ?? '',
        invoiceNo = j['invoice_no'] ?? '',
        productCode = j['product_code'] ?? '',
        productName = j['product_name'] ?? '',
        unitName = j['unit_name'] ?? '',
        qty = _d(j['qty']),
        pickedQty = _d(j['picked_qty']),
        pickedInfo = j['picked_info'] ?? '',
        reason = j['reason'] ?? '',
        status = j['status'] ?? '',
        posted = j['posted'] == true,
        cancelledByName = j['cancelled_by_name'] ?? '',
        createdAt = _dt(j['created_at']),
        needCheckerAck = j['need_checker_ack'] == true && j['checker_ack_at'] == null;
  /// Dibatalkan saat di posisi checker, belum dikonfirmasi checker.
  final bool needCheckerAck;

  bool get unread => status == 'MENUNGGU_BACA';
  bool get mustReturn => status == 'KEMBALI_RAK';
}

/// Status petugas login: role PICKER/CHECKER, READY, tugas aktif, pembatalan yang belum ditangani.
class WorkerStatus {
  final String role;
  final bool ready;
  final int pendingCancels;
  final String? activeTaskId;
  final String activeTaskNo;

  WorkerStatus.fromJson(Map<String, dynamic> j)
      : role = j['role'] ?? '',
        ready = j['ready'] == true,
        pendingCancels = (j['pending_cancels'] as num?)?.toInt() ?? 0,
        activeTaskId = j['active_task_id'],
        activeTaskNo = j['active_task_no'] ?? '';
}

class FulfillmentDetail {
  final String id;
  final String invoiceNo;
  final String customerName;
  final String customerAddress;
  final String warehouseName;
  final String notes;
  final String fulfillmentStatus;
  final String note;
  final String pickerName;
  final String checkerName;
  final String? pickerId;
  final String? checkerId;
  final DateTime? pickStartedAt;
  final int pickLimitMin;
  final String? shipGroupId;
  final String shipGroupNo;
  final List<GroupSale> groupSales;
  final List<CancelItem> cancellations;
  final List<FulfillmentLine> lines;
  final double totalWeight;
  final int weightMissing;
  // Cetak faktur oleh checker
  final bool isPrinted;
  final DateTime? printedAt;
  final PrintJobInfo? printJob;
  final bool stationOnline;

  FulfillmentDetail.fromJson(Map<String, dynamic> j)
      : id = j['id'] ?? '',
        totalWeight = _d(j['total_weight']),
        weightMissing = _d(j['weight_missing']).toInt(),
        isPrinted = j['is_printed'] == true,
        printedAt = DateTime.tryParse('${j['printed_at'] ?? ''}')?.toLocal(),
        printJob = j['print_job'] is Map ? PrintJobInfo.fromJson(Map<String, dynamic>.from(j['print_job'])) : null,
        stationOnline = j['station_online'] == true,
        invoiceNo = j['invoice_no'] ?? '',
        customerName = j['customer_name'] ?? '',
        customerAddress = j['customer_address'] ?? '',
        warehouseName = j['warehouse_name'] ?? '',
        notes = j['notes'] ?? '',
        fulfillmentStatus = j['fulfillment_status'] ?? '',
        note = j['fulfillment_note'] ?? '',
        pickerName = j['picker_name'] ?? '',
        checkerName = j['checker_name'] ?? '',
        pickerId = j['picker_id'],
        checkerId = j['checker_id'],
        pickStartedAt = _dt(j['pick_started_at']),
        pickLimitMin = (j['pick_limit_min'] as num?)?.toInt() ?? 0,
        shipGroupId = j['ship_group_id'],
        shipGroupNo = j['ship_group_no'] ?? '',
        groupSales = ((j['group_sales'] as List?) ?? []).map((e) => GroupSale.fromJson(e)).toList(),
        cancellations = ((j['cancellations'] as List?) ?? []).map((e) => CancelItem.fromJson(e)).toList(),
        lines = (((j['lines'] as List?) ?? []).map((e) => FulfillmentLine.fromJson(e)).toList()
          // urut rak A-Z supaya jalur ambil efisien; baris tanpa rak di akhir
          ..sort((a, b) {
            if (a.rack.isEmpty != b.rack.isEmpty) return a.rack.isEmpty ? 1 : -1;
            final r = a.rack.toUpperCase().compareTo(b.rack.toUpperCase());
            return r != 0 ? r : a.productName.compareTo(b.productName);
          }));

  List<FulfillmentLine> get rejectedLines => lines.where((l) => l.rejected).toList();
  bool get isRework => lines.any((l) => l.rejected) && fulfillmentStatus == 'PICKING';
}

class ScanResult {
  final FulfillmentDetail detail;
  final String message;
  final String warning;
  final String saleItemId;

  ScanResult(this.detail, this.message, this.warning, this.saleItemId);
}

/// Riwayat invoice yang sudah diselesaikan user (picker: selesai picking; checker: lulus cek).
class HistoryRow {
  final String id;
  final String invoiceNo;
  final String customerName;
  final int itemCount;
  final DateTime? doneAt;
  final int durationSec;
  final String fulfillmentStatus;
  final String status;
  final String pickerName;
  final String checkerName;
  final String shipGroupNo;
  final int rejected;
  final int cancelled;

  /// Lulus cek & belum dikirim, tetapi faktur belum dicetak.
  final bool needPrint;
  final bool printRequested;

  HistoryRow.fromJson(Map<String, dynamic> j)
      : id = '${j['id'] ?? ''}',
        invoiceNo = j['invoice_no'] ?? '',
        customerName = j['customer_name'] ?? '',
        itemCount = (j['item_count'] as num?)?.toInt() ?? 0,
        doneAt = DateTime.tryParse('${j['done_at'] ?? ''}'),
        durationSec = (j['duration_sec'] as num?)?.toInt() ?? 0,
        fulfillmentStatus = j['fulfillment_status'] ?? '',
        status = j['status'] ?? '',
        pickerName = j['picker_name'] ?? '',
        checkerName = j['checker_name'] ?? '',
        shipGroupNo = j['ship_group_no'] ?? '',
        rejected = (j['rejected'] as num?)?.toInt() ?? 0,
        cancelled = (j['cancelled'] as num?)?.toInt() ?? 0,
        needPrint = j['need_print'] == true,
        printRequested = j['print_requested'] == true;
}

class FulfillmentHistory {
  final List<HistoryRow> rows;
  final int invoices;
  final int items;
  final int avgSec;

  /// Ringkasan dihitung ulang untuk baris hasil saring.
  FulfillmentHistory.filtered(FulfillmentHistory src, this.rows)
      : invoices = rows.length,
        items = rows.fold(0, (a, r) => a + r.itemCount),
        avgSec = (() {
          final t = rows.where((r) => r.durationSec > 0).toList();
          return t.isEmpty ? 0 : t.fold<int>(0, (a, r) => a + r.durationSec) ~/ t.length;
        })();

  FulfillmentHistory.fromJson(Map<String, dynamic> j)
      : rows = ((j['rows'] as List?) ?? []).map((e) => HistoryRow.fromJson(e)).toList(),
        invoices = ((j['summary'] ?? {})['invoices'] as num?)?.toInt() ?? 0,
        items = ((j['summary'] ?? {})['items'] as num?)?.toInt() ?? 0,
        avgSec = ((j['summary'] ?? {})['avg_sec'] as num?)?.toInt() ?? 0;
}

/// Job cetak faktur terakhir (ANTRI → PROSES → DICETAK / GAGAL) di PC Stasiun Cetak.
class PrintJobInfo {
  final String id;
  final String status;
  final String stationName;
  final String error;
  final DateTime? printedAt;
  final DateTime? createdAt;

  PrintJobInfo.fromJson(Map<String, dynamic> j)
      : id = '${j['id'] ?? ''}',
        status = j['status'] ?? '',
        stationName = j['station_name'] ?? '',
        error = j['error'] ?? '',
        printedAt = DateTime.tryParse('${j['printed_at'] ?? ''}')?.toLocal(),
        createdAt = DateTime.tryParse('${j['created_at'] ?? ''}')?.toLocal();

  bool get pending => status == 'ANTRI' || status == 'PROSES';
}
