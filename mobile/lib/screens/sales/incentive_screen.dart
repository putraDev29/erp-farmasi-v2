import 'dart:async';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:intl/intl.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../config/app_theme.dart';
import '../../models/document_model.dart';
import '../../services/checkin_place.dart';
import '../../services/document_service.dart';
import '../../services/incentive_service.dart';
import '../../widgets/weight.dart';

part 'sales_overview.dart';
part 'sales_lists.dart';
part 'sales_customer_screen.dart';

// Menu "Dashboard" aplikasi Sales: Pencapaian, Ringkasan, Tim Saya (SPV/Manager), Slip. Isinya sama dengan dashboard web.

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
  'OVERRIDE': 'Insentif tim',
  'RETUR': 'Retur',
  'OUTLET': 'Bonus outlet baru',
  'POTONGAN': 'Ganti faktur belum lunas',
  'PENGEMBALIAN': 'Penggantian dikembalikan',
  'SALDO': 'Saldo minus periode lalu',
};

/// Asal insentif, dipakai di Pencapaian dan Slip (urutan & namanya sama dengan web).
List<(String, double)> _payoutParts(Map<String, dynamic> p) => [
      for (final (label, key) in const [
        ('Insentif penjualan sendiri', 'sales_amount'),
        ('Insentif tim', 'override_amount'),
        ('Bonus omzet', 'bonus_amount'),
        ('Bonus outlet baru', 'outlet_amount'),
        ('Retur', 'return_amount'),
        ('Ganti faktur belum lunas', 'overdue_amount'),
        ('Penggantian dikembalikan', 'refund_amount'),
        ('Saldo minus periode lalu', 'carry_amount'),
      ])
        if (incD(p[key]) != 0) (label, incD(p[key])),
    ];

/// "2%" atau "2% + 0,2%" (insentif sistem + bonus omzet).
String _rateText(double rate, double bonus) => bonus > 0 ? '${_pctText(rate)} + ${_pctText(bonus)}' : _pctText(rate);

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

/// Daftar pelanggan dan tagihan untuk menu Pelanggan.
class SalesCustomersList extends StatelessWidget {
  final bool hasTeam;
  const SalesCustomersList({super.key, required this.hasTeam});

  @override
  Widget build(BuildContext context) => _CustomersView(hasTeam: hasTeam);
}

class SalesReceivablesList extends StatelessWidget {
  final bool hasTeam;
  const SalesReceivablesList({super.key, required this.hasTeam});

  @override
  Widget build(BuildContext context) => _ReceivablesView(hasTeam: hasTeam);
}

class SalesDashboardTab extends StatefulWidget {
  final bool active, hasTeam;
  const SalesDashboardTab({super.key, required this.active, required this.hasTeam});

  @override
  State<SalesDashboardTab> createState() => _SalesDashboardTabState();
}

class _SalesDashboardTabState extends State<SalesDashboardTab> {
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
  void didUpdateWidget(covariant SalesDashboardTab old) {
    super.didUpdateWidget(old);
    if (widget.active && !old.active) _load();
  }

  int _req = 0; // hanya jawaban permintaan terakhir yang dipakai (bulan bisa diganti saat masih memuat)

