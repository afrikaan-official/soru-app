import 'package:flutter/material.dart';

import '../theme.dart';

/// Uygulama isareti: kadraj koseleri + merkez halka.
/// "Soruyu cerceveye al" demek - uygulamanin tek isi bu.
class AppMark extends StatelessWidget {
  const AppMark({super.key, this.size = 52, this.progress = 1});

  final double size;

  /// 0..1 arasi cizilme ilerlemesi. Acilis ekraninda kullaniliyor.
  final double progress;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: size,
      height: size,
      child: CustomPaint(painter: _MarkPainter(progress)),
    );
  }
}

class _MarkPainter extends CustomPainter {
  _MarkPainter(this.progress);

  final double progress;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 48);

    final stroke = Paint()
      ..color = Paper.pen
      ..style = PaintingStyle.stroke
      ..strokeWidth = 3.2
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round;

    // Koseler disaridan iceri dogru ciziliyor (0 -> 0.7).
    final corners = (progress / 0.7).clamp(0.0, 1.0);
    if (corners > 0) {
      final c = stroke..color = Paper.pen.withValues(alpha: corners);
      void corner(List<Offset> pts) {
        canvas.drawPath(
          Path()
            ..moveTo(pts[0].dx, pts[0].dy)
            ..lineTo(pts[1].dx, pts[1].dy)
            ..lineTo(pts[2].dx, pts[2].dy),
          c,
        );
      }

      // Kucuk bir ice dogru kayma: koseler cerceveye "oturuyor".
      final d = (1 - corners) * 5;
      corner([Offset(4 - d, 16), Offset(4 - d, 8 - d), Offset(16, 4 - d)]);
      corner([Offset(44 + d, 16), Offset(44 + d, 8 - d), Offset(32, 4 - d)]);
      corner([Offset(4 - d, 32), Offset(4 - d, 40 + d), Offset(16, 44 + d)]);
      corner([Offset(44 + d, 32), Offset(44 + d, 40 + d), Offset(32, 44 + d)]);
    }

    // Merkez halka sonra beliriyor (0.6 -> 1).
    final ring = ((progress - 0.6) / 0.4).clamp(0.0, 1.0);
    if (ring > 0) {
      canvas.drawCircle(
        const Offset(24, 24),
        7.5,
        Paint()
          ..color = Paper.pen.withValues(alpha: ring)
          ..style = PaintingStyle.stroke
          ..strokeWidth = 3.2,
      );
    }
  }

  @override
  bool shouldRepaint(_MarkPainter old) => old.progress != progress;
}
