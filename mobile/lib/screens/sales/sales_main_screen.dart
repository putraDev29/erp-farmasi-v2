import 'dart:async';

import 'package:flutter/material.dart';
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';

import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../services/notification_service.dart';
import '../../services/sales_app_service.dart';
import '../../widgets/weight.dart';
import '../driver/driver_main_screen.dart';
import '../auth/login_screen.dart';
import 'incentive_screen.dart';
import 'sales_order_form.dart';

final _rp = NumberFormat.currency(locale: 'id_ID', symbol: 'Rp ', decimalDigits: 0);
String _q(double v) => v == v.roundToDouble() ? v.toStringAsFixed(0) : v.toStringAsFixed(2);
String _err(Object e) => e.toString().replaceAll('Exception: ', '');

/// Aplikasi Sales / SPV / Manager: Dashboard, Pesanan, Pelanggan, Akun. Fiturnya sama dengan web;
/// server membatasi data ke milik sendiri dan bawahannya.
class SalesMainScreen extends StatefulWidget {
  const SalesMainScreen({super.key});

  @override
  State<SalesMainScreen> createState() => _SalesMainScreenState();
}

class _SalesMainScreenState extends State<SalesMainScreen> {
  int _tab = 0;
  final _ordersKey = GlobalKey<_MyOrdersTabState>();
  String _level = '';
  bool _hasTeam = false;

  @override
  void initState() {
    super.initState();
    _loadProfile();
  }

  Future<void> _loadProfile() async {
    try {
      final p = await SalesAppService.profile();
      if (mounted) {
        setState(() {
          _level = p.level;
          _hasTeam = p.hasTeam;
        });
      }
    } catch (_) {} // dicoba lagi saat pindah menu
  }

  Future<void> _newOrder() async {
    final ok = await openOrderForm(context);
    if (ok) _ordersKey.currentState?.load();
  }

  @override
  Widget build(BuildContext context) {
    final name = Provider.of<AuthProvider>(context).user?.fullName ?? 'Sales';
    NotificationService.start(); // idempoten: kabar antaran "Dibawa Sales"
    return _salesTheme(
      context,
      Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(
          title: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(name, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold, color: Colors.white)),
            Text('${_levelName(_level)} PBF', style: TextStyle(fontSize: 10, color: Colors.white70)),
          ]),
        ),
        body: SafeArea(
          child: IndexedStack(index: _tab, children: [
            SalesDashboardTab(active: _tab == 0, hasTeam: _hasTeam),
            _Tabs(
              key: ValueKey('pesanan$_hasTeam'),
              titles: const ['Pesanan', 'Penjualan', 'Antar', 'Retur'],
              children: [
                _MyOrdersTab(key: _ordersKey, hasTeam: _hasTeam, onNew: _newOrder),
                SalesInvoicesList(hasTeam: _hasTeam),
                const DeliveryTabs(),
                SalesReturnsList(hasTeam: _hasTeam),
              ],
            ),
            _Tabs(
              key: ValueKey('pelanggan$_hasTeam'),
              titles: const ['Pelanggan', 'Tagihan', 'Pembayaran'],
              children: [
                SalesCustomersList(hasTeam: _hasTeam),
                SalesReceivablesList(hasTeam: _hasTeam),
                SalesPaymentsList(hasTeam: _hasTeam),
              ],
            ),
            _AccountTab(level: _level, hasTeam: _hasTeam),
          ]),
        ),
        bottomNavigationBar: NavigationBar(
          selectedIndex: _tab,
          indicatorColor: AppTheme.primaryLight,
          onDestinationSelected: (i) {
            setState(() => _tab = i);
            if (i == 1) _ordersKey.currentState?.load();
            if (_level.isEmpty) _loadProfile();
          },
          destinations: const [
            NavigationDestination(
                icon: Icon(Icons.dashboard_outlined), selectedIcon: Icon(Icons.dashboard, color: AppTheme.primaryDark), label: 'Dashboard'),
            NavigationDestination(
                icon: Icon(Icons.receipt_long_outlined), selectedIcon: Icon(Icons.receipt_long, color: AppTheme.primaryDark), label: 'Pesanan'),
            NavigationDestination(icon: Icon(Icons.storefront_outlined), selectedIcon: Icon(Icons.storefront, color: AppTheme.primaryDark), label: 'Pelanggan'),
            NavigationDestination(icon: Icon(Icons.person_outline), selectedIcon: Icon(Icons.person, color: AppTheme.primaryDark), label: 'Akun'),
          ],
        ),
      ),
    );
  }
}

