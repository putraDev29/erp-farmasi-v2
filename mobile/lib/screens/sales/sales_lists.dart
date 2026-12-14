part of 'incentive_screen.dart';

// Daftar data untuk Sales / SPV / Manager, sama dengan menu web: Penjualan, Retur, Pembayaran, History Harga.
// Server hanya mengirim data sendiri dan bawahannya; pilihan Saya / Tim mempersempitnya.

String _qty(dynamic v) => NumberFormat.decimalPattern('id_ID').format(incD(v));
String _str(dynamic v) => v == null ? '' : '$v';

const _statusText = {
  'MENUNGGU_PENGIRIMAN': 'Menunggu dikirim',
  'POSTED': 'Tercatat',
  'DIKIRIM': 'Dikirim',
  'DITERIMA': 'Diterima',
  'SELESAI': 'Selesai',
  'COMPLETED': 'Selesai',
  'CANCELLED': 'Batal',
  'BATAL': 'Batal',
  'PENDING': 'Menunggu',
  'DITOLAK': 'Ditolak',
  'PAID': 'Lunas',
  'PARTIAL': 'Dibayar sebagian',
  'DP': 'DP',
  'UNPAID': 'Belum dibayar',
  'TEMPO': 'Belum dibayar',
};
String _status(dynamic s) => _statusText[_str(s).toUpperCase()] ?? _str(s).replaceAll('_', ' ');

Widget _chip(String t, Color c) => Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      decoration: BoxDecoration(color: c.withValues(alpha: 0.12), borderRadius: BorderRadius.circular(6)),
      child: Text(t, style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.bold, color: c)),
    );

class _ApiList extends StatefulWidget {
  final String path, hint, empty;
  final Map<String, String> query;
  final bool hasTeam, byMonth;
  final Widget Function(Map<String, dynamic> row, bool team) item;
  final String Function(List<Map<String, dynamic>> rows)? total;
  const _ApiList(
      {required this.path,
      required this.hint,
      required this.empty,
      this.query = const {},
      this.hasTeam = false,
      this.byMonth = true,
      required this.item,
      this.total});

  @override
  State<_ApiList> createState() => _ApiListState();
}

class _ApiListState extends State<_ApiList> with AutomaticKeepAliveClientMixin {
  late bool _team = widget.hasTeam;
  String _period = _periodOf(DateTime.now()), _q = '';
  List<Map<String, dynamic>>? _rows;
  Object? _err;
  bool _loading = false;
  int _req = 0;
  Timer? _debounce;

  @override
  bool get wantKeepAlive => true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _debounce?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    final req = ++_req;
    setState(() => _loading = true);
    final p = _period.split('-').map(int.parse).toList();
    final last = DateTime(p[0], p[1] + 1, 0).day;
    try {
      final r = await IncentiveService.list(widget.path, {
        ...widget.query,
        if (_q.isNotEmpty) 'search': _q,
        if (widget.hasTeam && !_team) 'scope': 'me',
        if (widget.byMonth) 'start_date': '$_period-01',
        if (widget.byMonth) 'end_date': '$_period-${last.toString().padLeft(2, '0')}',
      });
      if (!mounted || req != _req) return;
      setState(() {
        _rows = r;
        _err = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted || req != _req) return;
      setState(() {
        _rows = null;
        _err = e;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final rows = _rows;
    return Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 0),
        child: Column(children: [
          if (widget.byMonth)
            _PeriodBar(
                period: _period,
                loading: _loading,
                onPick: (p) {
                  _period = p;
                  _load();
                }),
          Row(children: [
            Expanded(
              child: TextField(
                onChanged: (v) {
                  _debounce?.cancel();
                  _debounce = Timer(const Duration(milliseconds: 400), () {
                    _q = v.trim();
                    _load();
                  });
                },
                decoration: InputDecoration(
                  isDense: true,
                  filled: true,
                  fillColor: Colors.white,
                  prefixIcon: const Icon(Icons.search, size: 20),
                  hintText: widget.hint,
                  border: OutlineInputBorder(borderRadius: BorderRadius.circular(10)),
                ),
              ),
            ),
            if (widget.hasTeam) ...[
              const SizedBox(width: 8),
              _MineTeam(
                  team: _team,
                  onChanged: (v) {
                    _team = v;
                    _load();
                  }),
            ],
          ]),
        ]),
      ),
      if (rows != null && widget.total != null)
        Padding(
          padding: const EdgeInsets.fromLTRB(14, 8, 14, 0),
          child: Align(alignment: Alignment.centerRight, child: Text(widget.total!(rows), style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.bold))),
        ),
      Expanded(
        child: rows == null
            ? (_err != null ? _errorBox(_err!, _load) : const Center(child: CircularProgressIndicator()))
            : RefreshIndicator(
                onRefresh: _load,
                child: rows.isEmpty
                    ? ListView(children: [
                        Padding(
                            padding: const EdgeInsets.all(40),
                            child: Text(widget.empty, textAlign: TextAlign.center, style: const TextStyle(color: AppTheme.textSecondary)))
                      ])
                    : ListView.builder(
                        padding: const EdgeInsets.all(12), itemCount: rows.length, itemBuilder: (_, i) => widget.item(rows[i], widget.hasTeam && _team)),
              ),
      ),
    ]);
  }
}

