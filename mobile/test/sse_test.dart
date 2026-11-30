import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:soruapp/api/sse.dart';

/// SSE ayristirmasi sessizce bozulabilen bir is: yanlis ayristirilan bir akis
/// hata vermez, sadece olay gelmez ve ekran sonsuza kadar bekler. Bu yuzden
/// saf Dart tutuldu ve burada ayrica test ediliyor.

Stream<List<int>> _bytes(String raw, {int chunkSize = 0}) async* {
  final data = utf8.encode(raw);
  if (chunkSize <= 0) {
    yield data;
    return;
  }
  for (var i = 0; i < data.length; i += chunkSize) {
    yield data.sublist(i, (i + chunkSize).clamp(0, data.length));
  }
}

void main() {
  test('olaylari sirayla ayristirir', () async {
    const raw = 'event: triage\n'
        'data: {"a":1}\n'
        '\n'
        'event: solution\n'
        'data: {"b":2}\n'
        '\n';

    final events = await parseSse(_bytes(raw)).toList();

    expect(events, hasLength(2));
    expect(events[0].name, 'triage');
    expect(events[0].data, '{"a":1}');
    expect(events[1].name, 'solution');
    expect(events[1].data, '{"b":2}');
  });

  test('heartbeat yorum satirlarini atlar', () async {
    const raw = ': ping\n'
        '\n'
        'event: triage\n'
        'data: {"a":1}\n'
        '\n'
        ': ping\n'
        '\n';

    final events = await parseSse(_bytes(raw)).toList();

    expect(events, hasLength(1), reason: 'yorum satirlari olay uretmemeli');
    expect(events.single.name, 'triage');
  });

  test('coklu data satirlarini \\n ile birlestirir', () async {
    const raw = 'event: note\ndata: birinci\ndata: ikinci\n\n';

    final events = await parseSse(_bytes(raw)).toList();

    expect(events.single.data, 'birinci\nikinci');
  });

  test('akis bos satir gelmeden kapanirsa son olayi yine de verir', () async {
    // Sunucu son olaydan sonra baglantiyi kapatabiliyor; bu olay kaybolursa
    // ogrenci cozumu hic gormez.
    const raw = 'event: solution\ndata: {"b":2}\n';

    final events = await parseSse(_bytes(raw)).toList();

    expect(events, hasLength(1));
    expect(events.single.name, 'solution');
  });

  test('event alani yoksa varsayilan message', () async {
    const raw = 'data: merhaba\n\n';

    final events = await parseSse(_bytes(raw)).toList();

    expect(events.single.name, 'message');
    expect(events.single.data, 'merhaba');
  });

  test('alan adindan sonra yalnizca TEK bosluk kirpilir', () async {
    const raw = 'data:  iki bosluk vardi\n\n';

    final events = await parseSse(_bytes(raw)).toList();

    expect(events.single.data, ' iki bosluk vardi');
  });

  test('parcali gelen baytlarda da dogru calisir', () async {
    // Gercek ag akisi satir sinirlarinda bolunmez; 7 baytlik parcalar
    // satirlari ortadan boler.
    const raw = 'event: triage\ndata: {"a":1}\n\nevent: solution\ndata: {"b":2}\n\n';

    final events = await parseSse(_bytes(raw, chunkSize: 7)).toList();

    expect(events, hasLength(2));
    expect(events[0].name, 'triage');
    expect(events[1].data, '{"b":2}');
  });

  test('bilinmeyen alanlari yok sayar', () async {
    const raw = 'id: 42\nretry: 1000\nevent: triage\ndata: x\n\n';

    final events = await parseSse(_bytes(raw)).toList();

    expect(events.single.name, 'triage');
    expect(events.single.data, 'x');
  });
}
