import 'package:flutter/material.dart';
import 'package:flutter_math_fork/flutter_math.dart';

import '../theme.dart';

/// `\$...\$` araliklarini formul olarak basan metin.
///
/// Model cozumleri karisik geliyor: "Katsayilari belirle: \$a=1\$, \$b=-5\$".
/// Duz Text ile basilsa ogrenci ham LaTeX gorurdu.
class MathText extends StatelessWidget {
  const MathText(this.text, {super.key, this.style, this.textAlign});

  final String text;
  final TextStyle? style;
  final TextAlign? textAlign;

  @override
  Widget build(BuildContext context) {
    final effective = style ?? DefaultTextStyle.of(context).style;

    // Tek sayida $ = dengesiz sinirlayici. Boyle bir metni bolmeye calismak
    // duz metni formul sanip bozuk render uretir; oldugu gibi basmak daha az
    // zararli.
    final count = r'$'.allMatches(text).length;
    if (count.isOdd || count == 0) {
      return Text(text, style: effective, textAlign: textAlign);
    }

    final parts = text.split(r'$');
    final spans = <InlineSpan>[];
    for (var i = 0; i < parts.length; i++) {
      if (parts[i].isEmpty) continue;
      if (i.isOdd) {
        spans.add(WidgetSpan(
          alignment: PlaceholderAlignment.middle,
          child: Math.tex(
            parts[i],
            textStyle: effective.copyWith(fontStyle: FontStyle.italic),
            // Bozuk LaTeX gelirse ekran patlamasin; ham metni goster.
            onErrorFallback: (_) => Text(parts[i], style: effective),
          ),
        ));
      } else {
        spans.add(TextSpan(text: parts[i], style: effective));
      }
    }
    return Text.rich(TextSpan(children: spans), textAlign: textAlign);
  }
}

/// Tek basina duran formul satiri.
///
/// Cizgili zeminin UZERINDE render edilen matematik okunmuyor: kesirler ve
/// alt indisler cizgilerle cakisiyor. Bu yuzden formuller cizgileri kesen
/// acik bir yuzeyde duruyor - kagida yapistirilmis kucuk bir not gibi.
class FormulaBox extends StatelessWidget {
  const FormulaBox(this.tex, {super.key});

  final String tex;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.symmetric(vertical: 6),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
      decoration: BoxDecoration(
        color: Paper.formulaBg,
        border: Border.all(color: Paper.formulaEdge),
        borderRadius: BorderRadius.circular(8),
      ),
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Math.tex(
          tex,
          textStyle: formulaStyle(),
          onErrorFallback: (_) => Text(tex, style: formulaStyle()),
        ),
      ),
    );
  }
}