Widget _docCard({required String title, required List<String> subs, required String value, List<Widget> chips = const [], VoidCallback? onTap}) => Card(
      elevation: 0,
      color: Colors.white,
      margin: const EdgeInsets.only(bottom: 10),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: AppTheme.borderLight)),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Expanded(child: Text(title, style: const TextStyle(fontWeight: FontWeight.bold))),
              const SizedBox(width: 8),
              Text(value, style: const TextStyle(fontWeight: FontWeight.bold)),
            ]),
            for (final s in subs.where((s) => s.isNotEmpty)) Text(s, style: const TextStyle(fontSize: 11.5, color: AppTheme.textSecondary)),
            if (chips.isNotEmpty) Padding(padding: const EdgeInsets.only(top: 6), child: Wrap(spacing: 6, runSpacing: 4, children: chips)),
          ]),
        ),
      ),
    );

void _push(BuildContext context, Widget screen) => Navigator.of(context).push(MaterialPageRoute(builder: (_) => screen));

/// Faktur penjualan (menu web: Penjualan).
class SalesInvoicesList extends StatelessWidget {
  final bool hasTeam;
  final String customerId;
  const SalesInvoicesList({super.key, this.hasTeam = false, this.customerId = ''});

  static bool _cancelled(Map<String, dynamic> r) => const ['CANCELLED', 'BATAL'].contains('${r['status']}');

  @override
  Widget build(BuildContext context) => _ApiList(
        path: '/sales',
        hint: 'Cari no. faktur / pelanggan',
        empty: 'Belum ada penjualan di bulan ini',
        hasTeam: hasTeam,
        query: {if (customerId.isNotEmpty) 'customer_id': customerId},
        total: (rows) {
          final ok = rows.where((r) => !_cancelled(r));
          return '${ok.length} faktur • ${_money(ok.fold<double>(0, (a, r) => a + incD(r['total_amount'])))}';
        },
        item: (r, team) {
          final cancelled = _cancelled(r), remaining = incD(r['remaining_amount']);
          final due = DateTime.tryParse(_str(r['due_date']))?.toLocal();
          final now = DateTime.now();
          final late = !cancelled && remaining > 0.5 && due != null && due.isBefore(DateTime(now.year, now.month, now.day));
          return _docCard(
            title: _str(incMap(r['customer'])['name']),
            value: _money(r['total_amount']),
            subs: ['${r['invoice_no']} • ${_fmtDate(r['date'])}', if (team && incMap(r['sales_rep']).isNotEmpty) 'Sales: ${incMap(r['sales_rep'])['name']}'],
            chips: [
              _chip(_status(r['status']), cancelled ? AppTheme.error : AppTheme.secondary),
              if (!cancelled)
                _chip(remaining > 0.5 ? 'Sisa ${_money(remaining)}${late ? ', lewat tempo' : ''}' : 'Lunas',
                    late ? AppTheme.error : (remaining > 0.5 ? AppTheme.warning : AppTheme.success)),
            ],
            onTap: () => _push(context, _invoice(r)),
          );
        },
      );

