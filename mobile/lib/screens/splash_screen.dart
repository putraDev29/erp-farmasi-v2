import 'package:flutter/material.dart';
import 'sales/sales_main_screen.dart';
import 'package:provider/provider.dart';
import '../config/app_theme.dart';
import '../providers/auth_provider.dart';
import 'auth/login_screen.dart';
import 'driver/driver_main_screen.dart';
import 'customer/customer_main_screen.dart';
import 'warehouse/warehouse_main_screen.dart';
import 'fulfillment/checker_main_screen.dart';
import 'auth/change_password_screen.dart';

class SplashScreen extends StatefulWidget {
  const SplashScreen({super.key});

  @override
  State<SplashScreen> createState() => _SplashScreenState();
}

class _SplashScreenState extends State<SplashScreen> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _checkAuth();
    });
  }

  Future<void> _checkAuth() async {
    final auth = Provider.of<AuthProvider>(context, listen: false);
    await auth.init();

    if (!mounted) return;

    if (auth.isAuthenticated) {
      Navigator.of(context).pushReplacement(
        MaterialPageRoute(builder: (_) => mobileHomeFor(auth)),
      );
    } else {
      Navigator.of(context).pushReplacement(
        MaterialPageRoute(builder: (_) => const LoginScreen()),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Colors.white,
      body: Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Container(
              width: 80,
              height: 80,
              decoration: BoxDecoration(
                color: AppTheme.primaryLight,
                shape: BoxShape.circle,
                border: Border.all(color: AppTheme.primary, width: 2),
              ),
              child: const Icon(
                Icons.local_pharmacy,
                size: 45,
                color: AppTheme.primaryDark,
              ),
            ),
            const SizedBox(height: 20),
            const Text(
              'ERP FARMASI & PBF',
              style: TextStyle(
                fontSize: 18,
                fontWeight: FontWeight.bold,
                letterSpacing: 1.2,
                color: AppTheme.textPrimary,
              ),
            ),
            const SizedBox(height: 6),
            const Text(
              'Apotek Berkat Purnama • PT Berkat Jaya Pharma',
              style: TextStyle(
                fontSize: 12,
                color: AppTheme.textSecondary,
              ),
            ),
            const SizedBox(height: 40),
            const SizedBox(
              width: 24,
              height: 24,
              child: CircularProgressIndicator(
                strokeWidth: 2.5,
                valueColor: AlwaysStoppedAnimation<Color>(AppTheme.primary),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Menentukan layar beranda mobile berdasarkan hak "Akses Mobile" pada kelompok user.
Widget mobileHomeFor(AuthProvider auth) {
  if (auth.isSopir) return passwordGate(auth, const DriverMainScreen());
  if (auth.isChecker) return passwordGate(auth, const CheckerMainScreen());
  if (auth.isGudang) return passwordGate(auth, const WarehouseMainScreen());
  if (auth.isSales) return passwordGate(auth, const SalesMainScreen());
  if (auth.isPelanggan || auth.user?.mobilePermissions == null) {
    return passwordGate(auth, const CustomerMainScreen());
  }
  return const MobileNoAccessScreen();
}

class MobileNoAccessScreen extends StatelessWidget {
  const MobileNoAccessScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context, listen: false);
    return Scaffold(
      backgroundColor: AppTheme.background,
      body: SafeArea(
        child: Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(Icons.lock_outline_rounded, size: 56, color: AppTheme.error),
                const SizedBox(height: 16),
                const Text(
                  'Akses Mobile Tidak Aktif',
                  style: TextStyle(fontSize: 18, fontWeight: FontWeight.bold, color: AppTheme.textPrimary),
                ),
                const SizedBox(height: 8),
                const Text(
                  'Kelompok akses akun Anda belum diberi izin untuk membuka aplikasi mobile. Hubungi Administrator.',
                  textAlign: TextAlign.center,
                  style: TextStyle(fontSize: 13, color: AppTheme.textSecondary),
                ),
                const SizedBox(height: 20),
                ElevatedButton.icon(
                  onPressed: () async {
                    final nav = Navigator.of(context);
                    await auth.logout();
                    nav.pushAndRemoveUntil(MaterialPageRoute(builder: (_) => const LoginScreen()), (r) => false);
                  },
                  icon: const Icon(Icons.logout_rounded, size: 18),
                  label: const Text('Keluar Akun'),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