  Future<void> _load() async {
    final req = ++_req;
    setState(() => _loading = true);
    try {
      final m = await IncentiveService.me(_period);
      if (!mounted || req != _req) return;
      setState(() {
        _me = m;
        _err = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted || req != _req) return;
      setState(() {
        _err = e;
        _loading = false;
      });
    }
  }

  void _pick(String period) {
    setState(() => _period = period);
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final hasTeam = widget.hasTeam;
    Widget waiting() => _err != null ? _errorBox(_err!, _load) : const Center(child: CircularProgressIndicator());
    final tabs = <Tab>[
      const Tab(text: 'Pencapaian'),
      const Tab(text: 'Ringkasan'),
      if (hasTeam) const Tab(text: 'Tim Saya'),
      const Tab(text: 'Slip'),
    ];
    return DefaultTabController(
      key: ValueKey(hasTeam),
      length: tabs.length,
      child: Column(children: [
        Material(
          color: Colors.white,
          child: TabBar(
            labelPadding: const EdgeInsets.symmetric(horizontal: 4),
            labelColor: AppTheme.primaryDark,
            unselectedLabelColor: AppTheme.textSecondary,
            indicatorColor: AppTheme.primary,
            labelStyle: const TextStyle(fontWeight: FontWeight.bold),
            tabs: tabs,
          ),
        ),
        Expanded(
          child: TabBarView(children: [
            _me == null ? waiting() : _AchievementView(me: _me!, period: _period, loading: _loading, error: _err, onPick: _pick, onRefresh: _load),
            _OverviewView(period: _period, hasTeam: hasTeam, active: widget.active, onPick: _pick),
            if (hasTeam)
              _me == null
                  ? waiting()
                  : _TeamView(team: incMap(_me!['team']), period: _period, loading: _loading, onPick: _pick, onRefresh: _load),
            const _SlipsView(),
          ]),
        ),
      ]),
    );
  }
}

// ───────────────────────── FILTER BULAN & TAHUN ─────────────────────────
class _PeriodBar extends StatelessWidget {
  final String period;
  final bool loading;
  final void Function(String) onPick;
  const _PeriodBar({required this.period, required this.loading, required this.onPick});

  DateTime get _date {
    final p = period.split('-');
    return DateTime(int.parse(p[0]), int.parse(p[1]));
  }

  void _shift(int n) => onPick(_periodOf(DateTime(_date.year, _date.month + n)));

  Future<void> _open(BuildContext context) async {
    final now = DateTime.now();
    var year = _date.year;
    final picked = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) => SafeArea(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              Row(children: [
                const Expanded(child: Text('Pilih bulan & tahun', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 16))),
                DropdownButton<int>(
                  value: year,
                  underline: const SizedBox.shrink(),
                  style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 16, color: AppTheme.primaryDark),
                  items: [
                    for (var y = now.year; y >= (year < now.year - 5 ? year : now.year - 5); y--) DropdownMenuItem(value: y, child: Text('$y')),
                  ],
                  onChanged: (v) => setSheet(() => year = v ?? year),
                ),
              ]),
              const SizedBox(height: 8),
              GridView.count(
                crossAxisCount: 3,
                shrinkWrap: true,
                physics: const NeverScrollableScrollPhysics(),
                mainAxisSpacing: 8,
                crossAxisSpacing: 8,
                childAspectRatio: 2.4,
                children: [
                  for (var m = 1; m <= 12; m++)
                    Builder(builder: (_) {
                      final d = DateTime(year, m);
                      final selected = _periodOf(d) == period;
                      return FilledButton(
                        style: FilledButton.styleFrom(
                          backgroundColor: selected ? AppTheme.primaryDark : AppTheme.primaryLight,
                          foregroundColor: selected ? Colors.white : AppTheme.primaryDark,
                          padding: EdgeInsets.zero,
                          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
                        ),
                        onPressed: d.isAfter(now) ? null : () => Navigator.pop(ctx, _periodOf(d)),
                        child: Text(_months[m - 1]),
                      );
                    }),
                ],
              ),
            ]),
          ),
        ),
      ),
    );
    if (picked != null && picked != period) onPick(picked);
  }

  @override
  Widget build(BuildContext context) {
    final isNow = period == _periodOf(DateTime.now());
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(children: [
        IconButton(tooltip: 'Bulan sebelumnya', onPressed: () => _shift(-1), icon: const Icon(Icons.chevron_left)),
        Expanded(
          child: OutlinedButton.icon(
            onPressed: () => _open(context),
            style: OutlinedButton.styleFrom(
              backgroundColor: Colors.white,
              foregroundColor: AppTheme.textPrimary,
              side: const BorderSide(color: AppTheme.border),
              shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
            ),
            icon: loading
                ? const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2))
                : const Icon(Icons.calendar_month, size: 18, color: AppTheme.primaryDark),
            label: Row(mainAxisSize: MainAxisSize.min, children: [
              Flexible(child: Text(_periodLabel(period), style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15))),
              const Icon(Icons.arrow_drop_down),
            ]),
          ),
        ),
        IconButton(tooltip: 'Bulan berikutnya', onPressed: isNow ? null : () => _shift(1), icon: const Icon(Icons.chevron_right)),
      ]),
    );
  }
}

