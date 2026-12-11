import 'dart:async';

import 'package:flutter/material.dart';
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';

import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../services/notification_service.dart';
import '../../services/sales_app_service.dart';
import '../driver/driver_main_screen.dart';
import '../auth/login_screen.dart';
import 'incentive_screen.dart';
import 'sales_order_form.dart';

final _rp = NumberFormat.currency(locale: 'id_ID', symbol: 'Rp ', decimalDigits: 0);
String _q(double v) => v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toStringAsFixed(2);
String _err(Object e) => e.toString().replaceAll('Exception: ', '');

/// Aplikasi Sales lapangan: Buat Pesanan (SO) → Admin memproses → pantau status sampai diterima pelanggan.
class SalesMainScreen extends StatefulWidget {
  const SalesMainScreen({super.key});

  @override
  State<SalesMainScreen> createState() => _SalesMainScreenState();
}

class _SalesMainScreenState extends State<SalesMainScreen> {
  int _tab = 0;
  final _ordersKey = GlobalKey<_MyOrdersTabState>();

  @override
  Widget build(BuildContext context) {
    final name = Provider.of<AuthProvider>(context).user?.fullName ?? 'Sales';
    NotificationService.start(); // idempoten: kabar antaran "Dibawa Sales"
    final selectedBg = WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? AppTheme.primary : Colors.white);
    final selectedFg = WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? Colors.white : AppTheme.textSecondary);
    // Warna sama dengan marketplace pelanggan: header, tombol & pilihan aktif hijau utama
    return Theme(
      data: Theme.of(context).copyWith(
        segmentedButtonTheme: SegmentedButtonThemeData(style: ButtonStyle(backgroundColor: selectedBg, foregroundColor: selectedFg)),
      ),
      child: Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(
          title: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(name, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold, color: Colors.white)),
            const Text('Aplikasi Sales PBF', style: TextStyle(fontSize: 10, color: Colors.white70)),
          ]),
        ),
        body: SafeArea(
          child: IndexedStack(index: _tab, children: [
            NewOrderTab(
                active: _tab == 0,
                onSubmitted: () {
                  setState(() => _tab = 1);
                  _ordersKey.currentState?.load();
                }),
            _MyOrdersTab(key: _ordersKey),
            const DeliveryTabs(),
            IncentiveTab(active: _tab == 3),
            const _AccountTab(),
          ]),
        ),
        bottomNavigationBar: NavigationBar(
          selectedIndex: _tab,
          indicatorColor: AppTheme.primaryLight,
          onDestinationSelected: (i) {
            setState(() => _tab = i);
            if (i == 1) _ordersKey.currentState?.load();
          },
          destinations: const [
            NavigationDestination(
                icon: Icon(Icons.add_shopping_cart_outlined), selectedIcon: Icon(Icons.add_shopping_cart, color: AppTheme.primaryDark), label: 'Buat Pesanan'),
            NavigationDestination(
                icon: Icon(Icons.receipt_long_outlined), selectedIcon: Icon(Icons.receipt_long, color: AppTheme.primaryDark), label: 'Pesanan Saya'),
            NavigationDestination(
                icon: Icon(Icons.local_shipping_outlined), selectedIcon: Icon(Icons.local_shipping, color: AppTheme.primaryDark), label: 'Antar Barang'),
            NavigationDestination(
                icon: Icon(Icons.emoji_events_outlined), selectedIcon: Icon(Icons.emoji_events, color: AppTheme.primaryDark), label: 'Insentif'),
            NavigationDestination(icon: Icon(Icons.person_outline), selectedIcon: Icon(Icons.person, color: AppTheme.primaryDark), label: 'Akun'),
          ],
        ),
      ),
    );
  }
}

// ═════════════════════════ PESANAN SAYA ═════════════════════════
const _stages = ['SO_MASUK', 'DIPROSES', 'PICKING', 'PENGECEKAN', 'SIAP_KIRIM', 'DIKIRIM', 'SELESAI'];
const _stageShort = ['SO masuk', 'Diproses', 'Diambil', 'Dicek', 'Siap kirim', 'Dikirim', 'Diterima'];

