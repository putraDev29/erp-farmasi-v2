import 'package:flutter/material.dart';
import 'package:intl/intl.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../config/app_theme.dart';
import '../../services/incentive_service.dart';

// Tab "Insentif" aplikasi Sales: Pencapaian, Tim Saya (SPV/Manager), Pelanggan, Tagihan, Slip.

final _rp = NumberFormat.currency(locale: 'id_ID', symbol: 'Rp ', decimalDigits: 0);
String _money(dynamic v) => _rp.format(incD(v));

String _periodOf(DateTime d) => '${d.year}-${d.month.toString().padLeft(2, '0')}';
const _months = ['Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni', 'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember'];
String _periodLabel(String p) {
  final parts = p.split('-');
  final m = parts.length == 2 ? int.tryParse(parts[1]) ?? 0 : 0;
  if (m < 1 || m > 12) return p;
  return '${_months[m - 1]} ${parts[0]}';
}

String _fmtDate(dynamic v) {
  final d = DateTime.tryParse('${v ?? ''}')?.toLocal();
  return d == null ? '-' : '${d.day.toString().padLeft(2, '0')} ${_months[d.month - 1].substring(0, 3)} ${d.year}';
}

const _levelLabel = {'MANAGER': 'Manager', 'SPV': 'SPV', 'SALES': 'Sales'};
Color _levelColor(String l) => switch (l) {
      'MANAGER' => const Color(0xFF7C3AED),
      'SPV' => AppTheme.warning,
      _ => AppTheme.secondary,
    };

const _kindLabel = {
  'PENJUALAN': 'Penjualan sendiri',
  'OVERRIDE': 'Override tim',
  'RETUR': 'Retur',
  'POTONGAN': 'Potongan tagihan macet',
  'PENGEMBALIAN': 'Pengembalian potongan',
  'SALDO': 'Saldo minus periode lalu',
};

Widget _levelChip(String level) => Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
      decoration: BoxDecoration(color: _levelColor(level).withValues(alpha: 0.12), borderRadius: BorderRadius.circular(6)),
      child: Text(_levelLabel[level] ?? level, style: TextStyle(fontSize: 10, fontWeight: FontWeight.bold, color: _levelColor(level))),
    );

Widget _card({required Widget child, EdgeInsets padding = const EdgeInsets.all(14), Color? color}) => Card(
      elevation: 0,
      color: color ?? Colors.white,
      margin: const EdgeInsets.only(bottom: 10),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
      child: Padding(padding: padding, child: child),
    );

Widget _errorBox(Object e, VoidCallback retry) => ListView(padding: const EdgeInsets.all(24), children: [
      const SizedBox(height: 40),
      const Icon(Icons.info_outline, size: 48, color: AppTheme.textMuted),
      const SizedBox(height: 12),
      Text('$e'.replaceFirst('Exception: ', ''), textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.textSecondary)),
      const SizedBox(height: 12),
      Center(child: OutlinedButton.icon(onPressed: retry, icon: const Icon(Icons.refresh), label: const Text('Coba lagi'))),
    ]);

class IncentiveTab extends StatefulWidget {
  final bool active;
  const IncentiveTab({super.key, required this.active});

  @override
  State<IncentiveTab> createState() => _IncentiveTabState();
}

class _IncentiveTabState extends State<IncentiveTab> {
  String _period = _periodOf(DateTime.now());
  Map<String, dynamic>? _me;
  Object? _err;
  bool _loading = false;

  @override
  void initState() {
    super.initState();
    if (widget.active) _load();
  }

  @override
  void didUpdateWidget(covariant IncentiveTab old) {
    super.didUpdateWidget(old);
    if (widget.active && !old.active) _load();
  }