// ───────────────────────── LEVEL PENCAPAIAN ─────────────────────────
/// Satu level = satu tingkat target di Aturan Insentif (web).
class _Rank {
  final String name;
  final IconData icon;
  final List<Color> colors;
  final double minPct, rate, bonus;
  const _Rank(this.name, this.icon, this.colors, this.minPct, this.rate, this.bonus);
  double get sum => rate + bonus;
}

const _rankStyle = [
  ('Perunggu', Icons.military_tech, [Color(0xFF9A5B2B), Color(0xFFC07A45)]),
  ('Perak', Icons.workspace_premium, [Color(0xFF475569), Color(0xFF7C8CA1)]),
  ('Emas', Icons.emoji_events, [Color(0xFFA16207), Color(0xFFCA8A04)]),
  ('Platinum', Icons.diamond, [Color(0xFF0369A1), Color(0xFF0891B2)]),
  ('Berlian', Icons.auto_awesome, [Color(0xFF6D28D9), Color(0xFFA855F7)]),
];
const _plainColors = [Color(0xFF00764B), Color(0xFF00A066)];

List<_Rank> _ranksOf(List<Map<String, dynamic>> tiers) => [
      for (final (i, t) in tiers.indexed)
        if (i < _rankStyle.length)
          _Rank(_rankStyle[i].$1, _rankStyle[i].$2, _rankStyle[i].$3, incD(t['min_pct']), incD(t['rate']), incD(t['bonus']))
        else
          _Rank('Level ${i + 1}', Icons.auto_awesome, _rankStyle.last.$3, incD(t['min_pct']), incD(t['rate']), incD(t['bonus'])),
    ];

String _pctText(double v) => '${v.toStringAsFixed(2).replaceAll(RegExp(r'\.?0+$'), '').replaceAll('.', ',')}%';

// ───────────────────────── PENCAPAIAN ─────────────────────────
class _AchievementView extends StatelessWidget {
  final Map<String, dynamic> me;
  final String period;
  final bool loading;
  final Object? error;
  final void Function(String) onPick;
  final Future<void> Function() onRefresh;
  const _AchievementView(
      {required this.me, required this.period, required this.loading, required this.error, required this.onPick, required this.onRefresh});

  @override
  Widget build(BuildContext context) {
    final bar = _PeriodBar(period: period, loading: loading, onPick: onPick);
    // data yang tampil harus milik bulan yang dipilih
    if ('${me['period']}' != period) {
      return ListView(padding: const EdgeInsets.all(12), children: [
        bar,
        const SizedBox(height: 80),
        if (error != null && !loading) ...[
          Text('$error'.replaceFirst('Exception: ', ''), textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.error)),
          Center(child: TextButton.icon(onPressed: onRefresh, icon: const Icon(Icons.refresh), label: const Text('Coba lagi'))),
        ] else
          const Center(child: CircularProgressIndicator()),
      ]);
    }

    final rep = incMap(me['rep']);
    final p = incMap(me['payout']);
    final lines = incList(me['lines']);
    final trend = incList(me['trend']);
    final status = '${me['status'] ?? ''}';
    final locked = status == 'DISETUJUI' || status == 'DIBAYAR';
    final ended = me['month_ended'] == true;
    // goal dihitung server: Sales = omzet sendiri, SPV / Manager = omzet tim (sama dengan web)
    final goal = incMap(me['goal']);
    final mine = goal['team'] == true ? ' tim' : '';
    final target = incD(goal['target']), base = incD(goal['base']), pct = incD(goal['pct']), remaining = incD(goal['remaining']);
    final total = incD(p['total_amount']);

    final ranks = target > 0 ? _ranksOf(incList(goal['tiers'])) : <_Rank>[];
    bool passed(_Rank r) => base > target * r.minPct / 100 + 0.005; // harus lebih dari batasnya
    final reached = ranks.where(passed).length;
    final rank = reached > 0 ? ranks[reached - 1] : null;
    final next = ranks.where((r) => !passed(r)).firstOrNull;
    final parts = _payoutParts(p);

