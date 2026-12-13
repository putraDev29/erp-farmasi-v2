import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import 'config/app_theme.dart';
import 'providers/auth_provider.dart';
import 'providers/cart_provider.dart';
import 'providers/catalog_provider.dart';
import 'providers/warehouse_provider.dart';
import 'screens/splash_screen.dart';
import 'screens/fulfillment/cancel_alert_screen.dart';
import 'services/busy.dart';
import 'services/notification_service.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  WidgetsBinding.instance.addObserver(BusyBackGuard());
  await NotificationService.init();
  runApp(const ErpFarmasiApp());
}

class ErpFarmasiApp extends StatelessWidget {
  const ErpFarmasiApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MultiProvider(
      providers: [
        ChangeNotifierProvider(create: (_) => AuthProvider()),
        ChangeNotifierProvider(create: (_) => CartProvider()),
        ChangeNotifierProvider(create: (_) => CatalogProvider()),
        ChangeNotifierProvider(create: (_) => WarehouseProvider()),
      ],
      child: MaterialApp(
        title: 'ERP Farmasi Mobile',
        navigatorKey: CancelAlert.navigatorKey,
        debugShowCheckedModeBanner: false,
        theme: AppTheme.lightTheme,
        builder: (_, child) => BusyOverlay(child: child!),
        home: const SplashScreen(),
      ),
    );
  }
}
