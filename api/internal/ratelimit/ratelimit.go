// Package ratelimit kullanici basina bellekte token kovasi.
//
// Gunluk kota veritabaninda (kalici, para ile ilgili); dakikalik hiz siniri
// burada (gecici, kotuye kullanimi yavaslatmak icin). Bellekte tutmak bir DB
// gidis-donusunu kurtariyor. Tek surecte calisir; birden fazla replikaya
// cikildiginda Redis'e tasinmasi gerekir.
package ratelimit

import (
	"sync"
	"time"
)

type bucket struct {
	tokens float64
	last   time.Time
}

type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64 // saniyede eklenen token
	burst   float64

	lastSweep time.Time
}

// New ornek: New(10, time.Minute) -> dakikada 10 istek, 10'luk burst.
func New(perInterval int, interval time.Duration) *Limiter {
	return &Limiter{
		buckets:   make(map[string]*bucket),
		rate:      float64(perInterval) / interval.Seconds(),
		burst:     float64(perInterval),
		lastSweep: time.Now(),
	}
}

func (l *Limiter) Allow(key string) bool {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.sweepLocked(now)

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sweepLocked bellek sizmasini onler: dolmus kovalari periyodik olarak atar.
func (l *Limiter) sweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < 5*time.Minute {
		return
	}
	for k, b := range l.buckets {
		if now.Sub(b.last) > 10*time.Minute {
			delete(l.buckets, k)
		}
	}
	l.lastSweep = now
}