    return RefreshIndicator(
      onRefresh: onRefresh,
      child: ListView(padding: const EdgeInsets.all(12), children: [
        bar,
        _HeroCard(
          name: '${rep['name'] ?? ''}',
          level: '${rep['level'] ?? 'SALES'}',
          parent: '${me['parent_name'] ?? ''}',
          rank: rank,
          hasRanks: ranks.isNotEmpty,
          total: total,
          pct: pct,
          hasTarget: target > 0,
          title: locked ? 'Insentif ${_periodLabel(period)}' : 'Perkiraan insentif ${_periodLabel(period)}',
          status: status == 'DIBAYAR' || '${p['payment_no'] ?? ''}'.isNotEmpty
              ? 'Sudah dibayar ${p['payment_no'] ?? ''}'
              : locked
                  ? (total > 0 ? 'Sudah final, menunggu pembayaran' : 'Sudah final')
                  : ended && total == 0
                      ? 'Tidak ada insentif di bulan ini'
                  : ended
                      ? 'Menunggu dikunci admin'
                      : '',
        ),
        if (total < 0)
          _note(Icons.info_outline, AppTheme.error, 'Minus tidak perlu Anda bayar. Jumlah ini dipotong dari insentif bulan berikutnya.'),
        _card(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Expanded(child: _stat('Target$mine', target > 0 ? _money(target) : 'Belum diatur')),
              Expanded(child: _stat('Sudah tercapai', _money(base))),
            ]),
            const SizedBox(height: 10),
            Row(children: [
              Expanded(child: _stat('Kurang', target <= 0 ? '-' : (remaining > 0 ? _money(remaining) : 'Target tercapai'))),
              Expanded(child: _stat('Insentif + bonus', _rateText(incD(goal['rate']), incD(goal['bonus'])))),
            ]),
          ]),
        ),
        _OutletCard(goal: goal),
        if (!ended && !locked && next != null) _NextCard(next: next, target: target, base: base),
        if (!ended && !locked && next == null && rank != null)
          _note(Icons.celebration, AppTheme.success, 'Anda sudah di level tertinggi. Setiap tambahan omzet lunas tetap menambah insentif ${_pctText(rank.sum)}.'),
        if (ranks.isNotEmpty) _RankLadder(ranks: ranks, reached: reached, target: target),
        if (parts.isNotEmpty)
          _card(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Text('Asal insentif', style: TextStyle(fontWeight: FontWeight.bold)),
              const SizedBox(height: 6),
              for (final e in parts)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 3),
                  child: Row(children: [
                    Expanded(child: Text(e.$1, style: const TextStyle(fontSize: 13))),
                    Text(_money(e.$2), style: TextStyle(fontWeight: FontWeight.w600, color: e.$2 < 0 ? AppTheme.error : AppTheme.textPrimary)),
                  ]),
                ),
              const Divider(height: 14),
              Row(children: [
                const Expanded(child: Text('Total', style: TextStyle(fontWeight: FontWeight.bold))),
                Text(_money(total), style: TextStyle(fontWeight: FontWeight.bold, color: total < 0 ? AppTheme.error : AppTheme.primaryDark)),
              ]),
            ]),
          ),
        if (trend.isNotEmpty) _TrendCard(title: 'Omzet lunas$mine 6 bulan terakhir', trend: trend, period: period, onPick: onPick),
        _card(
          padding: EdgeInsets.zero,
          child: ExpansionTile(
            title: Text('Rincian per faktur (${lines.length})', style: const TextStyle(fontWeight: FontWeight.bold)),
            shape: const Border(),
            children: [
              if (lines.isEmpty)
                const Padding(padding: EdgeInsets.all(16), child: Text('Belum ada faktur yang lunas di bulan ini', style: TextStyle(color: AppTheme.textSecondary))),
              for (final l in lines) _LineTile(l),
            ],
          ),
        ),
      ]),
    );
  }
}

Widget _stat(String label, String value) => Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(label, style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
      const SizedBox(height: 2),
      Text(value, style: const TextStyle(fontSize: 14, fontWeight: FontWeight.bold)),
    ]);

