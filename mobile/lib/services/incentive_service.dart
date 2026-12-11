import '../config/api_config.dart';
import 'api_client.dart';

// Insentif sales multi level untuk aplikasi HP Sales (/sales-incentive/me...).

double incD(dynamic v) => v == null ? 0 : (v is num ? v.toDouble() : double.tryParse('$v') ?? 0);
Map<String, dynamic> incMap(dynamic v) => v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};
List<Map<String, dynamic>> incList(dynamic v) => v is List ? v.map((e) => incMap(e)).toList() : <Map<String, dynamic>>[];

class IncentiveService {
  static String get _base => '${ApiConfig.baseUrl}/sales-incentive/me';

  /// Ringkasan periode: rep, payout, lines, team (pohon), tiers, trend.
  static Future<Map<String, dynamic>> me(String period) async => incMap((await ApiClient.get('$_base?period=$period'))['data']);

  static Future<List<Map<String, dynamic>>> customers({bool team = false}) async =>
      incList((await ApiClient.get('$_base/customers${team ? '?scope=team' : ''}'))['data']);

  static Future<Map<String, dynamic>> receivables({bool team = false}) async =>
      incMap((await ApiClient.get('$_base/receivables${team ? '?scope=team' : ''}'))['data']);

  static Future<List<Map<String, dynamic>>> slips() async => incList((await ApiClient.get('$_base/slips'))['data']);

  static Future<Map<String, dynamic>> slip(String periodId) async => incMap((await ApiClient.get('$_base/slips/$periodId'))['data']);
}
