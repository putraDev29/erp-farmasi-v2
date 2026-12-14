import '../config/api_config.dart';
import 'api_client.dart';
import 'checkin_place.dart';

// Insentif sales multi level untuk aplikasi HP Sales (/sales-incentive/me...).

double incD(dynamic v) => v == null ? 0 : (v is num ? v.toDouble() : double.tryParse('$v') ?? 0);
Map<String, dynamic> incMap(dynamic v) => v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};
List<Map<String, dynamic>> incList(dynamic v) => v is List ? v.map((e) => incMap(e)).toList() : <Map<String, dynamic>>[];

class IncentiveService {
  static String get _base => '${ApiConfig.baseUrl}/sales-incentive/me';

  /// Ringkasan periode: rep, payout, lines, team (pohon), goal (target, omzet, tingkat, outlet baru), trend.
  static Future<Map<String, dynamic>> me(String period) async => incMap((await ApiClient.get('$_base?period=$period'))['data']);

  static Future<List<Map<String, dynamic>>> customers({bool team = false}) async =>
      incList((await ApiClient.get('$_base/customers${team ? '?scope=team' : ''}'))['data']);

  static Future<Map<String, dynamic>> receivables({bool team = false}) async =>
      incMap((await ApiClient.get('$_base/receivables${team ? '?scope=team' : ''}'))['data']);

  /// Ringkasan dashboard, sama dengan web.
  static Future<Map<String, dynamic>> dashboard(String period, {bool team = true}) async =>
      incMap((await ApiClient.get('${ApiConfig.baseUrl}/dashboard/summary?period=$period&scope=${team ? 'team' : 'me'}'))['data']);

  /// Daftar dari menu web (/sales, /sales/returns, ...); server membatasi ke data sendiri & tim.
  static Future<List<Map<String, dynamic>>> list(String path, Map<String, String> query) async =>
      incList((await ApiClient.get(Uri.parse('${ApiConfig.baseUrl}$path').replace(queryParameters: query.isEmpty ? null : query).toString()))['data']);

  static Future<Map<String, dynamic>> customer(String id) async => incMap((await ApiClient.get('${ApiConfig.customers}/$id'))['data']);

  static Future<void> saveCustomer(String? id, Map<String, dynamic> body) async =>
      id == null ? await ApiClient.post(ApiConfig.customers, body: body) : await ApiClient.put('${ApiConfig.customers}/$id', body: body);

  /// Check-in di pelanggan (jam server); mengembalikan pesan untuk ditampilkan.
  static Future<String> checkIn(String customerId, String note, [CheckInPlace? place]) async =>
      '${incMap(await ApiClient.post('$_base/visits', body: {'customer_id': customerId, 'note': note, ...?place?.toJson()}))['message'] ?? 'Kunjungan tercatat'}';

  static Future<List<Map<String, dynamic>>> visits(String customerId) async =>
      incList((await ApiClient.get('$_base/visits?customer_id=$customerId'))['data']);

  static Future<List<Map<String, dynamic>>> slips() async => incList((await ApiClient.get('$_base/slips'))['data']);

  static Future<Map<String, dynamic>> slip(String periodId) async => incMap((await ApiClient.get('$_base/slips/$periodId'))['data']);
}