Widget _note(IconData icon, Color color, String text) => Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: color.withValues(alpha: 0.08), borderRadius: BorderRadius.circular(12)),
      child: Row(children: [
        Icon(icon, color: color, size: 20),
        const SizedBox(width: 10),
        Expanded(child: Text(text, style: TextStyle(fontSize: 12.5, color: color))),
      ]),
    );

/// Kartu utama: level saat ini, perkiraan insentif, dan cincin pencapaian.
class _HeroCard extends StatelessWidget {
  final String name, level, parent, title, status;
  final _Rank? rank;
  final bool hasRanks, hasTarget;
  final double total, pct;
  const _HeroCard(
      {required this.name,
      required this.level,
      required this.parent,
      required this.rank,
      required this.hasRanks,
      required this.hasTarget,
      required this.total,
      required this.pct,
      required this.title,
      required this.status});

  @override
  Widget build(BuildContext context) {
    final colors = rank?.colors ?? _plainColors;
    const soft = TextStyle(color: Colors.white, fontSize: 12);
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        gradient: LinearGradient(colors: colors, begin: Alignment.topLeft, end: Alignment.bottomRight),
        borderRadius: BorderRadius.circular(18),
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(name, style: const TextStyle(color: Colors.white, fontWeight: FontWeight.bold, fontSize: 16)),
              Text('${_levelLabel[level] ?? level}${parent.isNotEmpty ? ' • Atasan $parent' : ''}', style: soft),
              if (hasRanks) ...[
                const SizedBox(height: 10),
                Container(
                  padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                  decoration: BoxDecoration(color: Colors.white.withValues(alpha: 0.2), borderRadius: BorderRadius.circular(20)),
                  child: Row(mainAxisSize: MainAxisSize.min, children: [
                    Icon(rank?.icon ?? Icons.flag, color: Colors.white, size: 18),
                    const SizedBox(width: 6),
                    Flexible(child: Text(rank == null ? 'Belum ada level' : 'Level ${rank!.name}', style: const TextStyle(color: Colors.white, fontWeight: FontWeight.bold))),
                  ]),
                ),
              ],
            ]),
          ),
          if (hasTarget)
            TweenAnimationBuilder<double>(
              tween: Tween(begin: 0, end: pct),
              duration: const Duration(milliseconds: 900),
              curve: Curves.easeOutCubic,
              builder: (_, v, __) => SizedBox(
                width: 84,
                height: 84,
                child: Stack(fit: StackFit.expand, children: [
                  CircularProgressIndicator(
                    value: (v / 100).clamp(0, 1).toDouble(),
                    strokeWidth: 8,
                    strokeCap: StrokeCap.round,
                    color: Colors.white,
                    backgroundColor: Colors.white.withValues(alpha: 0.25),
                  ),
                  Center(
                    child: Column(mainAxisSize: MainAxisSize.min, children: [
                      Text('${(v < 0 ? 0 : v).toStringAsFixed(0)}%', style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w900, fontSize: 19)),
                      const Text('target', style: TextStyle(color: Colors.white, fontSize: 11)),
                    ]),
                  ),
                ]),
              ),
            ),
        ]),
        const SizedBox(height: 14),
        Text(title, style: soft),
        TweenAnimationBuilder<double>(
          tween: Tween(begin: 0, end: total),
          duration: const Duration(milliseconds: 900),
          curve: Curves.easeOutCubic,
          builder: (_, v, __) => FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: Text(_money(v), style: const TextStyle(color: Colors.white, fontSize: 34, fontWeight: FontWeight.w900)),
          ),
        ),
        if (status.trim().isNotEmpty) Text(status.trim(), style: soft),
      ]),
    );
  }
}

/// Outlet baru bulan ini (2/3) dan bonusnya.
class _OutletCard extends StatelessWidget {
  final Map<String, dynamic> goal;
  const _OutletCard({required this.goal});

