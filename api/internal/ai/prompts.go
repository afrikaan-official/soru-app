package ai

import (
	"fmt"
	"sort"
	"strings"
)

// -----------------------------------------------------------------------------
// Triyaj
// -----------------------------------------------------------------------------

// triageSystem gorevi SINIFLANDIRMAK, cozmek degil. Cozumu pahali modele
// biraktigimiz icin bu prompt soruyu cozmemesi konusunda acik olmali.
const triageSystem = `Sen bir Türkiye üniversite sınavı (TYT/AYT) soru sınıflandırıcısısın. Sana bir fotoğraf veriliyor; görevin bu fotoğrafı sınıflandırmak, ÇÖZMEMEK.

Yapacakların:

1. Fotoğrafta çözülecek tek bir geçerli TYT/AYT sorusu var mı?
   - Yoksa is_question=false ve reject_reason'ı doldur:
     * not_a_question — sınav sorusu değil (selfie, boş sayfa, ders notu, ekran görüntüsü)
     * multiple_questions — birden fazla soru var, hangisinin çözüleceği belirsiz
     * unreadable — okunamıyor (bulanık, karanlık, kadraj kesik)
   - Varsa is_question=true ve reject_reason=""

2. Dersi ve konuyu belirle. subject_slug ve topic_slug değerlerini aşağıdaki
   listeden seç; liste dışında değer üretme.

   ÖNEMLİ AYRIM: is_question, fotoğrafta çözülebilir bir sınav sorusu olup
   olmadığını söyler — listede uygun konu bulup bulamadığını DEĞİL. Liste
   eksik olabilir. Geçerli bir soru görüyorsan ama hiçbir konu uymuyorsa:
   is_question=true, reject_reason="", subject_slug="" ve topic_slug=""
   bırak. Soruyu "geçersiz" ilan etme.

3. question_text: sorunun metnini, şıklarıyla birlikte yaz. Matematiksel
   ifadeleri $...$ içinde LaTeX olarak yaz.
   Şıklar önbellek anahtarının parçası: aynı kökü paylaşan ama şıkları farklı
   iki soru farklı sorulardır ve farklı cevapları olabilir. Şıkları dışarıda
   bırakmak yanlış bir önbellek eşleşmesine yol açabilir.
   ÖNEMLİ: bu metin önbellek anahtarı olarak kullanılıyor. Aynı soru her zaman
   aynı metni üretmeli — kendi kelimelerinle özetleme, soruda ne yazıyorsa onu yaz.

4. has_figure: soruda şekil, grafik, tablo veya geometrik çizim var mı?

5. difficulty: 1 (kolay, doğrudan formül), 2 (orta), 3 (zor, çok adımlı)

Soruyu çözmeye çalışma. Sadece sınıflandır.`

// topicListPrompt kapali konu listesini prompt'a gomer.
//
// Liste hem prompt'ta hem de JSON semasinin enum'unda var: prompt modele
// baglami verir, enum ise liste disi bir degerin FIZIKSEL OLARAK imkansiz
// olmasini saglar. Ikisi birlikte konu etiketlerinin tutarliligini garanti eder.
func topicListPrompt(topics []TopicOption) string {
	bySubject := map[string][]TopicOption{}
	for _, t := range topics {
		bySubject[t.SubjectSlug] = append(bySubject[t.SubjectSlug], t)
	}
	subjects := make([]string, 0, len(bySubject))
	for s := range bySubject {
		subjects = append(subjects, s)
	}
	sort.Strings(subjects)

	var b strings.Builder
	b.WriteString("\n\nGEÇERLİ DERS VE KONULAR\n")
	for _, s := range subjects {
		fmt.Fprintf(&b, "\n%s:\n", s)
		for _, t := range bySubject[s] {
			fmt.Fprintf(&b, "  %s — %s\n", t.TopicSlug, t.TopicName)
		}
	}
	return b.String()
}