  Future<void> _load() async {
    if (_loading) return;
    setState(() => _loading = true);
    try {
      final m = await IncentiveService.me(_period);
      if (mounted)
        setState(() {
          _me = m;
          _err = null;
        });
    } catch (e) {
      if (mounted) setState(() => _err = e);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _shift(int months) {
    final p = _period.split('-');
    final d = DateTime(int.parse(p[0]), int.parse(p[1]) + months);
    if (d.isAfter(DateTime.now())) return;
    setState(() => _period = _periodOf(d));
    _load();
  }

  @override
  Widget build(BuildContext context) {
    if (_me == null) {
      if (_err != null) return _errorBox(_err!, _load);
      return const Center(child: CircularProgressIndicator());
    }
    final team = incMap(_me!['team']);
    final hasTeam = incList(team['children']).isNotEmpty;
    final tabs = <Tab>[
      const Tab(text: 'Pencapaian'),
      if (hasTeam) const Tab(text: 'Tim Saya'),
      const Tab(text: 'Pelanggan'),
      const Tab(text: 'Tagihan'),
      const Tab(text: 'Slip'),
    ];
    return DefaultTabController(
      key: ValueKey(hasTeam),
      length: tabs.length,
      child: Column(children: [
        Material(
          color: Colors.white,
          child: TabBar(
            isScrollable: true,
            tabAlignment: TabAlignment.start,
            labelColor: AppTheme.primaryDark,
            unselectedLabelColor: AppTheme.textSecondary,
            indicatorColor: AppTheme.primary,
            labelStyle: const TextStyle(fontWeight: FontWeight.bold),
            tabs: tabs,
          ),
        ),
        Expanded(
          child: TabBarView(children: [
            _AchievementView(me: _me!, period: _period, loading: _loading, onShift: _shift, onRefresh: _load),
            if (hasTeam) _TeamView(team: team, period: _period, onRefresh: _load),
            _CustomersView(hasTeam: hasTeam),
            _ReceivablesView(hasTeam: hasTeam),
            const _SlipsView(),
          ]),
        ),
      ]),
    );
  }
}

// ───────────────────────── PENCAPAIAN ─────────────────────────
class _AchievementView extends StatelessWidget {
  final Map<String, dynamic> me;
  final String period;
  final bool loading;
  final void Function(int) onShift;
  final Future<void> Function() onRefresh;
  const _AchievementView({required this.me, required this.period, required this.loading, required this.onShift, required this.onRefresh});

  @override
  Widget build(BuildContext context) {
    final rep = incMap(me['rep']);
    final p = incMap(me['payout']);
    final lines = incList(me['lines']);
    final tiers = incList(me['tiers']);
    final trend = incList(me['trend']);
    final target = incD(rep['target']);
    final base = incD(p['personal_base']);
    final pct = target > 0 ? base / target * 100 : 0.0;
    final total = incD(p['total_amount']);
    final status = '${me['status'] ?? ''}';
    final custom = me['custom_rate'] == true;
    // tingkat berikutnya
    Map<String, dynamic>? next;
    for (final t in tiers) {
      if (incD(t['min_pct']) > pct) {
        next = t;
        break;
      }
    }
    final isNow = period == _periodOf(DateTime.now());
    final parts = [
      ['Penjualan sendiri', p['sales_amount']],
      ['Override tim', p['override_amount']],
      ['Retur', p['return_amount']],
      ['Potongan tagihan macet', p['overdue_amount']],
      ['Pengembalian potongan', p['refund_amount']],
      ['Saldo minus periode lalu', p['carry_amount']],
    ].where((e) => incD(e[1]) != 0).toList();
    final maxTrend = trend.fold<double>(1, (a, t) => incD(t['base']) > a ? incD(t['base']) : a);

    return RefreshIndicator(
      onRefresh: onRefresh,
      child: ListView(padding: const EdgeInsets.all(12), children: [
        Row(children: [
          IconButton(onPressed: () => onShift(-1), icon: const Icon(Icons.chevron_left)),
          Expanded(
            child: Column(children: [
              Text(_periodLabel(period), style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 16)),
              Text(status == 'PERKIRAAN' ? 'Perkiraan berjalan' : status, style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary)),
            ]),
          ),
          IconButton(onPressed: isNow ? null : () => onShift(1), icon: const Icon(Icons.chevron_right)),
        ]),
        if (loading) const LinearProgressIndicator(minHeight: 2),
        _card(
          color: total < 0 ? const Color(0xFFFFF1F2) : AppTheme.primaryLight,
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              _levelChip('${rep['level'] ?? 'SALES'}'),
              const SizedBox(width: 6),
              Expanded(
                  child: Text('${rep['name'] ?? ''}${(rep['territory_name'] ?? '') != '' ? ' • ${rep['territory_name']}' : ''}',
                      style: const TextStyle(fontWeight: FontWeight.w600))),
            ]),
            if ((me['parent_name'] ?? '') != '') Text('Atasan: ${me['parent_name']}', style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
            const SizedBox(height: 10),
            const Text('Insentif', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            Text(_money(total), style: TextStyle(fontSize: 26, fontWeight: FontWeight.w900, color: total < 0 ? AppTheme.error : AppTheme.primaryDark)),
            if (total < 0) const Text('Minus: tidak dibayar, dibawa ke periode berikutnya', style: TextStyle(fontSize: 11, color: AppTheme.error)),
            if ((p['payment_no'] ?? '') != '') Text('Sudah dibayar • ${p['payment_no']}', style: const TextStyle(fontSize: 11, color: AppTheme.success)),
          ]),
        ),
        _card(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            const Text('Pembayaran masuk dari penjualan saya', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            Text(_money(base), style: const TextStyle(fontSize: 20, fontWeight: FontWeight.bold)),
            const Text('Nilai barang (tanpa PPN & ongkir), dikurangi retur', style: TextStyle(fontSize: 10.5, color: AppTheme.textMuted)),
            if (target > 0) ...[
              const SizedBox(height: 10),
              Row(children: [
                Expanded(
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(6),
                    child: LinearProgressIndicator(
                      value: (pct / 100).clamp(0, 1).toDouble(),
                      minHeight: 10,
                      backgroundColor: AppTheme.borderLight,
                      color: pct >= 100 ? AppTheme.success : (pct >= 80 ? AppTheme.secondary : AppTheme.warning),
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                Text('${pct.toStringAsFixed(0)}%', style: const TextStyle(fontWeight: FontWeight.bold)),
              ]),
              const SizedBox(height: 4),
              Text('Target ${_money(target)}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            ],
            const SizedBox(height: 8),
            Text('Tarif saya: ${incD(p['sales_rate']).toString().replaceAll(RegExp(r'\.0$'), '')}%${custom ? ' (tarif khusus)' : ''}',
                style: const TextStyle(fontWeight: FontWeight.w600)),
            if (!custom && next != null && target > 0)
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Text(
                  'Kurang ${_money(target * incD(next['min_pct']) / 100 - base)} lagi untuk tarif ${incD(next['rate'])}% (≥${incD(next['min_pct']).toStringAsFixed(0)}%)',
                  style: const TextStyle(fontSize: 12, color: AppTheme.secondary),
                ),
              ),
            if (!custom && tiers.isNotEmpty && target > 0) ...[
              const SizedBox(height: 8),
              Wrap(spacing: 6, runSpacing: 6, children: [
                for (final t in tiers)
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                    decoration: BoxDecoration(
                      color: pct >= incD(t['min_pct']) ? AppTheme.primaryLight : AppTheme.background,
                      border: Border.all(color: pct >= incD(t['min_pct']) ? AppTheme.primary : AppTheme.borderLight),
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Text('≥${incD(t['min_pct']).toStringAsFixed(0)}% → ${incD(t['rate'])}%', style: const TextStyle(fontSize: 11)),
                  ),
              ]),
            ],
          ]),
        ),
        if (parts.isNotEmpty)
          _card(
            child: Column(children: [
              for (final e in parts)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 3),
                  child: Row(children: [
                    Expanded(child: Text('${e[0]}', style: const TextStyle(fontSize: 13))),
                    Text(_money(e[1]), style: TextStyle(fontWeight: FontWeight.w600, color: incD(e[1]) < 0 ? AppTheme.error : AppTheme.textPrimary)),
                  ]),
                ),
            ]),
          ),
        if (trend.isNotEmpty)
          _card(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Text('Pembayaran masuk 6 bulan', style: TextStyle(fontWeight: FontWeight.bold)),
              const SizedBox(height: 10),
              SizedBox(
                height: 110,
                child: Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
                  for (final t in trend)
                    Expanded(
                      child: Column(mainAxisAlignment: MainAxisAlignment.end, children: [
                        Text(incD(t['base']) == 0 ? '' : NumberFormat.compact(locale: 'id_ID').format(incD(t['base'])), style: const TextStyle(fontSize: 9)),
                        Container(
                          height: 70 * (incD(t['base']).clamp(0, maxTrend) / maxTrend),
                          margin: const EdgeInsets.symmetric(horizontal: 6),
                          decoration: BoxDecoration(
                            color: t['period'] == period ? AppTheme.primary : AppTheme.primary.withValues(alpha: 0.35),
                            borderRadius: BorderRadius.circular(4),
                          ),
                        ),
                        const SizedBox(height: 4),
                        Text(_periodLabel('${t['period']}').substring(0, 3), style: const TextStyle(fontSize: 10, color: AppTheme.textSecondary)),
                      ]),
                    ),
                ]),
              ),
            ]),
          ),
        _card(
          padding: EdgeInsets.zero,
          child: ExpansionTile(
            title: Text('Rincian (${lines.length})', style: const TextStyle(fontWeight: FontWeight.bold)),
            shape: const Border(),
            children: [for (final l in lines) _LineTile(l)],
          ),
        ),
      ]),
    );
  }
}