Color _stageColor(String s) => switch (s) {
      'SELESAI' => AppTheme.success,
      'DIKIRIM' || 'SIAP_KIRIM' => AppTheme.primaryDark,
      'PICKING' || 'PENGECEKAN' => AppTheme.secondary,
      'BATAL' => AppTheme.error,
      _ => AppTheme.warning,
    };

class _MyOrdersTab extends StatefulWidget {
  const _MyOrdersTab({super.key});

  @override
  State<_MyOrdersTab> createState() => _MyOrdersTabState();
}

class _MyOrdersTabState extends State<_MyOrdersTab> {
  List<SalesOrderRow> _list = [];
  bool _loading = true;
  String? _error;
  String _filter = 'AKTIF';
  Timer? _poll;

  @override
  void initState() {
    super.initState();
    load();
    _poll = Timer.periodic(const Duration(seconds: 60), (_) => load(silent: true));
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  Future<void> load({bool silent = false}) async {
    if (!silent && mounted) setState(() => _loading = true);
    try {
      final l = await SalesAppService.myOrders();
      if (mounted)
        setState(() {
          _list = l;
          _error = null;
          _loading = false;
        });
    } catch (e) {
      if (mounted)
        setState(() {
          _error = _err(e);
          _loading = false;
        });
    }
  }

  @override
  Widget build(BuildContext context) {
    final shown = _list.where((o) {
      if (_filter == 'AKTIF') return o.stage != 'SELESAI' && o.stage != 'BATAL';
      if (_filter == 'SELESAI') return o.stage == 'SELESAI' || o.stage == 'BATAL';
      return true;
    }).toList();
    return Column(children: [
      Container(
        color: Colors.white,
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          const Text('Pesanan Saya', style: TextStyle(fontSize: 17, fontWeight: FontWeight.bold)),
          const SizedBox(height: 8),
          SegmentedButton<String>(
            showSelectedIcon: false,
            segments: [
              ButtonSegment(value: 'AKTIF', label: Text('Berjalan (${_list.where((o) => o.stage != 'SELESAI' && o.stage != 'BATAL').length})')),
              const ButtonSegment(value: 'SELESAI', label: Text('Selesai')),
              const ButtonSegment(value: 'SEMUA', label: Text('Semua')),
            ],
            selected: {_filter},
            onSelectionChanged: (s) => setState(() => _filter = s.first),
          ),
        ]),
      ),
      Expanded(
        child: _loading
            ? const Center(child: CircularProgressIndicator())
            : RefreshIndicator(
                onRefresh: load,
                child: ListView(
                  padding: const EdgeInsets.all(14),
                  children: [
                    if (_error != null) Text(_error!, style: const TextStyle(color: AppTheme.error)),
                    if (shown.isEmpty && _error == null)
                      const Padding(
                        padding: EdgeInsets.only(top: 80),
                        child: Column(children: [
                          Icon(Icons.receipt_long_outlined, size: 52, color: AppTheme.textMuted),
                          SizedBox(height: 8),
                          Text('Belum ada pesanan', style: TextStyle(color: AppTheme.textSecondary)),
                        ]),
                      ),
                    ...shown.map(_orderCard),
                  ],
                ),
              ),
      ),
    ]);
  }

  Widget _orderCard(SalesOrderRow o) {
    final idx = _stages.indexOf(o.stage);
    final c = _stageColor(o.stage);
    return Card(
      elevation: 0,
      margin: const EdgeInsets.only(bottom: 10),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => _OrderDetailScreen(id: o.id, title: o.orderNo))),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Expanded(child: Text(o.customerName, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 14))),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                decoration: BoxDecoration(color: c.withValues(alpha: 0.12), borderRadius: BorderRadius.circular(6)),
                child: Text(o.stageLabel, style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.bold, color: c)),
              ),
            ]),
            const SizedBox(height: 2),
            Text(
              [o.orderNo, if (o.invoiceNo.isNotEmpty) o.invoiceNo, if (o.date != null) DateFormat('dd/MM/yy HH:mm').format(o.date!)].join(' • '),
              style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
            ),
            const SizedBox(height: 4),
            Row(children: [
              Icon(o.source == 'SALES_WEB' ? Icons.computer : Icons.phone_android, size: 13, color: AppTheme.primaryDark),
              const SizedBox(width: 4),
              Expanded(
                child: Text('${o.source == 'SALES_WEB' ? 'Sales Web' : 'Sales Mobile'} • ${o.salesName}',
                    overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 11.5, color: AppTheme.primaryDark, fontWeight: FontWeight.w600)),
              ),
            ]),
            const SizedBox(height: 4),
            Text('${o.itemCount} obat • ${_rp.format(o.total)}', style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600)),
            if (idx >= 0) ...[
              const SizedBox(height: 10),
              Row(
                children: List.generate(
                    _stages.length,
                    (i) => Expanded(
                          child: Container(
                            height: 5,
                            margin: const EdgeInsets.symmetric(horizontal: 1.5),
                            decoration: BoxDecoration(
                              color: i <= idx ? c : const Color(0xFFE2E8F0),
                              borderRadius: BorderRadius.circular(3),
                            ),
                          ),
                        )),
              ),
            ],
          ]),
        ),
      ),
    );
  }
}

