import 'package:flutter/material.dart';
import '../services/api_client.dart';
import '../models/user_model.dart';
import '../models/customer_model.dart';
import '../services/auth_service.dart';
import '../services/notification_service.dart';
import '../services/fulfillment_service.dart';
import '../screens/fulfillment/cancel_alert_screen.dart';

enum AuthStatus { uninitialized, authenticated, unauthenticated, loading }

class AuthProvider with ChangeNotifier, WidgetsBindingObserver {
  AuthStatus _status = AuthStatus.uninitialized;
  UserModel? _user;
  String? _errorMessage;

  AuthStatus get status => _status;
  UserModel? get user => _user;
  String? get errorMessage => _errorMessage;

  /// Penjelasan di layar login saat sesi berakhir sendiri (bukan salah password).
  String? _sessionNotice;
  String? get sessionNotice => _sessionNotice;
  void clearSessionNotice() {
    if (_sessionNotice == null) return;
    _sessionNotice = null;
    notifyListeners();
  }

  bool get isAuthenticated => _status == AuthStatus.authenticated;
  bool get isGudang => _user?.isGudang ?? false;
  bool get isPelanggan => _user?.isPelanggan ?? false;
  bool get isChecker => _user?.isChecker ?? false;
  bool get isSales => _user?.isSales ?? false;
  bool get isSopir => _user?.isSopir ?? false;
  CustomerModel? get customer => _user?.customer;

  bool _observing = false;

  Future<void> init() async {
    _status = AuthStatus.loading;
    notifyListeners();

    if (!_observing) {
      _observing = true;
      WidgetsBinding.instance.addObserver(this);
      ApiClient.onUnauthorized = _onSessionExpired;
    }

    try {
      final user = await AuthService.getCurrentUser();
      if (user != null) {
        _user = user;
        _status = AuthStatus.authenticated;
      } else {
        _status = AuthStatus.unauthenticated;
        _sessionNotice = AuthService.sessionEndedNotice;
      }
    } catch (_) {
      _status = AuthStatus.unauthenticated;
    }
    AuthService.sessionEndedNotice = null;
    notifyListeners();
  }

  /// Sesudah ganti password: tidak perlu ganti lagi.
  void passwordChanged() {
    final u = _user;
    if (u == null) return;
    _user = UserModel.fromJson({...u.toJson(), 'must_change_password': false});
    notifyListeners();
  }

  Map<String, dynamic>? _mfa;

  /// Terisi bila password benar tetapi masih perlu kode authenticator.
  Map<String, dynamic>? get mfaChallenge => _mfa;

  Future<void> completeLogin(Map<String, dynamic> data) async {
    _user = await AuthService.finishLogin(data);
    _mfa = null;
    _status = AuthStatus.authenticated;
    notifyListeners();
  }

  Future<bool> login(String username, String password) async {
    _mfa = null;
    _status = AuthStatus.loading;
    _errorMessage = null;
    _sessionNotice = null;
    notifyListeners();

    try {
      final data = await AuthService.login(username, password);
      if (data['mfa_token'] != null) {
        _mfa = data;
        _status = AuthStatus.unauthenticated;
        notifyListeners();
        return false;
      }
      await completeLogin(data);
      return true;
    } catch (e) {
      _status = AuthStatus.unauthenticated;
      _errorMessage = e.toString().replaceAll('Exception: ', '');
      notifyListeners();
      return false;
    }
  }

  Future<bool> registerCustomer({
    required String username,
    required String password,
    required String fullName,
    String? email,
    required String phone,
    String customerType = 'PBF',
    required String businessName,
    String pharmacyType = 'APOTEK',
    String? address,
    String? city,
    String? province,
  }) async {
    _status = AuthStatus.loading;
    _errorMessage = null;
    notifyListeners();

    try {
      final user = await AuthService.registerCustomer(
        username: username,
        password: password,
        fullName: fullName,
        email: email,
        phone: phone,
        customerType: customerType,
        businessName: businessName,
        pharmacyType: pharmacyType,
        address: address,
        city: city,
        province: province,
      );
      _user = user;
      _status = AuthStatus.authenticated;
      notifyListeners();
      return true;
    } catch (e) {
      _status = AuthStatus.unauthenticated;
      _errorMessage = e.toString().replaceAll('Exception: ', '');
      notifyListeners();
      return false;
    }
  }

  Future<void> refreshProfile() async {
    try {
      final user = await AuthService.fetchMe();
      if (_user?.id != user.id) return; // sudah keluar / ganti akun
      _user = user;
      notifyListeners();
    } catch (_) {}
  }

  void updateCustomerProfile(CustomerModel updatedCustomer) {
    if (_user != null) {
      _user = UserModel(
        id: _user!.id,
        username: _user!.username,
        fullName: _user!.fullName,
        email: _user!.email,
        phone: _user!.phone,
        roles: _user!.roles,
        companyId: _user!.companyId,
        branchId: _user!.branchId,
        customer: updatedCustomer,
        mustChangePassword: _user!.mustChangePassword,
        mobilePermissions: _user!.mobilePermissions,
      );
      notifyListeners();
    }
  }

  /// Server menolak sesi (401): keluar tanpa memanggil server lagi.
  void _onSessionExpired() {
    if (_status != AuthStatus.authenticated) return;
    _forceLogout('Sesi Anda telah berakhir. Silakan login lagi.');
  }

  Future<void> _forceLogout(String message) async {
    if (_status != AuthStatus.authenticated) return;
    _user = null;
    _status = AuthStatus.unauthenticated;
    _errorMessage = message;
    _sessionNotice = message;
    notifyListeners();
    CancelAlert.stop();
    CheckerCancelAlert.stop();
    try {
      await NotificationService.stop();
    } catch (_) {}
    await ApiClient.clearToken();
  }

  /// Aplikasi dibuka lagi dari latar belakang: lewat 24 jam tidak dipakai = keluar, kalau belum = lanjut seperti biasa.
  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed || _status != AuthStatus.authenticated) return;
    () async {
      if (await ApiClient.idleLongerThan(AuthService.idleLimit)) {
        await _forceLogout('Sesi berakhir karena aplikasi tidak dipakai lebih dari 24 jam. Silakan login lagi.');
        return;
      }
      await ApiClient.touchActive(force: true);
      await refreshProfile(); // bila server sudah menolak sesi, 401 akan mengeluarkan pengguna
    }();
  }

  @override
  void dispose() {
    if (_observing) WidgetsBinding.instance.removeObserver(this);
    if (ApiClient.onUnauthorized == _onSessionExpired) ApiClient.onUnauthorized = null;
    super.dispose();
  }

  Future<void> logout() async {
    if (isGudang || isChecker) {
      // Petugas keluar = tidak READY lagi, supaya nota baru tidak dikirim ke HP ini
      try {
        await FulfillmentService.setReady(false);
      } catch (_) {}
      CancelAlert.stop();
      CheckerCancelAlert.stop();
    }
    await NotificationService.stop(); // lepas token HP sebelum sesi dihapus
    await AuthService.logout();
    _user = null;
    _status = AuthStatus.unauthenticated;
    notifyListeners();
  }
}
