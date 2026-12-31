import 'customer_model.dart';

class UserModel {
  final String id;
  final String username;
  final String fullName;
  final String? email;
  final String? phone;
  final List<String> roles;
  final String companyId;
  final String branchId;
  final CustomerModel? customer;
  final bool mustChangePassword; // wajib ganti password sebelum memakai aplikasi
  /// Hak akses khusus mobile dari Pengaturan > Kelompok Akses User > Akses Mobile.
  /// Null berarti payload lama / belum memuat field ini (pakai aturan role bawaan).
  final List<String>? mobilePermissions;

  UserModel({
    required this.id,
    required this.username,
    required this.fullName,
    this.email,
    this.phone,
    required this.roles,
    required this.companyId,
    required this.branchId,
    this.customer,
    this.mustChangePassword = false,
    this.mobilePermissions,
  });

  bool hasMobileAccess(String module, {bool fallback = false}) {
    final perms = mobilePermissions;
    if (perms == null) return fallback;
    return perms.contains(module);
  }

  bool get _legacyIsGudang => roles.any((r) {
        final up = r.toUpperCase();
        return up.contains('GUDANG') || up.contains('PICKER');
      }) || username.toLowerCase() == 'gudang';

  bool get _legacyIsChecker => roles.any((r) => r.toUpperCase().contains('CHECKER'));

  /// Akun yang semua role-nya sopir (aturan yang sama dengan server).
  bool get _legacyIsSopir => roles.isNotEmpty && roles.every((r) => RegExp('SOPIR|SUPIR|DRIVER').hasMatch(r.toUpperCase()));

  /// Sales lapangan (aplikasi pesanan / SO).
  bool get _legacyIsSales => roles.any((r) => r.toUpperCase() == 'SALES');

  bool get _legacyIsPelanggan => roles.any((r) =>
      r.toUpperCase().contains('PELANGGAN') ||
      r.toUpperCase().contains('CUSTOMER'));

  bool get isGudang => hasMobileAccess('Mobile : Aplikasi Gudang', fallback: _legacyIsGudang);
  bool get isChecker => hasMobileAccess('Mobile : Aplikasi Checker', fallback: _legacyIsChecker);
  bool get isSopir => hasMobileAccess('Mobile : Aplikasi Sopir (Pengiriman)', fallback: _legacyIsSopir);
  bool get isSales => hasMobileAccess('Mobile : Aplikasi Sales', fallback: _legacyIsSales);
  bool get isPelanggan => hasMobileAccess('Mobile : Aplikasi Pelanggan', fallback: _legacyIsPelanggan);

  bool get canMobilePicking => hasMobileAccess('Mobile : Picking Nota', fallback: isGudang);
  bool get canMobileReceivePO => hasMobileAccess('Mobile : Terima PO', fallback: isGudang);
  bool get canMobileReturn => hasMobileAccess('Mobile : Retur Gudang', fallback: isGudang);
  bool get canMobileStock => hasMobileAccess('Mobile : Stock Opname & Daftar Barcode', fallback: isGudang || isChecker);
  bool get canMobileRackTask => hasMobileAccess('Mobile : Tugas Isi Ulang Rak', fallback: isGudang);
  bool get canMobileVerifyBarcode => hasMobileAccess('Mobile : Verifikasi Barcode', fallback: isChecker);

  bool get isAdmin => roles.any((r) =>
      r.toUpperCase().contains('ADMIN') ||
      r.toUpperCase().contains('APOTEKER') ||
      r.toUpperCase().contains('SUPERADMIN'));

  factory UserModel.fromJson(Map<String, dynamic> json) {
    return UserModel(
      id: json['id'] ?? '',
      username: json['username'] ?? '',
      fullName: json['full_name'] ?? json['username'] ?? '',
      email: json['email'],
      phone: json['phone'],
      roles: (json['roles'] as List<dynamic>?)
              ?.map((e) => e.toString())
              .toList() ??
          [],
      companyId: json['company_id'] ?? '',
      branchId: json['branch_id'] ?? '',
      customer: json['customer'] != null
          ? CustomerModel.fromJson(json['customer'])
          : null,
      mustChangePassword: json['must_change_password'] == true,
      mobilePermissions: json['mobile_permissions'] is List
          ? (json['mobile_permissions'] as List).map((e) => e.toString()).toList()
          : null,
    );
  }

  Map<String, dynamic> toJson() {
    return {
      'id': id,
      'username': username,
      'full_name': fullName,
      'email': email,
      'phone': phone,
      'roles': roles,
      'company_id': companyId,
      'branch_id': branchId,
      'customer': customer?.toJson(),
      'must_change_password': mustChangePassword,
      if (mobilePermissions != null) 'mobile_permissions': mobilePermissions,
    };
  }
}
