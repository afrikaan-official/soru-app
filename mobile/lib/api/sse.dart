import 'dart:convert';

/// Server-Sent Events ayristiricisi.
///
/// Saf Dart: ag, dosya veya Flutter bagimliligi yok. Bu bilincli - akis
/// ayristirma sessizce bozulabilen bir is ve cihaz olmadan test edilebilmeli.
class SseEvent {
  const SseEvent(this.name, this.data);

  /// `event:` alani. Yoksa SSE spesifikasyonu geregi "message".
  final String name;

  /// `data:` alanlarinin birlesimi (coklu satirlar \n ile birlesir).
  final String data;

  @override
  String toString() => 'SseEvent($name, $data)';
}

/// Bayt akisini SSE olaylarina cevirir.
///
/// Spesifikasyona uyan davranislar:
/// - `:` ile baslayan satirlar yorumdur, atlanir (sunucunun heartbeat'i boyle)
/// - alan adindan sonraki TEK bir bosluk kirpilir
/// - bos satir olayi tamamlar
/// - birden fazla `data:` satiri \n ile birlesir
/// - `id` ve `retry` alanlari su an kullanilmiyor
Stream<SseEvent> parseSse(Stream<List<int>> byteStream) async* {
  var eventName = 'message';
  final data = StringBuffer();
  var hasData = false;

  final lines = byteStream
      .transform(utf8.decoder)
      .transform(const LineSplitter());

  await for (final line in lines) {
    if (line.isEmpty) {
      if (hasData) {
        yield SseEvent(eventName, data.toString());
      }
      eventName = 'message';
      data.clear();
      hasData = false;
      continue;
    }

    // Yorum satiri: heartbeat buradan geliyor, baglantiyi canli tutuyor.
    if (line.startsWith(':')) continue;

    final colon = line.indexOf(':');
    final field = colon == -1 ? line : line.substring(0, colon);
    var value = colon == -1 ? '' : line.substring(colon + 1);
    if (value.startsWith(' ')) value = value.substring(1);

    switch (field) {
      case 'event':
        eventName = value;
      case 'data':
        if (hasData) data.write('\n');
        data.write(value);
        hasData = true;
    }
  }

  // Akis bos satir gelmeden kapanirsa elde kalani yine de ver:
  // sunucu son olaydan sonra baglantiyi kapatabiliyor.
  if (hasData) {
    yield SseEvent(eventName, data.toString());
  }
}
