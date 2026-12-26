import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../../config/app_theme.dart';
import '../../services/stock_app_service.dart';

// Semua dialog di sini memiliki controller-nya sendiri (StatefulWidget) dan membuangnya saat widget dilepas.
// Membuang controller tepat setelah `await showDialog(...)` menyebabkan error "TextEditingController was used after being disposed",
// karena dialog masih tampil selama animasi menutup.

/// Isi jumlah. Mengembalikan {'qty': double} atau {'zero': true}; null = dibatalkan.
Future<Map<String, dynamic>?> showQtyDialog(BuildContext context,
    {required String title, List<Widget> info = const [], required String unitLabel, bool allowZero = false, bool allowPas = false}) {
  return showDialog<Map<String, dynamic>>(
    context: context,
    builder: (_) => _QtyDialog(title: title, info: info, unitLabel: unitLabel, allowZero: allowZero, allowPas: allowPas),
  );
}

class _QtyDialog extends StatefulWidget {
  final String title;
  final List<Widget> info;
  final String unitLabel;
  final bool allowZero;
  final bool allowPas;
  const _QtyDialog({required this.title, required this.info, required this.unitLabel, required this.allowZero, required this.allowPas});

  @override
  State<_QtyDialog> createState() => _QtyDialogState();
}

class _QtyDialogState extends State<_QtyDialog> {
  final _c = TextEditingController();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  void _save() {
    final v = double.tryParse(_c.text.replaceAll(',', '.'));
    Navigator.pop(context, {'qty': v});
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text(widget.title, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.bold)),
      content: SingleChildScrollView(
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          ...widget.info,
          const SizedBox(height: 10),
          TextField(
            controller: _c,
            autofocus: true,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            inputFormatters: [FilteringTextInputFormatter.allow(RegExp(r'[0-9.,]'))],
            onSubmitted: (_) => _save(),
            decoration: InputDecoration(labelText: 'Jumlah fisik (${widget.unitLabel})'),
          ),
        ]),
      ),
      actionsPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
      actions: [
        SizedBox(
          width: double.infinity,
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            if (widget.allowZero || widget.allowPas)
              Row(children: [
                if (widget.allowZero) Expanded(child: OutlinedButton(onPressed: () => Navigator.pop(context, {'zero': true}), style: OutlinedButton.styleFrom(foregroundColor: AppTheme.error, side: const BorderSide(color: AppTheme.error)), child: const Text('Tidak ada (0)'))),
                if (widget.allowZero && widget.allowPas) const SizedBox(width: 8),
                if (widget.allowPas) Expanded(child: OutlinedButton(onPressed: () => Navigator.pop(context, {'pas': true}), style: OutlinedButton.styleFrom(foregroundColor: AppTheme.success, side: const BorderSide(color: AppTheme.success)), child: const Text('Stok pas'))),
              ]),
            if (widget.allowZero || widget.allowPas) const SizedBox(height: 8),
            Row(children: [
              Expanded(child: TextButton(onPressed: () => Navigator.pop(context), child: const Text('Batal'))),
              const SizedBox(width: 8),
              Expanded(child: ElevatedButton(onPressed: _save, child: const Text('Simpan'))),
            ]),
          ]),
        ),
      ],
    );
  }
}

/// Batch baru (ketik): mengembalikan {'batch': String, 'ed': DateTime}; null = dibatalkan.
Future<Map<String, dynamic>?> showNewBatchDialog(BuildContext context) {
  return showDialog<Map<String, dynamic>>(context: context, builder: (_) => const _NewBatchDialog());
}

class _NewBatchDialog extends StatefulWidget {
  const _NewBatchDialog();

  @override
  State<_NewBatchDialog> createState() => _NewBatchDialogState();
}

class _NewBatchDialogState extends State<_NewBatchDialog> {
  final _b = TextEditingController();
  DateTime? _ed;

  @override
  void dispose() {
    _b.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('Batch baru'),
      content: SingleChildScrollView(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Text('Lebih mudah: tutup ini lalu scan LABEL ED barangnya.', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
          TextField(controller: _b, onChanged: (_) => setState(() {}), textCapitalization: TextCapitalization.characters, decoration: const InputDecoration(labelText: 'No. Batch')),
          const SizedBox(height: 8),
          OutlinedButton.icon(
            icon: const Icon(Icons.event_rounded),
            label: Text(_ed == null ? 'Pilih tanggal ED' : '${_ed!.day.toString().padLeft(2, '0')}-${_ed!.month.toString().padLeft(2, '0')}-${_ed!.year}'),
            onPressed: () async {
              final d = await showDatePicker(context: context, initialDate: DateTime.now().add(const Duration(days: 365)), firstDate: DateTime(2020), lastDate: DateTime(2050));
              if (d != null && mounted) setState(() => _ed = d);
            },
          ),
        ]),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('Batal')),
        ElevatedButton(
          onPressed: _b.text.trim().isEmpty || _ed == null ? null : () => Navigator.pop(context, {'batch': _b.text.trim().toUpperCase(), 'ed': _ed}),
          child: const Text('Lanjut'),
        ),
      ],
    );
  }
}

/// Cari obat lewat nama / kode (ke seluruh master). Mengembalikan baris obat yang dipilih.
Future<Map<String, dynamic>?> showProductSearch(BuildContext context) {
  return showModalBottomSheet<Map<String, dynamic>>(
    context: context,
    isScrollControlled: true,
    builder: (_) => const _ProductSearchSheet(),
  );
}

class _ProductSearchSheet extends StatefulWidget {
  const _ProductSearchSheet();

  @override
  State<_ProductSearchSheet> createState() => _ProductSearchSheetState();
}

class _ProductSearchSheetState extends State<_ProductSearchSheet> {
  final _q = TextEditingController();
  List<Map<String, dynamic>> _found = [];
  bool _loading = false;
  int _seq = 0;

  @override
  void dispose() {
    _q.dispose();
    super.dispose();
  }

  Future<void> _search(String v) async {
    final t = v.trim();
    if (t.length < 2) {
      setState(() => _found = []);
      return;
    }
    final my = ++_seq;
    setState(() => _loading = true);
    try {
      final r = await StockAppService.searchProducts(t);
      if (!mounted || my != _seq) return;
      setState(() {
        _found = r;
        _loading = false;
      });
    } catch (_) {
      if (mounted && my == _seq) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final h = MediaQuery.of(context).size.height;
    return SafeArea(
      child: Padding(
        padding: EdgeInsets.only(bottom: MediaQuery.of(context).viewInsets.bottom),
        child: ConstrainedBox(
          constraints: BoxConstraints(maxHeight: h * 0.7),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Padding(
              padding: const EdgeInsets.all(12),
              child: TextField(
                controller: _q,
                autofocus: true,
                decoration: const InputDecoration(hintText: 'Nama / kode obat (min. 2 huruf)', prefixIcon: Icon(Icons.search)),
                onChanged: _search,
              ),
            ),
            if (_loading) const LinearProgressIndicator(minHeight: 2),
            Flexible(
              child: ListView.separated(
                shrinkWrap: true,
                itemCount: _found.length,
                separatorBuilder: (_, __) => const Divider(height: 1),
                itemBuilder: (_, i) => ListTile(
                  title: Text('${_found[i]['name']}', style: const TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
                  subtitle: Text('${_found[i]['code']} • ${_found[i]['unit_name']}${_found[i]['has_barcode'] == true ? '' : ' • belum ada barcode'}', style: const TextStyle(fontSize: 12)),
                  onTap: () => Navigator.pop(context, _found[i]),
                ),
              ),
            ),
          ]),
        ),
      ),
    );
  }
}