class _LineTile extends StatelessWidget {
  final Map<String, dynamic> l;
  const _LineTile(this.l);

  @override
  Widget build(BuildContext context) {
    final amt = incD(l['amount']);
    final kind = '${l['kind']}';
    final sub = [
      _fmtDate(l['date']),
      if ((l['customer'] ?? '') != '') '${l['customer']}',
      if (kind == 'OVERRIDE' && (l['source_name'] ?? '') != '') 'dari ${l['source_name']}',
      if (incD(l['base']) != 0) '${_money(l['base'])} × ${incD(l['rate'])}%',
    ].join(' • ');
    return ListTile(
      dense: true,
      title: Text('${_kindLabel[kind] ?? kind} • ${l['ref_no'] ?? ''}', style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600)),
      subtitle: Text((l['note'] ?? '') != '' ? '$sub\n${l['note']}' : sub, style: const TextStyle(fontSize: 11)),
      trailing: Text(_money(amt), style: TextStyle(fontWeight: FontWeight.bold, color: amt < 0 ? AppTheme.error : AppTheme.textPrimary)),
    );
  }
}

// ───────────────────────── TIM SAYA ─────────────────────────
class _TeamView extends StatelessWidget {
  final Map<String, dynamic> team;
  final String period;
  final Future<void> Function() onRefresh;
  const _TeamView({required this.team, required this.period, required this.onRefresh});