  @override
  Widget build(BuildContext context) {
    final team = goal['team'] == true;
    final count = incD(goal['outlet_count']).round(), target = incD(goal['outlet_target']).round();
    final bonus = incList(goal['outlet_bonus']);
    final names = (goal['outlet_names'] is List ? goal['outlet_names'] as List : const []).join(', ');
    final next = bonus.where((b) => count < incD(b['count'])).firstOrNull;
    final now = incD(goal['outlet_amount']);
    final text = team
        ? '${_money(goal['outlet_per_item'])} per outlet baru bawahan'
        : next != null
            ? '${incD(next['count']).round() - count} outlet lagi dapat bonus ${_money(next['amount'])}'
            : '';
    return _card(
      child: Row(children: [
        const Icon(Icons.add_business, color: AppTheme.primaryDark),
        const SizedBox(width: 12),
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(team ? 'Outlet baru tim' : 'Outlet baru', style: const TextStyle(fontWeight: FontWeight.bold)),
            if (now > 0) Text('Bonus ${_money(now)}', style: const TextStyle(fontSize: 13, fontWeight: FontWeight.bold, color: AppTheme.primaryDark)),
            if (text.isNotEmpty) Text(text, style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            if (names.isNotEmpty) Text(names, maxLines: 3, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
          ]),
        ),
        Text(target > 0 ? '$count/$target' : '$count', style: const TextStyle(fontSize: 24, fontWeight: FontWeight.w900, color: AppTheme.primaryDark)),
      ]),
    );
  }
}

/// Ajakan ke level berikutnya: kurang berapa, dan insentifnya jadi berapa.
class _NextCard extends StatelessWidget {
  final _Rank next;
  final double target, base;
  const _NextCard({required this.next, required this.target, required this.base});

  @override
  Widget build(BuildContext context) {
    final need = target * next.minPct / 100;
    final now = DateTime.now();
    final daysLeft = DateTime(now.year, now.month + 1, 0).day - now.day + 1;
    return _card(
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Icon(next.icon, color: next.colors.first),
          const SizedBox(width: 8),
          Expanded(child: Text('Menuju level ${next.name}', style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 15))),
          Text('$daysLeft hari lagi', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
        ]),
        const SizedBox(height: 10),
        ClipRRect(
          borderRadius: BorderRadius.circular(6),
          child: LinearProgressIndicator(
            value: need > 0 ? (base / need).clamp(0, 1).toDouble() : 0,
            minHeight: 10,
            backgroundColor: AppTheme.borderLight,
            color: next.colors.last,
          ),
        ),
        const SizedBox(height: 10),
        Text.rich(
          TextSpan(children: [
            const TextSpan(text: 'Kurang '),
            TextSpan(text: _money(need - base), style: const TextStyle(fontWeight: FontWeight.bold)),
            const TextSpan(text: ' omzet lunas lagi. Insentif omzet Anda jadi sekitar '),
            TextSpan(text: _money(need * next.sum / 100), style: const TextStyle(fontWeight: FontWeight.bold, color: AppTheme.primaryDark)),
            const TextSpan(text: '.'),
          ]),
          style: const TextStyle(fontSize: 13),
        ),
      ]),
    );
  }
}

/// Semua level beserta syarat dan perkiraan insentifnya.
class _RankLadder extends StatelessWidget {
  final List<_Rank> ranks;
  final int reached;
  final double target;
  const _RankLadder({required this.ranks, required this.reached, required this.target});

  @override
  Widget build(BuildContext context) {
    return _card(
      padding: const EdgeInsets.fromLTRB(14, 14, 14, 6),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        const Text('Level pencapaian', style: TextStyle(fontWeight: FontWeight.bold)),
        const SizedBox(height: 8),
        for (var i = ranks.length - 1; i >= 0; i--) _row(ranks[i], i),
      ]),
    );
  }

  Widget _row(_Rank r, int i) {
    final done = i < reached, current = i == reached - 1;
    final amount = target * r.minPct / 100;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: current ? r.colors.last.withValues(alpha: 0.1) : null,
        border: Border.all(color: current ? r.colors.last : AppTheme.borderLight, width: current ? 1.5 : 1),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Row(children: [
        CircleAvatar(
          radius: 19,
          backgroundColor: done ? r.colors.first : AppTheme.borderLight,
          child: Icon(done ? r.icon : Icons.lock_outline, size: 20, color: done ? Colors.white : AppTheme.textSecondary),
        ),
        const SizedBox(width: 10),
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(current ? '${r.name} • level Anda' : r.name, style: const TextStyle(fontWeight: FontWeight.bold)),
            Text(amount > 0 ? 'Lebih dari ${_pctText(r.minPct)} target, ${_money(amount)}' : 'Mulai dari faktur lunas pertama',
                style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
          ]),
        ),
        const SizedBox(width: 8),
        Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
          Text(_rateText(r.rate, r.bonus), style: TextStyle(fontWeight: amount > 0 ? FontWeight.normal : FontWeight.bold, fontSize: 12)),
          if (amount > 0) Text(_money(amount * r.sum / 100), style: const TextStyle(fontWeight: FontWeight.bold, color: AppTheme.primaryDark)),
        ]),
      ]),
    );
  }
}