  Widget _invoice(Map<String, dynamic> r) => _DocScreen(
        title: _str(r['invoice_no']),
        info: [
          ('Pelanggan', _str(incMap(r['customer'])['name'])),
          ('Sales', _str(incMap(r['sales_rep'])['name'])),
          ('Tanggal', _fmtDate(r['date'])),
          ('Jatuh tempo', _fmtDate(r['due_date'])),
          ('Status', _status(r['status'])),
          ('Pembayaran', _status(r['payment_status'])),
          ('Surat jalan', _str(r['delivery_order_no'])),
          ('Diterima', r['received_date'] == null ? '' : '${_fmtDate(r['received_date'])} oleh ${_str(r['received_by'])}'),
        ],
        lines: [
          for (final i in incList(r['items']))
            (
              _str(incMap(i['product'])['name']),
              '${_qty(i['qty'])} ${_str(incMap(i['unit'])['name'])} x ${_money(i['unit_price'])}${_str(i['batch_number']).isEmpty ? '' : '\nBatch ${i['batch_number']}'}',
              _money(i['total_amount'])
            ),
        ],
        totals: [
          ('Subtotal', _money(r['subtotal'])),
          ('Total', _money(r['total_amount'])),
          ('Sudah dibayar', _money(r['paid_amount'])),
          ('Sisa tagihan', _money(r['remaining_amount'])),
          ('Berat barang', totalWeightText(weightNum(r['total_weight']), weightNum(r['weight_missing']).toInt())),
        ],
      );
}

/// Retur penjualan (menu web: Retur Jual).
class SalesReturnsList extends StatelessWidget {
  final bool hasTeam;
  const SalesReturnsList({super.key, required this.hasTeam});

  @override
  Widget build(BuildContext context) => _ApiList(
        path: '/sales/returns',
        hint: 'Cari no. retur / pelanggan',
        empty: 'Belum ada retur di bulan ini',
        hasTeam: hasTeam,
        item: (r, _) {
          final customer = _str(incMap(r['customer'])['name']), invoice = _str(incMap(r['sale'])['invoice_no']);
          return _docCard(
            title: customer,
            value: _money(r['total_amount']),
            subs: ['${r['return_no']} • ${_fmtDate(r['date'])}', if (invoice.isNotEmpty) 'Faktur $invoice', _str(r['reason'])],
            chips: [_chip(_status(r['status']), '${r['status']}' == 'SELESAI' ? AppTheme.success : AppTheme.warning)],
            onTap: () => _push(
              context,
              _DocScreen(
                title: _str(r['return_no']),
                info: [
                  ('Pelanggan', customer),
                  ('Faktur', invoice),
                  ('Tanggal', _fmtDate(r['date'])),
                  ('Status', _status(r['status'])),
                  ('Alasan', _str(r['reason'])),
                ],
                lines: [
                  for (final i in incList(r['items']))
                    (
                      _str(incMap(i['product'])['name']),
                      '${_qty(i['qty'])} ${_str(incMap(i['unit'])['name'])} x ${_money(i['unit_price'])}${_str(i['condition']).isEmpty ? '' : '\nKondisi ${i['condition']}'}',
                      _money(i['total_amount'])
                    ),
                ],
                totals: [
                  ('Total retur', _money(r['total_amount'])),
                  ('Berat barang', totalWeightText(weightNum(r['total_weight']), weightNum(r['weight_missing']).toInt())),
                ],
              ),
            ),
          );
        },
      );
}

/// Pembayaran piutang yang sudah diterima (menu web: Bayar Piutang).
class SalesPaymentsList extends StatelessWidget {
  final bool hasTeam;
  const SalesPaymentsList({super.key, required this.hasTeam});

  // Satu pembayaran bisa memuat faktur sales lain: yang dijumlah hanya baris yang boleh dilihat.
  static double _sum(Map<String, dynamic> r) {
    final d = incList(r['details']);
    return d.isEmpty ? incD(r['total_amount']) : d.fold(0, (a, x) => a + incD(x['amount_paid']));
  }

  @override
  Widget build(BuildContext context) => _ApiList(
        path: '/sales/payments',
        hint: 'Cari no. bukti / pelanggan',
        empty: 'Belum ada pembayaran di bulan ini',
        hasTeam: hasTeam,
        total: (rows) => '${rows.length} pembayaran • ${_money(rows.fold<double>(0, (a, r) => a + _sum(r)))}',
        item: (r, _) => _docCard(
          title: _str(incMap(r['customer'])['name']),
          value: _money(_sum(r)),
          subs: [
            '${r['payment_no']} • ${_fmtDate(r['date'])} • ${_str(r['payment_method'])}',
            for (final d in incList(r['details']))
              if (incMap(d['sale']).isNotEmpty) 'Faktur ${incMap(d['sale'])['invoice_no']}: ${_money(d['amount_paid'])}',
            _str(r['notes']),
          ],
        ),
      );
}

