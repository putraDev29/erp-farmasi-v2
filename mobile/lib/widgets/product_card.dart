import 'package:flutter/material.dart';
import 'package:intl/intl.dart';
import '../config/app_theme.dart';
import '../models/product_model.dart';
import 'auth_network_image.dart';

class ProductCard extends StatelessWidget {
  final ProductModel product;
  final VoidCallback onAddToCart;
  final VoidCallback? onTap;

  const ProductCard({
    super.key,
    required this.product,
    required this.onAddToCart,
    this.onTap,
  });

  String _formatCurrency(double amount) {
    final format = NumberFormat.currency(
      locale: 'id_ID',
      symbol: 'Rp ',
      decimalDigits: 0,
    );
    return format.format(amount);
  }

  @override
  Widget build(BuildContext context) {
    final hasStock = product.physicalStock > 0;

    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(10),
      child: Container(
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(
          color: Colors.white,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: AppTheme.borderLight),
          boxShadow: [
            BoxShadow(
              color: Colors.black.withOpacity(0.02),
              blurRadius: 4,
              offset: const Offset(0, 2),
            ),
          ],
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Product Image
            if (product.fullImageUrl != null) ...[
              ClipRRect(
                borderRadius: BorderRadius.circular(6),
                child: AuthNetworkImage(
                  product.fullImageUrl!,
                  height: 76,
                  width: double.infinity,
                  fit: BoxFit.cover,
                  errorBuilder: (_, __, ___) => Container(
                    height: 76,
                    width: double.infinity,
                    color: Colors.grey.shade100,
                    child: const Icon(Icons.medication_outlined, size: 28, color: AppTheme.textSecondary),
                  ),
                ),
              ),
              const SizedBox(height: 6),
            ],
            Text(
              product.code,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontFamily: 'monospace', fontSize: 10, fontWeight: FontWeight.bold, color: AppTheme.textSecondary),
            ),
            const SizedBox(height: 4),

            // Row 2: Drug Name
            Text(
              product.name,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                fontSize: 12.5,
                fontWeight: FontWeight.bold,
                color: AppTheme.textPrimary,
                height: 1.2,
              ),
            ),

            if (product.brandName != null && product.brandName!.isNotEmpty) ...[
              const SizedBox(height: 2),
              Text(
                'Merek: ${product.brandName}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 10,
                  color: AppTheme.textSecondary,
                ),
              ),
            ],

            // Kategori di baris sendiri: nama panjang tidak mendesak kode obat
            // Obat wajib resep (pelanggan umum) menampilkan tanda wajib resep di tempat yang sama
            if (product.isPrescriptionRequired || (product.categoryName?.isNotEmpty ?? false)) ...[
              const SizedBox(height: 4),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1.5),
                decoration: BoxDecoration(color: product.isPrescriptionRequired ? const Color(0xFFFEE2E2) : AppTheme.primaryLight, borderRadius: BorderRadius.circular(4)),
                child: Text(
                  product.isPrescriptionRequired ? 'Wajib Resep' : product.categoryName!,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontSize: 9, fontWeight: FontWeight.w600, color: product.isPrescriptionRequired ? AppTheme.error : AppTheme.primaryDark),
                ),
              ),
            ],

            const Spacer(),

            // Row 3: Stock Badge
            Row(
              children: [
                Icon(
                  hasStock ? Icons.check_circle_outline : Icons.highlight_off,
                  size: 13,
                  color: hasStock ? AppTheme.success : AppTheme.error,
                ),
                const SizedBox(width: 4),
                Expanded(child: Text(
                  hasStock
                      ? 'Stok: ${product.physicalStock.toStringAsFixed(0)} ${product.unitName}'
                      : 'Stok Habis',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: 10.5,
                    fontWeight: FontWeight.w600,
                    color: hasStock ? AppTheme.success : AppTheme.error,
                  ),
                )),
              ],
            ),
            const SizedBox(height: 6),

            // Row 4: Price & Add Button
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Expanded(
                  child: FittedBox(
                    fit: BoxFit.scaleDown,
                    alignment: Alignment.centerLeft,
                    child: Text(
                      _formatCurrency(product.sellingPrice),
                      style: const TextStyle(fontSize: 13, fontWeight: FontWeight.bold, color: AppTheme.primaryDark),
                    ),
                  ),
                ),
                SizedBox(
                  height: 28,
                  child: ElevatedButton(
                    onPressed: hasStock ? onAddToCart : null,
                    style: ElevatedButton.styleFrom(
                      backgroundColor: AppTheme.primary,
                      padding: const EdgeInsets.symmetric(horizontal: 10),
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(6),
                      ),
                    ),
                    child: const Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(Icons.add_shopping_cart, size: 14),
                        SizedBox(width: 4),
                        Text(
                          'Pilih',
                          style: TextStyle(fontSize: 11, fontWeight: FontWeight.bold),
                        ),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
