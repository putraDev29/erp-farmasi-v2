import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../config/api_config.dart';
import '../../config/app_theme.dart';
import '../../providers/auth_provider.dart';
import '../../services/api_client.dart';
import 'login_screen.dart';

/// Layar tujuan setelah login: wajib ganti password dulu bila diminta server.
Widget passwordGate(AuthProvider auth, Widget home) =>
    (auth.user?.mustChangePassword ?? false) ? ChangePasswordScreen(next: home) : home;

/// Aturan sama dengan server (utils.ValidatePassword).
String? passwordProblem(String pw, String username) {
  if (pw.length < 8) return 'Minimal 8 karakter';
  if (!RegExp(r'[A-Za-z]').hasMatch(pw) || !RegExp(r'[0-9]').hasMatch(pw)) return 'Harus berisi huruf dan angka';
  if (username.length >= 3 && pw.toLowerCase().contains(username.toLowerCase())) return 'Tidak boleh memuat username';
  return null;
}

class ChangePasswordScreen extends StatefulWidget {
  final Widget next;
  const ChangePasswordScreen({super.key, required this.next});

  @override
  State<ChangePasswordScreen> createState() => _ChangePasswordScreenState();
}

class _ChangePasswordScreenState extends State<ChangePasswordScreen> {
  final _old = TextEditingController();
  final _new = TextEditingController();
  final _again = TextEditingController();
  bool _busy = false;
  String _error = '';

  @override
  void dispose() {
    _old.dispose();
    _new.dispose();
    _again.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final auth = Provider.of<AuthProvider>(context, listen: false);
    final p = passwordProblem(_new.text, auth.user?.username ?? '');
    if (_old.text.isEmpty) return setState(() => _error = 'Isi password lama');
    if (p != null) return setState(() => _error = p);
    if (_new.text != _again.text) return setState(() => _error = 'Ulangi password baru tidak sama');
    setState(() {
      _busy = true;
      _error = '';
    });
    try {
      await ApiClient.post('${ApiConfig.baseUrl}/auth/change-password', body: {'old_password': _old.text, 'new_password': _new.text})
          .timeout(const Duration(seconds: 20));
      auth.passwordChanged();
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Password berhasil diganti'), backgroundColor: AppTheme.success));
      Navigator.of(context).pushReplacement(MaterialPageRoute(builder: (_) => widget.next));
    } catch (e) {
      if (mounted) setState(() => _error = e.toString().replaceAll('Exception: ', ''));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _logout() async {
    final nav = Navigator.of(context);
    await Provider.of<AuthProvider>(context, listen: false).logout();
    nav.pushAndRemoveUntil(MaterialPageRoute(builder: (_) => const LoginScreen()), (r) => false);
  }

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context, listen: false);
    InputDecoration dec(String l) => InputDecoration(labelText: l, border: const OutlineInputBorder());
    return PopScope(
      canPop: false,
      child: Scaffold(
        backgroundColor: AppTheme.background,
        appBar: AppBar(
          automaticallyImplyLeading: false,
          backgroundColor: Colors.white,
          foregroundColor: AppTheme.textPrimary,
          title: const Text('Ganti Password', style: TextStyle(fontWeight: FontWeight.bold)),
        ),
        body: ListView(padding: const EdgeInsets.all(18), children: [
          Text('Demi keamanan, password akun ${auth.user?.username ?? ''} harus diganti sebelum memakai aplikasi.',
              style: const TextStyle(fontSize: 14, color: AppTheme.warning)),
          const SizedBox(height: 16),
          TextField(controller: _old, obscureText: true, enabled: !_busy, decoration: dec('Password lama')),
          const SizedBox(height: 12),
          TextField(controller: _new, obscureText: true, enabled: !_busy, decoration: dec('Password baru'), onChanged: (_) => setState(() {})),
          const SizedBox(height: 12),
          TextField(controller: _again, obscureText: true, enabled: !_busy, decoration: dec('Ulangi password baru')),
          const SizedBox(height: 10),
          const Text('• Minimal 8 karakter, berisi huruf dan angka\n• Tidak memuat username, bukan password umum (mis. admin123)',
              style: TextStyle(fontSize: 12.5, color: AppTheme.textSecondary)),
          if (_error.isNotEmpty) ...[
            const SizedBox(height: 12),
            Text(_error, style: const TextStyle(color: AppTheme.error, fontWeight: FontWeight.w600)),
          ],
          const SizedBox(height: 18),
          SizedBox(
            height: 52,
            child: ElevatedButton(
              onPressed: _busy ? null : _save,
              child: Text(_busy ? 'MENYIMPAN...' : 'SIMPAN PASSWORD BARU', style: const TextStyle(fontWeight: FontWeight.bold)),
            ),
          ),
          TextButton(onPressed: _busy ? null : _logout, child: const Text('Keluar')),
        ]),
      ),
    );
  }
}
