import 'package:flutter/material.dart';
import '../../config/app_theme.dart';
import 'barcode_register_screen.dart';
import 'barcode_verify_screen.dart';
import 'opname_list_screen.dart';

/// Menu stok di HP gudang: daftar barcode, stock opname, dan (checker / admin) verifikasi barcode.
class StockHubTab extends StatelessWidget {
  final bool canVerify;
  const StockHubTab({super.key, this.canVerify = false});

  Widget _card(BuildContext context, IconData icon, String title, String sub, Widget page) {
    return Card(
      child: ListTile(
        contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        leading: CircleAvatar(backgroundColor: AppTheme.primaryLight, child: Icon(icon, color: AppTheme.primaryDark)),
        title: Text(title, style: const TextStyle(fontWeight: FontWeight.bold)),
        subtitle: Text(sub, style: const TextStyle(fontSize: 12)),
        trailing: const Icon(Icons.chevron_right_rounded),
        onTap: () => Navigator.push(context, MaterialPageRoute(builder: (_) => page)),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return ListView(padding: const EdgeInsets.all(12), children: [
      _card(context, Icons.fact_check_rounded, 'Stock Opname', 'Hitung stok fisik dengan scan (hitung buta)', const OpnameListScreen()),
      _card(context, Icons.qr_code_2_rounded, 'Daftar Barcode', 'Pasang barcode pabrik ke obat yang belum punya', const BarcodeRegisterScreen()),
      if (canVerify) _card(context, Icons.verified_rounded, 'Verifikasi Barcode', 'Cek usulan barcode dengan scan ulang barang', const BarcodeVerifyScreen()),
    ]);
  }
}
