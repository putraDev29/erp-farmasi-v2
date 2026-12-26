import '../config/api_config.dart';
import '../models/user_model.dart';
import 'api_client.dart';

class AuthService {
  /// Mengembalikan data login: {token, user}, atau {mfa_token, ...} bila perlu kode authenticator.
  static Future<Map<String, dynamic>> login(String username, String password) async {
    // Login selalu mulai bersih: token lama yang tertinggal tidak boleh ikut terkirim (401 salah password dianggap sesi habis)
    await ApiClient.clearToken();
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
    final user = UserModel.fromJson(data['user']);
    await ApiClient.touchActive(force: true);
    await ApiClient.saveCachedUser(user.toJson());
    return user;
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

    final user = UserModel.fromJson(data['user']);
    await ApiClient.touchActive(force: true);
    await ApiClient.saveCachedUser(user.toJson());
    return user;
  }

  static Future<UserModel?> getCurrentUser() async {
    final token = await ApiClient.getToken();
    if (token == null) return null;

    // HP tidak dibuka lebih dari 24 jam: keluar otomatis (server juga menolak sesi seperti ini)
    if (await ApiClient.idleLongerThan(idleLimit)) {
      await ApiClient.clearToken();
      sessionEndedNotice = 'Sesi berakhir karena aplikasi tidak dipakai lebih dari 24 jam. Silakan login lagi.';
      return null;
    }

    try {
      final user = UserModel.fromJson((await ApiClient.get(ApiConfig.me))['data']);
      await ApiClient.touchActive(force: true);
      await ApiClient.saveCachedUser(user.toJson());
      return user;
    } on SessionExpiredException {
      sessionEndedNotice = 'Sesi Anda telah berakhir. Silakan login lagi.';
      return null; // server menolak sesi: token sudah dihapus
    } catch (_) {
      // Tanpa jaringan / server sedang bermasalah: tetap masuk dengan data terakhir, tidak perlu login ulang.
      // Bila sesinya memang sudah tidak berlaku, permintaan berikutnya yang akan mengeluarkan pengguna.
      final cached = await ApiClient.getCachedUser();
      if (cached != null) {
        try {
          await ApiClient.touchActive(force: true);
          return UserModel.fromJson(cached);
        } catch (_) {}
      }
      return null;
    }
  }

  /// Batas tidak dipakai sebelum login HP otomatis berakhir (server memakai aturan yang sama).
  static const Duration idleLimit = Duration(hours: 24);

  /// Diisi saat sesi berakhir ketika aplikasi baru dibuka; dibaca lalu dikosongkan oleh AuthProvider.init.
  static String? sessionEndedNotice;

  /// Data akun terbaru; gagal jaringan tidak menghapus sesi login.
  static Future<UserModel> fetchMe() async {
    final res = await ApiClient.get(ApiConfig.me);
    final user = UserModel.fromJson(res['data']);
    await ApiClient.saveCachedUser(user.toJson());
    return user;
  }

  static Future<void> logout() async {
    await ApiClient.clearToken();
  }
}
