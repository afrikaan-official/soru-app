# soruapp

TYT/AYT soru cozucu. Fotograf cek, cozumu al. Sonraki faz: ogrencinin hangi
konuda eksigi oldugunu veriden cikarip icerik onermek.

Calisma adi `soruapp`; urun adi belirlenince degistirilecek.

## Mimari kararlar

**Istemci veritabanini hic gormez.** Tum erisim Go API uzerinden. Bu, vendor
bagimliliginin asil tehlikeli bicimini bastan engelliyor: "client dogrudan DB'ye
baglansin, RLS korusun" deseni secilse, baska bir altyapiya gecis bir goc degil
yeniden yazim olurdu.

Bagimsizligi koruyan dort kural:

1. Istemci yalnizca API'yi cagirir, veritabanina dogrudan erismez.
2. Duz SQL; ORM yok. Tek eklenti bagimliligi `pg_trgm` (her yerde var).
3. Obje depolama S3 arayuzunun arkasinda tutulacak (R2 / B2 / MinIO / yerel).
4. Kimlik dogrulama standart OIDC: Apple/Google ID token + kendi JWT'imiz.

Sonuc: veritabaninin hangi sunucuda kostugu bir `DATABASE_URL` detayi.

**Sifre yok.** Yalnizca Apple Sign In, Google Sign In ve anonim cihaz girisi.
Boylece sifre sifirlama akisi, e-posta gonderimi, hash yonetimi ve hesap
kurtarma gibi auth yuzeyinin buyuk kismi hic var olmuyor.

| Katman | Secim |
|---|---|
| Mobil | Flutter |
| Backend | Go (stdlib `net/http`) |
| Veritabani | PostgreSQL + `pg_trgm` |
| Dagitim | Dokploy (Docker + Traefik) |
| Odeme | RevenueCat + Apple/Google IAP |

Dogrudan Go bagimliligi uc tane: `pgx`, `golang-jwt` ve `anthropic-sdk-go`.

## Yerel gelistirme

```
make env     # .env olusturur, JWT_SECRET uretir
make db      # Postgres'i ayaga kaldirir, migration'lari kosturur
make run     # API'yi yerelde calistirir (localhost:8080)
```

Domain veya TLS gerekmiyor. iOS simulatorunden `localhost:8080`, Android
emulatorunden `10.0.2.2:8080` erisilir.

Diger komutlar: `make psql`, `make logs`, `make reset` (tum veriyi siler),
`make vet`, `make test`, `make up` (API'yi de container'da kosturur).

## Veritabani

`db/` altindaki dosyalar Postgres ilk acilista alfabetik sirayla kosar:

| Dosya | Icerik |
|---|---|
| `001_init.sql` | Tablolar |
| `002_functions.sql` | Kota fonksiyonlari, analiz gorunumleri, plan limitleri |
| `003_seed_taxonomy.sql` | 10 ders, 138 konu |

Dikkat edilmesi gereken uc nokta:

**Kota sunucuda belirlenir.** `consume_quota()` plani kendisi okur; istemciden
limit kabul etmez. `users` satirini kilitledigi icin es zamanli isteklerde cift
harcama olmaz. Suresi gecmis veya `plan_expires_at` bos olan premium her yerde
free sayilir.

**Gun donumu Turkiye saatine bagli.** `tr_today()` bunu garanti eder; UTC
sunucuda kota gece 03:00'te sifirlanmaz.

**Konu serbest metin degil.** Triyaj modeli `topics` tablosundaki kapali
listeden slug secer. Aksi halde ayni konu birkac farkli isimle kaydedilir ve
eksik analizi anlamsizlasir. Taksonomi ÖSYM konu dagilimina gore
genisletilmeli; su hali MVP icin yeterli ama eksiksiz degil.

## Uclar

| Uc | Aciklama |
|---|---|
| `GET /healthz` | Canlilik |
| `GET /readyz` | Veritabani erisimi |
| `POST /v1/auth/apple` | Apple ID token -> erisim token'i |
| `POST /v1/auth/google` | Google ID token -> erisim token'i |
| `POST /v1/auth/device` | Anonim giris |
| `GET /v1/me` | Kullanici + plan |
| `GET /v1/topics` | Konu taksonomisi |
| `POST /v1/solve` | Fotograf (multipart `image`) -> cozum |
| `POST /v1/attempts/{id}/answer` | Ogrencinin isaretledigi secenek |
| `POST /v1/attempts/{id}/flag` | "Bu cozum yanlis" bildirimi |
| `GET /v1/me/weak-topics` | En zayif konular |

### Gorsel formati: HEIC KABUL EDILMIYOR