  @override
  Widget build(BuildContext context) {
    final rows = <(Map<String, dynamic>, int)>[];
    void walk(Map<String, dynamic> n, int depth) {
      rows.add((n, depth));
      for (final c in incList(n['children'])) {
        walk(c, depth + 1);
      }
    }

    for (final c in incList(team['children'])) {
      walk(c, 0);
    }
    final teamTarget = incD(team['team_target']);
    final teamBase = incD(team['team_base']);
    return RefreshIndicator(
      onRefresh: onRefresh,
      child: ListView(padding: const EdgeInsets.all(12), children: [
        _card(
          color: AppTheme.primaryLight,
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('Tim saya • ${_periodLabel(period)}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            Text(_money(teamBase), style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w900, color: AppTheme.primaryDark)),
            Text('Pembayaran masuk seluruh tim (termasuk saya) • ${team['members']} anggota',
                style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
            if (teamTarget > 0) ...[
              const SizedBox(height: 8),
              LinearProgressIndicator(
                  value: (teamBase / teamTarget).clamp(0, 1).toDouble(), minHeight: 8, backgroundColor: Colors.white, color: AppTheme.primary),
              const SizedBox(height: 4),
              Text('${(teamBase / teamTarget * 100).toStringAsFixed(0)}% dari target tim ${_money(teamTarget)}', style: const TextStyle(fontSize: 11.5)),
            ],
          ]),
        ),
        for (final (n, depth) in rows)
          Padding(
            padding: EdgeInsets.only(left: depth * 16.0),
            child: _card(
              padding: const EdgeInsets.all(12),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Row(children: [
                  _levelChip('${n['level']}'),
                  const SizedBox(width: 6),
                  Expanded(child: Text('${n['name']}', style: const TextStyle(fontWeight: FontWeight.bold))),
                  Text(_money(n['personal_base']), style: const TextStyle(fontWeight: FontWeight.bold)),
                ]),
                const SizedBox(height: 6),
                if (incD(n['target']) > 0) ...[
                  LinearProgressIndicator(
                    value: (incD(n['personal_base']) / incD(n['target'])).clamp(0, 1).toDouble(),
                    minHeight: 6,
                    backgroundColor: AppTheme.borderLight,
                    color: incD(n['personal_base']) >= incD(n['target']) ? AppTheme.success : AppTheme.secondary,
                  ),
                  const SizedBox(height: 3),
                ],
                Text(
                  [
                    if (incD(n['target']) > 0) '${(incD(n['personal_base']) / incD(n['target']) * 100).toStringAsFixed(0)}% dari ${_money(n['target'])}',
                    if (incList(n['children']).isNotEmpty) 'tim ${_money(n['team_base'])}',
                    '${n['customers']} pelanggan',
                  ].join(' • '),
                  style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
                ),
                if (incD(n['outstanding']) > 0)
                  Text(
                    'Piutang ${_money(n['outstanding'])}${incD(n['overdue']) > 0 ? ' • macet ${_money(n['overdue'])}' : ''}',
                    style: TextStyle(fontSize: 11.5, color: incD(n['overdue']) > 0 ? AppTheme.error : AppTheme.textSecondary),
                  ),
              ]),
            ),
          ),
      ]),
    );
  }
}

