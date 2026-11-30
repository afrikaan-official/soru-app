// Package pipeline cozum hattinin orkestrasyonu:
// triyaj -> onbellek -> cozucu -> kalici kayit.
package pipeline

import (
	"context"
	"fmt"

	"soruapp/api/internal/ai"
	"soruapp/api/internal/solve"
	"soruapp/api/internal/store"
)

// Taxonomy ders/konu listesini bellekte tutar.
//
// Taksonomi statik oldugu icin surec basinda bir kez yuklenir; her istekte
// veritabanina gitmiyoruz. Konu listesi ayrica her triyaj prompt'una girdigi
// icin burada hazir durmasi gerekiyor.
//
// Taksonomi degistiginde (yeni konu eklendiginde) surec yeniden baslatilmali.
type Taxonomy struct {
	options   []ai.TopicOption
	byTopic   map[string]taxEntry
	bySubject map[string]subjectEntry
}

type taxEntry struct {
	subjectID   int16
	subjectSlug string
	subjectName string
	topicID     int16
	topicName   string
}

type subjectEntry struct {
	id        int16
	name      string
	supported bool
}

func LoadTaxonomy(ctx context.Context, st *store.Store) (*Taxonomy, error) {
	topics, err := st.ListTopics(ctx)
	if err != nil {
		return nil, fmt.Errorf("taksonomi yuklenemedi: %w", err)
	}
	if len(topics) == 0 {
		return nil, fmt.Errorf("taksonomi bos - 003_seed_taxonomy.sql kosmus mu?")
	}

	t := &Taxonomy{
		options:   make([]ai.TopicOption, 0, len(topics)),
		byTopic:   make(map[string]taxEntry, len(topics)),
		bySubject: make(map[string]subjectEntry),
	}
	for _, row := range topics {
		t.options = append(t.options, ai.TopicOption{
			SubjectSlug: row.SubjectSlug,
			TopicSlug:   row.Slug,
			TopicName:   row.Name,
		})
		t.byTopic[row.Slug] = taxEntry{
			subjectID:   row.SubjectID,
			subjectSlug: row.SubjectSlug,
			subjectName: row.SubjectName,
			topicID:     row.ID,
			topicName:   row.Name,
		}
		t.bySubject[row.SubjectSlug] = subjectEntry{
			id: row.SubjectID, name: row.SubjectName, supported: row.Supported,
		}
	}
	return t, nil
}

func (t *Taxonomy) Options() []ai.TopicOption { return t.options }
func (t *Taxonomy) Len() int                  { return len(t.options) }

// supported dersin su an cozulup cozulmedigini soyler.
//
// Bilinmeyen ders (taksonomide hic olmayan, orn. Turkce) de desteklenmez
// sayilir - ogrenciye "bu dersi henuz cozemiyoruz" demek, "bu fotografta
// soru bulamadim" demekten cok daha dogru bir mesaj.
func (t *Taxonomy) supported(subjectSlug string) bool {
	e, ok := t.bySubject[subjectSlug]
	return ok && e.supported
}

// SupportedNames acik derslerin goruntulenen adlari (hata mesajinda kullanilir).
func (t *Taxonomy) SupportedNames() []string {
	seen := map[string]bool{}
	var out []string
	for _, o := range t.options {
		e, ok := t.bySubject[o.SubjectSlug]
		if !ok || !e.supported || seen[e.name] {
			continue
		}
		seen[e.name] = true
		out = append(out, e.name)
	}
	return out
}

// resolve triyajin dondurdugu slug'i id'lere ve goruntulenecek adlara cevirir.
//
// Model sema enum'u sayesinde liste disi bir slug uretemez, ama yine de
// dogruluyoruz: sema degisir, model degisir, taksonomi degisir - bu kontrol
// bedava ve bozuk veri yazmaktan koruyor.
func (t *Taxonomy) resolve(subjectSlug, topicSlug string) (subjectID, topicID *int16, topicRef, subjectRef *solve.Ref) {
	if e, ok := t.byTopic[topicSlug]; ok {
		sid, tid := e.subjectID, e.topicID
		return &sid, &tid,
			&solve.Ref{ID: e.topicID, Slug: topicSlug, Name: e.topicName},
			&solve.Ref{ID: e.subjectID, Slug: e.subjectSlug, Name: e.subjectName}
	}
	// Konu cozulemedi ama ders cozulebiliyorsa en azindan onu kaydet.
	if se, ok := t.bySubject[subjectSlug]; ok {
		sid := se.id
		return &sid, nil, nil, &solve.Ref{ID: sid, Slug: subjectSlug, Name: se.name}
	}
	return nil, nil, nil, nil
}
