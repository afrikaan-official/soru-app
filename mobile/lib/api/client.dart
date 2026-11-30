import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:http/http.dart' as http;
import 'package:http_parser/http_parser.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'models.dart';
import 'sse.dart';

class ApiException implements Exception {
  ApiException(this.error);
  final ApiError error;
  @override
  String toString() => 'ApiException(${error.code}: ${error.message})';
}

class SoruappApi {
  SoruappApi({required this.baseUrl, http.Client? client})
      : _http = client ?? http.Client();

  final String baseUrl;
  final http.Client _http;

  String? _token;
  bool get isSignedIn => _token != null;

  static const _tokenKey = 'access_token';
  static const _deviceKey = 'device_id';

  /// Anonim giris: kayit olmadan ilk soruyu cozdurebilmek icin.
  ///
  /// device_id bir kez uretilip cihazda saklanir; silinirse kullanici yeni bir
  /// hesap gibi gorunur ve gunluk hakki sifirlanir. Yayina cikmadan once
  /// App Attest / Play Integrity ile dogrulanmasi gerekiyor - su an bu uc
  /// taklit edilebilir.
  Future<void> signIn() async {
    final prefs = await SharedPreferences.getInstance();

    final saved = prefs.getString(_tokenKey);
    if (saved != null && saved.isNotEmpty) {
      _token = saved;
      // Token suresi gecmis olabilir; /v1/me ile dogrula.
      if (await _tokenWorks()) return;
      _token = null;
    }

    var deviceId = prefs.getString(_deviceKey);
    if (deviceId == null || deviceId.length < 16) {
      deviceId = _randomId();
      await prefs.setString(_deviceKey, deviceId);
    }

    final res = await _http.post(
      Uri.parse('$baseUrl/v1/auth/device'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'device_id': deviceId}),
    );
    if (res.statusCode != 200) {
      throw ApiException(_errorFrom(res.body, res.statusCode));
    }
    final body = jsonDecode(res.body) as Map<String, dynamic>;
    _token = body['access_token'] as String?;
    if (_token != null) {
      await prefs.setString(_tokenKey, _token!);
    }
  }

  Future<bool> _tokenWorks() async {
    try {
      final res = await _http.get(
        Uri.parse('$baseUrl/v1/me'),
        headers: {'Authorization': 'Bearer $_token'},
      );
      return res.statusCode == 200;
    } on Object {
      return false;
    }
  }

  /// Fotografi gonderir ve cozum akisini dondurur.
  ///
  /// Akis sirasi: triage -> solution, ya da triage -> error, ya da dogrudan
  /// error. Triyaj olayi ~2. saniyede gelir ve ekranda ders/konu gosterilir;
  /// cozum ~15 saniye sonra. Arada ogrenciye kendi cevabi sorulur, boylece
  /// bekleme dolu gecer.
  Stream<SolveEvent> solve(File image) async* {
    final token = _token;
    if (token == null) {
      throw StateError('solve cagrilmadan once signIn gerekiyor');
    }

    final req = http.MultipartRequest('POST', Uri.parse('$baseUrl/v1/solve'))
      ..headers['Authorization'] = 'Bearer $token'
      ..headers['Accept'] = 'text/event-stream'
      ..files.add(await http.MultipartFile.fromPath(
        'image',
        image.path,
        contentType: mediaTypeFor(image.path),
      ));

    final res = await _http.send(req);

    // Akis BASLAMADAN once yakalanabilen hatalar (kota, format, hiz siniri)
    // normal HTTP kodu doner - sunucu bunlari bilerek akisa tasimiyor.
    if (res.statusCode != 200) {
      final body = await res.stream.bytesToString();
      yield SolveFailed(_errorFrom(body, res.statusCode));
      return;
    }

    await for (final ev in parseSse(res.stream)) {
      final data = _decode(ev.data);
      if (data == null) continue;
      switch (ev.name) {
        case 'triage':
          yield TriageReceived(TriageInfo.fromJson(data));
        case 'solution':
          yield SolutionReceived(SolveResult.fromJson(data));
        case 'error':
          yield SolveFailed(ApiError.fromJson(data));
      }
    }
  }

  /// Ogrencinin isaretledigi secenegi kaydeder.
  ///
  /// [askedBeforeSolution] cozum GOSTERILMEDEN once soruldugunu belirtir.
  /// Yalnizca bu kayitlar eksik analizine girer; cozumu gordukten sonra
  /// girilen cevap dogruluk sinyali degildir.
  Future<bool?> recordAnswer(
    String attemptId,
    String answer, {
    required bool askedBeforeSolution,
  }) async {
    final res = await _http.post(
      Uri.parse('$baseUrl/v1/attempts/$attemptId/answer'),
      headers: {
        'Authorization': 'Bearer $_token',
        'Content-Type': 'application/json',
      },
      body: jsonEncode({
        'answer': answer,
        'asked_before_solution': askedBeforeSolution,
      }),
    );
    if (res.statusCode != 200) {
      throw ApiException(_errorFrom(res.body, res.statusCode));
    }
    return (jsonDecode(res.body) as Map<String, dynamic>)['is_correct']
        as bool?;
  }

  /// "Bu cozum yanlis" bildirimi.
  Future<void> flag(String attemptId) async {
    final res = await _http.post(
      Uri.parse('$baseUrl/v1/attempts/$attemptId/flag'),
      headers: {'Authorization': 'Bearer $_token'},
    );
    if (res.statusCode != 200) {
      throw ApiException(_errorFrom(res.body, res.statusCode));
    }
  }

  void close() => _http.close();

  // --- yardimcilar ---------------------------------------------------------

  Map<String, dynamic>? _decode(String raw) {
    try {
      final v = jsonDecode(raw);
      return v is Map<String, dynamic> ? v : null;
    } on FormatException {
      return null;
    }
  }

  ApiError _errorFrom(String body, int status) {
    final data = _decode(body);
    if (data != null) return ApiError.fromJson(data);
    return ApiError(
      code: status == 429 ? ErrorCodes.rateLimited : ErrorCodes.internal,
      message: 'Sunucuya ulasilamadi (HTTP $status).',
    );
  }

  static String _randomId() {
    final rnd = Random.secure();
    return List.generate(24, (_) => rnd.nextInt(256))
        .map((b) => b.toRadixString(16).padLeft(2, '0'))
        .join();
  }
}

/// Dosya uzantisindan MIME tipi.
///
/// HEIC bilerek YOK: Anthropic API'si kabul etmiyor. image_picker
/// imageQuality verildiginde zaten JPEG'e cevirir; bu yalnizca ikinci savunma.
MediaType mediaTypeFor(String path) {
  final lower = path.toLowerCase();
  if (lower.endsWith('.png')) return MediaType('image', 'png');
  if (lower.endsWith('.webp')) return MediaType('image', 'webp');
  return MediaType('image', 'jpeg');
}
