import 'dart:io';

import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';

import '../api/client.dart';
import '../theme.dart';
import '../widgets/app_mark.dart';
import '../widgets/notebook.dart';
import 'solving_screen.dart';

class CaptureScreen extends StatefulWidget {
  const CaptureScreen({super.key, required this.api, this.remaining = 3, this.dailyLimit = 3});

  final SoruappApi api;
  final int remaining;
  final int dailyLimit;

  @override
  State<CaptureScreen> createState() => _CaptureScreenState();
}

class _CaptureScreenState extends State<CaptureScreen> {
  final _picker = ImagePicker();
  bool _busy = false;

  /// Fotografi alir ve cozum ekranina gecer.
  ///
  /// maxWidth/maxHeight/imageQuality native tarafta uygulaniyor ve uc isi
  /// birden yapiyor:
  ///   1. HEIC -> JPEG cevrimi (Anthropic API'si HEIC kabul etmiyor)
  ///   2. kucultme: ham telefon fotografi ~4000 token, bu hali ~750
  ///   3. yeniden kodlama sirasinda EXIF (konum dahil) genelde dusuyor
  ///
  /// 3. madde GARANTI DEGIL - yayin oncesi dogrulanmali.
  Future<void> _pick(ImageSource source) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      final picked = await _picker.pickImage(
        source: source,
        maxWidth: 1092,
        maxHeight: 1092,
        imageQuality: 85,
      );
      if (picked == null || !mounted) return;
      await Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => SolvingScreen(api: widget.api, image: File(picked.path)),
        ),
      );
    } on Object catch (e) {
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('Fotoğraf alınamadı: $e')),
      );
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Scaffold(
      body: NotebookPage(
        phase: MediaQuery.paddingOf(context).top + Paper.lineH,
        child: SafeArea(
          child: Padding(
            // Sol sinir marj cizgisinin sagi; hicbir sey uzerinden gecmez.
            padding: const EdgeInsets.fromLTRB(Paper.textLeft, 0, 20, 0),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Spacer(),
                const Center(child: AppMark(size: 52)),
                const SizedBox(height: Paper.lineH),
                Text('Takıldığın soruyu çek',
                    style: t.headlineSmall, textAlign: TextAlign.center),
                const SizedBox(height: 8),
                Text(
                  'Tek soru görünsün. Yakın ve aydınlık çekim daha iyi sonuç verir.',
                  style: t.bodyMedium?.copyWith(color: Paper.inkSoft),
                  textAlign: TextAlign.center,
                ),
                const SizedBox(height: Paper.lineH),
                _Quota(remaining: widget.remaining, limit: widget.dailyLimit),
                const Spacer(),
                FilledButton.icon(
                  onPressed: _busy ? null : () => _pick(ImageSource.camera),
                  icon: const Icon(Icons.photo_camera_outlined, size: 20),
                  label: const Text('Fotoğraf çek'),
                ),
                const SizedBox(height: 4),
                TextButton(
                  onPressed: _busy ? null : () => _pick(ImageSource.gallery),
                  child: const Text('Galeriden seç'),
                ),
                const SizedBox(height: 12),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Kalan hak gostergesi. Uyari ya da satis baskisi gibi DURMAMALI.
class _Quota extends StatelessWidget {
  const _Quota({required this.remaining, required this.limit});
  final int remaining;
  final int limit;

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Row(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        for (var i = 0; i < limit; i++)
          Container(
            width: 7,
            height: 7,
            margin: const EdgeInsets.only(right: 3),
            decoration: BoxDecoration(
              color: i < remaining ? Paper.pen : const Color(0xFFD6CFC0),
              borderRadius: BorderRadius.circular(2),
            ),
          ),
        const SizedBox(width: 5),
        Text.rich(
          TextSpan(
            style: t.bodySmall,
            children: [
              const TextSpan(text: 'Bugün '),
              TextSpan(
                text: '$remaining soru',
                style: t.bodySmall?.copyWith(
                    fontWeight: FontWeight.w600, color: Paper.ink),
              ),
              const TextSpan(text: ' hakkın var'),
            ],
          ),
        ),
      ],
    );
  }
}
