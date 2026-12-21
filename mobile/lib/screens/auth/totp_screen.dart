import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:url_launcher/url_launcher.dart';
import '../../config/app_theme.dart';
import '../../services/auth_service.dart';
import '../../widgets/custom_button.dart';

/// Langkah kedua login: kode authenticator (dipasang dulu bila belum ada).
/// Menutup dengan data login {token, user} bila berhasil.
class TotpScreen extends StatefulWidget {
  const TotpScreen({super.key, required this.mfaToken, required this.needSetup, required this.fullName});

  final String mfaToken;
  final bool needSetup;
  final String fullName;

  @override
  State<TotpScreen> createState() => _TotpScreenState();
}

class _TotpScreenState extends State<TotpScreen> {
  final _code = TextEditingController();
  Map<String, dynamic>? _setup; // secret, qr, otpauth_url
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    if (widget.needSetup) _loadSetup();
  }

  @override
  void dispose() {
    _code.dispose();
    super.dispose();
  }

  String _message(Object e) => e.toString().replaceAll('Exception: ', '');

  Future<void> _loadSetup() async {
    setState(() => _error = null);
    try {
      final data = await AuthService.totpSetup(widget.mfaToken);
      if (mounted) setState(() => _setup = data);
    } catch (e) {
      if (mounted) setState(() => _error = _message(e));
    }
  }

  Future<void> _openAuthenticator() async {
    var opened = false;
    try {
      opened = await launchUrl(Uri.parse(_setup!['otpauth_url']), mode: LaunchMode.externalApplication);
    } catch (_) {}
    if (!opened && mounted) {
      setState(() => _error = 'Aplikasi authenticator belum terpasang. Pasang Google Authenticator atau Microsoft Authenticator dulu.');
    }
  }

  Future<void> _submit() async {
    final code = _code.text.trim();
    if (code.isEmpty || _busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final data = await AuthService.totpSubmit(widget.mfaToken, code, enable: widget.needSetup);
      if (!mounted) return;
      final codes = (data['backup_codes'] as List?)?.join('\n');
      if (codes != null) await _showBackupCodes(codes);
      if (mounted) Navigator.of(context).pop(data);
    } catch (e) {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = _message(e);
        });
      }
    }
  }

  Future<void> _showBackupCodes(String codes) => showDialog(
        context: context,
        barrierDismissible: false,
        builder: (ctx) => PopScope(
          canPop: false,
          child: AlertDialog(
            title: const Text('Simpan kode cadangan', style: TextStyle(fontSize: 15, fontWeight: FontWeight.bold)),
            content: SingleChildScrollView(
              child: Column(mainAxisSize: MainAxisSize.min, children: [
                const Text('Dipakai bila HP authenticator hilang. Tiap kode hanya berlaku sekali dan tidak ditampilkan lagi.',
                    style: TextStyle(fontSize: 12)),
                const SizedBox(height: 12),
                SelectableText(codes, style: const TextStyle(fontSize: 15, fontFamily: 'monospace', height: 1.6)),
              ]),
            ),
            actions: [
              TextButton(onPressed: () => Clipboard.setData(ClipboardData(text: codes)), child: const Text('Salin')),
              ElevatedButton(onPressed: () => Navigator.pop(ctx), child: const Text('Sudah saya simpan')),
            ],
          ),
        ),
      );

  @override
  Widget build(BuildContext context) {
    final setup = _setup;
    return Scaffold(
      backgroundColor: Colors.white,
      appBar: AppBar(title: Text(widget.needSetup ? 'Pasang Authenticator' : 'Kode Authenticator', style: const TextStyle(fontSize: 16))),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(24),
          children: [
            Text('Halo, ${widget.fullName}', style: const TextStyle(fontSize: 16, fontWeight: FontWeight.bold)),
            const SizedBox(height: 6),
            Text(
              widget.needSetup
                  ? 'Tambahkan akun ini ke Google / Microsoft Authenticator, lalu isi kode 6 angkanya.'
                  : 'Isi 6 angka dari aplikasi authenticator, atau satu kode cadangan.',
              style: const TextStyle(fontSize: 12, color: AppTheme.textSecondary),
            ),
            if (widget.needSetup && setup != null) ...[
              const SizedBox(height: 16),
              ElevatedButton.icon(onPressed: _openAuthenticator, icon: const Icon(Icons.open_in_new, size: 18), label: const Text('Buka aplikasi authenticator')),
              TextButton.icon(
                onPressed: () {
                  Clipboard.setData(ClipboardData(text: setup['secret']));
                  ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Kunci disalin')));
                },
                icon: const Icon(Icons.copy, size: 16),
                label: Text('Salin kunci: ${setup['secret']}', style: const TextStyle(fontSize: 11)),
              ),
              if ((setup['qr'] ?? '').toString().contains(',')) ...[
                const Text('Atau pindai dari HP lain:', textAlign: TextAlign.center, style: TextStyle(fontSize: 11, color: AppTheme.textMuted)),
                Center(child: Image.memory(base64Decode(setup['qr'].toString().split(',').last), width: 180, height: 180, gaplessPlayback: true)),
              ],
            ],
            if (widget.needSetup && setup == null && _error == null)
              const Padding(padding: EdgeInsets.all(24), child: Center(child: CircularProgressIndicator())),
            const SizedBox(height: 16),
            TextField(
              controller: _code,
              autofocus: !widget.needSetup,
              textAlign: TextAlign.center,
              style: const TextStyle(fontSize: 22, letterSpacing: 4),
              keyboardType: widget.needSetup ? TextInputType.number : TextInputType.visiblePassword,
              decoration: const InputDecoration(hintText: '000000', border: OutlineInputBorder()),
              onSubmitted: (_) => _submit(),
            ),
            if (_error != null) ...[
              const SizedBox(height: 10),
              Text(_error!, style: const TextStyle(color: AppTheme.error, fontSize: 12)),
              if (widget.needSetup && setup == null) TextButton(onPressed: _loadSetup, child: const Text('Coba lagi')),
            ],
            const SizedBox(height: 16),
            CustomButton(text: 'Verifikasi', isLoading: _busy, onPressed: _submit),
          ],
        ),
      ),
    );
  }
}
