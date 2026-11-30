import 'package:flutter/material.dart';

import '../theme.dart';

/// "Bir seyler yaziliyor" gostergesi.
///
/// Kalem uc satiri sirayla yaziyor, yazi birikiyor, dongu sonunda yumusakca
/// soluyor ve bastan basliyor.
///
/// SILGI YOK - bilincli. Silmek "yanlis yaptim, bastan aliyorum" demek;
/// uygulama cozumu hazirlarken yazdigini silerse beceriksizlik gibi okunur.
/// Biriken yazi ilerleme hissi verir.
///
/// Boyut kucuk ve opaklik dusuk tutulmali: ayni ekranda ogrenciye "sen ne
/// isaretledin?" diye soruluyor ve dikkat oraya ait.
class PencilIndicator extends StatefulWidget {
  const PencilIndicator({super.key, this.size = 48, this.opacity = 1});

  final double size;
  final double opacity;

  @override
  State<PencilIndicator> createState() => _PencilIndicatorState();
}

class _PencilIndicatorState extends State<PencilIndicator>
    with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: 2400),
  );

  @override
  void initState() {
    super.initState();
    _c.repeat();
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    // Hareketi azaltan kullanicida yazilmis son kareyi sabit gosteriyoruz.
    final reduce = MediaQuery.maybeDisableAnimationsOf(context) ?? false;
    return Opacity(
      opacity: widget.opacity,
      child: SizedBox(
        width: widget.size,
        height: widget.size,
        child: reduce
            ? CustomPaint(painter: _PencilPainter(1, showPen: false))
            : AnimatedBuilder(
                animation: _c,
                builder: (context, child) =>
                    CustomPaint(painter: _PencilPainter(_c.value)),
              ),
      ),
    );
  }
}

class _Line {
  const _Line(this.y, this.width, this.start);
  final double y;
  final double width;

  /// Yazilmaya baslama ani (0..1).
  final double start;
}

class _PencilPainter extends CustomPainter {
  _PencilPainter(this.t, {this.showPen = true});

  final double t;
  final bool showPen;

  // 48x48'lik tasarim uzayi; cizim olcekleniyor.
  static const _box = 48.0;
  static const _draw = 0.25; // bir satirin yazilma suresi
  static const _lines = [
    _Line(14, 30, 0.00),
    _Line(24, 24, 0.30),
    _Line(34, 28, 0.60),
  ];

  @override
  void paint(Canvas canvas, Size size) {
    final s = size.width / _box;
    canvas.scale(s);

    // Dongu sonunda yazi soluyor.
    final fade = t < 0.86 ? 1.0 : (1 - ((t - 0.86) / 0.11)).clamp(0.0, 1.0);

    final ink = Paint()..color = Paper.pen.withValues(alpha: fade);
    for (final l in _lines) {
      final p = ((t - l.start) / _draw).clamp(0.0, 1.0);
      if (p <= 0) continue;
      canvas.drawRRect(
        RRect.fromRectAndRadius(
          Rect.fromLTWH(8, l.y, l.width * p, 3.2),
          const Radius.circular(1.6),
        ),
        ink,
      );
    }

    if (!showPen) return;

    // Kalem ucu, o an yazilan satirin sonunda durur.
    final head = _head(t);
    if (head == null) return;
    canvas.save();
    canvas.translate(head.dx, head.dy);
    _paintPencil(canvas, fade);
    canvas.restore();
  }

  /// Yazma kafasinin konumu; satir aralarinda kalem bir sonraki satira gecer.
  Offset? _head(double t) {
    if (t > 0.96) return null;
    for (var i = 0; i < _lines.length; i++) {
      final l = _lines[i];
      final end = l.start + _draw;
      if (t >= l.start && t <= end) {
        final p = (t - l.start) / _draw;
        return Offset(8 + l.width * p, l.y + 3.2);
      }
      if (i + 1 < _lines.length && t > end && t < _lines[i + 1].start) {
        // Satir degisimi: kalem havalanip sola doner.
        final n = _lines[i + 1];
        final p = (t - end) / (n.start - end);
        return Offset(
          8 + l.width * (1 - p),
          l.y + 3.2 + (n.y - l.y) * p,
        );
      }
    }
    final last = _lines.last;
    return Offset(8 + last.width, last.y + 3.2);
  }

  void _paintPencil(Canvas canvas, double fade) {
    final body = Path()
      ..moveTo(2.6, -2.6)
      ..lineTo(10.6, -10.6)
      ..lineTo(13.6, -7.6)
      ..lineTo(5.6, 0.4)
      ..close();
    final ferrule = Path()
      ..moveTo(10.6, -10.6)
      ..lineTo(13.6, -7.6)
      ..lineTo(15.2, -9.2)
      ..lineTo(12.2, -12.2)
      ..close();
    final tip = Path()
      ..moveTo(2.6, -2.6)
      ..lineTo(5.6, 0.4)
      ..lineTo(0.4, 1.6)
      ..close();

    canvas.drawPath(body, Paint()..color = const Color(0xFFC8922F).withValues(alpha: fade));
    canvas.drawPath(ferrule, Paint()..color = const Color(0xFFCFC4B2).withValues(alpha: fade));
    canvas.drawPath(tip, Paint()..color = const Color(0xFF3A3028).withValues(alpha: fade));
  }

  @override
  bool shouldRepaint(_PencilPainter old) => old.t != t || old.showPen != showPen;
}
