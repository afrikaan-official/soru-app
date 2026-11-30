# Supabase'e gecis - tasarim

Tarih: 2026-11-30. Durum: onay bekliyor.

## Amac ve neden

Urunu **cepten ek para cikmadan** yayina almak. Kendi sunucu + Postgres +
Dokploy kurgusu birakiliyor; yerine Supabase'in ucretsiz katmani geliyor.
AI maliyeti, Kaan'in Max planina dahil aylik 100 USD Claude API kredisinden
karsilaniyor. Kredi bitince API istekleri durur, fatura kesilmez - yani
harcamanin dogal bir tavani var.

## Hedefler

- Bugunku urun davranisinin tamami korunur: triyaj -> onbellek (hash +
  pg_trgm) -> cozucu, SSE akisi, "cevabi cozumden once sor", kota ve iade,
  desteklenmeyen dersi triyajdan sonra reddetme, zayif konu analizi, sikayet.
- Aylik sabit maliyet: 0 USD.
- AI harcamasi aylik krediyi asamaz ve **premium kullanici asla krediden
  mahrum kalmaz** (asagida "Butce bekcisi").

## Hedef olmayanlar

- RevenueCat / odeme. Ayri konusulacak; `plan` kolonu ve `webhook_events`
  tablosu yerinde kalir.
