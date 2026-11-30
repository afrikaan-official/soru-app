import 'dart:io';

/// Gelistirmede API'nin nerede oldugu.
///
/// iOS simulatoru ana makineyi localhost olarak gorur; Android emulatoru
/// gormez, 10.0.2.2 uzerinden ulasir. Bunu karistirmak "neden baglanmiyor"
/// diye saatler harcatan klasik bir tuzak.
///
/// Uretimde --dart-define=API_BASE_URL=https://... ile gecilir.
String defaultBaseUrl() {
  const override = String.fromEnvironment('API_BASE_URL');
  if (override.isNotEmpty) return override;
  if (Platform.isAndroid) return 'http://10.0.2.2:8080';
  return 'http://localhost:8080';
}