Anthropic API'si yalnizca JPEG, PNG, GIF ve WebP kabul ediyor. iOS foto
kutuphanesinden HEIC gelebilecegi icin **Flutter istemcisi HEIC'i JPEG'e
cevirmek zorunda**; aksi halde sunucu 400 doner.

### Onemli urun notu: cevabi cozumden ONCE sor

`POST /v1/attempts/{id}/answer` cagrisi, cozum ekranda gosterilmeden once
yapilmali (`asked_before_solution: true`). Cozumu gordukten sonra girilen cevap
dogruluk sinyali degildir ve `user_topic_stats` gorunumunden disarida kalir.

Bu sorulmazsa elde yalnizca "ogrenci hangi konuyu SORDU" verisi olur; "hangi
konuda YANILDI" verisi olmaz. Premium ozelligin tum degeri bu ikinci bilgide.

## Dokploy'a dagitim

- API: `api/` dizinini Dockerfile ile derle. Imaj `scratch` tabanli, 16 MB;
  icinde kabuk, paket yonetici ve arac yok.
- Postgres: Dokploy'un kendi servisi olarak. **Public porta cikmamali**,
  yalnizca internal network'te goruner.
- Gizli degerler Dokploy'un secret yonetiminde; dosyada veya repoda degil.
- TLS'i Traefik halleder.

`docker-compose.yml` yalnizca yerel gelistirme icindir; icindeki 5433 port
eslemesi uretimde olmamali.

### Yedek: atlanmamasi gereken tek kalem

Tek sunucu tek ariza noktasidir. Gereken: gecelik `pg_dump`, **sunucu disinda**
bir obje depolamaya (R2 / B2), ve geri yukleme testi. Yedek, restore edilene
kadar yedek degildir.

## Testler

```
make test        # sifir maliyetli: gercek Postgres + sahte AI saglayici
```

7 entegrasyon testi onbellek, ret yolu, sekil kurali ve Turkce normalize
davranisini dogruluyor. **Hicbiri API cagrisi yapmiyor.**

Para harcayan testler build etiketi arkasinda ve `go test ./...` tarafindan
hic gorulmuyor:

```
go test -tags smoke ./internal/ai/ -run TestLiveTriage -v
```

Gercek bir soru fotografiyla tam hat (triyaj + cozucu, ~0.04 USD):

```
SMOKE_QUESTION_IMAGE=/yol/soru.jpg go test -tags smoke ./internal/ai/ -run TestLiveSolve -v
```

### API anahtari olmadan calistirma

`ANTHROPIC_API_KEY` bos ise sunucu sahte saglayiciya duser ve yuksek sesle
uyarir; tum akis (kota, onbellek, kayit) API cagrisi yapmadan kosturulabilir.
Uretimde kazara olmasi imkansiz - `config.Load` prod'da anahtari zorunlu kilar.

## Sirada ne var

- [ ] **Streaming.** Cozum su an bloklu donuyor; 10-20 saniyelik bekleme
      ogrenciye uzun gelir. SSE ile adimlar akarak gelmeli.
- [ ] **Gercek fotografla cozucu dogrulamasi.** Test fotografi olmadigi icin
      Opus cozucu canli hic cagrilmadi; test hazir, fotograf bekliyor.
- [ ] **Prompt caching olcumu.** `usage.CacheReadInputTokens` kontrol edilmeli.
- [ ] **Eval seti** (120-150 cikmis soru) -> model ve effort karari.
      `effortFor()` eslemesi su an tahmin.
- [ ] Obje depolama: fotograf yukleme + saklama suresi sonunda silme
- [ ] RevenueCat webhook'u
- [ ] Flutter uygulamasi

## Yayin oncesi kapatilmasi gereken acikler

- **App Attest / Play Integrity zorunlu olmali.** `device_id` su an istemci
  tarafindan uretiliyor ve taklit edilebilir; bir script sinirsiz anonim hesap
  acip gunluk bedava kotayi yakabilir. Gercek istismar vektoru bu.
- **EXIF temizligi.** Fotograf yuklenmeden once cihazda konum verisi silinmeli.
- **KVKK.** Kullanici kitlesi buyuk oranda 18 yas alti; yurt disi sunucu icin
  acik riza metni gerekiyor. Mimari hazir (veri minimizasyonu, otomatik silme,
  tek bolge) ama hukuki metinler eksik - avukat gorusu alinmali.
- **Gizlilik politikasi URL'i.** App Store gonderimi icin zorunlu; bu asamada
  bir domain gerekecek.
- **`retired` otomasyonu.** `flagged_count` esigi gecen cozumler su an elle
  elden geciriliyor.
