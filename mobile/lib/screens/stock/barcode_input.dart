import 'package:flutter/material.dart';
import '../../config/app_theme.dart';
import '../fulfillment/camera_scanner_screen.dart';

/// Minta barcode dari petugas: bisa scan kamera, mengetik, atau memakai alat scan (keyboard) lalu Enter.
/// Mengembalikan barcode (huruf besar, tanpa spasi pinggir) atau null bila dibatalkan.
Future<String?> askBarcode(BuildContext context, {required String title, String? subtitle, String okLabel = 'Lanjut'}) {
  final c = TextEditingController();
  return showDialog<String>(
    context: context,
    builder: (ctx) => AlertDialog(
      title: Text(title, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
      content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
        if (subtitle != null) Padding(padding: const EdgeInsets.only(bottom: 10), child: Text(subtitle, style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary))),
        TextField(
          controller: c,
          autofocus: true,
          textCapitalization: TextCapitalization.characters,
          textInputAction: TextInputAction.done,
          onSubmitted: (v) => Navigator.pop(ctx, v.trim().toUpperCase()),
          decoration: InputDecoration(
            labelText: 'Barcode',
            hintText: 'ketik / scan dengan alat',
            suffixIcon: IconButton(
              icon: const Icon(Icons.qr_code_scanner_rounded, color: AppTheme.primaryDark),
              tooltip: 'Scan dengan kamera',
              onPressed: () async {
                final code = await CameraScannerScreen.open(ctx, title);
                if (code != null && ctx.mounted) Navigator.pop(ctx, code.trim().toUpperCase());
              },
            ),
          ),
        ),
      ]),
      actions: [
        TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Batal')),
        ElevatedButton(onPressed: () => Navigator.pop(ctx, c.text.trim().toUpperCase()), child: Text(okLabel)),
      ],
    ),
  ).then((v) => (v == null || v.isEmpty) ? null : v);
}