- Apple/Google giris arayuzu. Istemcide bugun de yok; v1 yalnizca anonim.
  Supabase Auth ikisini de destekliyor, sonra eklenir ve anonim hesaba
  baglanir (ayni kullanici id'si korunur, gecmis kaybolmaz).
- Fotograf saklama. Fotograf hic saklanmiyor (KVKK acisindan da daha temiz);
  `attempts.image_path` bos kalir.
- Eval seti, kirpma ekrani, App Attest. Bu isten bagimsiz, listede kaliyorlar.

## Anti-hedefler (calissa bile basarisizlik sayilir)

- Istemcinin veritabanina dogrudan baglanmasi (supabase-js ile tablo okumak).
  Bu, Supabase'den cikisi yeniden yazima ceviren desen.
- Aylik bir faturanin dogmasi (ucretli eklenti, kredi kartli servis).
- Kredinin ucretsiz kullanicilar tarafindan bitirilip premium'un kesilmesi.

## Kisitlar

- Supabase Free: 2 proje, proje basina 500 MB DB, 5 GB egress, 500K Edge
  Function cagrisi/ay, 50K MAU, **otomatik yedek yok**, 1 hafta hareketsizlikte
  duraklatma.
- Edge Function: CPU 2 sn/istek (async I/O sayilmaz), istek bosta 150 sn
  zaman asimi, worker omru 150 sn. Bizim cozum ~20 sn, en kotu 110 sn - sigar.
- Edge Function'lar stateless ve cok kopyali: **bellekte durum tutulamaz**
  (bugunku bellek ici hiz siniri ve bellek ici taksonomi onbellegi buna dikkat).
- Anthropic API anahtari, Max kredisinin tanimlandigi organizasyondan olmali.

## Degerlendirilen yaklasimlar

| Yaklasim | Artisi | Eksisi |
|---|---|---|
| **A. Supabase: DB + Auth + Edge Functions (TypeScript)** - SECILDI | Tek yer, 0 USD, auth kodu tamamen gidiyor, migration araci (Supabase CLI) bedavaya geliyor | Go backend TypeScript'e yeniden yaziliyor |
| B. Supabase DB + Auth, Go API baska ucretsiz bir yerde | Go kodu korunur | Ucretsiz Go barindirma ya kart istiyor ya uyuyor; iki saglayici, iki arıza noktasi |
| C. Istemci dogrudan Anthropic'e | Sunucu yok | API anahtari APK'dan cikarilir, kota/onbellek/veri yok. Elendi. |

Kaan A'yi secti: "TypeScript'e gecmek uyar, yeter ki cepten para cikmasin."

## Tasarim

### Bilesenler

```
Flutter --HTTPS--> Supabase Auth (anonim giris, token yenileme)
Flutter --HTTPS--> Edge Function "api"  --SQL--> Postgres (Supabase)
                                         \--HTTPS--> Anthropic API
```

- **Tek Edge Function: `api`.** Bugunku uclar ayni yollarla ona tasinir:
  `POST /solve`, `GET /me`, `GET /topics`, `GET /me/weak-topics`,
  `POST /attempts/{id}/answer`, `POST /attempts/{id}/flag`. Tek fonksiyon:
  istemci tarafinda yalnizca taban adres degisir, soguk baslangic tek yerde.
- **Veritabanina erisim duz SQL ile** (`npm:postgres`, Supabase'in verdigi
  `SUPABASE_DB_URL` uzerinden, transaction pooler). ORM yok, supabase-js ile
  tablo erisimi yok. `consume_quota()` gibi fonksiyonlar oldugu gibi kalir.
- **Istemci veritabanini gormez.** Tum public tablolarda RLS acik ve politika
  YOK; `anon` ve `authenticated` rollerinden tablo ve gorunum yetkileri geri
  alinir. Gorunumler (`user_topic_stats`, `daily_cost`) RLS'i atlayabildigi
  icin ayrica `security_invoker` + yetki geri alma.

### Kimlik

- Supabase Auth, **anonim giris** acik. Istemci ilk acilista anonim hesap
  acar, `access_token` + `refresh_token` saklar, suresi dolunca yeniler.
- `api` fonksiyonu JWT'yi Supabase'in kendi dogrulamasiyla kabul eder
  (`verify_jwt`), kullanici id'si `sub`'dan gelir.
- `public.users.id = auth.users.id`. Satir ilk istekte olusturulur
  (`insert ... on conflict do nothing`). `apple_sub`, `google_sub`,
  `device_id` kolonlari kalkar - kimlik artik Supabase Auth'ta.
- Istemci Auth'u **REST ile** cagirir (`/auth/v1/signup`, `/auth/v1/token`),
  `supabase_flutter` paketi eklenmez. Gerekce: bagimlilik eklemek bir karar;
  ihtiyac uc HTTP cagrisi, mevcut `http` paketi yetiyor.

**Bilinen acik buyuyor:** eskiden cihaz basina tek anonim hesap vardi; Supabase
anonim girisi her cagrida yeni hesap acabilir. Supabase'in anonim giris hiz
siniri (IP basina saatlik) + asagidaki butce bekcisi zararin ust sinirini
cizer, ama App Attest / Play Integrity yayin oncesi zorunlu olmaya devam eder.

### Butce bekcisi (yeni)

- `app_settings` tablosunda `free_daily_budget_micro_usd` (baslangic:
  3_300_000 = 3.3 USD = 100 USD / 30 gun). Degistirmek tek UPDATE.
- `consume_quota()` ucretsiz plan icin, bugunun (Turkiye saati) toplam
  `cost_micro_usd`'si butceyi gectiyse hakki dusmeden `allowed=false`,
  `reason='free_capacity'` doner. Premium bu kontrolden muaf.
- HTTP 402, kod `free_capacity`, mesaj: "Bugunluk ucretsiz kontenjan doldu,
  yarin sifirlaniyor." Istemci bunu "kotan doldu"dan ayri gosterir.
- Butce gun icinde biraz asilabilir (o an akista olan istekler). Kabul
  edilebilir: asim en fazla eszamanli istek sayisi x 0.04 USD.
- Anthropic kredisi gercekten biterse: cagri hata doner, kota iade edilir,
  ogrenci "su an cozemiyoruz" mesajini gorur.

### Fatura cikmaz garantisi

Kaan'in sarti: Edge Function cagrilari (ve hicbir kalem) fatura cikarmamali.

- Supabase Free'de kota asimi **ucretlendirilmez**; surekli asimda once ek
  sure, sonra Fair Use Policy ile servis kisitlanir. Yani risk fatura degil,
  uygulamanin durmasi.
- Supabase organizasyonuna **odeme yontemi eklenmez, plan yukseltilmez.**
  Anthropic tarafinda ek kredi alinmaz, otomatik yukleme acilmaz. Iki taraf da
  tavanda durur, fatura kesmez.
- Pay hesabi: cozum basina 2-3 cagri (solve, answer, nadiren flag). 100 USD
  kredi ~3.000 yeni cozum/ay -> ~10-15 bin cagri. Kota 500 bin; ~35 kat pay.
  Darbogaz AI kredisi, onu butce bekcisi tutuyor.
- Istemci gereksiz cagri yapmaz: acilista `/me` yok (token gecerliligi yerelde
  `expires_at`'ten), `/topics` istemcide kullanilmiyor.
- Kota / butce / hiz siniri reddi AI'a gitmeden tek SQL ile doner.
- Cagri sayisini kendimiz sayariz: `api` her istekte `request_counts(day)`
  satirini bir arttirir (tek UPSERT; Supabase'in kullanim API'sine baglanmamak
  icin). Gece calisan GitHub Actions isi (yedekle ayni) bu ayki toplam cagri
  veya `pg_database_size` kotanin %50'sini gecerse basarisiz olur -> GitHub
  e-postasi uyari olarak gelir. Ek servis yok. (Gateway'de JWT dogrulamasinda
  reddedilen istekler bu sayaca girmez; payin buyuklugu bunu tolere eder.)

### Hiz siniri

Bellek ici limiter cok kopyali ortamda calismaz. Yerine: `solve` oncesi
kullanicinin son 60 sn'deki deneme sayisi (`attempts_user_time_idx` ile ucuz)
>= 10 ise 429. Giris tarafindaki IP siniri Supabase Auth'un kendi siniri.

### Cozum hatti

Go'daki `ai`, `pipeline`, `solve`, `sse` paketleri TypeScript'e birebir
tasinir; davranis ve yorumlardaki gerekceler korunur:
- Modeller, effort eslemesi, fiyat tablosu, prompt'lar, semalar ayni.
  `@anthropic-ai/sdk` (npm) kullanilir.
- `sanitize()` (rune'a gore kesme), Turkce'ye duyarli `normalizeQuestion()`,
  sha256 hash, yakin eslesme esigi 0.90, sekilli soruda yakin eslesme yok.
- Taksonomi her worker'da ilk istekte yuklenip bellekte tutulur (worker
  basina bir sorgu; ders acma artik yeniden baslatma gerektirmez - en gec
  worker yenilendiginde gorulur).
- SSE: `ReadableStream`, 10 sn heartbeat, `triage` / `solution` / `error`
  olaylari ve iki asamali hata modeli aynen. Ust sinir 110 sn.
- Kota iadesi: hat hata verirse, istemci baglantiyi kesse bile iade calisir
  (iade istek iptaline bagli degil).

### Veritabani ve migration

- `db/*.sql` -> `supabase/migrations/` (Supabase CLI). Uretimde veri yok,
  temiz bir baslangic yapiliyor; `004_supported_subjects` ilk semaya katlanir.
  "Migration araci yok" acigi bununla kapanir.
- Proje bolgesi Frankfurt (eu-central-1). `api` fonksiyonu da istemcinin
  gonderdigi `x-region` basligi ile ayni bolgede kosturulur (her istek DB'ye
  birkac kez gidiyor).

### Yedek

GitHub Actions, her gece: `pg_dump` -> parola ile simetrik sifreleme (gpg) ->
workflow artifact'i, 30 gun saklama. Kart isteyen bir servis yok. Sifreleme
sart: veri buyuk olcude 18 yas alti kullanicilara ait. Geri yukleme adimlari
README'de; ilk yedekten sonra bir kez denenecek.

### Mobil

- `config.dart`: taban adres Supabase fonksiyon adresi; yerelde
  `supabase start` ile ayni yapi.
- `client.dart`: anonim giris + token yenileme REST ile; diger cagrilar ayni
  yollar. Yeni hata kodu `free_capacity` icin ayri mesaj.
- Ekranlar degismez.

### Testler

- Go'daki entegrasyon testlerinin karsiliklari Deno testleri olarak: gercek
  Postgres (yerel Supabase) + sahte AI saglayici, sifir API maliyeti.
  Kapsam en az bugunku kadar: tam/yakin eslesme, sekilli soru, ret yolu,
  cozucu hatasi, Turkce normalize, kota dolmasi, iade, **butce bekcisi**,
  RLS'in istemciyi gercekten engelledigi.
- Para harcayan canli test yine ayrik ve elle calistirilir.
- Flutter testleri yeni auth akisi icin guncellenir.

### Go kodu

TypeScript surumu testlerden gecip uctan uca dogrulanana kadar `api/` durur;
sonra silinir (git gecmisinde kalir). `docker-compose.yml`, `Makefile`,
README ve CLAUDE.md yeni yapiya gore guncellenir.

## Builder'a birakilanlar

- Dosya duzeni (`supabase/functions/api/` + `_shared/`), test yapisi,
  Deno surumu, pooler ayarlari.
- Hata mesajlarinin son metinleri (mevcut tonu koruyarak).

## Kaan'in kararlari

- Supabase Free + TypeScript Edge Functions (yaklasim A).
- AI icin Max planin 100 USD aylik kredisi.
- Gunluk butce dolunca ucretsizler durur, premium devam eder.
- RevenueCat sonra konusulacak.
- Edge Function cagrilari dahil hicbir kalem fatura cikarmamali.

## Claude'un kararlari (kontrol icin)

- Tek `api` fonksiyonu; duz SQL ile DB erisimi (`npm:postgres`).
- Istemcide `supabase_flutter` yerine REST.
- Gunluk butce = 3.3 USD, ayarlanabilir.
- Hiz siniri DB'den sayarak.
- Fotograf saklanmiyor.
- Yedek: sifreli GitHub artifact.
- Uretimde veri olmadigi icin semaya temiz baslangic.
