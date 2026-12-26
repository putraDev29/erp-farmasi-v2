import 'package:flutter/material.dart';
import '../sales/sales_main_screen.dart';
import 'package:provider/provider.dart';
import '../../config/api_config.dart';
import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../widgets/custom_button.dart';
import '../../widgets/custom_text_field.dart';
import 'register_screen.dart';
import '../customer/customer_main_screen.dart';
import '../warehouse/warehouse_main_screen.dart';
import '../fulfillment/checker_main_screen.dart';
import '../driver/driver_main_screen.dart';
import 'change_password_screen.dart';
import 'totp_screen.dart';

class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key});

  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final _usernameController = TextEditingController();
  final _passwordController = TextEditingController();
  final _formKey = GlobalKey<FormState>();
  bool _obscurePassword = true;

  @override
  void dispose() {
    _usernameController.dispose();
    _passwordController.dispose();
    super.dispose();
  }

  void _showApiSettingsDialog() {
    final urlController = TextEditingController(text: ApiConfig.baseUrl);
    showDialog(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Pengaturan Alamat Server API', style: TextStyle(fontSize: 14, fontWeight: FontWeight.bold)),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text(
              'Gunakan IP jaringan komputer Anda jika testing di HP fisik:\nContoh: http://192.168.1.10:8080/api/v1\nEmulator Android: http://10.0.2.2:8080/api/v1',
              style: TextStyle(fontSize: 11, color: AppTheme.textSecondary),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: urlController,
              decoration: const InputDecoration(
                labelText: 'Base API URL',
                hintText: 'http://10.0.2.2:8080/api/v1',
              ),
              style: const TextStyle(fontSize: 12),
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('Batal'),
          ),
          ElevatedButton(
            onPressed: () {
              ApiConfig.setBaseUrl(urlController.text.trim());
              Navigator.pop(ctx);
              ScaffoldMessenger.of(context).showSnackBar(
                SnackBar(content: Text('Server API diubah ke: ${ApiConfig.baseUrl}')),
              );
            },
            child: const Text('Simpan'),
          ),
        ],
      ),
    );
  }

  Future<void> _handleLogin() async {
    if (!_formKey.currentState!.validate()) return;

    final auth = Provider.of<AuthProvider>(context, listen: false);
    var success = await auth.login(
      _usernameController.text.trim(),
      _passwordController.text.trim(),
    );

    if (!mounted) return;

    final mfa = auth.mfaChallenge;
    if (mfa != null) {
      final data = await Navigator.of(context).push<Map<String, dynamic>>(MaterialPageRoute(
        builder: (_) => TotpScreen(
          mfaToken: mfa['mfa_token'],
          needSetup: mfa['mfa_setup_required'] == true,
          fullName: mfa['full_name'] ?? '',
        ),
      ));
      if (data == null || !mounted) return; // dibatalkan
      await auth.completeLogin(data);
      if (!mounted) return;
      success = true;
    }

    if (success) {
      if (auth.isSopir) {
        Navigator.of(context).pushReplacement(
          MaterialPageRoute(builder: (_) => passwordGate(auth, const DriverMainScreen())),
        );
      } else if (auth.isChecker) {
        Navigator.of(context).pushReplacement(
          MaterialPageRoute(builder: (_) => passwordGate(auth, const CheckerMainScreen())),
        );
      } else if (auth.isGudang) {
        Navigator.of(context).pushReplacement(
          MaterialPageRoute(builder: (_) => passwordGate(auth, const WarehouseMainScreen())),
        );
      } else if (auth.isSales) {
        Navigator.of(context).pushReplacement(
          MaterialPageRoute(builder: (_) => passwordGate(auth, const SalesMainScreen())),
        );
      } else {
        Navigator.of(context).pushReplacement(
          MaterialPageRoute(builder: (_) => passwordGate(auth, const CustomerMainScreen())),
        );
      }
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(auth.errorMessage ?? 'Login gagal, periksa username dan password'),
          backgroundColor: AppTheme.error,
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);

    return Scaffold(
      backgroundColor: const Color(0xFFF4F7F6),
      body: Stack(
        children: [
          // Header hijau bergradasi dengan lingkaran dekoratif
          Container(
            height: 300,
            decoration: const BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [AppTheme.primary, AppTheme.primaryDark],
              ),
            ),
            child: Stack(
              children: [
                Positioned(
                  top: -50,
                  right: -40,
                  child: _decorCircle(170, 0.10),
                ),
                Positioned(
                  top: 110,
                  left: -60,
                  child: _decorCircle(140, 0.08),
                ),
                Positioned(
                  bottom: -30,
                  right: 60,
                  child: _decorCircle(90, 0.08),
                ),
              ],
            ),
          ),
          SafeArea(
            child: Column(
              children: [
                Align(
                  alignment: Alignment.centerRight,
                  child: IconButton(
                    icon: const Icon(Icons.settings, color: Colors.white),
                    tooltip: 'Pengaturan IP Server',
                    onPressed: _showApiSettingsDialog,
                  ),
                ),
                Expanded(
                  child: SingleChildScrollView(
                    keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
                    padding: const EdgeInsets.fromLTRB(22, 0, 22, 24),
                    child: Form(
                      key: _formKey,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          // Branding
                          Center(
                            child: Container(
                              width: 76,
                              height: 76,
                              decoration: BoxDecoration(
                                color: Colors.white,
                                shape: BoxShape.circle,
                                boxShadow: [
                                  BoxShadow(
                                    color: Colors.black.withOpacity(0.18),
                                    blurRadius: 18,
                                    offset: const Offset(0, 8),
                                  ),
                                ],
                              ),
                              child: const Icon(
                                Icons.local_pharmacy,
                                size: 40,
                                color: AppTheme.primaryDark,
                              ),
                            ),
                          ),
                          const SizedBox(height: 14),
                          const Text(
                            'ERP Farmasi',
                            textAlign: TextAlign.center,
                            style: TextStyle(
                              fontSize: 22,
                              fontWeight: FontWeight.w800,
                              color: Colors.white,
                              letterSpacing: 0.3,
                            ),
                          ),
                          const SizedBox(height: 4),
                          Text(
                            'Portal Pelanggan & Petugas',
                            textAlign: TextAlign.center,
                            style: TextStyle(
                              fontSize: 12.5,
                              color: Colors.white.withOpacity(0.9),
                            ),
                          ),
                          const SizedBox(height: 28),

                          // Kartu form
                          Container(
                            padding: const EdgeInsets.fromLTRB(20, 22, 20, 18),
                            decoration: BoxDecoration(
                              color: Colors.white,
                              borderRadius: BorderRadius.circular(18),
                              boxShadow: [
                                BoxShadow(
                                  color: Colors.black.withOpacity(0.08),
                                  blurRadius: 24,
                                  offset: const Offset(0, 10),
                                ),
                              ],
                            ),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                if (auth.sessionNotice != null) ...[
                                  Container(
                                    padding: const EdgeInsets.fromLTRB(12, 10, 4, 10),
                                    decoration: BoxDecoration(
                                      color: const Color(0xFFFFF4E0),
                                      borderRadius: BorderRadius.circular(10),
                                      border: Border.all(color: const Color(0xFFF5C26B)),
                                    ),
                                    child: Row(
                                      crossAxisAlignment: CrossAxisAlignment.start,
                                      children: [
                                        const Padding(
                                          padding: EdgeInsets.only(top: 2),
                                          child: Icon(Icons.schedule, size: 18, color: Color(0xFFB26A00)),
                                        ),
                                        const SizedBox(width: 8),
                                        Expanded(
                                          child: Text(
                                            auth.sessionNotice!,
                                            style: const TextStyle(fontSize: 13, color: Color(0xFF7A4A00), height: 1.35),
                                          ),
                                        ),
                                        IconButton(
                                          visualDensity: VisualDensity.compact,
                                          icon: const Icon(Icons.close, size: 18, color: Color(0xFFB26A00)),
                                          tooltip: 'Tutup',
                                          onPressed: auth.clearSessionNotice,
                                        ),
                                      ],
                                    ),
                                  ),
                                  const SizedBox(height: 16),
                                ],
                                const Text(
                                  'Selamat datang',
                                  style: TextStyle(
                                    fontSize: 18,
                                    fontWeight: FontWeight.bold,
                                    color: AppTheme.textPrimary,
                                  ),
                                ),
                                const SizedBox(height: 3),
                                const Text(
                                  'Masuk untuk melanjutkan ke akun Anda',
                                  style: TextStyle(fontSize: 12, color: AppTheme.textSecondary),
                                ),
                                const SizedBox(height: 20),

                                // Username Input
                                CustomTextField(
                                  label: 'Username atau Email',
                                  hint: 'Masukkan username...',
                                  controller: _usernameController,
                                  keyboardType: TextInputType.emailAddress,
                                  textInputAction: TextInputAction.next,
                                  prefixIcon: const Icon(Icons.person_outline, size: 18),
                                  validator: (v) => (v == null || v.isEmpty) ? 'Username wajib diisi' : null,
                                ),
                                const SizedBox(height: 14),

                                // Password Input
                                CustomTextField(
                                  label: 'Kata Sandi',
                                  hint: 'Masukkan kata sandi...',
                                  controller: _passwordController,
                                  obscureText: _obscurePassword,
                                  textInputAction: TextInputAction.done,
                                  onSubmitted: (_) {
                                    if (auth.status != AuthStatus.loading) _handleLogin();
                                  },
                                  prefixIcon: const Icon(Icons.lock_outline, size: 18),
                                  suffixIcon: IconButton(
                                    icon: Icon(
                                      _obscurePassword ? Icons.visibility_off : Icons.visibility,
                                      size: 18,
                                      color: AppTheme.textMuted,
                                    ),
                                    onPressed: () => setState(() => _obscurePassword = !_obscurePassword),
                                  ),
                                  validator: (v) => (v == null || v.isEmpty) ? 'Kata sandi wajib diisi' : null,
                                ),
                                const SizedBox(height: 22),

                                // Submit Login Button
                                CustomButton(
                                  text: 'Masuk Sekarang',
                                  isLoading: auth.status == AuthStatus.loading,
                                  onPressed: _handleLogin,
                                ),
                                const SizedBox(height: 16),
                                const Divider(height: 1, color: AppTheme.borderLight),
                                const SizedBox(height: 14),

                                // Register Link for Customer
                                Wrap(
                                  alignment: WrapAlignment.center,
                                  children: [
                                    const Text(
                                      'Belum memiliki akun pelanggan? ',
                                      style: TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
                                    ),
                                    GestureDetector(
                                      onTap: () {
                                        Navigator.of(context).push(
                                          MaterialPageRoute(builder: (_) => const RegisterScreen()),
                                        );
                                      },
                                      child: const Text(
                                        'Daftar di Sini',
                                        style: TextStyle(
                                          fontSize: 11.5,
                                          fontWeight: FontWeight.bold,
                                          color: AppTheme.primaryDark,
                                          decoration: TextDecoration.underline,
                                        ),
                                      ),
                                    ),
                                  ],
                                ),
                              ],
                            ),
                          ),
                          const SizedBox(height: 20),
                          const Text(
                            'Sistem Informasi Farmasi',
                            textAlign: TextAlign.center,
                            style: TextStyle(fontSize: 11, color: AppTheme.textMuted),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _decorCircle(double size, double opacity) {
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        color: Colors.white.withOpacity(opacity),
      ),
    );
  }
}
