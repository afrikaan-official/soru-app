import 'package:flutter/material.dart';

import '../theme.dart';
import '../widgets/app_mark.dart';
import '../widgets/notebook.dart';

/// Acilis ekrani.
///
/// Anonim giris arka planda yapilirken ~1 saniye gorunur. Tek bir KARE olarak
/// da bitmis gorunmeli: hizli cihazlarda animasyon tamamlanmadan kaybolabilir.
class SplashScreen extends StatefulWidget {
  const SplashScreen({super.key, this.message});

  /// Giris uzun surerse gosterilecek bilgi (normalde bos).
  final String? message;

  @override
  State<SplashScreen> createState() => _SplashScreenState();
}

class _SplashScreenState extends State<SplashScreen>
    with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: 600),
  )..forward();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final reduce = MediaQuery.maybeDisableAnimationsOf(context) ?? false;

    return Scaffold(
      body: NotebookPage(
        phase: MediaQuery.paddingOf(context).top + Paper.lineH,
        child: Center(
          child: Padding(
            padding: const EdgeInsets.fromLTRB(Paper.textLeft, 0, 20, 0),
            child: AnimatedBuilder(
              animation: _c,
              builder: (context, child) {
                final p = reduce ? 1.0 : Curves.easeOut.transform(_c.value);
                return Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    AppMark(size: 76, progress: p),
                    const SizedBox(height: 18),
                    Opacity(
                      opacity: ((p - 0.6) / 0.4).clamp(0.0, 1.0),
                      child: Text(
                        'soruapp',
                        style: t.headlineSmall?.copyWith(
                            fontSize: 26, fontWeight: FontWeight.w700),
                      ),
                    ),
                    if (widget.message != null) ...[
                      const SizedBox(height: Paper.lineH),
                      Text(widget.message!,
                          textAlign: TextAlign.center, style: t.bodySmall),
                    ],
                  ],
                );
              },
            ),
          ),
        ),
      ),
    );
  }
}
