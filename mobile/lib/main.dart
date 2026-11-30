import 'package:flutter/material.dart';

import 'api/client.dart';
import 'config.dart';
import 'screens/capture_screen.dart';
import 'screens/splash_screen.dart';
import 'theme.dart';

void main() => runApp(const SoruApp());

class SoruApp extends StatefulWidget {
  const SoruApp({super.key});

  @override
  State<SoruApp> createState() => _SoruAppState();
}

class _SoruAppState extends State<SoruApp> {
  late final SoruappApi _api = SoruappApi(baseUrl: defaultBaseUrl());
  Object? _error;
  bool _ready = false;

  @override
  void initState() {
    super.initState();
    _signIn();
  }

  /// Anonim giris acilista yapilir: ogrenci kayit olmadan ilk soruyu cozer.
  /// Donusum orani icin en degerli karar bu.
  Future<void> _signIn() async {
    try {
      await _api.signIn();
      if (mounted) setState(() => _ready = true);
    } on Object catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  @override
  void dispose() {
    _api.close();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'soruapp',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(),
      home: _buildHome(),
    );
  }

  Widget _buildHome() {
    if (_error != null) {
      return Scaffold(
        body: Center(
          child: Padding(
            padding: const EdgeInsets.all(32),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text('Bağlantı kurulamadı.', textAlign: TextAlign.center),
                const SizedBox(height: 16),
                FilledButton(
                  onPressed: () {
                    setState(() {
                      _error = null;
                      _ready = false;
                    });
                    _signIn();
                  },
                  child: const Text('Tekrar dene'),
                ),
              ],
            ),
          ),
        ),
      );
    }
    if (!_ready) return const SplashScreen();
    return CaptureScreen(api: _api);
  }
}