/// History harga jual per pelanggan (menu web: History Harga Jual).
class SalesPriceHistoryList extends StatelessWidget {
  final bool hasTeam;
  final String customerId;
  const SalesPriceHistoryList({super.key, this.hasTeam = false, this.customerId = ''});

  @override
  Widget build(BuildContext context) => _ApiList(
        path: '/sales/price-history',
        hint: 'Cari obat / pelanggan',
        empty: 'Belum ada history harga',
        byMonth: false,
        hasTeam: hasTeam,
        query: {if (customerId.isNotEmpty) 'customer_id': customerId},
        item: (r, _) => _docCard(
          title: _str(r['product_name']),
          value: _money(r['unit_price']),
          subs: [
            if (customerId.isEmpty) _str(r['customer_name']),
            '${r['invoice_no']} • ${_fmtDate(r['date'])}',
            '${_qty(r['qty'])} ${_str(r['unit_name'])}${incD(r['discount_percent']) > 0 ? ' • potongan ${_pctText(incD(r['discount_percent']))}' : ''}',
          ],
        ),
      );
}

/// Daftar obat: harga dan stok yang bisa dijual (menu web: Daftar Item).
class SalesProductsList extends StatelessWidget {
  const SalesProductsList({super.key});

  @override
  Widget build(BuildContext context) => _ApiList(
        path: '/sales-app/products',
        hint: 'Cari nama / kode obat',
        empty: 'Obat tidak ditemukan',
        byMonth: false,
        item: (r, _) => _docCard(
          title: _str(r['name']),
          value: '${_money(r['price'])}/${_str(r['unit_name'])}',
          subs: [
            [_str(r['code']), _str(r['brand']), _str(r['drug_class']).replaceAll('_', ' ')].where((s) => s.isNotEmpty).join(' • '),
          ],
          chips: [incD(r['stock']) > 0 ? _chip('Stok ${_qty(r['stock'])}', AppTheme.primaryDark) : _chip('Stok habis', AppTheme.error)],
        ),
      );
}

class _DocScreen extends StatelessWidget {
  final String title;
  final List<(String, String)> info, totals;
  final List<(String, String, String)> lines;
  const _DocScreen({required this.title, required this.info, required this.lines, required this.totals});

  @override
  Widget build(BuildContext context) => Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(title: Text(title)),
        body: SafeArea(
          child: ListView(padding: const EdgeInsets.all(12), children: [
            _card(child: Column(children: [for (final (k, v) in info) _infoRow(k, v)])),
            _card(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text('Obat (${lines.length})', style: const TextStyle(fontWeight: FontWeight.bold)),
                for (final (name, sub, value) in lines)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 6),
                    child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Expanded(
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                          Text(name, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
                          Text(sub, style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary)),
                        ]),
                      ),
                      const SizedBox(width: 8),
                      Text(value, style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 13)),
                    ]),
                  ),
                const Divider(),
                for (final (k, v) in totals)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 3),
                    child: Row(children: [
                      Expanded(child: Text(k, style: TextStyle(fontWeight: k.startsWith('Total') ? FontWeight.bold : FontWeight.normal))),
                      Text(v, style: TextStyle(fontWeight: k.startsWith('Total') ? FontWeight.w900 : FontWeight.w600)),
                    ]),
                  ),
              ]),
            ),
          ]),
        ),
      );
}

/// Baris "label: isi"; tidak tampil bila isinya kosong.
Widget _infoRow(String label, dynamic v) => _str(v).trim().isEmpty || v == '-'
    ? const SizedBox.shrink()
    : Padding(
        padding: const EdgeInsets.symmetric(vertical: 3),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          SizedBox(width: 115, child: Text(label, style: const TextStyle(fontSize: 13, color: AppTheme.textSecondary))),
          Expanded(child: Text(_str(v), style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600))),
        ]),
      );