/// Omzet lunas 6 bulan; ketuk batang untuk membuka bulan itu.
class _TrendCard extends StatelessWidget {
  final String title;
  final List<Map<String, dynamic>> trend;
  final String period;
  final void Function(String) onPick;
  const _TrendCard({required this.title, required this.trend, required this.period, required this.onPick});

  @override
  Widget build(BuildContext context) {
    final maxV = trend.fold<double>(1, (a, t) => incD(t['base']) > a ? incD(t['base']) : a);
    return _card(
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(title, style: const TextStyle(fontWeight: FontWeight.bold)),
        const SizedBox(height: 10),
        SizedBox(
          height: 120,
          child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            for (final t in trend)
              Expanded(
                child: InkWell(
                  borderRadius: BorderRadius.circular(8),
                  onTap: '${t['period']}' == period ? null : () => onPick('${t['period']}'),
                  child: Column(mainAxisAlignment: MainAxisAlignment.end, children: [
                    Text(incD(t['base']) == 0 ? '' : NumberFormat.compact(locale: 'id_ID').format(incD(t['base'])), style: const TextStyle(fontSize: 10)),
                    Container(
                      height: 2 + 68 * (incD(t['base']).clamp(0, maxV) / maxV),
                      margin: const EdgeInsets.symmetric(horizontal: 6),
                      decoration: BoxDecoration(
                        color: t['period'] == period ? AppTheme.primaryDark : AppTheme.primary.withValues(alpha: 0.35),
                        borderRadius: BorderRadius.circular(4),
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(_periodLabel('${t['period']}').substring(0, 3),
                        style: TextStyle(fontSize: 11, color: AppTheme.textSecondary, fontWeight: t['period'] == period ? FontWeight.bold : FontWeight.normal)),
                  ]),
                ),
              ),
          ]),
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
      if (incD(l['base']) != 0) '${_money(l['base'])} × ${_rateText(incD(l['rate']), incD(l['bonus_rate']))}',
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
  final bool loading;
  final void Function(String) onPick;
  final Future<void> Function() onRefresh;
  const _TeamView({required this.team, required this.period, required this.loading, required this.onPick, required this.onRefresh});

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
        _PeriodBar(period: period, loading: loading, onPick: onPick),
        _card(
          color: AppTheme.primaryLight,
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('Tim saya • ${_periodLabel(period)}', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
            Text(_money(teamBase), style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w900, color: AppTheme.primaryDark)),
            Text('Omzet lunas seluruh tim (termasuk saya) • ${team['members']} anggota',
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
                    if (n['level'] == 'SALES') 'outlet baru ${incD(n['outlet_count']).round()}/${incD(n['outlet_target']).round()}',
                    '${n['customers']} pelanggan',
                  ].join(' • '),
                  style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
                ),
                if (incD(n['outstanding']) > 0)
                  Text(
                    'Piutang ${_money(n['outstanding'])}${incD(n['overdue']) > 0 ? ' • lewat batas ${_money(n['overdue'])}' : ''}',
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
  late bool _team = widget.hasTeam;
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

  Future<void> _add() async {
    final ok = await Navigator.of(context).push<bool>(MaterialPageRoute(builder: (_) => const CustomerFormScreen()));
    if (ok == true) _load();
  }

  Future<void> _open(Map<String, dynamic> c) async {
    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => _CustomerScreen(id: '${c['id']}', name: '${c['name']}')));
    _load();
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
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text('${list.length} pelanggan', style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
              Text('Piutang ${_money(out)}', style: const TextStyle(fontSize: 12, fontWeight: FontWeight.bold)),
            ]),
          ),
          FilledButton.icon(onPressed: _add, icon: const Icon(Icons.person_add_alt, size: 18), label: const Text('Tambah')),
        ]),
      ),
      Expanded(
        child: RefreshIndicator(
          onRefresh: _load,
          child: list.isEmpty
              ? ListView(children: const [
                  Padding(
                    padding: EdgeInsets.all(30),
                    child: Text('Belum ada pelanggan yang dipegang. Admin mengatur pelanggan per sales di web (Insentif Sales > Pelanggan Sales).',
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
                      padding: EdgeInsets.zero,
                      child: InkWell(
                        borderRadius: BorderRadius.circular(12),
                        onTap: () => _open(c),
                        child: Padding(padding: const EdgeInsets.fromLTRB(12, 10, 4, 10), child: Row(children: [
                        Expanded(
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Text('${c['name']}', style: const TextStyle(fontWeight: FontWeight.bold)),
                            Text(
                              [c['address'], c['city']].where((e) => '${e ?? ''}'.isNotEmpty).join(', '),
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary),
                            ),
                            if (_team && '${c['sales_name']}'.isNotEmpty) Text('Sales: ${c['sales_name']}', style: const TextStyle(fontSize: 11, color: AppTheme.secondary)),
                            if (incD(c['outstanding']) > 0)
                              Text(
                                'Piutang ${_money(c['outstanding'])}${overdue > 0 ? ' • lewat batas ${_money(overdue)}' : ''}',
                                style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: overdue > 0 ? AppTheme.error : AppTheme.textPrimary),
                              ),
                            if (c['release_in_days'] != null)
                              Text(
                                '${c['last_visit_at'] == null ? 'Belum dikunjungi' : 'Dikunjungi ${_fmtDate(c['last_visit_at'])}'}'
                                '${incD(c['release_in_days']) <= 7 ? ', lepas ${incD(c['release_in_days']).round()} hari lagi' : ''}',
                                style: TextStyle(fontSize: 11.5, color: incD(c['release_in_days']) <= 7 ? AppTheme.error : AppTheme.textSecondary),
                              ),
                            if ('${c['last_visit_place'] ?? ''}'.isNotEmpty)
                              Text('Check-in di ${c['last_visit_place']}',
                                  maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
                          ]),
                        ),
                        if ('${c['phone'] ?? ''}'.isNotEmpty)
                          IconButton(onPressed: () => _call('${c['phone']}'), icon: const Icon(Icons.phone, color: AppTheme.primaryDark)),
                        ])),
                      ),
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
  late bool _team = widget.hasTeam;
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
                child: Text('⚠ ${_money(_d!['overdue'])} belum lunas lebih dari $months bulan dan harus Anda ganti. Keuangan memotongnya dari insentif.',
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
            child: Text('Belum ada slip. Slip muncul setelah insentif bulanan dikunci admin.',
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
                          : 'Sudah final • menunggu pembayaran',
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
    final rows = _payoutParts(p);
    final lead = p['level'] != 'SALES';
    final target = incD(p[lead ? 'team_target' : 'target']);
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
                  Text('Omzet lunas${lead ? ' tim' : ''} ${_money(p[lead ? 'team_base' : 'personal_base'])}'
                      '${target > 0 ? ' (${_pctText(incD(p[lead ? 'team_pct' : 'achievement_pct']))} dari target ${_money(target)})' : ''}'),
                  Text(
                      'Insentif + bonus ${lead ? _rateText(incD(p['team_rate']), incD(p['team_bonus_rate'])) : _rateText(incD(p['sales_rate']), incD(p['sales_bonus_rate']))}'
                      ' • outlet baru ${incD(p[lead ? 'team_outlet_count' : 'outlet_count']).round()}',
                      style: const TextStyle(fontSize: 12)),
                  const Divider(),
                  for (final e in rows)
                    Row(children: [Expanded(child: Text(e.$1)), Text(_money(e.$2), style: TextStyle(color: e.$2 < 0 ? AppTheme.error : null))]),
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
