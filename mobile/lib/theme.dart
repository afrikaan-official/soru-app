import 'package:flutter/material.dart';
import 'package:google_fonts/google_fonts.dart';

/// Defter temasi.
///
/// v1 YALNIZCA ACIK TEMA. Karanlik tema bilincli olarak yok: defter metaforu
/// kagit uzerine kuruluyor ve "koyu kagit" diye bir sey yok. Eklenecekse
/// metafor da yeniden dusunulmeli, renkleri ters cevirmek yetmez.
class Paper {
  Paper._();

  static const paper = Color(0xFFFBF7EE); // sicak defter kagidi
  static const rule = Color(0xFFCBD8EA); // klasik defter cizgisi
  static const margin = Color(0xFFE0A79F); // solmus kirmizi marj
  static const ink = Color(0xFF1E2838); // mavi-siyah murekkep
  static const inkSoft = Color(0xFF6B7585);
  static const pen = Color(0xFF2B4C9B); // tukenmez mavi, vurgu
  static const penWash = Color(0xFFE6EBF7);
  static const correct = Color(0xFF2C6E49);
  static const correctWash = Color(0xFFE4F0E8);
  static const wrong = Color(0xFFB03A2E); // ogretmen kirmizisi
  static const wrongWash = Color(0xFFF8E7E4);
  static const noteBg = Color(0xFFFFFBEF);
  static const noteEdge = Color(0xFFE8DEC2);
  static const noteRail = Color(0xFFD9BF6E);
  static const formulaBg = Color(0xFFFFFDF7);
  static const formulaEdge = Color(0xFFE6DFCE);
  static const optionEdge = Color(0xFFCDC3B0);

  /// Cizgi araligi. Govde satir yuksekligi buna ESIT olmali - defter hissinin
  /// tamami metnin cizgilere oturmasindan geliyor.
  static const lineH = 28.0;

  /// Marj cizgisinin soldan uzakligi.
  static const marginX = 52.0;

  /// Yazi alaninin sol siniri. Marj cizgisi bir SINIR: metin uzerinden
  /// gecmez, cizginin sagindan baslar.
  static const textLeft = marginX + 16;

  /// Govde yazi boyutu; satir carpani lineH / bodySize olacak sekilde secildi.
  static const bodySize = 15.0;
}

/// Defter ritmini koruyan metin stili.
///
/// Satir yuksekligi HER ZAMAN [Paper.lineH]'in bir kati olmali. Bir tek stil
/// bile 28'in disina ciktiginda o bloktan sonraki her sey cizgilerden kayiyor
/// ve defter hissi bozuluyor - ilk denemede basliga 32 verilmisti, tum sayfa
/// kaymisti.
///
/// [TextLeadingDistribution.even] da sart: varsayilan dagitim bos alani
/// orantisiz paylastirdigi icin metin satir kutusunun ortasina oturmuyor.
TextStyle _line(
  double size, {
  int lines = 1,
  FontWeight? weight,
  Color? color,
  double? spacing,
}) {
  return GoogleFonts.figtree(
    fontSize: size,
    height: Paper.lineH * lines / size,
    fontWeight: weight,
    color: color ?? Paper.ink,
    letterSpacing: spacing,
  ).copyWith(leadingDistribution: TextLeadingDistribution.even);
}

ThemeData buildTheme() {
  final base = ThemeData(
    useMaterial3: true,
    brightness: Brightness.light,
    scaffoldBackgroundColor: Paper.paper,
    colorScheme: const ColorScheme.light(
      primary: Paper.pen,
      onPrimary: Colors.white,
      secondary: Paper.pen,
      surface: Paper.paper,
      onSurface: Paper.ink,
      error: Paper.wrong,
    ),
  );

  // Figtree: tam Turkce destegi var (noktasiz i dahil) ve defter sayfasinda
  // fazla "teknoloji" durmuyor.
  final text = GoogleFonts.figtreeTextTheme(base.textTheme).copyWith(
    // Baslik iki satirlik kutuya oturur: 2 x 28 = 56.
    headlineSmall: _line(23, lines: 2, weight: FontWeight.w600, spacing: -0.35),
    titleMedium: _line(16, weight: FontWeight.w600),
    titleSmall: _line(15, weight: FontWeight.w600),
    bodyLarge: _line(Paper.bodySize),
    bodyMedium: _line(14),
    bodySmall: _line(12.5, color: Paper.inkSoft),
    labelLarge: _line(11.5, weight: FontWeight.w700, spacing: 0.8, color: Paper.inkSoft),
  );

  return base.copyWith(
    textTheme: text,
    appBarTheme: AppBarTheme(
      backgroundColor: Colors.transparent,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      centerTitle: false,
      titleTextStyle: text.titleMedium,
      iconTheme: const IconThemeData(color: Paper.inkSoft, size: 21),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: Paper.pen,
        foregroundColor: Colors.white,
        minimumSize: const Size.fromHeight(52),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        textStyle: GoogleFonts.figtree(fontSize: 16, fontWeight: FontWeight.w600),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        foregroundColor: Paper.pen,
        minimumSize: const Size.fromHeight(44),
        textStyle: GoogleFonts.figtree(fontSize: 15, fontWeight: FontWeight.w500),
      ),
    ),
  );
}

/// Formul dizgisi icin serif italik.
///
/// Formuller kendi kutusunda durdugu ve cizgileri kestigi icin defter
/// ritmine uymak zorunda degil.
TextStyle formulaStyle() => GoogleFonts.sourceSerif4(
      fontSize: 17,
      height: 26 / 17,
      fontStyle: FontStyle.italic,
      color: Paper.ink,
    );