class _OrderDetailScreen extends StatefulWidget {
  final String id;
  final String title;
  const _OrderDetailScreen({required this.id, required this.title});

  @override
  State<_OrderDetailScreen> createState() => _OrderDetailScreenState();
}

class _OrderDetailScreenState extends State<_OrderDetailScreen> {
  SalesOrderDetail? _d;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final d = await SalesAppService.orderDetail(widget.id);
      if (mounted) setState(() => _d = d);
    } catch (e) {
      if (mounted) setState(() => _error = _err(e));
    }
  }

  @override
  Widget build(BuildContext context) {
    final d = _d;
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(title: Text(widget.title)),
      body: d == null
          ? Center(child: _error != null ? Text(_error!) : const CircularProgressIndicator())
          : RefreshIndicator(
              onRefresh: _load,
              child: ListView(padding: const EdgeInsets.all(14), children: [
                _timeline(d.progress),
                if (d.cancellations.isNotEmpty) ...[
                  const SizedBox(height: 12),
                  Container(
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(color: const Color(0xFFFFF1F2), borderRadius: BorderRadius.circular(10)),
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      const Text('Item dibatalkan', style: TextStyle(fontWeight: FontWeight.bold, color: AppTheme.error)),
                      ...d.cancellations.map((c) => Text('• ${c['product_name']} ${_q((c['qty'] as num?)?.toDouble() ?? 0)} ${c['unit_name']} — ${c['reason']}',
                          style: const TextStyle(fontSize: 12))),
                    ]),
                  ),
                ],
                const SizedBox(height: 14),
                const Text('Obat dipesan', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 14)),
                const SizedBox(height: 6),
                ...d.lines.map((l) => ListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      title: Text(l.productName, style: const TextStyle(fontWeight: FontWeight.w600)),
                      subtitle: Text('${_q(l.qty)} ${l.unitName} × ${_rp.format(l.price)}'),
                      trailing: Text(_rp.format(l.subtotal), style: const TextStyle(fontWeight: FontWeight.bold)),
                    )),
                const Divider(),
                Row(children: [
                  const Text('Total', style: TextStyle(fontWeight: FontWeight.bold)),
                  const Spacer(),
                  Text(_rp.format(d.progress.total), style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 16)),
                ]),
              ]),
            ),
    );
  }

  Widget _timeline(SalesOrderRow o) {
    final idx = o.stage == 'BATAL' ? -1 : _stages.indexOf(o.stage);
    final info = <String, String>{
      'DIPROSES': o.invoiceNo.isNotEmpty ? 'Invoice ${o.invoiceNo}' : '',
      'PICKING': o.pickerName.isNotEmpty ? 'Picker: ${o.pickerName}' : '',
      'PENGECEKAN': o.checkerName.isNotEmpty ? 'Checker: ${o.checkerName}' : '',
      'DIKIRIM': [if (o.courier.isNotEmpty) o.courier, if (o.shippedAt != null) DateFormat('dd/MM/yy HH:mm').format(o.shippedAt!)].join(' • '),
      'SELESAI': o.receivedDate != null ? DateFormat('dd/MM/yyyy').format(o.receivedDate!) : '',
    };
    return Card(
      elevation: 0,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(o.customerName, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15)),
          const SizedBox(height: 2),
          Text(o.stageLabel, style: TextStyle(color: _stageColor(o.stage), fontWeight: FontWeight.bold)),
          const SizedBox(height: 12),
          if (o.stage == 'BATAL')
            const Text('Pesanan dibatalkan', style: TextStyle(color: AppTheme.error))
          else
            ...List.generate(_stages.length, (i) {
              final done = i <= idx;
              final cur = i == idx;
              final c = done ? _stageColor(o.stage) : AppTheme.textMuted;
              final sub = info[_stages[i]] ?? '';
              return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Column(children: [
                  Icon(done ? (cur ? Icons.radio_button_checked : Icons.check_circle) : Icons.radio_button_unchecked, size: 20, color: c),
                  if (i < _stages.length - 1) Container(width: 2, height: 22, color: i < idx ? c : const Color(0xFFE2E8F0)),
                ]),
                const SizedBox(width: 10),
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.only(top: 1),
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(_stageShort[i],
                          style: TextStyle(fontWeight: cur ? FontWeight.bold : FontWeight.w500, color: done ? AppTheme.textPrimary : AppTheme.textMuted)),
                      if (done && sub.isNotEmpty) Text(sub, style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
                    ]),
                  ),
                ),
              ]);
            }),
        ]),
      ),
    );
  }
}

