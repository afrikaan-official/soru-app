import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';

import '../api/client.dart';
import '../api/models.dart';
import '../theme.dart';
import '../widgets/notebook.dart';
import '../widgets/pencil_indicator.dart';
import 'solution_screen.dart';

/// Cozum beklenirken gosterilen ekran.
///
/// URUNUN EN ONEMLI EKRANI, cunku burada 15-20 saniyelik bir bekleme var ve
/// nasil doldurdugumuz her seyi belirliyor:
///
///   ~2. saniye  triyaj gelir -> ders ve konu gosterilir. Ogrenci uygulamanin
///               fotografi ANLADIGINI gorur; spinner degil.
///   2-20. sn    ogrenciye "sen ne isaretledin?" sorulur. Cevabi dusunurken
///               model zaten calisiyor - bekleme algilanmiyor.
///   ~20. sn     cozum hazir; ogrenci cevabini vermisse dogrudan acilir.
///
/// Bu soru ayrica urunun ikinci fazinin TEK veri kaynagi: cozumu gormeden
/// once verilen cevap, "hangi konuda yaniliyor" bilgisini uretiyor.
class SolvingScreen extends StatefulWidget {
  const SolvingScreen({super.key, required this.api, required this.image});

  final SoruappApi api;
  final File image;

  @override
  State<SolvingScreen> createState() => _SolvingScreenState();
}

class _SolvingScreenState extends State<SolvingScreen> {
  StreamSubscription<SolveEvent>? _sub;

  TriageInfo? _triage;
  SolveResult? _result;
  ApiError? _error;
  String? _studentAnswer;
  bool _navigated = false;

  @override
  void initState() {
    super.initState();
    _start();
  }

  void _start() {
    _sub = widget.api.solve(widget.image).listen(
      (event) {
        if (!mounted) return;
        switch (event) {
          case TriageReceived(:final info):
            setState(() => _triage = info);
          case SolutionReceived(:final result):
            setState(() => _result = result);
            _maybeFinish();
          case SolveFailed(:final error):
            setState(() => _error = error);
        }
      },
      onError: (Object e) {
        if (!mounted) return;
        setState(() => _error = const ApiError(
              code: ErrorCodes.internal,
              message: 'Bağlantı kurulamadı. İnternetini kontrol et.',
            ));
      },
    );
  }

  @override
  void dispose() {
    _sub?.cancel();
    super.dispose();
  }

  void _chooseAnswer(String? answer) {
    setState(() => _studentAnswer = answer ?? '');
    _maybeFinish();
  }

