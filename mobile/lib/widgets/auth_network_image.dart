import 'package:flutter/material.dart';
import '../services/api_client.dart';

/// Gambar dari server yang wajib login (/uploads): token dikirim lewat header Authorization.
class AuthNetworkImage extends StatelessWidget {
  final String url;
  final double? height;
  final double? width;
  final BoxFit fit;
  final ImageErrorWidgetBuilder? errorBuilder;

  const AuthNetworkImage(this.url, {super.key, this.height, this.width, this.fit = BoxFit.cover, this.errorBuilder});

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<String?>(
      future: ApiClient.getToken(),
      builder: (context, snap) {
        if (snap.connectionState != ConnectionState.done) {
          return SizedBox(height: height, width: width);
        }
        final token = snap.data;
        return Image.network(
          url,
          height: height,
          width: width,
          fit: fit,
          headers: (token != null && token.isNotEmpty) ? {'Authorization': 'Bearer $token'} : null,
          errorBuilder: errorBuilder,
        );
      },
    );
  }
}
