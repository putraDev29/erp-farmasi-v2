import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:intl/intl.dart';

import '../config/app_theme.dart';

// Berat barang dalam gram, dihitung server dari berat satuan terkecil di master item.

double weightNum(dynamic v) => v is num ? v.toDouble() : double.tryParse('${v ?? ''}') ?? 0;

/// 750 → "750 g", 1250 → "1,25 kg"
String fmtWeight(double gram) => gram < 1000
    ? '${NumberFormat('#,##0.##', 'id_ID').format(gram)} g'
    : '${NumberFormat('#,##0.###', 'id_ID').format(gram / 1000)} kg';

/// Berat satu baris: qty × berat 1 satuan.
String lineWeightText(double qty, double unitWeight) => unitWeight > 0 ? fmtWeight(qty * unitWeight) : 'berat belum diisi';

/// Total berat dokumen; [missing] = jumlah item yang beratnya belum diisi di master.
String totalWeightText(double total, int missing) => total <= 0
    ? (missing > 0 ? 'berat belum diisi' : '-')
    : '${fmtWeight(total)}${missing > 0 ? ' ($missing item berat belum diisi)' : ''}';

/// "2,5" → 2.5; kosong / tidak valid → null
double? parseKg(String v) {
  final n = double.tryParse(v.trim().replaceAll(',', '.'));
  return n != null && n > 0 ? n : null;
}

/// Selisih hasil timbang terhadap berat hitungan (gram).
String weightDiffText(double actual, double expected) {
  final d = actual - expected;
  return d.abs() < 1 ? 'sesuai hitungan' : '${d < 0 ? 'kurang' : 'lebih'} ${fmtWeight(d.abs())} dari hitungan';
}

/// Isian berat hasil timbang (kg, boleh kosong), dibandingkan dengan berat hitungan.
class WeighField extends StatefulWidget {
  final TextEditingController controller;
  final double expected;
  final int missing;
  const WeighField({super.key, required this.controller, required this.expected, required this.missing});

  @override
  State<WeighField> createState() => _WeighFieldState();
}

class _WeighFieldState extends State<WeighField> {
  @override
  Widget build(BuildContext context) {
    final kg = parseKg(widget.controller.text);
    final compare = kg != null && widget.expected > 0 && widget.missing == 0;
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(12), border: Border.all(color: AppTheme.borderLight)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text('Berat hitungan: ${totalWeightText(widget.expected, widget.missing)}', style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
        const SizedBox(height: 8),
        TextField(
          controller: widget.controller,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          inputFormatters: [FilteringTextInputFormatter.allow(RegExp(r'[0-9.,]'))],
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            isDense: true,
            labelText: 'Berat hasil timbang (boleh kosong)',
            suffixText: 'kg',
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
          ),
        ),
        if (compare) ...[
          const SizedBox(height: 6),
          Text('Timbangan ${weightDiffText(kg * 1000, widget.expected)}', style: const TextStyle(fontSize: 12.5, color: AppTheme.textPrimary)),
        ],
      ]),
    );
  }
}