// ───────────────────────── PELANGGAN ─────────────────────────
class _CustomersView extends StatefulWidget {
  final bool hasTeam;
  const _CustomersView({required this.hasTeam});

  @override
  State<_CustomersView> createState() => _CustomersViewState();
}

class _CustomersViewState extends State<_CustomersView> with AutomaticKeepAliveClientMixin {
  bool _team = false;
  String _q = '';
  List<Map<String, dynamic>>? _list;
  Object? _err;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final l = await IncentiveService.customers(team: _team);
      if (mounted)
        setState(() {
          _list = l;
          _err = null;
        });
    } catch (e) {
      if (mounted) setState(() => _err = e);
    }
  }

  Future<void> _call(String phone) async {
    final uri = Uri(scheme: 'tel', path: phone.replaceAll(RegExp(r'[^0-9+]'), ''));
    await launchUrl(uri, mode: LaunchMode.externalApplication);
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    if (_list == null) return _err != null ? _errorBox(_err!, _load) : const Center(child: CircularProgressIndicator());
    final q = _q.toLowerCase();
    final list = _list!.where((c) => q.isEmpty || '${c['name']} ${c['city']} ${c['code']}'.toLowerCase().contains(q)).toList();
    final out = list.fold<double>(0, (a, c) => a + incD(c['outstanding']));
    return Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 4),
        child: Row(children: [
          Expanded(
            child: TextField(
              onChanged: (v) => setState(() => _q = v),
              decoration: InputDecoration(
                isDense: true,
                prefixIcon: const Icon(Icons.search, size: 20),
                hintText: 'Cari pelanggan',
                border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
              ),
            ),
          ),
          if (widget.hasTeam) ...[
            const SizedBox(width: 8),
            SegmentedButton<bool>(
              showSelectedIcon: false,
              segments: const [ButtonSegment(value: false, label: Text('Saya')), ButtonSegment(value: true, label: Text('Tim'))],
              selected: {_team},
              onSelectionChanged: (s) {
                setState(() {
                  _team = s.first;
                  _list = null;
                });
                _load();
              },
            ),
          ],
        ]),
      ),
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 4),
        child: Row(children: [
          Text('${list.length} pelanggan', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
          const Spacer(),
          Text('Piutang ${_money(out)}', style: const TextStyle(fontSize: 12, fontWeight: FontWeight.bold)),
        ]),
      ),
      Expanded(
        child: RefreshIndicator(
          onRefresh: _load,
          child: list.isEmpty
              ? ListView(children: const [
                  Padding(
                    padding: EdgeInsets.all(30),
                    child: Text('Belum ada pelanggan yang dipegang. Admin mengatur pelanggan per sales di web (Insentif Sales > Pelanggan per Sales).',
                        textAlign: TextAlign.center, style: TextStyle(color: AppTheme.textSecondary)),
                  ),
                ])
              : ListView.builder(
                  padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
                  itemCount: list.length,
                  itemBuilder: (_, i) {
                    final c = list[i];
                    final overdue = incD(c['overdue']);
                    return _card(
                      padding: const EdgeInsets.fromLTRB(12, 10, 4, 10),
                      child: Row(children: [
                        Expanded(
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Text('${c['name']}', style: const TextStyle(fontWeight: FontWeight.bold)),
                            Text(
                              [c['address'], c['city']].where((e) => '${e ?? ''}'.isNotEmpty).join(', '),
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
                            ),
                            if (_team) Text('Sales: ${c['sales_name']}', style: const TextStyle(fontSize: 11, color: AppTheme.secondary)),
                            if (incD(c['outstanding']) > 0)
                              Text(
                                'Piutang ${_money(c['outstanding'])}${overdue > 0 ? ' • macet ${_money(overdue)}' : ''}',
                                style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: overdue > 0 ? AppTheme.error : AppTheme.textPrimary),
                              ),
                          ]),
                        ),
                        if ('${c['phone'] ?? ''}'.isNotEmpty)
                          IconButton(onPressed: () => _call('${c['phone']}'), icon: const Icon(Icons.phone, color: AppTheme.primaryDark)),
                      ]),
                    );
                  },
                ),
        ),
      ),
    ]);
  }
}

