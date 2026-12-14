import 'package:flutter/material.dart';
import '../models/product_model.dart';
import '../services/product_service.dart';

class CatalogProvider with ChangeNotifier {
  List<ProductModel> _products = [];
  List<Map<String, dynamic>> _categories = [];
  bool _isLoading = false;
  String? _errorMessage;
  String _searchQuery = '';
  String? _selectedCategoryId;
  bool _retail = false; // pelanggan umum: wajib memilih cabang apotek
  List<ApotekBranch> _branches = [];
  ApotekBranch? _branch;

  bool get retail => _retail;
  List<ApotekBranch> get branches => _branches;
  ApotekBranch? get branch => _branch;
  bool get needsBranch => _retail && _branch == null;

  List<ProductModel> get products => _products;
  List<Map<String, dynamic>> get categories => _categories;
  bool get isLoading => _isLoading;
  String? get errorMessage => _errorMessage;
  String get searchQuery => _searchQuery;
  String? get selectedCategoryId => _selectedCategoryId;

  /// Dipanggil saat masuk: katalog akun sebelumnya dibuang.
  Future<void> start({required bool retail}) {
    _retail = retail;
    _branches = [];
    _branch = null;
    _products = [];
    _searchQuery = '';
    _selectedCategoryId = null;
    return loadCatalog();
  }

  void selectBranch(ApotekBranch b) {
    _branch = b;
    _products = [];
    loadCatalog();
  }

  Future<void> loadCatalog() async {
    _isLoading = true;
    _errorMessage = null;
    notifyListeners();

    try {
      if (_retail && _branches.isEmpty) {
        _branches = await ProductService.getBranches();
        if (_branches.isEmpty) throw Exception('Belum ada cabang apotek yang melayani pesanan.');
        if (_branches.length == 1) _branch = _branches.first;
      }
      if (needsBranch) {
        _isLoading = false;
        notifyListeners();
        return;
      }
      final prodsFuture = ProductService.getProducts(
        search: _searchQuery.isNotEmpty ? _searchQuery : null,
        categoryId: _selectedCategoryId,
        branchId: _branch?.id,
      );
      final catsFuture = ProductService.getCategories();

      final results = await Future.wait([prodsFuture, catsFuture]);
      _products = results[0] as List<ProductModel>;
      _categories = results[1] as List<Map<String, dynamic>>;
      _isLoading = false;
    } catch (e, stack) {
      debugPrint("Error loading catalog: $e\n$stack");
      _isLoading = false;
      _errorMessage = e.toString().replaceAll('Exception: ', '');
    }
    notifyListeners();
  }

  void setSearchQuery(String query) {
    _searchQuery = query;
    loadCatalog();
  }

  void selectCategory(String? categoryId) {
    if (_selectedCategoryId == categoryId) {
      _selectedCategoryId = null;
    } else {
      _selectedCategoryId = categoryId;
    }
    loadCatalog();
  }
}
