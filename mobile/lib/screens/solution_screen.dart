import 'package:flutter/material.dart';

import '../api/client.dart';
import '../api/models.dart';
import '../theme.dart';
import '../widgets/math_text.dart';
import '../widgets/notebook.dart';

class SolutionScreen extends StatefulWidget {
  const SolutionScreen({
    super.key,
    required this.api,
    required this.result,
    this.studentAnswer,
    this.isCorrect,
  });

  final SoruappApi api;
  final SolveResult result;
  final String? studentAnswer;
  final bool? isCorrect;

  @override
  State<SolutionScreen> createState() => _SolutionScreenState();
}

class _SolutionScreenState extends State<SolutionScreen> {
  bool _flagged = false;

  Future<void> _flag() async {
    setState(() => _flagged = true);
    try {
      await widget.api.flag(widget.result.attemptId);
    } on Object {
      // Sikayet bildirimi kritik degil; basarisiz olursa sessizce gecilir.
    }
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Bildirdin, teşekkürler.')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final s = widget.result.solution;

    return Scaffold(
      body: NotebookPage(
        phase: MediaQuery.paddingOf(context).top + Paper.lineH,
        child: SafeArea(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _Bar(
                title: widget.result.topic?.name ?? 'Çözüm',
                action: IconButton(
                  tooltip: 'Bu çözüm yanlış',
                  onPressed: _flagged ? null : _flag,
                  icon: Icon(_flagged ? Icons.flag : Icons.outlined_flag),
                ),
              ),
              Expanded(
                child: ListView(
                  padding: const EdgeInsets.fromLTRB(Paper.textLeft, 0, 20, 32),
                  children: [
                    _Verdict(
                      studentAnswer: widget.studentAnswer,
                      correctAnswer: s.answer,
                      isCorrect: widget.isCorrect,
                    ),
                    const SizedBox(height: 14),
                    for (var i = 0; i < s.steps.length; i++)
                      _Step(index: i + 1, step: s.steps[i]),
                    if (s.rule.isNotEmpty) _RuleNote(rule: s.rule),
                    if (s.distractors.isNotEmpty) ...[
                      const SizedBox(height: 18),
                      Text('SIK TUZAKLAR', style: t.labelLarge),
                      const SizedBox(height: 4),
                      for (final d in s.distractors) _Trap(distractor: d),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Bar extends StatelessWidget {
  const _Bar({required this.title, this.action});
  final String title;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(Paper.textLeft, 2, 8, 2),
      child: Row(
        children: [
          Expanded(
            child: Text(title,
                style: Theme.of(context).textTheme.titleMedium,
                overflow: TextOverflow.ellipsis),
          ),
          ?action,
        ],
      ),
    );
  }
}

/// Dogru/yanlis geri bildirimi.
///
/// Ekranin ilk gorunen ogesi olmasi bilincli: yanlis yapan ogrenci adimlari
/// gercekten okur, dogru yapan hizlica gecer.
class _Verdict extends StatelessWidget {
  const _Verdict({
    required this.studentAnswer,
    required this.correctAnswer,
    required this.isCorrect,
  });

  final String? studentAnswer;
  final String correctAnswer;
  final bool? isCorrect;

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;

    late final Color fg;
    late final Color bg;
    late final IconData icon;
    late final String label;

    if (studentAnswer == null) {
      fg = Paper.ink;
      bg = const Color(0xFFEFEADC);
      icon = Icons.lightbulb_outline;
      label = 'Doğru cevap';
    } else if (isCorrect ?? (studentAnswer == correctAnswer)) {
      fg = Paper.correct;
      bg = Paper.correctWash;
      icon = Icons.check_circle_outline;
      label = 'Doğru!';
    } else {
      fg = Paper.wrong;
      bg = Paper.wrongWash;
      icon = Icons.cancel_outlined;
      label = 'Senin cevabın $studentAnswer';
    }

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(12),
      ),
      child: Row(
        children: [
          Icon(icon, color: fg, size: 21),
          const SizedBox(width: 11),
          Expanded(child: Text(label, style: t.titleMedium?.copyWith(color: fg))),
          Text('Cevap: $correctAnswer',
              style: t.titleMedium?.copyWith(color: fg, fontWeight: FontWeight.w700)),
        ],
      ),
    );
  }
}

class _Step extends StatelessWidget {
  const _Step({required this.index, required this.step});
  final int index;
  final SolutionStep step;

  /// Govde tek basina bir formulse ayri bir kutuda basiyoruz; cizgili zeminin
  /// uzerinde duran matematik okunmuyor.
  bool get _isPureFormula {
    final b = step.body.trim();
    return b.length > 2 &&
        b.startsWith(r'$') &&
        b.endsWith(r'$') &&
        r'$'.allMatches(b).length == 2;
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final body = step.body.trim();

    return Padding(
      padding: const EdgeInsets.only(bottom: 14),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 24,
            height: 24,
            margin: const EdgeInsets.only(top: 3),
            decoration: const BoxDecoration(
              color: Paper.penWash,
              shape: BoxShape.circle,
            ),
            alignment: Alignment.center,
            child: Text('$index',
                style: t.bodySmall?.copyWith(
                    color: Paper.pen, fontWeight: FontWeight.w700, height: 1)),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(step.title, style: t.titleSmall),
                if (_isPureFormula)
                  FormulaBox(body.substring(1, body.length - 1))
                else
                  MathText(body, style: t.bodyLarge),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// "Akilda kalsin" karti: ogrencinin ezberleyecegi genel kural.
class _RuleNote extends StatelessWidget {
  const _RuleNote({required this.rule});
  final String rule;

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    // DIKKAT: BoxDecoration'da esit olmayan kenarlik + borderRadius birlikte
    // KULLANILAMAZ; Flutter bu bilesimde icerigi cizmiyor (sessizce, hata
    // vermeden). Sol serit bu yuzden ayri bir oge olarak duruyor.
    return Container(
      margin: const EdgeInsets.only(top: 4),
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        color: Paper.noteBg,
        border: Border.all(color: Paper.noteEdge),
        borderRadius: BorderRadius.circular(8),
      ),
      child: IntrinsicHeight(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(width: 3, color: Paper.noteRail),
            Expanded(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 10, 13, 12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text('AKILDA KALSIN',
                        style: t.labelLarge
                            ?.copyWith(color: const Color(0xFF8A7430))),
                    const SizedBox(height: 4),
                    MathText(rule, style: t.bodyMedium),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Trap extends StatelessWidget {
  const _Trap({required this.distractor});
  final Distractor distractor;

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 18,
            child: Text(distractor.option,
                style: t.titleSmall?.copyWith(color: Paper.wrong)),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: MathText(distractor.whyWrong,
                style: t.bodyMedium?.copyWith(color: Paper.inkSoft)),
          ),
        ],
      ),
    );
  }
}
