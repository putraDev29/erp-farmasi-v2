import '../config/api_config.dart';
import '../models/user_model.dart';
import 'api_client.dart';

class AuthService {
  /// Mengembalikan data login: {token, user}, atau {mfa_token, ...} bila perlu kode authenticator.
  static Future<Map<String, dynamic>> login(String username, String password) async {
    final res = await ApiClient.post(
      ApiConfig.login,
      body: {
        'username': username,
        'password': password,
      },
    );

    return Map<String, dynamic>.from(res['data']);
  }

  static Future<UserModel> finishLogin(Map<String, dynamic> data) async {
    await ApiClient.saveToken(data['token']);
    return UserModel.fromJson(data['user']);
  }

  static Future<Map<String, dynamic>> totpSetup(String mfaToken) async {
    final res = await ApiClient.post(ApiConfig.totpSetup, body: {'mfa_token': mfaToken});
    return Map<String, dynamic>.from(res['data']);
  }

  /// enable = pemasangan pertama (server juga mengirim kode cadangan).
  static Future<Map<String, dynamic>> totpSubmit(String mfaToken, String code, {required bool enable}) async {
    final res = await ApiClient.post(enable ? ApiConfig.totpEnable : ApiConfig.totpVerify, body: {'mfa_token': mfaToken, 'code': code});
    return Map<String, dynamic>.from(res['data']);
  }

  static Future<UserModel> registerCustomer({
    required String username,
    required String password,
    required String fullName,
    String? email,
    required String phone,
    String customerType = 'PBF', // UMUM atau PBF
    required String businessName,
    String pharmacyType = 'APOTEK',
    String? address,
    String? city,
    String? province,
  }) async {
    final res = await ApiClient.post(
      ApiConfig.registerCustomer,
      body: {
        'username': username,
        'password': password,
        'full_name': fullName,
        'email': email,
        'phone': phone,
        'customer_type': customerType,
        'business_name': businessName,
        'pharmacy_type': pharmacyType,
        'address': address,
        'city': city,
        'province': province,
      },
    );

    final data = res['data'];
    final token = data['token'];
    await ApiClient.saveToken(token);

    return UserModel.fromJson(data['user']);
  }

  static Future<UserModel?> getCurrentUser() async {
    final token = await ApiClient.getToken();
    if (token == null) return null;

    try {
      final res = await ApiClient.get(ApiConfig.me);
      final data = res['data'];
      return UserModel.fromJson(data);
    } catch (_) {
      await ApiClient.clearToken();
      return null;
    }
  }

  /// Data akun terbaru; gagal jaringan tidak menghapus sesi login.
  static Future<UserModel> fetchMe() async {
    final res = await ApiClient.get(ApiConfig.me);
    return UserModel.fromJson(res['data']);
  }

  static Future<void> logout() async {
    await ApiClient.clearToken();
  }
}
