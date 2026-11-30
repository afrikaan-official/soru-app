import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:soruapp/widgets/math_text.dart';

Future<void> _pump(WidgetTester tester, String text) {
  return tester.pumpWidget(
    MaterialApp(home: Scaffold(body: MathText(text))),
  );
}

void main() {
  testWidgets('duz metni basar', (tester) async {
    await _pump(tester, 'Katsayilari belirle');
    expect(find.text('Katsayilari belirle'), findsOneWidget);
  });

  testWidgets('karisik metin + formul patlamaz', (tester) async {
    await _pump(tester, r'Katsayilar: $a=1$, $b=-5$ olur.');
    expect(tester.takeException(), isNull);
  });

  testWidgets(r'dengesiz $ duz metin olarak basilir', (tester) async {
    // Model tek bir $ dondurebilir; bolmeye calismak duz metni formul
    // sanip bozuk render uretirdi.
    const text = r'Fiyat 5$ civari';
    await _pump(tester, text);
    expect(find.text(text), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('bozuk LaTeX ekrani patlatmaz', (tester) async {
    await _pump(tester, r'Hata: $\frac{1}{$ burada');
    expect(tester.takeException(), isNull);
  });
}
