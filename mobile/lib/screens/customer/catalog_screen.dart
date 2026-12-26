import '../../widgets/auth_network_image.dart';
import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../providers/cart_provider.dart';
import '../../providers/catalog_provider.dart';
import '../../services/product_service.dart';
import '../../widgets/product_card.dart';

class CatalogScreen extends StatefulWidget {
  const CatalogScreen({super.key});

  @override
  State<CatalogScreen> createState() => _CatalogScreenState();
}

class _CatalogScreenState extends State<CatalogScreen> {
  final _searchController = TextEditingController();

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final public = context.read<AuthProvider>().customer?.isPublic ?? false;
      context.read<CatalogProvider>().start(retail: public);
    });
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  void _showAddToCartSheet(BuildContext context, dynamic product) {
    double qty = 1.0;
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(16)),
      ),
      builder: (ctx) {
        return StatefulBuilder(
          builder: (context, setSheetState) {
            return Padding(
              padding: EdgeInsets.only(
                left: 20,
                right: 20,
                top: 20,
                bottom: MediaQuery.of(context).viewInsets.bottom + 20,
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      Expanded(child: Text(
                        product.code,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          fontFamily: 'monospace',
                          fontSize: 11,
                          color: AppTheme.textSecondary,
                        ),
                      )),
                      IconButton(
                        icon: const Icon(Icons.close, size: 18),
                        onPressed: () => Navigator.pop(ctx),
                      ),
                    ],
                  ),
                  Text(
                    product.name,
                    style: const TextStyle(
                      fontSize: 15,
                      fontWeight: FontWeight.bold,
                      color: AppTheme.textPrimary,
                    ),
                  ),
                  if (product.fullImageUrl != null) ...[
                    const SizedBox(height: 10),
                    ClipRRect(
                      borderRadius: BorderRadius.circular(8),
                      child: AuthNetworkImage(
                        product.fullImageUrl!,
                        height: 140,
                        width: double.infinity,
                        fit: BoxFit.cover,
                        errorBuilder: (_, __, ___) => const SizedBox.shrink(),
                      ),
                    ),
                  ],
                  const SizedBox(height: 6),
                  Text(
                    'Stok: ${product.physicalStock.toStringAsFixed(0)} ${product.unitName}',
                    style: const TextStyle(
                      fontSize: 12,
                      fontWeight: FontWeight.w600,
                      color: AppTheme.primaryDark,
                    ),
                  ),
                  if (product.isPrescriptionRequired)
                    const Padding(
                      padding: EdgeInsets.only(top: 6),
                      child: Text('Wajib resep dokter. Siapkan foto resep saat checkout.',
                          style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: AppTheme.error)),
                    ),
                  const SizedBox(height: 16),
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      const Text(
                        'Jumlah Pesan:',
                        style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold),
                      ),
                      Flexible(child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          IconButton(
                            icon: const Icon(Icons.remove_circle_outline),
                            color: AppTheme.primaryDark,
                            onPressed: qty > 1
                                ? () => setSheetState(() => qty -= 1)
                                : null,
                          ),
                          Flexible(child: Container(
                            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
                            decoration: BoxDecoration(
                              color: const Color(0xFFF1F5F9),
                              borderRadius: BorderRadius.circular(6),
                            ),
                            child: Text(
                              '${qty.toInt()} ${product.unitName}',
                              style: const TextStyle(
                                fontSize: 13,
                                fontWeight: FontWeight.bold,
                              ),
                            ),
                          )),
                          IconButton(
                            icon: const Icon(Icons.add_circle_outline),
                            color: AppTheme.primaryDark,
                            onPressed: qty < product.physicalStock
                                ? () => setSheetState(() => qty += 1)
                                : null,
                          ),
                        ],
                      )),
                    ],
                  ),
                  const SizedBox(height: 20),
                  SizedBox(
                    width: double.infinity,
                    height: 44,
                    child: ElevatedButton(
                      style: ElevatedButton.styleFrom(
                        backgroundColor: AppTheme.primary,
                        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
                      ),
                      onPressed: () {
                        Provider.of<CartProvider>(context, listen: false).addItem(product, qty: qty);
                        Navigator.pop(ctx);
                        ScaffoldMessenger.of(context).showSnackBar(
                          SnackBar(
                            content: Text('${product.name} (${qty.toInt()} ${product.unitName}) ditambahkan ke keranjang.'),
                            backgroundColor: AppTheme.primaryDark,
                            duration: const Duration(seconds: 2),
                          ),
                        );
                      },
                      child: const Row(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          Icon(Icons.shopping_bag_outlined, size: 18),
                          SizedBox(width: 8),
                          Text(
                            'Masukkan ke Keranjang',
                            style: TextStyle(fontSize: 13, fontWeight: FontWeight.bold),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            );
          },
        );
      },
    );
  }

  /// Stok dan harga mengikuti cabang, jadi keranjang dikosongkan saat cabang diganti.
  Future<void> _useBranch(ApotekBranch b) async {
    final catalog = context.read<CatalogProvider>();
    final cart = context.read<CartProvider>();
    if (b.id == catalog.branch?.id) return;
    if (cart.itemCount > 0) {
      final ok = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('Ganti cabang?', style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold)),
          content: const Text('Isi keranjang akan dikosongkan karena stok tiap cabang berbeda.'),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
            ElevatedButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Ganti')),
          ],
        ),
      );
      if (ok != true || !mounted) return;
      cart.clear();
    }
    catalog.selectBranch(b);
  }

  Widget _branchTile(ApotekBranch b, {required bool selected, required VoidCallback onTap}) => Card(
        margin: const EdgeInsets.only(bottom: 8),
        child: ListTile(
          leading: const Icon(Icons.storefront_outlined, color: AppTheme.primaryDark),
          title: Text(b.name, style: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.bold)),
          subtitle: b.address.isEmpty && b.phone.isEmpty ? null : Text([b.address, b.phone].where((s) => s.isNotEmpty).join('\n'), style: const TextStyle(fontSize: 12)),
          trailing: Icon(selected ? Icons.check_circle : Icons.chevron_right, color: selected ? AppTheme.success : AppTheme.textMuted),
          onTap: onTap,
        ),
      );

  void _chooseBranch(CatalogProvider catalog) => showModalBottomSheet<void>(
        context: context,
        isScrollControlled: true,
        builder: (ctx) => SafeArea(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(16),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
              const Text('Pilih cabang apotek', style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold)),
              const SizedBox(height: 10),
              for (final b in catalog.branches)
                _branchTile(b, selected: b.id == catalog.branch?.id, onTap: () {
                  Navigator.pop(ctx);
                  _useBranch(b);
                }),
            ]),
          ),
        ),
      );

  @override
  Widget build(BuildContext context) {
    final catalog = Provider.of<CatalogProvider>(context);

    if (catalog.needsBranch && catalog.branches.isNotEmpty) {
      return Scaffold(
        backgroundColor: const Color(0xFFF8FAFC),
        body: ListView(padding: const EdgeInsets.all(16), children: [
          const Text('Pilih cabang apotek', style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
          const SizedBox(height: 4),
          const Text('Pesanan Anda disiapkan oleh cabang yang dipilih.', style: TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
          const SizedBox(height: 12),
          for (final b in catalog.branches) _branchTile(b, selected: false, onTap: () => _useBranch(b)),
        ]),
      );
    }

    return Scaffold(
      backgroundColor: const Color(0xFFF8FAFC),
      body: Column(
        children: [
          if (catalog.branch != null)
            Material(
              color: AppTheme.primaryLight,
              child: InkWell(
                onTap: catalog.branches.length > 1 ? () => _chooseBranch(catalog) : null,
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                  child: Row(children: [
                    const Icon(Icons.storefront_outlined, size: 18, color: AppTheme.primaryDark),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text('Cabang: ${catalog.branch!.name}',
                          overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.bold, color: AppTheme.primaryDark)),
                    ),
                    if (catalog.branches.length > 1) const Text('Ganti', style: TextStyle(fontSize: 12.5, fontWeight: FontWeight.bold, color: AppTheme.secondary)),
                  ]),
                ),
              ),
            ),
          // Search & Filter Header
          Container(
            color: Colors.white,
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 8),
            child: Column(
              children: [
                // Search Input
                TextField(
                  controller: _searchController,
                  onChanged: (val) => catalog.setSearchQuery(val.trim()),
                  style: const TextStyle(fontSize: 12.5),
                  decoration: InputDecoration(
                    hintText: 'Cari nama obat, kode, barcode...',
                    prefixIcon: const Icon(Icons.search, size: 18, color: AppTheme.textSecondary),
                    suffixIcon: _searchController.text.isNotEmpty
                        ? IconButton(
                            icon: const Icon(Icons.clear, size: 16),
                            onPressed: () {
                              _searchController.clear();
                              catalog.setSearchQuery('');
                            },
                          )
                        : null,
                    contentPadding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(8),
                      borderSide: const BorderSide(color: AppTheme.border),
                    ),
                  ),
                ),
                const SizedBox(height: 8),

                // Category Filter Chips
                if (catalog.categories.isNotEmpty)
                  SizedBox(
                    height: 30,
                    child: ListView(
                      scrollDirection: Axis.horizontal,
                      children: [
                        Padding(
                          padding: const EdgeInsets.only(right: 6),
                          child: ChoiceChip(
                            label: const Text('Semua'),
                            selected: catalog.selectedCategoryId == null,
                            labelStyle: TextStyle(
                              fontSize: 10.5,
                              color: catalog.selectedCategoryId == null
                                  ? Colors.white
                                  : AppTheme.textSecondary,
                            ),
                            selectedColor: AppTheme.primary,
                            onSelected: (_) => catalog.selectCategory(null),
                          ),
                        ),
                        ...catalog.categories.map((cat) {
                          final isSelected = catalog.selectedCategoryId == cat['id'];
                          return Padding(
                            padding: const EdgeInsets.only(right: 6),
                            child: ChoiceChip(
                              label: Text(cat['name'] ?? ''),
                              selected: isSelected,
                              labelStyle: TextStyle(
                                fontSize: 10.5,
                                color: isSelected ? Colors.white : AppTheme.textSecondary,
                              ),
                              selectedColor: AppTheme.primary,
                              onSelected: (_) => catalog.selectCategory(cat['id']),
                            ),
                          );
                        }),
                      ],
                    ),
                  ),
              ],
            ),
          ),

          // Catalog Grid
          Expanded(
            child: catalog.isLoading
                ? const Center(
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : catalog.errorMessage != null
                    ? Center(
                        child: Column(
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: [
                            const Icon(Icons.error_outline, color: AppTheme.error, size: 36),
                            const SizedBox(height: 8),
                            Text(
                              catalog.errorMessage!,
                              style: const TextStyle(fontSize: 12, color: AppTheme.error),
                            ),
                            const SizedBox(height: 12),
                            ElevatedButton(
                              onPressed: () => catalog.loadCatalog(),
                              child: const Text('Coba Lagi', style: TextStyle(fontSize: 12)),
                            ),
                          ],
                        ),
                      )
                    : catalog.products.isEmpty
                        ? const Center(
                            child: Text(
                              'Tidak ada obat yang cocok dengan pencarian.',
                              style: TextStyle(fontSize: 12, color: AppTheme.textSecondary),
                            ),
                          )
                        : RefreshIndicator(
                            onRefresh: () => catalog.loadCatalog(),
                            child: GridView.builder(
                              padding: const EdgeInsets.all(12),
                              gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(
                                crossAxisCount: 2,
                                // Tinggi mengikuti isi kartu dan ukuran huruf HP, bukan lebar layar
                                mainAxisExtent: 78 + MediaQuery.textScalerOf(context).scale(102) + (catalog.products.any((p) => p.fullImageUrl != null) ? 82 : 0),
                                crossAxisSpacing: 10,
                                mainAxisSpacing: 10,
                              ),
                              itemCount: catalog.products.length,
                              itemBuilder: (context, idx) {
                                final p = catalog.products[idx];
                                return ProductCard(
                                  product: p,
                                  onAddToCart: () => _showAddToCartSheet(context, p),
                                );
                              },
                            ),
                          ),
          ),
        ],
      ),
    );
  }
}
