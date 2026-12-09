import '../config/api_config.dart';
import '../models/customer_model.dart';
import 'api_client.dart';

class CustomerService {
  static Future<CustomerModel> getCustomerDetail(String customerId) async {
    final res = await ApiClient.get('${ApiConfig.customers}/$customerId');
    return CustomerModel.fromJson(res['data']);
  }

  /// Kirim data usaha. Status verifikasi ditentukan server.
  static Future<({CustomerModel customer, String message})> updateBusiness(String customerId, Map<String, dynamic> body) async {
    final res = await ApiClient.put('${ApiConfig.customers}/$customerId', body: body);
    return (customer: CustomerModel.fromJson(res['data']), message: '${res['message'] ?? ''}');
  }
}

/// Jenis fasilitas, sama dengan pilihan di Master Pelanggan web.
const pharmacyTypes = {
  'APOTEK': 'Apotek',
  'KLINIK': 'Klinik',
  'RUMAH_SAKIT': 'Rumah Sakit (RS)',
  'PBF': 'PBF',
  'TOKO_OBAT': 'Toko Obat Berizin',
  'PUSKESMAS': 'Puskesmas / Faskes Pemda',
  'PRAKTEK_MANDIRI': 'Dokter Praktek Mandiri',
  'LAINNYA': 'Lainnya',
};
