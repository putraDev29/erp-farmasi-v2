import 'package:flutter/material.dart';

/// Toast hasil aksi: hijau = berhasil, merah = gagal. Menggantikan toast sebelumnya supaya tidak menumpuk.
void stockToast(BuildContext context, String message, {required bool ok}) {
  if (!context.mounted || message.isEmpty) return;
  final m = ScaffoldMessenger.of(context);
  m.hideCurrentSnackBar();
  m.showSnackBar(SnackBar(
    behavior: SnackBarBehavior.floating,
    backgroundColor: ok ? const Color(0xFF16A34A) : const Color(0xFFE11D48),
    duration: Duration(seconds: ok ? 3 : 5),
    margin: const EdgeInsets.fromLTRB(12, 0, 12, 16),
    content: Row(children: [
      Icon(ok ? Icons.check_circle_rounded : Icons.error_rounded, color: Colors.white, size: 22),
      const SizedBox(width: 10),
      Expanded(child: Text(message, style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w600))),
    ]),
  ));
}