String _levelName(String level) => switch (level) { 'MANAGER' => 'Manager Sales', 'SPV' => 'SPV Sales', _ => 'Sales' };

/// Warna sama dengan marketplace pelanggan: tombol & pilihan aktif hijau utama.
Widget _salesTheme(BuildContext context, Widget child) {
  final selectedBg = WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? AppTheme.primary : Colors.white);
  final selectedFg = WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? Colors.white : AppTheme.textSecondary);
  return Theme(
    data: Theme.of(context).copyWith(
      segmentedButtonTheme: SegmentedButtonThemeData(style: ButtonStyle(backgroundColor: selectedBg, foregroundColor: selectedFg)),
    ),
    child: child,
  );
}

/// Buka form pesanan baru / ubah pesanan. true = tersimpan.
Future<bool> openOrderForm(BuildContext context, {SalesOrderDetail? edit}) async =>
    await Navigator.of(context).push<bool>(MaterialPageRoute(
      builder: (ctx) => _salesTheme(
        ctx,
        Scaffold(
          backgroundColor: AppTheme.background,
          appBar: AppBar(title: Text(edit == null ? 'Buat Pesanan' : 'Ubah ${edit.progress.orderNo}')),
          body: SafeArea(child: NewOrderTab(edit: edit, onSubmitted: () => Navigator.of(ctx).pop(true))),
        ),
      ),
    )) ??
    false;

/// Beberapa layar dalam satu menu, dipilih lewat tab di atas.
class _Tabs extends StatelessWidget {
  final List<String> titles;
  final List<Widget> children;
  const _Tabs({super.key, required this.titles, required this.children});

  @override
  Widget build(BuildContext context) => DefaultTabController(
        length: titles.length,
        child: Column(children: [
          Material(
            color: Colors.white,
            child: TabBar(
              labelColor: AppTheme.primaryDark,
              unselectedLabelColor: AppTheme.textSecondary,
              indicatorColor: AppTheme.primary,
              labelPadding: const EdgeInsets.symmetric(horizontal: 4),
              labelStyle: const TextStyle(fontWeight: FontWeight.bold),
              tabs: [for (final t in titles) Tab(text: t)],
            ),
          ),
          Expanded(child: TabBarView(children: children)),
        ]),
      );
}

// ═════════════════════════ PESANAN ═════════════════════════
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
  final bool hasTeam;
  final VoidCallback onNew;
  const _MyOrdersTab({super.key, required this.hasTeam, required this.onNew});

  @override
  State<_MyOrdersTab> createState() => _MyOrdersTabState();
}

class _MyOrdersTabState extends State<_MyOrdersTab> with AutomaticKeepAliveClientMixin {
  late bool _team = widget.hasTeam;

  @override
  bool get wantKeepAlive => true;

