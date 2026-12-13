part of 'incentive_screen.dart';

// Tab "Ringkasan" di menu Dashboard. Angkanya dari server yang sama dengan dashboard web (/dashboard/summary).

class _OverviewView extends StatefulWidget {
  final String period;
  final bool hasTeam, active;
  final void Function(String) onPick;
  const _OverviewView({required this.period, required this.hasTeam, required this.active, required this.onPick});

  @override
  State<_OverviewView> createState() => _OverviewViewState();
}

class _OverviewViewState extends State<_OverviewView> with AutomaticKeepAliveClientMixin {
  bool _team = true;
  Map<String, dynamic>? _d;
  Object? _err;
  bool _loading = false;
  int _req = 0;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(covariant _OverviewView old) {
    super.didUpdateWidget(old);
    if (old.period != widget.period || (widget.active && !old.active)) _load();
  }

  Future<void> _load() async {
    final req = ++_req;
    setState(() => _loading = true);
    try {
      final d = await IncentiveService.dashboard(widget.period, team: _team);
      if (!mounted || req != _req) return;
      setState(() {
        _d = d;
        _err = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted || req != _req) return;
      setState(() {
        _d = null;
        _err = e;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final d = _d;
    if (d == null) return _err != null ? _errorBox(_err!, _load) : const Center(child: CircularProgressIndicator());
    final sales = incMap(d['sales']), prev = incMap(d['prev_sales']), orders = incMap(d['orders']);
    final recv = incMap(d['receivables']), cust = incMap(d['customers']);
    final team = widget.hasTeam && _team;
    final before = incD(prev['amount']);
    final growth = before > 0 ? ((incD(sales['amount']) - before) / before * 100).round() : null;
    final late = incD(recv['overdue_count']) > 0;
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(padding: const EdgeInsets.all(12), children: [
        _PeriodBar(period: widget.period, loading: _loading, onPick: widget.onPick),
        if (widget.hasTeam) ...[
          _MineTeam(
              team: _team,
              onChanged: (v) {
                setState(() => _team = v);
                _load();
              }),
          const SizedBox(height: 10),
        ],
        if ('${d['notice'] ?? ''}'.isNotEmpty) _note(Icons.info_outline, AppTheme.warning, '${d['notice']}'),
        if (d['achievement'] != null) _achievement('Pencapaian saya', incMap(d['achievement'])),
        if (d['team_achievement'] != null) _achievement('Pencapaian tim (termasuk saya)', incMap(d['team_achievement'])),
        Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Expanded(
              child: _tile('Penjualan', _money(sales['amount']),
                  '${sales['count']} faktur${growth == null ? '' : '\n${growth >= 0 ? 'Naik' : 'Turun'} ${growth.abs()}% dari bulan lalu'}')),
          const SizedBox(width: 10),
          Expanded(child: _tile('Pesanan', '${orders['count']} pesanan', '${d['orders_waiting']} menunggu Admin\n${d['orders_running']} sedang diproses')),
        ]),
        Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Expanded(
              child: _tile('Tagihan belum lunas', _money(recv['total']),
                  late ? '${recv['overdue_count']} lewat tempo\n${_money(recv['overdue'])}' : '${recv['count']} faktur',
                  warn: late)),
          const SizedBox(width: 10),
          Expanded(child: _tile('Pelanggan', '${cust['total']} pelanggan', '${cust['active']} membeli bulan ini')),
        ]),
        _chart(incList(d['chart'])),
        _rows('Jatuh tempo 7 hari ke depan dan yang sudah lewat', 'Tidak ada tagihan yang mendesak', [
          for (final x in incList(d['due_receivables']))
            (
              '${x['customer_name']}',
              [
                '${x['invoice_no']}',
                if (team && '${x['sales_name']}'.isNotEmpty) '${x['sales_name']}',
                incD(x['days']) < 0 ? 'lewat ${-incD(x['days']).toInt()} hari' : (incD(x['days']) == 0 ? 'hari ini' : '${incD(x['days']).toInt()} hari lagi'),
              ].join(' • '),
              _money(x['remaining']),
              incD(x['days']) < 0,
            ),
        ]),
        _rows('Pelanggan teratas', 'Belum ada penjualan di bulan ini',
            [for (final x in incList(d['top_customers'])) ('${x['name']}', '${incD(x['qty']).toInt()} faktur', _money(x['amount']), false)]),
        _rows('Produk terlaris', 'Belum ada penjualan di bulan ini',
            [for (final x in incList(d['top_products'])) ('${x['name']}', '${_qty(x['qty'])} terjual', _money(x['amount']), false)]),
        _rows('Penjualan terakhir', 'Belum ada penjualan', [
          for (final x in incList(d['recent_sales']))
            (
              '${x['customer_name']}',
              ['${x['invoice_no']}', _fmtDate(x['date']), if (team && '${x['sales_name']}'.isNotEmpty) '${x['sales_name']}'].join(' • '),
              _money(x['total_amount']),
              false,
            ),
        ]),
      ]),
    );
  }

  Widget _achievement(String title, Map<String, dynamic> a) {
    final target = incD(a['target']), pct = incD(a['pct']), kurang = incD(a['remaining']);
    return _card(
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Expanded(child: Text(title, style: const TextStyle(fontWeight: FontWeight.bold))),
          if (target > 0) Text(_pctText(pct), style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 18, color: AppTheme.primaryDark)),
        ]),
        const SizedBox(height: 8),
        ClipRRect(
          borderRadius: BorderRadius.circular(6),
          child: LinearProgressIndicator(
              value: (pct / 100).clamp(0, 1).toDouble(), minHeight: 10, backgroundColor: AppTheme.borderLight, color: AppTheme.primary),
        ),
        const SizedBox(height: 10),
        Row(children: [
          Expanded(child: _stat('Sudah tercapai', _money(a['base']))),
          Expanded(child: _stat('Target', target > 0 ? _money(target) : 'Belum diatur')),
        ]),
        if (target > 0) ...[
          const SizedBox(height: 8),
          Text(kurang > 0 ? 'Kurang ${_money(kurang)} lagi untuk mencapai target.' : 'Target sudah tercapai.',
              style: const TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
        ],
      ]),
    );
  }

  Widget _tile(String label, String value, String sub, {bool warn = false}) => _card(
        child: SizedBox(
          width: double.infinity,
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(label, style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            const SizedBox(height: 2),
            FittedBox(fit: BoxFit.scaleDown, child: Text(value, style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 16))),
            const SizedBox(height: 2),
            Text(sub, style: TextStyle(fontSize: 11.5, color: warn ? AppTheme.error : AppTheme.textSecondary)),
          ]),
        ),
      );

  Widget _chart(List<Map<String, dynamic>> data) {
    var maxV = 1.0;
    for (final x in data) {
      for (final k in ['sales', 'paid']) {
        if (incD(x[k]) > maxV) maxV = incD(x[k]);
      }
    }
    Widget bar(dynamic v, Color c) => Expanded(
          child: Container(
            height: 2 + 90 * (incD(v).clamp(0, maxV) / maxV),
            margin: const EdgeInsets.symmetric(horizontal: 1),
            decoration: BoxDecoration(color: c, borderRadius: const BorderRadius.vertical(top: Radius.circular(4))),
          ),
        );
    Widget legend(String t, Color c) => Row(mainAxisSize: MainAxisSize.min, children: [
          Container(width: 10, height: 10, color: c),
          const SizedBox(width: 5),
          Text(t, style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
          const SizedBox(width: 14),
        ]);
    return _card(
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        const Text('Penjualan dan omzet lunas 6 bulan', style: TextStyle(fontWeight: FontWeight.bold)),
        const SizedBox(height: 4),
        Row(children: [legend('Penjualan', AppTheme.secondary), legend('Omzet lunas', AppTheme.primaryDark)]),
        const SizedBox(height: 10),
        Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
          for (final x in data)
            Expanded(
              child: Semantics(
                label: '${_periodLabel('${x['period']}')}: penjualan ${_money(x['sales'])}, omzet lunas ${_money(x['paid'])}',
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 4),
                  child: Column(children: [
                    Text(incD(x['sales']) == 0 ? '' : NumberFormat.compact(locale: 'id_ID').format(incD(x['sales'])), style: const TextStyle(fontSize: 10)),
                    Row(crossAxisAlignment: CrossAxisAlignment.end, children: [bar(x['sales'], AppTheme.secondary), bar(x['paid'], AppTheme.primaryDark)]),
                    const SizedBox(height: 4),
                    Text(_periodLabel('${x['period']}').substring(0, 3), style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
                  ]),
                ),
              ),
            ),
        ]),
      ]),
    );
  }

  Widget _rows(String title, String empty, List<(String, String, String, bool)> rows) => _card(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(title, style: const TextStyle(fontWeight: FontWeight.bold)),
          const SizedBox(height: 4),
          if (rows.isEmpty)
            Padding(
                padding: const EdgeInsets.symmetric(vertical: 10),
                child: Text(empty, style: const TextStyle(color: AppTheme.textSecondary, fontSize: 12.5))),
          for (final (name, sub, value, warn) in rows)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 6),
              child: Row(children: [
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(name, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
                    Text(sub, style: TextStyle(fontSize: 11.5, color: warn ? AppTheme.error : AppTheme.textSecondary)),
                  ]),
                ),
                const SizedBox(width: 8),
                Text(value, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 13)),
              ]),
            ),
        ]),
      );
}

/// Pilihan data sendiri atau seluruh tim (hanya SPV / Manager).
class _MineTeam extends StatelessWidget {
  final bool team;
  final ValueChanged<bool> onChanged;
  const _MineTeam({required this.team, required this.onChanged});

  @override
  Widget build(BuildContext context) => SegmentedButton<bool>(
        showSelectedIcon: false,
        segments: const [ButtonSegment(value: false, label: Text('Saya')), ButtonSegment(value: true, label: Text('Tim'))],
        selected: {team},
        onSelectionChanged: (s) => onChanged(s.first),
      );
}
