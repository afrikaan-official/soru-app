package ai

import (
	"context"
	"fmt"

	"soruapp/api/internal/solve"
)

// Fake gercek API cagrisi yapmayan Provider.
//
// Varlik sebebi: orkestrasyonun (onbellek, hash, kota iadesi, DB yazimi)
// buyuk kismi modelden bagimsiz. Bunlari sifir maliyetle test edebilmek icin
// Provider arayuzunun sahte bir uygulamasi var. Gercek cagri yalnizca canli
// baglantiyi dogrulamak icin kullanilir.
type Fake struct {
	// Alanlar testin davranisi yonlendirmesi icin.
	TriageOut *TriageResult
	SolveOut  *solve.Solution
	TriageErr error
	SolveErr  error

	TriageCalls int
	SolveCalls  int
}

func (f *Fake) Triage(_ context.Context, _ Image, topics []TopicOption) (*TriageResult, Usage, error) {
	f.TriageCalls++
	if f.TriageErr != nil {
		return nil, Usage{}, f.TriageErr
	}
	out := f.TriageOut
	if out == nil {
		if len(topics) == 0 {
			return nil, Usage{}, fmt.Errorf("fake: konu listesi bos")
		}
		out = &TriageResult{
			IsQuestion:   true,
			SubjectSlug:  topics[0].SubjectSlug,
			TopicSlug:    topics[0].TopicSlug,
			Difficulty:   2,
			QuestionText: "$x^2 - 5x + 6 = 0$ denkleminin koklerinin toplami kactir?",
		}
	}
	// Gercekci token sayilari: maliyet hesabi da test edilebilsin.
	return out, Usage{Model: ModelTriage, InputTokens: 1500, OutputTokens: 120, MicroUSD: 210}, nil
}

func (f *Fake) Solve(_ context.Context, _ Image, _ *TriageResult) (*solve.Solution, Usage, error) {
	f.SolveCalls++
	if f.SolveErr != nil {
		return nil, Usage{}, f.SolveErr
	}
	out := f.SolveOut
	if out == nil {
		s := solve.Mock()
		out = &s
	}
	return out, Usage{Model: ModelSolver, InputTokens: 900, OutputTokens: 2000, MicroUSD: 43600}, nil
}
