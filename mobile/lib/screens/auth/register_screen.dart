import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../services/customer_service.dart';
import '../../widgets/custom_button.dart';
import '../../widgets/custom_text_field.dart';
import '../customer/customer_main_screen.dart';

class RegisterScreen extends StatefulWidget {
  const RegisterScreen({super.key});

  @override
  State<RegisterScreen> createState() => _RegisterScreenState();
}

class _RegisterScreenState extends State<RegisterScreen> {
  final _formKey = GlobalKey<FormState>();

  final _usernameController = TextEditingController();
  final _passwordController = TextEditingController();
  final _fullNameController = TextEditingController();
  final _emailController = TextEditingController();
  final _phoneController = TextEditingController();
  final _businessNameController = TextEditingController();
  final _addressController = TextEditingController();
  final _cityController = TextEditingController(text: 'Pontianak');
  final _provinceController = TextEditingController(text: 'Kalimantan Barat');

  String _pharmacyType = 'APOTEK';
  bool _public = true; // pelanggan umum (belanja di apotek) atau PBF / sarana farmasi
  bool _obscurePassword = true;

  @override
  void dispose() {
    _usernameController.dispose();
    _passwordController.dispose();
    _fullNameController.dispose();
    _emailController.dispose();
    _phoneController.dispose();
    _businessNameController.dispose();
    _addressController.dispose();
    _cityController.dispose();
    _provinceController.dispose();
    super.dispose();
  }

