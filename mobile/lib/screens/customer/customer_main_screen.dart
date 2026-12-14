import 'dart:async';
import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../providers/cart_provider.dart';
import '../../services/notification_service.dart';
import '../auth/login_screen.dart';
import 'catalog_screen.dart';
import 'cart_screen.dart';
import 'order_history_screen.dart';
import 'business_registration_screen.dart';

class CustomerMainScreen extends StatefulWidget {
  final int initialIndex;

  const CustomerMainScreen({super.key, this.initialIndex = 0});

  @override
  State<CustomerMainScreen> createState() => _CustomerMainScreenState();
}

class _CustomerMainScreenState extends State<CustomerMainScreen> with WidgetsBindingObserver {
  late int _currentIndex;
  StreamSubscription? _sub;

  @override
  void initState() {
    super.initState();
    _currentIndex = widget.initialIndex;
    WidgetsBinding.instance.addObserver(this);
    final auth = context.read<AuthProvider>();
    // Hasil verifikasi & perubahan data dari web langsung tampil
    _sub = NotificationService.events.listen((e) {
      if (!e.event.startsWith('customer_')) return;
      auth.refreshProfile();
      if (e.title.isEmpty || !mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(
        content: Text('${e.title}\n${e.body}'),
        backgroundColor: e.event == 'customer_rejected' || e.event == 'customer_order_rejected'
            ? AppTheme.error
            : e.event == 'customer_waiting'
                ? AppTheme.warning
                : AppTheme.success,
        duration: const Duration(seconds: 5),
      ));
    });
    NotificationService.start();
    WidgetsBinding.instance.addPostFrameCallback((_) => auth.refreshProfile());
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) context.read<AuthProvider>().refreshProfile();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _sub?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final cart = Provider.of<CartProvider>(context);
    final auth = Provider.of<AuthProvider>(context);
    final public = auth.customer?.isPublic ?? false; // pelanggan umum tidak punya registrasi usaha
    final custName = auth.customer?.name ?? auth.user?.fullName ?? 'Pelanggan';

    return Scaffold(
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              custName,
              style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold, color: Colors.white),
              overflow: TextOverflow.ellipsis,
            ),
            Row(children: [
              Icon(public ? Icons.person_outline : auth.customer?.isVerified == true ? Icons.verified : auth.customer?.isRejected == true ? Icons.cancel : Icons.schedule,
                  size: 12, color: Colors.white),
              const SizedBox(width: 4),
              Flexible(child: Text(public ? 'Pelanggan Umum' : auth.customer?.verificationStatus ?? 'Data usaha belum terhubung', overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 11, color: Colors.white))),
            ]),
          ],
        ),
        actions: [
          IconButton(
            icon: const Icon(Icons.logout, size: 20),
            tooltip: 'Keluar',
            onPressed: () async {
              final confirm = await showDialog<bool>(
                context: context,
                builder: (ctx) => AlertDialog(
                  title: const Text('Keluar dari Akun?', style: TextStyle(fontSize: 14, fontWeight: FontWeight.bold)),
                  content: const Text('Apakah Anda yakin ingin keluar dari aplikasi?'),
                  actions: [
                    TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
                    ElevatedButton(
                      style: ElevatedButton.styleFrom(backgroundColor: AppTheme.error),
                      onPressed: () => Navigator.pop(ctx, true),
                      child: const Text('Keluar'),
                    ),
                  ],
                ),
              );

              if (confirm == true && mounted) {
                cart.clear(); // keranjang tidak terbawa ke akun lain
                await auth.logout();
                Navigator.of(context).pushAndRemoveUntil(
                  MaterialPageRoute(builder: (_) => const LoginScreen()),
                  (route) => false,
                );
              }
            },
          ),
        ],
      ),
      body: IndexedStack(
        index: _currentIndex,
        children: [
          const CatalogScreen(),
          const CartScreen(),
          const OrderHistoryScreen(),
          if (!public) const BusinessRegistrationScreen(),
        ],
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _currentIndex,
        onDestinationSelected: (idx) {
          setState(() => _currentIndex = idx);
          if (idx == 3) auth.refreshProfile();
        },
        indicatorColor: AppTheme.primaryLight,
        destinations: [
          const NavigationDestination(
            icon: Icon(Icons.medication_outlined),
            selectedIcon: Icon(Icons.medication, color: AppTheme.primaryDark),
            label: 'Katalog Obat',
          ),
          NavigationDestination(
            icon: Badge(
              isLabelVisible: cart.itemCount > 0,
              label: Text(cart.itemCount.toString()),
              backgroundColor: AppTheme.primaryDark,
              child: const Icon(Icons.shopping_cart_outlined),
            ),
            selectedIcon: Badge(
              isLabelVisible: cart.itemCount > 0,
              label: Text(cart.itemCount.toString()),
              backgroundColor: AppTheme.primaryDark,
              child: const Icon(Icons.shopping_cart, color: AppTheme.primaryDark),
            ),
            label: 'Keranjang',
          ),
          const NavigationDestination(
            icon: Icon(Icons.receipt_long_outlined),
            selectedIcon: Icon(Icons.receipt_long, color: AppTheme.primaryDark),
            label: 'Pesanan Saya',
          ),
          if (!public) const NavigationDestination(
            icon: Icon(Icons.assignment_outlined),
            selectedIcon: Icon(Icons.assignment, color: AppTheme.primaryDark),
            label: 'Registrasi Usaha',
          ),
        ],
      ),
    );
  }
}