// ═════════════════════════ AKUN ═════════════════════════
class _AccountTab extends StatelessWidget {
  const _AccountTab();

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);
    final u = auth.user;
    final name = u?.fullName ?? 'Sales';
    return ListView(padding: const EdgeInsets.all(20), children: [
      const SizedBox(height: 20),
      CircleAvatar(
        radius: 38,
        backgroundColor: AppTheme.primaryLight,
        child: Text(name.isEmpty ? 'S' : name[0].toUpperCase(), style: const TextStyle(fontSize: 30, fontWeight: FontWeight.bold, color: AppTheme.primaryDark)),
      ),
      const SizedBox(height: 12),
      Text(name, textAlign: TextAlign.center, style: const TextStyle(fontSize: 18, fontWeight: FontWeight.bold)),
      Text('SALES • ${u?.username ?? ''}', textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.textSecondary)),
      const SizedBox(height: 28),
      Card(
        elevation: 0,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
        child: const Padding(
          padding: EdgeInsets.all(14),
          child: Text(
            'Alur: Anda kirim SO → Admin memproses & membuat invoice → Gudang mengambil barang → Checker memeriksa → dikirim ke pelanggan. '
            'Status setiap pesanan bisa dipantau di Pesanan Saya.',
            style: TextStyle(fontSize: 12.5, color: AppTheme.textSecondary, height: 1.4),
          ),
        ),
      ),
      const SizedBox(height: 20),
      OutlinedButton.icon(
        style: OutlinedButton.styleFrom(
          foregroundColor: AppTheme.error,
          side: const BorderSide(color: AppTheme.error),
          padding: const EdgeInsets.symmetric(vertical: 14),
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        ),
        onPressed: () async {
          final nav = Navigator.of(context);
          await auth.logout();
          nav.pushAndRemoveUntil(MaterialPageRoute(builder: (_) => const LoginScreen()), (r) => false);
        },
        icon: const Icon(Icons.logout),
        label: const Text('Keluar', style: TextStyle(fontWeight: FontWeight.bold)),
      ),
    ]);
  }
}