// ───────────────────────── TAGIHAN ─────────────────────────
class _ReceivablesView extends StatefulWidget {
  final bool hasTeam;
  const _ReceivablesView({required this.hasTeam});

  @override
  State<_ReceivablesView> createState() => _ReceivablesViewState();
}

class _ReceivablesViewState extends State<_ReceivablesView> with AutomaticKeepAliveClientMixin {
  bool _team = false;
  Map<String, dynamic>? _d;
  Object? _err;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final d = await IncentiveService.receivables(team: _team);
      if (mounted)
        setState(() {
          _d = d;
          _err = null;
        });
    } catch (e) {
      if (mounted) setState(() => _err = e);
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    if (_d == null) return _err != null ? _errorBox(_err!, _load) : const Center(child: CircularProgressIndicator());
    final inv = incList(_d!['invoices']);
    final buckets = (_d!['buckets'] as List? ?? []).map(incD).toList();
    final months = _d!['overdue_months'] ?? 6;
    const names = ['0-30 hr', '31-60', '61-90', '91-180', '>180'];
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(padding: const EdgeInsets.all(12), children: [
        if (widget.hasTeam)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: SegmentedButton<bool>(
              showSelectedIcon: false,
              segments: const [ButtonSegment(value: false, label: Text('Tagihan saya')), ButtonSegment(value: true, label: Text('Tagihan tim'))],
              selected: {_team},
              onSelectionChanged: (s) {
                setState(() {
                  _team = s.first;
                  _d = null;
                });
                _load();
              },
            ),
          ),
        _card(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            const Text('Total tagihan belum lunas', style: TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            Text(_money(_d!['total']), style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w900)),
            if (incD(_d!['overdue']) > 0 && _d!['overdue_enabled'] == true)
              Container(
                margin: const EdgeInsets.only(top: 6),
                padding: const EdgeInsets.all(8),
                decoration: BoxDecoration(color: const Color(0xFFFFF1F2), borderRadius: BorderRadius.circular(8)),
                child: Text('⚠ ${_money(_d!['overdue'])} sudah lebih dari $months bulan: memotong insentif sampai lunas.',
                    style: const TextStyle(fontSize: 12, color: AppTheme.error, fontWeight: FontWeight.w600)),
              ),
            const SizedBox(height: 10),
            Row(children: [
              for (var i = 0; i < names.length && i < buckets.length; i++)
                Expanded(
                  child: Column(children: [
                    Text(names[i], style: const TextStyle(fontSize: 10, color: AppTheme.textSecondary)),
                    Text(buckets[i] == 0 ? '-' : NumberFormat.compact(locale: 'id_ID').format(buckets[i]),
                        style: TextStyle(fontSize: 12, fontWeight: FontWeight.bold, color: i >= 3 && buckets[i] > 0 ? AppTheme.error : AppTheme.textPrimary)),
                  ]),
                ),
            ]),
          ]),
        ),
        if (inv.isEmpty) const Padding(padding: EdgeInsets.all(30), child: Text('Tidak ada tagihan 🎉', textAlign: TextAlign.center)),
        for (final i in inv)
          _card(
            padding: const EdgeInsets.all(12),
            color: i['overdue'] == true ? const Color(0xFFFFF1F2) : null,
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Expanded(child: Text('${i['customer']}', style: const TextStyle(fontWeight: FontWeight.bold))),
                Text(_money(i['remaining']), style: const TextStyle(fontWeight: FontWeight.bold)),
              ]),
              Text('${i['invoice_no']} • ${_fmtDate(i['date'])} • umur ${i['age_days']} hari',
                  style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
              Text(
                [
                  'Jatuh tempo ${_fmtDate(i['due_date'])}',
                  if ((i['past_due_days'] ?? 0) > 0) 'lewat ${i['past_due_days']} hari',
                  if (_team) 'sales ${i['sales_name']}',
                ].join(' • '),
                style: TextStyle(fontSize: 11.5, color: (i['past_due_days'] ?? 0) > 0 ? AppTheme.error : AppTheme.textSecondary),
              ),
            ]),
          ),
      ]),
    );
  }
}

