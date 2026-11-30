import 'package:flutter/material.dart';

import '../theme.dart';

/// Cizgili defter sayfasi.
///
/// Dikey ritim: tum cizgiler [Paper.lineH] araliginda ve [phase]'den baslar.
/// Ekranlardaki dikey bosluklar da bunun KATLARI olmali, aksi halde metin
/// cizgilerin arasina kayar ve defter hissi bozulur.
class NotebookPage extends StatelessWidget {
  const NotebookPage({super.key, required this.child, this.phase = 0});

  final Widget child;

  /// Ilk cizginin ustten uzakligi. Ekranin ust bosluguna gore ayarlanir.
  final double phase;

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      painter: _NotebookPainter(phase: phase),
      // Zemin cocugun arkasina cizilsin diye isComplex degil child veriliyor.
      child: child,
    );
  }
}

class _NotebookPainter extends CustomPainter {
  _NotebookPainter({required this.phase});

  final double phase;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawRect(
      Offset.zero & size,
      Paint()..color = Paper.paper,
    );

    final rulePaint = Paint()
      ..color = Paper.rule
      ..strokeWidth = 1
      ..isAntiAlias = false;

    for (var y = phase; y < size.height; y += Paper.lineH) {
      // Tam piksele oturt: yarim piksele denk gelen cizgi bulanik cikiyor.
      final yy = y.roundToDouble() + 0.5;
      canvas.drawLine(Offset(0, yy), Offset(size.width, yy), rulePaint);
    }

    // Marj cizgisi: bir SINIR. Yazi alani bunun sagindan baslar
    // (bkz. Paper.textLeft), hicbir sey uzerinden gecmez.
    final marginPaint = Paint()
      ..color = Paper.margin.withValues(alpha: 0.6)
      ..strokeWidth = 1
      ..isAntiAlias = false;
    final mx = Paper.marginX.roundToDouble() + 0.5;
    canvas.drawLine(Offset(mx, 0), Offset(mx, size.height), marginPaint);
  }

  @override
  bool shouldRepaint(_NotebookPainter old) => old.phase != phase;
}