  @override
  void didUpdateWidget(covariant _MyOrdersTab old) {
    super.didUpdateWidget(old);
    if (old.hasTeam != widget.hasTeam) {
      _team = widget.hasTeam;
      load();
    }
  }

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
      final team = _team;
      final l = await SalesAppService.myOrders(team: team);
      if (mounted && team == _team)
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
    super.build(context);
    final shown = _list.where((o) {
      if (_filter == 'AKTIF') return o.stage != 'SELESAI' && o.stage != 'BATAL';
      if (_filter == 'SELESAI') return o.stage == 'SELESAI' || o.stage == 'BATAL';
      return true;
    }).toList();
    return Column(children: [
      Container(
        color: Colors.white,
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Wrap(alignment: WrapAlignment.spaceBetween, crossAxisAlignment: WrapCrossAlignment.center, spacing: 8, children: [
            if (widget.hasTeam)
              SegmentedButton<bool>(
                showSelectedIcon: false,
                segments: const [ButtonSegment(value: false, label: Text('Saya')), ButtonSegment(value: true, label: Text('Tim'))],
                selected: {_team},
                onSelectionChanged: (s) {
                  _team = s.first;
                  load();
                },
              )
            else
              const Text('Pesanan Saya', style: TextStyle(fontSize: 17, fontWeight: FontWeight.bold)),
            FilledButton.icon(onPressed: widget.onNew, icon: const Icon(Icons.add, size: 18), label: const Text('Buat Pesanan')),
          ]),
          const SizedBox(height: 10),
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
        onTap: () async {
          final changed = await Navigator.of(context).push<bool>(MaterialPageRoute(builder: (_) => _OrderDetailScreen(id: o.id, title: o.orderNo)));
          if (changed == true) load();
        },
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

  Future<void> _edit() async {
    final nav = Navigator.of(context);
    if (await openOrderForm(context, edit: _d)) nav.pop(true);
  }

  Future<void> _delete() async {
    final nav = Navigator.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final yes = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('Hapus ${widget.title}?'),
        content: const Text('Pesanan ini belum diproses Admin. Setelah dihapus tidak bisa dikembalikan.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          FilledButton(style: FilledButton.styleFrom(backgroundColor: AppTheme.error), onPressed: () => Navigator.pop(ctx, true), child: const Text('Hapus')),
        ],
      ),
    );
    if (yes != true) return;
    try {
      await SalesAppService.deleteOrder(widget.id);
      nav.pop(true);
    } catch (e) {
      messenger.showSnackBar(SnackBar(backgroundColor: AppTheme.error, content: Text(_err(e))));
    }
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
      appBar: AppBar(title: Text(widget.title), actions: [
        if (d != null && d.progress.canEdit) ...[
          IconButton(tooltip: 'Ubah pesanan', onPressed: _edit, icon: const Icon(Icons.edit)),
          if (d.progress.stage != 'BATAL') IconButton(tooltip: 'Hapus pesanan', onPressed: _delete, icon: const Icon(Icons.delete_outline)),
        ],
      ]),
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
                      subtitle: Text('${_q(l.qty)} ${l.unitName} × ${_rp.format(l.price)} • ${lineWeightText(l.qty, l.unitWeight)}'),
                      trailing: Text(_rp.format(l.subtotal), style: const TextStyle(fontWeight: FontWeight.bold)),
                    )),
                const Divider(),
                Row(children: [
                  const Text('Total', style: TextStyle(fontWeight: FontWeight.bold)),
                  const Spacer(),
                  Text(_rp.format(d.progress.total), style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 16)),
                ]),
                const SizedBox(height: 4),
                Text(
                  'Total berat: ${totalWeightText(weightNum(d.order['total_weight']), weightNum(d.order['weight_missing']).toInt())}',
                  style: const TextStyle(fontSize: 13, color: AppTheme.textSecondary),
                ),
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
  final String level;
  final bool hasTeam;
  const _AccountTab({required this.level, required this.hasTeam});

  void _open(BuildContext context, String title, Widget list) => Navigator.of(context).push(MaterialPageRoute(
        builder: (ctx) => _salesTheme(ctx, Scaffold(backgroundColor: AppTheme.background, appBar: AppBar(title: Text(title)), body: SafeArea(child: list))),
      ));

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
      Text('${_levelName(level)} • ${u?.username ?? ''}', textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.textSecondary)),
      const SizedBox(height: 24),
      Card(
        elevation: 0,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
        child: Column(children: [
          ListTile(
              leading: const Icon(Icons.medication_outlined, color: AppTheme.primaryDark),
              title: const Text('Daftar obat, harga & stok'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => _open(context, 'Daftar obat', const SalesProductsList())),
          const Divider(height: 1),
          ListTile(
              leading: const Icon(Icons.history, color: AppTheme.primaryDark),
              title: const Text('History harga jual'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => _open(context, 'History harga jual', SalesPriceHistoryList(hasTeam: hasTeam))),
        ]),
      ),
      const SizedBox(height: 8),
      Card(
        elevation: 0,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
        child: const Padding(
          padding: EdgeInsets.all(14),
          child: Text(
            'Alur: Anda kirim SO → Admin memproses & membuat invoice → Gudang mengambil barang → Checker memeriksa → dikirim ke pelanggan. '
            'Status setiap pesanan bisa dipantau di menu Pesanan.',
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
