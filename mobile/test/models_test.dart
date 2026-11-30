import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:soruapp/api/models.dart';

/// Sozlesme testleri. Buradaki JSON, Go tarafinin gercekten dondurdugu govde -
/// alan adlari degisirse bu testler patlar ve sessiz bir uyumsuzluk olusmaz.

void main() {
  test('cozum govdesini cozer', () {
    const raw = '''
{
  "attempt_id": "30d8a598-0f15-4921-b5bb-e4e1631d4146",
  "source": "fresh",
  "subject": {"id": 1, "slug": "tyt_fizik", "name": "TYT Fizik"},
  "topic": {"id": 3004, "slug": "basinc", "name": "Basinc"},
  "difficulty": 2,
  "solution": {
    "answer": "C",
    "rule": "Kokler toplami \$-b/a\$'dir.",
    "steps": [
      {"title": "Standart forma getir", "body": "\$x^2-5x+6=0\$"},
      {"title": "Katsayilar", "body": "\$a=1\$, \$b=-5\$"}
    ],
    "distractors": [
      {"option": "A", "why_wrong": "Carpim ile karistirilmis."}
    ]
  },
  "quota": {"remaining": 2, "daily_limit": 3}
}
''';

    final r = SolveResult.fromJson(
        jsonDecode(raw) as Map<String, dynamic>);

    expect(r.attemptId, '30d8a598-0f15-4921-b5bb-e4e1631d4146');
    expect(r.source, 'fresh');
    expect(r.subject?.name, 'TYT Fizik');
    expect(r.topic?.slug, 'basinc');
    expect(r.solution.answer, 'C');
    expect(r.solution.steps, hasLength(2));
    expect(r.solution.steps.first.title, 'Standart forma getir');
    expect(r.solution.distractors.single.option, 'A');
    expect(r.quota.remaining, 2);
    expect(r.quota.dailyLimit, 3);
  });

  test('eksik alanlar patlatmaz', () {
    // Sunucu bir alani bos birakirsa uygulama cokmemeli.
    final r = SolveResult.fromJson(
        jsonDecode('{"attempt_id":"x"}') as Map<String, dynamic>);

    expect(r.attemptId, 'x');
    expect(r.subject, isNull);
    expect(r.solution.steps, isEmpty);
    expect(r.quota.dailyLimit, 0);
  });

  test('triyaj olayini cozer', () {
    const raw = '{"subject":{"id":1,"slug":"tyt_fizik","name":"TYT Fizik"},'
        '"topic":{"id":3004,"slug":"basinc","name":"Basinc"},'
        '"difficulty":2,"question_text":"Bir soru"}';

    final t = TriageInfo.fromJson(jsonDecode(raw) as Map<String, dynamic>);

    expect(t.subject?.name, 'TYT Fizik');
    expect(t.topic?.name, 'Basinc');
    expect(t.questionText, 'Bir soru');
  });

  test('kapsam disi ders hatasini cozer', () {
    const raw = '{"code":"unsupported_subject",'
        '"message":"TYT Kimya sorularini henuz cozemiyoruz.",'
        '"reject_reason":"unsupported_subject",'
        '"supported_names":["TYT Matematik","TYT Fizik"]}';

    final e = ApiError.fromJson(jsonDecode(raw) as Map<String, dynamic>);

    expect(e.code, ErrorCodes.unsupportedSubject);
    expect(e.supportedNames, hasLength(2));
    // Ogrencinin duzeltebilecegi bir sey yok; "tekrar cek" denmemeli.
    expect(e.isRetryable, isFalse);
  });

  test('okunamayan fotograf hatasi tekrar denenebilir', () {
    const raw = '{"code":"image_rejected","message":"Fotograf okunamadi.",'
        '"reject_reason":"unreadable"}';

    final e = ApiError.fromJson(jsonDecode(raw) as Map<String, dynamic>);

    expect(e.isRetryable, isTrue);
  });

  test('ic ice error zarfini cozer (HTTP hata govdesi)', () {
    // Akis disi hatalar {"error":{...}} seklinde geliyor.
    const raw = '{"error":{"code":"quota_exceeded","message":"Hakkin doldu."},'
        '"quota":{"remaining":0,"daily_limit":3}}';

    final e = ApiError.fromJson(jsonDecode(raw) as Map<String, dynamic>);

    expect(e.code, ErrorCodes.quotaExceeded);
    expect(e.message, 'Hakkin doldu.');
  });
}