// ───────────────────────── SLIP ─────────────────────────
class _SlipsView extends StatefulWidget {
  const _SlipsView();

  @override
  State<_SlipsView> createState() => _SlipsViewState();
}

class _SlipsViewState extends State<_SlipsView> with AutomaticKeepAliveClientMixin {
  List<Map<String, dynamic>>? _list;
  Object? _err;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final l = await IncentiveService.slips();
      if (mounted)
        setState(() {
          _list = l;
          _err = null;
        });
    } catch (e) {
      if (mounted) setState(() => _err = e);
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    if (_list == null) return _err != null ? _errorBox(_err!, _load) : const Center(child: CircularProgressIndicator());
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(padding: const EdgeInsets.all(12), children: [
        if (_list!.isEmpty)
          const Padding(
            padding: EdgeInsets.all(30),
            child: Text('Belum ada slip. Slip muncul setelah insentif bulanan disetujui admin.',
                textAlign: TextAlign.center, style: TextStyle(color: AppTheme.textSecondary)),
          ),
        for (final s in _list!)
          _card(
            padding: EdgeInsets.zero,
            child: ListTile(
              leading: const Icon(Icons.receipt_long, color: AppTheme.primaryDark),
              title: Text(_periodLabel('${s['period']}'), style: const TextStyle(fontWeight: FontWeight.bold)),
              subtitle: Text(
                  incD(s['total_amount']) < 0
                      ? 'Minus • dipotong di periode berikutnya'
                      : '${s['payment_no']}'.isNotEmpty
                          ? 'Dibayar • ${s['payment_no']}'
                          : 'Disetujui • menunggu pembayaran',
                  style: TextStyle(
                      color: incD(s['total_amount']) < 0
                          ? AppTheme.error
                          : '${s['payment_no']}'.isNotEmpty
                              ? AppTheme.success
                              : AppTheme.warning,
                      fontSize: 12)),
              trailing: Text(_money(s['total_amount']),
                  style: TextStyle(fontWeight: FontWeight.bold, color: incD(s['total_amount']) < 0 ? AppTheme.error : AppTheme.textPrimary)),
              onTap: () =>
                  Navigator.of(context).push(MaterialPageRoute(builder: (_) => _SlipDetailScreen(periodId: '${s['period_id']}', period: '${s['period']}'))),
            ),
          ),
      ]),
    );
  }
}

