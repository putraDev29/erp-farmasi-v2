import 'package:flutter/services.dart';
import 'dart:async';
import 'dart:convert';

import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/painting.dart' show Color;
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import '../config/api_config.dart';
import 'api_client.dart';

/// Kabar alur picking dari server (WebSocket / FCM).
/// event: new_pick, new_check, claimed (sudah diambil orang lain), returned (revisi checker → picker),
/// group_added (invoice tambahan digabung ke tugas picker), back_to_checker (revisi picker selesai),
/// customer_* (hasil verifikasi / perubahan data usaha pelanggan; saleId = id pelanggan),
/// items_cancelled (Admin membatalkan item — peringatan merah wajib dikonfirmasi).
class FulfillmentEvent {
  final String event;
  final String stage;
  final String saleId;
  final String invoiceNo;
  final String title;
  final String body;
  final String by;

  FulfillmentEvent.fromMap(Map<String, dynamic> m)
      : event = '${m['event'] ?? ''}',
        stage = '${m['stage'] ?? ''}',
        saleId = '${m['sale_id'] ?? ''}',
        invoiceNo = '${m['invoice_no'] ?? ''}',
        title = '${m['title'] ?? ''}',
        body = '${m['body'] ?? ''}',
        by = '${m['by'] ?? ''}';
}

const _channel = AndroidNotificationChannel(
  'nota_masuk',
  'Nota masuk',
  description: 'Nota baru untuk picking / pengecekan',
  importance: Importance.high,
);

/// Kanal peringatan item dibatalkan: bunyi + getar panjang, tampil di atas layar.
final _cancelChannel = AndroidNotificationChannel(
  'nota_batal',
  'Item dibatalkan',
  description: 'Peringatan Admin membatalkan item nota yang sedang dikerjakan',
  importance: Importance.max,
  enableVibration: true,
  vibrationPattern: Int64List.fromList([0, 800, 300, 800, 300, 1200]),
  playSound: true,
);

/// Kanal bunyi alarm pop-up batal: pakai volume ALARM supaya tetap terdengar.
const _alarmChannel = AndroidNotificationChannel(
  'alarm_batal',
  'Alarm item dibatalkan',
  description: 'Bunyi berulang selama peringatan pembatalan belum dikonfirmasi',
  importance: Importance.max,
  playSound: true,
  sound: UriAndroidNotificationSound('content://settings/system/notification_sound'),
  audioAttributesUsage: AudioAttributesUsage.alarm,
  enableVibration: true,
);
const _alarmId = 990077;

/// Pesan FCM saat aplikasi di latar belakang / tertutup. Notifikasi "nota baru" ditampilkan
/// otomatis oleh sistem; di sini hanya menangani "claimed": hapus notifikasi nota yang sudah diambil orang lain.
@pragma('vm:entry-point')
Future<void> firebaseBackgroundHandler(RemoteMessage message) async {
  if (message.data['event'] == 'claimed') {
    final saleId = '${message.data['sale_id']}';
    final plugin = FlutterLocalNotificationsPlugin();
    await plugin.initialize(
      settings: const InitializationSettings(android: AndroidInitializationSettings('@mipmap/ic_launcher')),
    );
    await plugin.cancel(id: 0, tag: saleId); // notifikasi yang ditampilkan FCM (tag = id nota)
    await plugin.cancel(id: saleId.hashCode & 0x7fffffff);
  }
}

/// Notifikasi untuk HP picker & checker:
///  - WebSocket: realtime saat aplikasi terbuka (tidak butuh Firebase, jalan juga di emulator).
///  - FCM: notifikasi sistem saat aplikasi di latar belakang / tertutup (aktif bila google-services.json dipasang).
class NotificationService {
  static final _events = StreamController<FulfillmentEvent>.broadcast();
  static Stream<FulfillmentEvent> get events => _events.stream;

  static final _local = FlutterLocalNotificationsPlugin();
  static bool _fcmReady = false;
  static bool _started = false;
  static String? _fcmToken;
  static WebSocketChannel? _ws;
  static StreamSubscription? _wsSub;
  static Timer? _reconnect;
  static int _retrySec = 3;
  static final Map<String, DateTime> _recent = {};
  static final List<StreamSubscription> _fcmSubs = [];

  static bool get fcmReady => _fcmReady;

  /// Dipanggil sekali di main(). Gagal init Firebase (belum ada google-services.json) tidak menghentikan aplikasi.
  static Future<void> init() async {
    try {
      await Firebase.initializeApp();
      FirebaseMessaging.onBackgroundMessage(firebaseBackgroundHandler);
      _fcmReady = true;
    } catch (e) {
      _fcmReady = false;
      debugPrint('[Notif] Firebase belum dikonfigurasi, notifikasi hanya saat aplikasi terbuka: $e');
    }
    try {
      await _local.initialize(
        settings: const InitializationSettings(android: AndroidInitializationSettings('@mipmap/ic_launcher')),
      );
      final android = _local.resolvePlatformSpecificImplementation<AndroidFlutterLocalNotificationsPlugin>();
      await android?.createNotificationChannel(_channel);
      await android?.createNotificationChannel(_cancelChannel);
      await android?.createNotificationChannel(_alarmChannel);
      await android?.requestNotificationsPermission();
    } catch (e) {
      debugPrint('[Notif] local notification: $e');
    }
  }

