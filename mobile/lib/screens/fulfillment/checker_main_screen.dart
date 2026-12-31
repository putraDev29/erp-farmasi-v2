import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../auth/login_screen.dart';
import 'cancel_alert_screen.dart';
import 'fulfillment_history_screen.dart';
import 'fulfillment_queue_screen.dart';
import '../stock/stock_hub_tab.dart';
import '../../services/notification_service.dart';

/// Beranda user Checker: antrian nota yang sudah dipick dan menunggu pengecekan.
class CheckerMainScreen extends StatelessWidget {
  const CheckerMainScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);
    NotificationService.start(); // idempoten
    CheckerCancelAlert.start(); // idempoten
    final name = auth.user?.fullName ?? 'Checker';
    final showStock = auth.user?.canMobileStock ?? true;
    final canVerify = auth.user?.canMobileVerifyBarcode ?? true;
    return DefaultTabController(
      key: ValueKey('checker_$showStock'),
      length: showStock ? 3 : 2,
      child: Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(
          backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle,
          foregroundColor: AppTheme.textPrimary,
          elevation: 0,
          title: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(name, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
            const Text('CHECKER • Pengecekan nota sebelum kirim',
                style: TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
          ]),
          actions: [
            IconButton(
              icon: const Icon(Icons.logout_rounded, size: 21),
              tooltip: 'Keluar Akun',
              onPressed: () async {
                final ok = await showDialog<bool>(
                  context: context,
                  builder: (ctx) => AlertDialog(
                    title: const Text('Keluar dari akun?'),
                    actions: [
                      TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
                      ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Keluar')),
                    ],
                  ),
                );
                if (ok != true || !context.mounted) return;
                final nav = Navigator.of(context);
                await auth.logout();
                nav.pushAndRemoveUntil(MaterialPageRoute(builder: (_) => const LoginScreen()), (r) => false);
              },
            ),
          ],
          bottom: TabBar(
            labelColor: AppTheme.primaryDark,
            unselectedLabelColor: AppTheme.textSecondary,
            indicatorColor: AppTheme.primary,
            labelStyle: const TextStyle(fontWeight: FontWeight.bold, fontSize: 13),
            tabs: [
              const Tab(
                  height: 44,
                  child: Row(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [Icon(Icons.fact_check_outlined, size: 18), SizedBox(width: 6), Text('Antrian Cek')])),
              const Tab(
                  height: 44,
                  child: Row(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [Icon(Icons.history_rounded, size: 18), SizedBox(width: 6), Text('Riwayat')])),
              if (showStock)
                const Tab(
                    height: 44,
                    child: Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [Icon(Icons.fact_check_rounded, size: 18), SizedBox(width: 6), Text('Stok')])),
            ],
          ),
        ),
        body: TabBarView(children: [
          const FulfillmentQueueView(stage: 'CHECK'),
          const FulfillmentHistoryView(stage: 'CHECK'),
          if (showStock) StockHubTab(canVerify: canVerify),
        ]),
      ),
    );
  }
}