  Future<void> _handleRegister() async {
    if (!_formKey.currentState!.validate()) return;

    final auth = Provider.of<AuthProvider>(context, listen: false);
    final success = await auth.registerCustomer(
      username: _usernameController.text.trim(),
      password: _passwordController.text.trim(),
      fullName: _fullNameController.text.trim(),
      email: _emailController.text.trim(),
      phone: _phoneController.text.trim(),
      customerType: _public ? 'UMUM' : 'PBF',
      businessName: _public ? '' : _businessNameController.text.trim(),
      pharmacyType: _pharmacyType,
      address: _addressController.text.trim(),
      city: _cityController.text.trim(),
      province: _provinceController.text.trim(),
    );

    if (!mounted) return;

    if (success) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(_public ? 'Registrasi berhasil! Pilih cabang apotek untuk mulai belanja.' : 'Registrasi berhasil! Silakan lengkapi dokumen usaha di menu Registrasi Usaha.'),
          backgroundColor: AppTheme.success,
        ),
      );
      Navigator.of(context).pushAndRemoveUntil(
        MaterialPageRoute(builder: (_) => const CustomerMainScreen()),
        (route) => false,
      );
    } else {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(auth.errorMessage ?? 'Registrasi gagal'),
          backgroundColor: AppTheme.error,
        ),
      );
    }
  }

  Widget _typeCard(bool public, IconData icon, String title, String desc) {
    final on = _public == public;
    return Expanded(
      child: InkWell(
        onTap: () => setState(() => _public = public),
        borderRadius: BorderRadius.circular(8),
        child: Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: on ? AppTheme.primaryLight : Colors.white,
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: on ? AppTheme.primary : AppTheme.border, width: on ? 1.5 : 1),
          ),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Icon(icon, size: 22, color: on ? AppTheme.primaryDark : AppTheme.textSecondary),
              const Spacer(),
              Icon(on ? Icons.radio_button_checked : Icons.radio_button_off, size: 18, color: on ? AppTheme.primaryDark : AppTheme.textMuted),
            ]),
            const SizedBox(height: 6),
            Text(title, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.bold)),
            const SizedBox(height: 2),
            Text(desc, style: const TextStyle(fontSize: 11, color: AppTheme.textSecondary, height: 1.3)),
          ]),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);

    return Scaffold(
      backgroundColor: Colors.white,
      appBar: AppBar(
        title: const Text('Registrasi Pelanggan Baru'),
      ),
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
          child: Form(
            key: _formKey,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text('Daftar sebagai', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 13, color: AppTheme.textPrimary)),
                const SizedBox(height: 8),
                IntrinsicHeight(
                  child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                    _typeCard(true, Icons.person_outline, 'Pelanggan Umum', 'Belanja obat untuk pribadi di cabang apotek kami'),
                    const SizedBox(width: 10),
                    _typeCard(false, Icons.local_hospital_outlined, 'PBF', 'Apotek, klinik, RS atau sarana farmasi yang memesan ke PBF'),
                  ]),
                ),
                const SizedBox(height: 16),

                // Data Akun Login
                const Text('1. Data Akun Pengguna', style: TextStyle(fontWeight: FontWeight.bold, fontSize: 13, color: AppTheme.textPrimary)),
                const SizedBox(height: 8),

                CustomTextField(
                  label: _public ? 'Nama Lengkap *' : 'Nama Lengkap Pemohon / APJ *',
                  hint: _public ? 'Contoh: Sarah Amalia' : 'Contoh: apt. Sarah Amalia, S.Farm.',
                  controller: _fullNameController,
                  validator: (v) => (v == null || v.isEmpty) ? 'Wajib diisi' : null,
                ),
                const SizedBox(height: 10),

                CustomTextField(
                  label: 'Nomor WhatsApp / HP Aktif *',
                  hint: '081234567890',
                  controller: _phoneController,
                  keyboardType: TextInputType.phone,
                  validator: (v) => (v == null || v.isEmpty) ? 'Wajib diisi' : null,
                ),
                const SizedBox(height: 10),

                CustomTextField(
                  label: 'Username Login *',
                  hint: _public ? 'sarah_amalia' : 'apotek_sehat',
                  controller: _usernameController,
                  validator: (v) => (v == null || v.isEmpty) ? 'Wajib diisi' : null,
                ),
                const SizedBox(height: 10),

                CustomTextField(
                  label: 'Kata Sandi *',
                  hint: 'Minimal 8 karakter, huruf dan angka',
                  controller: _passwordController,
                  obscureText: _obscurePassword,
                  suffixIcon: IconButton(
                    icon: Icon(_obscurePassword ? Icons.visibility_off : Icons.visibility, size: 18),
                    onPressed: () => setState(() => _obscurePassword = !_obscurePassword),
                  ),
                  validator: (v) => (v == null || v.length < 8) ? 'Minimal 8 karakter, huruf dan angka' : null,
                ),
                const SizedBox(height: 10),

                CustomTextField(
                  label: 'Email (Opsional)',
                  hint: 'nama@email.com',
                  controller: _emailController,
                  keyboardType: TextInputType.emailAddress,
                ),
                const SizedBox(height: 18),

                // Data Sarana Farmasi
                Text(_public ? '2. Alamat Pengiriman' : '2. Data Fasilitas / Sarana Usaha', style: const TextStyle(fontWeight: FontWeight.bold, fontSize: 13, color: AppTheme.textPrimary)),
                const SizedBox(height: 8),

                if (!_public) ...[
                CustomTextField(
                  label: 'Nama Sarana / Usaha Farmasi *',
                  hint: 'Contoh: APOTEK SEHAT FARMA',
                  controller: _businessNameController,
                  validator: (v) => (v == null || v.isEmpty) ? 'Nama sarana wajib diisi' : null,
                ),
                const SizedBox(height: 10),

                // Tipe Sarana Dropdown
                Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Text('Tipe Fasilitas Farmasi *', style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600, color: AppTheme.textSecondary)),
                    const SizedBox(height: 4),
                    DropdownButtonFormField<String>(
                      value: _pharmacyType,
                      isExpanded: true,
                      decoration: const InputDecoration(contentPadding: EdgeInsets.symmetric(horizontal: 12, vertical: 8)),
                      items: [for (final t in pharmacyTypes.entries) DropdownMenuItem(value: t.key, child: Text(t.value, overflow: TextOverflow.ellipsis))],
                      onChanged: (v) => setState(() => _pharmacyType = v ?? 'APOTEK'),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                ],

                CustomTextField(
                  label: _public ? 'Alamat Lengkap *' : 'Alamat Lengkap Sarana *',
                  hint: 'Jl. Raya Gajah Mada No. 120...',
                  controller: _addressController,
                  maxLines: 2,
                  validator: (v) => (v == null || v.isEmpty) ? 'Alamat wajib diisi' : null,
                ),
                const SizedBox(height: 10),

                Row(
                  children: [
                    Expanded(
                      child: CustomTextField(
                        label: 'Kota / Kabupaten *',
                        controller: _cityController,
                        validator: (v) => (v == null || v.isEmpty) ? 'Wajib diisi' : null,
                      ),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: CustomTextField(
                        label: 'Provinsi *',
                        controller: _provinceController,
                        validator: (v) => (v == null || v.isEmpty) ? 'Wajib diisi' : null,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 24),

                // Submit Button
                CustomButton(
                  text: 'Daftar Akun Sekarang',
                  isLoading: auth.status == AuthStatus.loading,
                  onPressed: _handleRegister,
                ),
                const SizedBox(height: 16),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