  /// Mulai menerima kabar (setelah login sebagai Gudang / Checker).
  static Future<void> start() async {
    if (_started) return;
    _started = true;
    _retrySec = 3;
    _connectWs();
    if (_fcmReady) {
      try {
        final fm = FirebaseMessaging.instance;
        await fm.requestPermission();
        _fcmToken = await fm.getToken();
        if (_fcmToken != null) await _registerToken(_fcmToken!);
        _fcmSubs.add(fm.onTokenRefresh.listen((t) {
          _fcmToken = t;
          _registerToken(t);
        }));
        // Aplikasi terbuka: FCM tidak menampilkan notifikasi sendiri → tangani seperti pesan WebSocket
        _fcmSubs.add(FirebaseMessaging.onMessage.listen((m) => _handle(m.data)));
        _fcmSubs.add(FirebaseMessaging.onMessageOpenedApp.listen((m) => _handle(m.data, silent: true)));
      } catch (e) {
        debugPrint('[Notif] FCM: $e');
      }
    }
  }

  /// Berhenti (saat logout) dan lepaskan token HP dari user ini.
  static Future<void> stop() async {
    _started = false;
    _reconnect?.cancel();
    await _wsSub?.cancel();
    await _ws?.sink.close();
    _ws = null;
    for (final s in _fcmSubs) {
      await s.cancel();
    }
    _fcmSubs.clear();
    try {
      await ApiClient.post('${ApiConfig.baseUrl}/devices/unregister', body: {'token': _fcmToken ?? ''}, silent: true);
    } catch (_) {}
    _fcmToken = null;
  }

  static Future<void> _registerToken(String token) async {
    try {
      await ApiClient.post('${ApiConfig.baseUrl}/devices/register', body: {
        'token': token,
        'platform': defaultTargetPlatform.name,
      }, silent: true);
    } catch (e) {
      debugPrint('[Notif] daftar token gagal: $e');
    }
  }

  static Future<void> _connectWs() async {
    if (!_started) return;
    final token = await ApiClient.getToken();
    if (token == null || token.isEmpty) return;
    final wsUrl = '${ApiConfig.baseUrl.replaceFirst(RegExp(r'^http'), 'ws')}/ws?token=${Uri.encodeQueryComponent(token)}';
    try {
      final ch = WebSocketChannel.connect(Uri.parse(wsUrl));
      await ch.ready;
      _ws = ch;
      _retrySec = 3;
      _wsSub = ch.stream.listen(
        (raw) {
          try {
            _handle(Map<String, dynamic>.from(jsonDecode('$raw')));
          } catch (_) {}
        },
        onDone: _scheduleReconnect,
        onError: (_) => _scheduleReconnect(),
        cancelOnError: true,
      );
    } catch (_) {
      _scheduleReconnect();
    }
  }

  static void _scheduleReconnect() {
    if (!_started) return;
    _reconnect?.cancel();
    _reconnect = Timer(Duration(seconds: _retrySec), _connectWs);
    _retrySec = (_retrySec * 2).clamp(3, 30);
  }

  static const _alarmCh = MethodChannel('erp/alarm');

  /// Nada alarm (volume ALARM, berulang) selama pop-up merah tampil. Aman dipanggil berulang.
  static void alarmBeep(String title) {
    _alarmCh.invokeMethod('play').catchError((_) {});
  }

  static void stopAlarm() {
    _alarmCh.invokeMethod('stop').catchError((_) {});
    _local.cancel(id: _alarmId);
  }

  static void _handle(Map<String, dynamic> data, {bool silent = false}) {
    if (data['type'] != 'fulfillment' && data['type'] != 'customer') return;
    final e = FulfillmentEvent.fromMap(data);
    // Pesan yang sama bisa datang dari WebSocket dan FCM sekaligus → tampilkan sekali
    final key = '${e.event}|${e.saleId}|${data['at'] ?? ''}';
    final now = DateTime.now();
    _recent.removeWhere((_, t) => now.difference(t).inSeconds > 15);
    final dup = _recent.containsKey(key);
    _recent[key] = now;
    if (!dup) _events.add(e);
    final id = e.saleId.hashCode & 0x7fffffff;
    if (e.event == 'claimed' || e.event == 'assign_hide') {
      _local.cancel(id: id);
      _local.cancel(id: 0, tag: e.saleId);
      return;
    }
    if (dup || silent || e.title.isEmpty) return;
    final cancel = e.event == 'items_cancelled' || e.event == 'items_cancelled_check' || e.event == 'print_reminder' || e.event == 'print_failed';
    _local.show(
      id: cancel ? id ^ 0x5a5a : id,
      title: e.title,
      body: e.body,
      notificationDetails: NotificationDetails(
        android: cancel
            ? AndroidNotificationDetails(
                _cancelChannel.id,
                _cancelChannel.name,
                channelDescription: _cancelChannel.description,
                importance: Importance.max,
                priority: Priority.max,
                category: AndroidNotificationCategory.alarm,
                color: const Color(0xFFDC2626),
                vibrationPattern: _cancelChannel.vibrationPattern,
                styleInformation: BigTextStyleInformation(e.body),
              )
            : AndroidNotificationDetails(
                _channel.id,
                _channel.name,
                channelDescription: _channel.description,
                importance: Importance.high,
                priority: Priority.high,
                styleInformation: BigTextStyleInformation(e.body),
              ),
      ),
    );
  }
}