  /// Hem cozum geldiyse hem ogrenci cevabini verdiyse cozum ekranina gec.
  ///
  /// Sira onemli degil: ogrenci once cevap verip bekleyebilir, ya da cozum
  /// once gelip ogrenciyi bekleyebilir. Her iki durumda da cozum ogrenci
  /// cevabini verene kadar GOSTERILMEZ - gosterilseydi cevap dogruluk
  /// sinyali olmaktan cikardi.
  Future<void> _maybeFinish() async {
    if (_navigated) return;
    final result = _result;
    final answer = _studentAnswer;
    if (result == null || answer == null) return;
    _navigated = true;

    bool? isCorrect;
    if (answer.isNotEmpty) {
      try {
        isCorrect = await widget.api.recordAnswer(
          result.attemptId,
          answer,
          // Cozum bu noktaya kadar hic gosterilmedi.
          askedBeforeSolution: true,
        );
      } on Object {
        // Kayit basarisiz olsa da ogrenciyi cozumden mahrum birakmayiz.
      }
    }

    if (!mounted) return;
    await Navigator.of(context).pushReplacement(
      MaterialPageRoute<void>(
        builder: (_) => SolutionScreen(
          api: widget.api,
          result: result,
          studentAnswer: answer.isEmpty ? null : answer,
          isCorrect: isCorrect,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final error = _error;

    return Scaffold(
      body: NotebookPage(
        phase: MediaQuery.paddingOf(context).top + Paper.lineH,
        child: SafeArea(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(Paper.textLeft, 2, 20, 2),
                child: Row(
                  children: [
                    Expanded(child: Text('Çözülüyor', style: t.titleMedium)),
                    // Cevap sorusu ekrandayken animasyon kuculup basliga
                    // cekiliyor: isin arka plana gectigini, siranin ogrenciye
                    // geldigini anlatiyor.
                    if (error == null && _triage != null)
                      const PencilIndicator(size: 26, opacity: 0.7),
                  ],
                ),
              ),
              Expanded(
                child: error != null ? _buildError(error) : _buildProgress(),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildError(ApiError error) {
    final t = Theme.of(context).textTheme;
    final unsupported = error.code == ErrorCodes.unsupportedSubject;

    return Padding(
      padding: const EdgeInsets.fromLTRB(Paper.textLeft, 0, 20, 16),
      child: Column(
        children: [
          const Spacer(),
          Icon(
            unsupported ? Icons.school_outlined : Icons.image_not_supported_outlined,
            size: 52,
            color: Paper.inkSoft.withValues(alpha: 0.65),
          ),
          const SizedBox(height: 14),
          Text(error.message, textAlign: TextAlign.center, style: t.titleMedium),
          if (unsupported && error.supportedNames.isNotEmpty) ...[
            const SizedBox(height: 10),
            Text('Şu an açık olan dersler', style: t.bodySmall),
            const SizedBox(height: 6),
            Wrap(
              spacing: 7,
              runSpacing: 6,
              alignment: WrapAlignment.center,
              children: [
                for (final n in error.supportedNames)
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 4),
                    decoration: BoxDecoration(
                      color: Paper.penWash,
                      borderRadius: BorderRadius.circular(999),
                    ),
                    child: Text(n,
                        style: t.bodySmall?.copyWith(
                            color: Paper.pen, fontWeight: FontWeight.w500)),
                  ),
              ],
            ),
          ],
          const Spacer(),
          // Desteklenmeyen derste "tekrar dene" DEMIYORUZ: ogrencinin
          // duzeltebilecegi bir sey yok, bosuna ugrastirmis oluruz.
          FilledButton(
            onPressed: () => Navigator.of(context).pop(),
            child: Text(error.isRetryable ? 'Tekrar çek' : 'Geri dön'),
          ),
        ],
      ),
    );
  }

  Widget _buildProgress() {
    final t = Theme.of(context).textTheme;
    final triage = _triage;

    return Padding(
      padding: const EdgeInsets.fromLTRB(Paper.textLeft, 0, 20, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (triage == null) ...[
            const SizedBox(height: 6),
            Row(
              children: [
                const PencilIndicator(size: 48),
                const SizedBox(width: 12),
                Expanded(
                  child: Text('Soruyu okuyorum…',
                      style: t.bodyLarge?.copyWith(color: Paper.inkSoft)),
                ),
              ],
            ),
          ] else ...[
            _TopicChip(triage: triage),
            const SizedBox(height: Paper.lineH),
            if (_studentAnswer == null)
              _AnswerPrompt(onChoose: _chooseAnswer)
            else
              _PickedAnswer(
                answer: _studentAnswer!,
                ready: _result != null,
              ),
          ],
          const Spacer(),
          if (triage != null && _studentAnswer == null)
            Text('Seçince çözüm açılacak.',
                textAlign: TextAlign.center, style: t.bodySmall),
        ],
      ),
    );
  }
}

/// Triyaj etiketi: ekranin duygusal cekirdegi.
///
/// Uygulamanin fotografi ANLADIGININ kaniti. Spinner "bekle" der;
/// bu "seni anladim" der.
class _TopicChip extends StatelessWidget {
  const _TopicChip({required this.triage});
  final TriageInfo triage;

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final parts = [
      if (triage.subject != null) triage.subject!.name,
      if (triage.topic != null) triage.topic!.name,
    ];
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
        decoration: BoxDecoration(
          color: Paper.penWash,
          borderRadius: BorderRadius.circular(10),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.check, size: 16, color: Paper.pen),
            const SizedBox(width: 8),
            Flexible(
              child: Text(
                parts.isEmpty ? 'Soru tanındı' : parts.join(' · '),
                style: t.titleSmall?.copyWith(color: Paper.pen),
                overflow: TextOverflow.ellipsis,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AnswerPrompt extends StatelessWidget {
  const _AnswerPrompt({required this.onChoose});
  final void Function(String?) onChoose;

  static const _options = ['A', 'B', 'C', 'D', 'E'];

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text('Sen ne işaretledin?', style: t.headlineSmall),
        const SizedBox(height: 4),
        Text('Önce cevabını seç, sonra çözüme bakalım.', style: t.bodyMedium),
        const SizedBox(height: 20),
        Row(
          children: [
            for (final o in _options)
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 3.5),
                  child: OutlinedButton(
                    onPressed: () => onChoose(o),
                    style: OutlinedButton.styleFrom(
                      foregroundColor: Paper.ink,
                      backgroundColor: const Color(0xFFFFFCF5),
                      side: const BorderSide(color: Paper.optionEdge, width: 1.5),
                      padding: const EdgeInsets.symmetric(vertical: 15),
                      shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(11)),
                    ),
                    child: Text(o,
                        style: t.titleMedium?.copyWith(fontSize: 18)),
                  ),
                ),
              ),
          ],
        ),
        const SizedBox(height: 6),
        TextButton(
          onPressed: () => onChoose(null),
          child: const Text('Boş bıraktım, çözümü göster'),
        ),
      ],
    );
  }
}

class _PickedAnswer extends StatelessWidget {
  const _PickedAnswer({required this.answer, required this.ready});
  final String answer;
  final bool ready;

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (answer.isNotEmpty)
          Row(
            children: [
              Container(
                width: 26,
                height: 26,
                decoration: BoxDecoration(
                  color: Paper.pen,
                  borderRadius: BorderRadius.circular(7),
                ),
                alignment: Alignment.center,
                child: Text(answer,
                    style: t.bodySmall?.copyWith(
                        color: Colors.white,
                        fontWeight: FontWeight.w700,
                        fontSize: 14,
                        height: 1)),
              ),
              const SizedBox(width: 8),
              Text('Senin cevabın', style: t.bodySmall),
            ],
          ),
        const SizedBox(height: 14),
        Text(ready ? 'Çözüm hazır, açılıyor…' : 'Çözüm hazırlanıyor…',
            style: t.bodyLarge?.copyWith(color: Paper.inkSoft)),
      ],
    );
  }
}
