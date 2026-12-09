import 'package:flutter/material.dart';

import '../../config/app_theme.dart';
import 'fulfillment_history_screen.dart';
import 'fulfillment_queue_screen.dart';

/// Tab Picking (HP gudang): Antrian tugas + riwayat invoice yang saya picking, dipisah per status.
class PickingTab extends StatefulWidget {
  const PickingTab({super.key});

  @override
  State<PickingTab> createState() => _PickingTabState();
}

class _PickingTabState extends State<PickingTab> {
  String _sel = 'ANTRIAN';

  static const _tabs = [
    ('ANTRIAN', 'Antrian & Tugas', Icons.inbox_outlined),
    ('MENUNGGU_CEK', 'Menunggu Cek', Icons.hourglass_top),
    ('CEK', 'Sedang Dicek', Icons.fact_check_outlined),
    ('REVISI', 'Revisi', Icons.replay),
    ('SIAP_KIRIM', 'Siap Kirim', Icons.inventory_2_outlined),
    ('DIKIRIM', 'Dikirim', Icons.local_shipping_outlined),
    ('SELESAI', 'Selesai', Icons.check_circle_outline),
    ('BATAL', 'Batal', Icons.block),
    ('SEMUA', 'Semua Riwayat', Icons.history),
  ];

  @override
  Widget build(BuildContext context) {
    return Column(children: [
      Container(
        color: AppTheme.background,
        padding: const EdgeInsets.fromLTRB(14, 10, 14, 2),
        child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(children: [
            for (final t in _tabs)
              Padding(
                padding: const EdgeInsets.only(right: 6),
                child: InkWell(
                  borderRadius: BorderRadius.circular(20),
                  onTap: () => setState(() => _sel = t.$1),
                  child: AnimatedContainer(
                    duration: const Duration(milliseconds: 180),
                    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
                    decoration: BoxDecoration(
                      color: _sel == t.$1 ? AppTheme.primaryDark : Colors.white,
                      borderRadius: BorderRadius.circular(20),
                      border: Border.all(color: _sel == t.$1 ? AppTheme.primaryDark : const Color(0xFFCBD5E1)),
                    ),
                    child: Row(mainAxisSize: MainAxisSize.min, children: [
                      Icon(t.$3, size: 15, color: _sel == t.$1 ? Colors.white : AppTheme.textSecondary),
                      const SizedBox(width: 5),
                      Text(t.$2,
                          style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w600,
                              color: _sel == t.$1 ? Colors.white : AppTheme.textPrimary)),
                    ]),
                  ),
                ),
              ),
          ]),
        ),
      ),
      Expanded(
        child: _sel == 'ANTRIAN'
            ? const FulfillmentQueueView(stage: 'PICK')
            : FulfillmentHistoryView(
                key: ValueKey(_sel),
                stage: 'PICK',
                positionFilter: _sel == 'SEMUA' ? null : _sel,
              ),
      ),
    ]);
  }
}
