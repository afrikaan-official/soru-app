// Package solve cozum hattinin veri sozlesmesi.
//
// Modelden DUZ METIN degil, bu sekilde KATI JSON isteyecegiz (structured
// output). Uygulama bunu native komponentlerle basar: ekranda sohbet baloncugu
// yok, adim adim bir cozum karti var. "Basit, dikkat dagitmayan" sarti tam
// olarak burada saglaniyor - kullanici "adim adim goster" diye durtmek
// zorunda kalmiyor, format zaten garanti.
package solve

type Ref struct {
	ID   int16  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Step struct {
	Title string `json:"title"`
	// LaTeX icerebilir; istemci $...$ araliklarini KaTeX ile basar.
	Body string `json:"body"`
}

type Distractor struct {
	Option   string `json:"option"`
	WhyWrong string `json:"why_wrong"`
}

// Solution modelin urettigi cozum govdesi (solutions.payload icinde saklanir).
type Solution struct {
	Answer      string       `json:"answer"`
	Steps       []Step       `json:"steps"`
	Rule        string       `json:"rule,omitempty"`
	Distractors []Distractor `json:"distractors,omitempty"`
}

type QuotaInfo struct {
	Remaining  int `json:"remaining"`
	DailyLimit int `json:"daily_limit"`
}

// Response /v1/solve yaniti. Flutter tarafi bu sozlesmeye gore yazilir.
type Response struct {
	AttemptID  string    `json:"attempt_id"`
	Source     string    `json:"source"` // fresh | cache_exact | cache_near
	Subject    *Ref      `json:"subject,omitempty"`
	Topic      *Ref      `json:"topic,omitempty"`
	Difficulty int16     `json:"difficulty,omitempty"`
	Solution   Solution  `json:"solution"`
	Quota      QuotaInfo `json:"quota"`
}

// Mock gercek AI hatti baglanana kadar sozlesmeyi dogrulamak icin kullanilir.
// Bir sonraki adimda yerini Haiku triyaj + onbellek + Opus cozucu hatti alacak.
func Mock() Solution {
	return Solution{
		Answer: "C",
		// Gercek model formulleri $...$ icinde donduruyor; sahte veri de ayni
		// bicimde olmali, aksi halde LaTeX render'i testte hic calismaz.
		Rule: "Ikinci dereceden $ax^2+bx+c=0$ denkleminde kokler toplami $-b/a$'dir.",
		Steps: []Step{
			{Title: "Denklemi standart forma getir", Body: "$x^2 - 5x + 6 = 0$"},
			{Title: "Katsayilari belirle", Body: "$a=1$, $b=-5$, $c=6$"},
			{Title: "Kokler toplamini yaz", Body: "$x_1 + x_2 = -\\frac{b}{a} = -\\frac{-5}{1} = 5$"},
		},
		Distractors: []Distractor{
			{Option: "A", WhyWrong: "Koklerin carpimi ($c/a = 6$) ile karistirilmis."},
			{Option: "B", WhyWrong: "Isaret hatasi: $-b/a$ yerine $b/a$ alinmis."},
		},
	}
}