class _SlipDetailScreen extends StatefulWidget {
  final String periodId, period;
  const _SlipDetailScreen({required this.periodId, required this.period});

  @override
  State<_SlipDetailScreen> createState() => _SlipDetailScreenState();
}

class _SlipDetailScreenState extends State<_SlipDetailScreen> {
  Map<String, dynamic>? _d;
  Object? _err;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final d = await IncentiveService.slip(widget.periodId);
      if (mounted)
        setState(() {
          _d = d;
          _err = null;
        });
    } catch (e) {
      if (mounted) setState(() => _err = e);
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = incMap(_d?['payout']);
    final lines = incList(_d?['lines']);
    final rows = [
      ['Penjualan sendiri', p['sales_amount']],
      ['Override tim', p['override_amount']],
      ['Retur', p['return_amount']],
      ['Potongan tagihan macet', p['overdue_amount']],
      ['Pengembalian potongan', p['refund_amount']],
      ['Saldo minus periode lalu', p['carry_amount']],
    ].where((e) => incD(e[1]) != 0).toList();
    return Scaffold(
      backgroundColor: AppTheme.background,
      appBar: AppBar(title: Text('Slip ${_periodLabel(widget.period)}')),
      body: _d == null
          ? (_err != null ? _errorBox(_err!, _load) : const Center(child: CircularProgressIndicator()))
          : ListView(padding: const EdgeInsets.all(12), children: [
              _card(
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text('${incMap(_d!['company'])['name'] ?? ''}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                  const Text('SLIP INSENTIF SALES', style: TextStyle(fontWeight: FontWeight.w900, fontSize: 16)),
                  const SizedBox(height: 6),
                  Row(children: [
                    _levelChip('${p['level']}'),
                    const SizedBox(width: 6),
                    Text('${p['name']} (${p['code']})', style: const TextStyle(fontWeight: FontWeight.bold))
                  ]),
                  if ('${p['territory_name'] ?? ''}'.isNotEmpty) Text('Wilayah ${p['territory_name']}', style: const TextStyle(fontSize: 12)),
                  if ('${p['parent_name'] ?? ''}'.isNotEmpty) Text('Atasan ${p['parent_name']}', style: const TextStyle(fontSize: 12)),
                  const Divider(),
                  Text('Pembayaran masuk ${_money(p['personal_base'])}'
                      '${incD(p['target']) > 0 ? ' (${incD(p['achievement_pct']).toStringAsFixed(0)}% dari target ${_money(p['target'])})' : ''}'),
                  Text('Tarif sales ${incD(p['sales_rate'])}%${incD(p['team_base']) != 0 ? ' • dasar tim ${_money(p['team_base'])}' : ''}',
                      style: const TextStyle(fontSize: 12)),
                  const Divider(),
                  for (final e in rows)
                    Row(children: [Expanded(child: Text('${e[0]}')), Text(_money(e[1]), style: TextStyle(color: incD(e[1]) < 0 ? AppTheme.error : null))]),
                  const Divider(),
                  Row(children: [
                    const Expanded(child: Text('TOTAL', style: TextStyle(fontWeight: FontWeight.w900))),
                    Text(_money(p['total_amount']),
                        style:
                            TextStyle(fontWeight: FontWeight.w900, fontSize: 18, color: incD(p['total_amount']) < 0 ? AppTheme.error : AppTheme.primaryDark)),
                  ]),
                  if ('${p['payment_no'] ?? ''}'.isNotEmpty)
                    Text('Dibayar • ${p['payment_no']}', style: const TextStyle(color: AppTheme.success, fontSize: 12)),
                  if (incD(p['total_amount']) < 0)
                    const Text('Total minus tidak dibayar dan dibawa ke periode berikutnya.', style: TextStyle(color: AppTheme.error, fontSize: 12)),
                ]),
              ),
              _card(
                padding: EdgeInsets.zero,
                child: Column(children: [
                  const ListTile(dense: true, title: Text('Rincian', style: TextStyle(fontWeight: FontWeight.bold))),
                  for (final l in lines) _LineTile(l),
                ]),
              ),
            ]),
    );
  }
}
