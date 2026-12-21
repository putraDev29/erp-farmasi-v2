import 'package:flutter/material.dart';
import '../../config/app_theme.dart';
import '../../services/stock_app_service.dart';
import 'opname_count_screen.dart';

/// Daftar lembar stock opname yang sedang dihitung. Boleh dihitung beberapa orang sekaligus.
class OpnameListScreen extends StatefulWidget {
  const OpnameListScreen({super.key});

  @override
  State<OpnameListScreen> createState() => _OpnameListScreenState();
}

class _OpnameListScreenState extends State<OpnameListScreen> {
  List<Map<String, dynamic>> _rows = [];
  bool _loading = true;
  String _err = '';

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final r = await StockAppService.sheets();
      if (!mounted) return;
      setState(() {
        _rows = r;
        _loading = false;
        _err = '';
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _err = e.toString().replaceFirst('Exception: ', '');
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(title: const Text('Stock Opname'), backgroundColor: Colors.white,
        titleTextStyle: AppTheme.darkTitle, foregroundColor: AppTheme.textPrimary, elevation: 0, actions: [
        IconButton(icon: const Icon(Icons.refresh_rounded), onPressed: _load),
      ]),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _err.isNotEmpty
              ? Center(child: Padding(padding: const EdgeInsets.all(24), child: Text(_err, style: const TextStyle(color: AppTheme.error))))
              : _rows.isEmpty
                  ? const Center(child: Text('Belum ada lembar opname yang dibuka.\nMinta Admin membuat lembar di web.', textAlign: TextAlign.center))
                  : ListView.separated(
                      padding: const EdgeInsets.all(12),
                      itemCount: _rows.length + 1,
                      separatorBuilder: (_, __) => const SizedBox(height: 8),
                      itemBuilder: (_, i) {
                        if (i == 0) {
                          return Padding(
                            padding: const EdgeInsets.fromLTRB(4, 4, 4, 0),
                            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                              Text('Daftar Stock Opname (${_rows.length})', style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold, color: AppTheme.textPrimary)),
                              const Text('Pilih lembar untuk mulai menghitung stok.', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                            ]),
                          );
                        }
                        final s = _rows[i - 1];
                        final total = (s['total_rows'] as num?)?.toInt() ?? 0;
                        final done = (s['counted_rows'] as num?)?.toInt() ?? 0;
                        final awal = s['kind'] == 'SALDO_AWAL';
                        return Card(
                          child: ListTile(
                            title: Text('${s['opname_no']}', style: const TextStyle(fontWeight: FontWeight.bold)),
                            subtitle: Text('${awal ? 'SALDO AWAL • ' : ''}${s['warehouse_name']} • ${s['scope']}\n${awal ? '$done baris dihitung' : '$done dari $total baris dihitung'}'),
                            isThreeLine: true,
                            trailing: const Icon(Icons.chevron_right_rounded),
                            onTap: () async {
                              await Navigator.push(context, MaterialPageRoute(builder: (_) => OpnameCountScreen(sheet: s)));
                              _load();
                            },
                          ),
                        );
                      },
                    ),
    );
  }
}