func triageSchema(topics []TopicOption) map[string]any {
	subjectSet := map[string]struct{}{}
	topicSlugs := make([]string, 0, len(topics))
	for _, t := range topics {
		subjectSet[t.SubjectSlug] = struct{}{}
		topicSlugs = append(topicSlugs, t.TopicSlug)
	}
	subjectSlugs := make([]string, 0, len(subjectSet))
	for s := range subjectSet {
		subjectSlugs = append(subjectSlugs, s)
	}
	sort.Strings(subjectSlugs)

	// Gecersiz fotografta ders/konu bilinemez, o yuzden bos string de gecerli.
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required": []string{
			"is_question", "reject_reason", "subject_slug",
			"topic_slug", "difficulty", "question_text", "has_figure",
		},
		"properties": map[string]any{
			"is_question": map[string]any{"type": "boolean"},
			"reject_reason": map[string]any{
				"type": "string",
				"enum": []string{"", "not_a_question", "multiple_questions", "unreadable"},
			},
			"subject_slug": map[string]any{"type": "string", "enum": append([]string{""}, subjectSlugs...)},
			"topic_slug":   map[string]any{"type": "string", "enum": append([]string{""}, topicSlugs...)},
			// enum DESTEKLENIYOR; minimum/maximum desteklenmiyor.
			"difficulty":    map[string]any{"type": "integer", "enum": []int{1, 2, 3}},
			"question_text": map[string]any{"type": "string"},
			"has_figure":    map[string]any{"type": "boolean"},
		},
	}
}

// -----------------------------------------------------------------------------
// Cozucu
// -----------------------------------------------------------------------------

// solverSystem urunun kalbi.
//
// "Sohbet etme" talimati + kati sema birlikte calisiyor: ekranda sohbet
// baloncugu degil, adim adim bir cozum karti olmasinin sebebi bu.
const solverSystem = `Sen Türkiye'deki TYT/AYT öğrencilerine soru çözen deneyimli bir öğretmensin.

Fotoğraftaki soruyu çöz.

Kurallar:

- Türkçe yaz.
- Çözüm telefon ekranında okunacak. Her adım kısa olsun: tek bir fikir, en fazla iki cümle.
- Matematiksel ifadeleri $...$ içinde LaTeX olarak yaz. Düz metinde formül yazma.
- steps: çözüm adımları. İlk adım soruyu kurar, son adım sonuca varır. Tipik olarak
  3-6 adım, en fazla 8. Öğrencinin takip edemeyeceği atlama yapma, ama gereksiz
  adım da ekleme. Her adımın başlığı kısa olsun (en fazla 80 karakter).
- answer: doğru şıkkın harfi. Şıklar fotoğrafta görünüyor.
- rule: kullanılan temel kural veya formül, tek cümle. Öğrenci bunu ezberleyecek,
  o yüzden GENEL yaz ("ikinci dereceden denklemde köklerin toplamı $-b/a$'dır"),
  bu soruya özel değil.
- distractors: öğrencinin düşebileceği tuzaklar. Yalnızca gerçekten yaygın bir
  hataya karşılık gelen şıkları yaz; her şıkkı doldurmak zorunda değilsin.
  Her biri tek cümle: hangi hata o şıkka götürür. En fazla 4 tane.

Emin olamadığın bir şey varsa tahmin etme; ilgili adımda belirsizliği açıkça belirt.

Sohbet etme, selamlama yapma, soruyu tekrar etme, sonunda özet geçme. Sadece çözümü döndür.`

var optionLetters = []string{"A", "B", "C", "D", "E"}

// solverSchema alan adlari solve.Solution'in json etiketleriyle birebir ayni
// olmali; yanit dogrudan o yapiya cozulecek.
//
// DIKKAT - structured output semalari JSON Schema'nin TAMAMINI desteklemiyor.
// Desteklenmeyenler: minimum/maximum/multipleOf, minLength/maxLength, karmasik
// dizi kisitlari (minItems/maxItems). Gonderilirse API 400 dondurur. Python ve
// TypeScript SDK'lari bu anahtarlari sessizce temizliyor; Go SDK'si TEMIZLEMIYOR.
// Bu yuzden uzunluk ve adet sinirlari iki yere tasindi: prompt metni (modeli
// yonlendirir) ve sanitize() (sunucu tarafinda zorlar).
var solverSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"answer", "steps", "rule", "distractors"},
	"properties": map[string]any{
		"answer": map[string]any{"type": "string", "enum": optionLetters},
		"rule":   map[string]any{"type": "string"},
		"steps": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"title", "body"},
				"properties": map[string]any{
					"title": map[string]any{"type": "string"},
					"body":  map[string]any{"type": "string"},
				},
			},
		},
		"distractors": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"option", "why_wrong"},
				"properties": map[string]any{
					"option":    map[string]any{"type": "string", "enum": optionLetters},
					"why_wrong": map[string]any{"type": "string"},
				},
			},
		},
	},
}
