// API sozlesmesi. Alan adlari Go tarafindaki json etiketleriyle birebir ayni
// olmali - sozlesmenin tek kaynagi sunucudur.

class Ref {
  const Ref({required this.id, required this.slug, required this.name});

  final int id;
  final String slug;
  final String name;

  static Ref? fromJson(Object? json) {
    if (json is! Map<String, dynamic>) return null;
    return Ref(
      id: json['id'] as int? ?? 0,
      slug: json['slug'] as String? ?? '',
      name: json['name'] as String? ?? '',
    );
  }
}

class SolutionStep {
  const SolutionStep({required this.title, required this.body});

  final String title;

  /// `$...$` araliklarinda LaTeX icerebilir.
  final String body;

  factory SolutionStep.fromJson(Map<String, dynamic> json) => SolutionStep(
        title: json['title'] as String? ?? '',
        body: json['body'] as String? ?? '',
      );
}

class Distractor {
  const Distractor({required this.option, required this.whyWrong});

  final String option;
  final String whyWrong;

  factory Distractor.fromJson(Map<String, dynamic> json) => Distractor(
        option: json['option'] as String? ?? '',
        whyWrong: json['why_wrong'] as String? ?? '',
      );
}

class Solution {
  const Solution({
    required this.answer,
    required this.steps,
    required this.rule,
    required this.distractors,
  });

  final String answer;
  final List<SolutionStep> steps;
  final String rule;
  final List<Distractor> distractors;

  factory Solution.fromJson(Map<String, dynamic> json) => Solution(
        answer: json['answer'] as String? ?? '',
        rule: json['rule'] as String? ?? '',
        steps: (json['steps'] as List<dynamic>? ?? const [])
            .map((e) => SolutionStep.fromJson(e as Map<String, dynamic>))
            .toList(),
        distractors: (json['distractors'] as List<dynamic>? ?? const [])
            .map((e) => Distractor.fromJson(e as Map<String, dynamic>))
            .toList(),
      );
}

class QuotaInfo {
  const QuotaInfo({required this.remaining, required this.dailyLimit});

  final int remaining;
  final int dailyLimit;

  factory QuotaInfo.fromJson(Map<String, dynamic>? json) => QuotaInfo(
        remaining: json?['remaining'] as int? ?? 0,
        dailyLimit: json?['daily_limit'] as int? ?? 0,
      );
}

/// Triyaj sonucu: cozum hazir olmadan ~2. saniyede gelir.
class TriageInfo {
  const TriageInfo({
    this.subject,
    this.topic,
    this.difficulty = 0,
    this.questionText = '',
  });

  final Ref? subject;
  final Ref? topic;
  final int difficulty;
  final String questionText;

  factory TriageInfo.fromJson(Map<String, dynamic> json) => TriageInfo(
        subject: Ref.fromJson(json['subject']),
        topic: Ref.fromJson(json['topic']),
        difficulty: json['difficulty'] as int? ?? 0,
        questionText: json['question_text'] as String? ?? '',
      );
}

class SolveResult {
  const SolveResult({
    required this.attemptId,
    required this.source,
    required this.solution,
    required this.quota,
    this.subject,
    this.topic,
    this.difficulty = 0,
  });

  final String attemptId;

  /// fresh | cache_exact | cache_near
  final String source;
  final Solution solution;
  final QuotaInfo quota;
  final Ref? subject;
  final Ref? topic;
  final int difficulty;

  factory SolveResult.fromJson(Map<String, dynamic> json) => SolveResult(
        attemptId: json['attempt_id'] as String? ?? '',
        source: json['source'] as String? ?? '',
        solution:
            Solution.fromJson(json['solution'] as Map<String, dynamic>? ?? {}),
        quota: QuotaInfo.fromJson(json['quota'] as Map<String, dynamic>?),
        subject: Ref.fromJson(json['subject']),
        topic: Ref.fromJson(json['topic']),
        difficulty: json['difficulty'] as int? ?? 0,
      );
}

/// Sunucunun sabit hata kodlari. Istemci dallanmayi MESAJA gore degil bu
/// kodlara gore yapar; mesaj degisebilir, kod degismez.
class ErrorCodes {
  static const badRequest = 'bad_request';
  static const unauthorized = 'unauthorized';
  static const quotaExceeded = 'quota_exceeded';
  static const rateLimited = 'rate_limited';
  static const imageRejected = 'image_rejected';
  static const unsupportedSubject = 'unsupported_subject';
  static const upstream = 'upstream_error';
  static const internal = 'internal_error';
  static const tooLarge = 'payload_too_large';
}

class ApiError {
  const ApiError({
    required this.code,
    required this.message,
    this.rejectReason,
    this.supportedNames = const [],
  });

  final String code;
  final String message;
  final String? rejectReason;
  final List<String> supportedNames;

  /// Kullanici fotografi duzelterek tekrar deneyebilir mi?
  ///
  /// Desteklenmeyen ders bu gruba GIRMEZ: ogrencinin yapabilecegi bir sey yok,
  /// ona "tekrar dene" demek bosuna ugrastirmak olur.
  bool get isRetryable => code == ErrorCodes.imageRejected;

  factory ApiError.fromJson(Map<String, dynamic> json) {
    final nested = json['error'];
    final body = nested is Map<String, dynamic> ? nested : json;
    return ApiError(
      code: body['code'] as String? ?? ErrorCodes.internal,
      message: body['message'] as String? ?? 'Beklenmeyen bir hata olustu.',
      rejectReason: json['reject_reason'] as String?,
      supportedNames:
          (json['supported_names'] as List<dynamic>? ?? const [])
              .map((e) => e.toString())
              .toList(),
    );
  }
}

/// Cozum akisinin olaylari.
sealed class SolveEvent {
  const SolveEvent();
}

class TriageReceived extends SolveEvent {
  const TriageReceived(this.info);
  final TriageInfo info;
}

class SolutionReceived extends SolveEvent {
  const SolutionReceived(this.result);
  final SolveResult result;
}

class SolveFailed extends SolveEvent {
  const SolveFailed(this.error);
  final ApiError error;
}
