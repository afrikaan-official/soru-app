# CLAUDE.md

Bu dosya projenin karar kaydi ve calisma kurallaridir. Yeni bir oturum bu dosyayi
okuyarak projeye devam edebilmeli.

## Proje

TYT/AYT soru cozucu mobil uygulama. Ogrenci soruyu fotograflar, adim adim cozumu
alir. Ikinci faz: biriken veriden ogrencinin zayif konularini cikarip icerik
(video) onermek - premium ozellik.

Calisma adi `soruapp`. Urun adi henuz belirlenmedi.

Urun ilkesi: **basit ve dikkat dagitmayan**. Ekranda sohbet arayuzu yok; uc ekran
var (kamera -> kirpma -> cozum karti). Fiyatlandirma da ayni mantikta tek plan.

## Calisma kurallari

- Kullaniciyla **Turkce** konusulur.
- Kod yorumlari Turkce, ama **ASCII** (Turkce karakter kullanilmaz) - kaynak
  dosyalar her ortamda ayni gorunsun.
- Yorum "ne yaptigini" degil **"neden boyle oldugunu"** anlatir. Kodun kendisi
  ne yaptigini soyluyor; kaybolan bilgi gerekcedir.
- **Bagimlilik eklemek bir karardir.** Go tarafinda su an iki dogrudan
  bagimlilik var (`pgx`, `golang-jwt`); ucuncusunu eklemeden once stdlib ile
  yapilip yapilamayacagi dusunulur. Gerekce: kullanicinin guvenlik onceligi ve
  tedarik zinciri yuzeyini kucuk tutmak.
- SQL **duz yazilir**, ORM kullanilmaz.

---

# Mimari kararlar

## 1. Kendi API'miz + kendi Postgres'imiz (BaaS degil)

**Karar:** Supabase/Firebase gibi bir BaaS kullanilmiyor. Go API + kendi
sunucudaki Postgres.

**Gerekce:** Kullanicinin onceligi vendor bagimsizligi. Ancak asil tehlike
Supabase'in kendisi degil, **RLS + client'in dogrudan DB'ye baglanmasi deseni**.
O desen secilseydi veri erisim mantigi DB politikalarina ve client'a dagilirdi;
sonraki gecis bir goc degil **yeniden yazim** olurdu.

Belirleyici ikinci sebep: bu uygulamada backend'den kacis yok. AI API anahtari
sunucuda olmak zorunda, yani ana akis (`fotograf -> AI -> cozum`) zaten bizim
yazdigimiz sunucudan geciyor. "BaaS sayesinde backend yazmazsin" vaadi bastan
gecersiz. Geriye kalan CRUD yuzeyi kucuk: 8 tablo, ~10 uc.

**Reddedilen gerekce:** "Supabase olceklenince pahalilasir." Bu dogru ama
ikincil. 10.000 aktif kullanici / ayda 50 soru senaryosunda AI cikarimi
~13.000 USD, Supabase ~200-400 USD - yani faturanin %2-3'u. Mimariyi %3'luk
kalem uzerine kurmak yanlis olurdu. Karari veren sey maliyet degil, kontrol.

## 2. Bagimsizligi koruyan dort pazarliksiz kural

Bunlar bozulursa yukaridaki karar anlamsizlasir:

1. **Istemci veritabanini hic gormez.** Tum erisim API uzerinden. RLS yine
   kullanilabilir ama **ikinci** savunma hatti olarak, tek hat olarak degil.
2. **Duz SQL, ORM yok.** Tek eklenti bagimliligi `pg_trgm` (her Postgres
   dagitiminda var).
3. **Obje depolama S3 arayuzunun arkasinda.** Boylece R2 / B2 / MinIO / yerel
   disk birbirinin yerine gecer.
4. **Kimlik dogrulama standart OIDC.** Apple/Google ID token dogrulama + kendi
   JWT'imiz. Saglayiciya ozgu SDK'ya baglanmiyoruz.

Sonuc: veritabaninin hangi sunucuda kostugu bir `DATABASE_URL` detayi.

## 3. Mobil: Flutter. Backend: Go.

| Katman | Secim |
|---|---|
| Mobil | Flutter (Dart) |
| Backend | Go, stdlib `net/http` |
| Veritabani | PostgreSQL 17 + `pg_trgm` |
| Dagitim | Dokploy (Docker + Traefik), kullanicinin mevcut sunucusu |
| Odeme | RevenueCat + Apple/Google IAP |
| Izleme | Sentry + PostHog (henuz kurulmadi) |

**Flutter gerekcesi:** sifir bulut servisi bagimliligi (Expo'nun degeri buyuk
olcude EAS Build/Update'e bagliydi, ikisi de Expo'nun ucretli servisi),
matematigi `flutter_math_fork` ile native basiyor, tek binary.

**Flutter'in bedeli ve nasil sondurduldugu:** OTA guncelleme yok. Ama en sik
degisecek sey prompt'lar ve bunlar sunucuda - yani iterasyonun buyuk kismi
uygulama guncellemesi gerektirmiyor.

**Onemli not:** Expo'nun lock-in'i ucuzdu (`expo prebuild` native projeleri
veriyor, build kendi CI'da alinabilir). Yani mobil karari korkuyla degil
liyakatle verildi; veri katmani lock-in'i ile ayni kefeye konmamali.

**Go gerekcesi:** tek statik binary, ~20MB RAM, node_modules tedarik zinciri
yuzeyi yok, SSE streaming stdlib'de, pgx mukemmel. Kullanicinin "kendi sunucum,
az ops, yuksek guvenlik" ucluseyle en iyi oturan secenek.

## 4. Sifre yok

Yalnizca Apple Sign In, Google Sign In ve anonim cihaz girisi.

**Gerekce:** Sifre yoksa sifre sifirlama akisi, e-posta gonderimi, hash
yonetimi ve hesap kurtarma da yok - auth yuzeyinin buyuk kismi hic var olmuyor.
Kitlesi 17 yasinda olan bir uygulamada kimse zaten sifre istemiyor.

Anonim giris ayrica donusum icin en degerli ozellik: kayit olmadan ilk soru
cozdurulebiliyor.

## 5. Embedding degil `pg_trgm`

Yakin-kopya tespiti icin embedding **kullanilmiyor**.

**Gerekce:** Embedding ikinci bir saglayiciya (embedding API'si) bagimlilik
demekti - vendor bagimsizligi onceligine ters. Trigram benzerligi Postgres'in
icinde, bedava ve matematik sorularinin OCR varyansini yakalamak icin yeterli.
Ileride yetmezse migration ile eklenir.

---

# AI mimarisi

**Model secimi tahminle degil olcumle yapilacak.** ÖSYM'nin yayinladigi cevap
anahtari belli 120-150 cikmis sorudan bir **eval seti** (gercek kullanim
kosullarinda fotograflanmis: basili kitap, el yazisi, egik cekim, kotu isik),
sonra modeller/effort seviyeleri bu set uzerinde karsilastirilacak. Maliyeti
~5-10 USD. Bu set sonradan prompt degisikliklerinde regresyon testi olur.

Baslangic onerisi: **kalite cipasi Claude Opus 5.5**; eval'de Sonnet 5.5
dogrulugu tutuyorsa maliyet icin ona inmek urun sahibinin karari.

## Dort katmanli hat

**Katman 0 - Cihazda (bedava, en buyuk kazanc).** Kullanici soruyu kirpar, EXIF
(GPS dahil) silinir, uzun kenar 1092px'e iner. Ham telefon fotografi ~4000
token; kirpilmis+kucultulmus hali ~600-900 token. Maliyetin yarisi burada
kazanilir, hem de dogruluk artarak.

**Katman 1 - Triyaj: Claude Haiku 5.5, `effort: low`.** Structured output ile
doner: `gecerli_soru`, `ders`, `konu`, `zorluk`, `soru_metni`, `has_figure`.
Isi: gecersiz fotografi (selfie, bos sayfa, 3 soru birden) pahali modele hic
gondermemek + konu etiketini uretmek. Maliyeti ~0.0002 USD.

**Katman 2 - Onbellek (asil maliyet kiran yer).** Ogrenciler ayni deneme
kitaplarindan ayni sorulari cekiyor. Iki kademe:
- `text_hash` (normalize metnin sha256'si) -> tam eslesme
- `pg_trgm` benzerligi -> yakin eslesme (OCR varyansi)

`has_figure = true` ise **yakin eslesme kullanilmaz**; sekilli sorularda metin
benzerligi yanlis pozitif uretir. Birkac bin kullanicidan sonra isabet orani
%30-50 beklenir - hem maliyet hem gecikme kazanci (aninda cevap).

**Katman 3 - Cozucu: Claude Opus 5.5, streaming + structured output.**
- `output_config.format` ile **kati JSON** (duz metin degil). Uygulama bunu
  native komponentlerle basar. "Basit, dikkat dagitmayan" sarti tam olarak
  burada saglanir: kullanici "adim adim goster" diye durtmek zorunda kalmiyor,
  format garanti.
- **Streaming zorunlu.** Cozum 10-20 saniye surebilir; adimlar akarak gelince
  algilanan hiz bambaska. Ayrica HTTP timeout riskini de kaldirir.
- `effort` Katman 1'in `zorluk` etiketine gore ayarlanir - maliyet/kalite dugmesi.
- Sistem promptu (format + few-shot ornekler) **prompt caching** ile cache'lenir.
  Not: cache'in devreye girmesi icin prefix yeterince uzun olmali; few-shot
  ornek koymak hem kaliteyi artirir hem cache'i acar.
- `stop_reason` kontrol edilir (model nadiren reddedebilir) ve sunucu tarafli
  fallback acilir. Ogrenciye "bir hata olustu" gosterilmemeli.
- Saglayici tek bir `solve()` arayuzunun arkasinda tutulur; model degistirmek
  config degisikligi olmali.

## Structured output sema kisitlamalari (tuzak)

`output_config.format` JSON Schema'nin TAMAMINI desteklemiyor. Gonderilirse
API 400 dondurur:

- `minimum`, `maximum`, `multipleOf`
- `minLength`, `maxLength`
- karmasik dizi kisitlari (`minItems`, `maxItems`)

Desteklenenler: temel tipler, `enum`, `const`, `anyOf`, `allOf`, `$ref`,
string formatlari ve `additionalProperties: false` (her nesnede zorunlu).

**Onemli:** Python ve TypeScript SDK'lari bu anahtarlari sessizce temizleyip
istemci tarafinda dogruluyor; **Go SDK'si temizlemiyor**. Bu yuzden sinirlar
iki yere tasindi: prompt metni (modeli yonlendirir) ve `ai.sanitize()`
(sunucuda zorlar). Zorluk alani `minimum/maximum` yerine `enum: [1,2,3]`
kullaniyor - enum destekleniyor.

Ayrica: yeni bir sema ilk istekte bir defalik derleme gecikmesi yasiyor,
sonrasinda 24 saat onbellekte kaliyor. Semalari sabit tutmak lazim.

## Gorsel formatlari (istemci icin baglayici)

Anthropic API'si yalnizca **JPEG, PNG, GIF, WebP** kabul ediyor. **HEIC YOK.**

iOS foto kutuphanesinden HEIC gelebilecegi icin **Flutter istemcisi HEIC'i
JPEG'e cevirmek zorunda**. Sunucu HEIC'i 400 ile reddediyor
(`ai.MediaTypeSupported` tek dogruluk kaynagi).

## Maliyet (cozulmus soru basina)

Kirpilmis gorsel ~800 token girdi, ~2000 token cikti (thinking dahil):

| Model | Soru basi | 150 soru/ay abone |
|---|---|---|
| Opus 5.5 | ~0.043 USD | ~6.4 USD |
| Sonnet 5.5 | ~0.022 USD | ~3.3 USD |
| + Haiku triyaj | +0.0002 USD | ihmal edilebilir |
| **Onbellek %40 isabetle** | **~0.026 / ~0.013 USD** | **~3.9 / ~2.0 USD** |

Ustune Apple/Google %15 (yillik ciro 1M USD altindaysa Small Business programi).
Premium fiyati bu tabanin en az 3-4 kati olmali ve **mutlaka aylik soru limiti**
bulunmali - limitsiz plan acik cek demek.

---

# Urun kararlari

## Cevabi cozumden ONCE sor (en kritik urun detayi)

`POST /v1/attempts/{id}/answer` cagrisi cozum ekranda gosterilmeden once
yapilmali (`asked_before_solution: true`).

**Gerekce:** Sorulmazsa elde yalnizca "ogrenci hangi konuyu SORDU" verisi olur;
"hangi konuda YANILDI" verisi olmaz. Premium ozelligin (eksik analizi) tum
degeri bu ikinci bilgide. Cozumu gordukten sonra girilen cevap dogruluk sinyali
degildir ve `user_topic_stats` gorunumunden disarida kalir.

**Ayrica:** 2. faz urununu satabilmek icin veri 1. gunden toplanmali. Analiz
ekrani v1'de olmasa bile `attempts` kaydi v1'de var - yoksa ekrani actigin gun
elinde gecmis veri olmaz.

## Konu serbest metin degil

Triyaj modeli konuyu `topics` tablosundaki **kapali listeden** slug olarak
secer, serbest metin uretmez.

**Gerekce:** Aksi halde "2. derece denklem" / "ikinci dereceden denklemler" /
"parabol" uc ayri konu olur ve eksik analizi coper.

## Kapsam: matematik, geometri, fizik (2026-11-08)

Acik dersler: **TYT/AYT Matematik, Geometri, Fizik**. Kimya ve biyoloji
taksonomide duruyor ama `subjects.supported = false`; sorulari reddediliyor.

Gerekce: fotograftan cozmenin degeri bu uc derste en yuksek. Kaynaklari
dagitmak yerine once burada iyi olmak.

**Ret, triyajdan SONRA yapiliyor - bilincli bir karar.** Desteklenmeyen dersin
sorusu once dogru etiketleniyor, `attempts`'e ders ve konusuyla yaziliyor,
sonra reddediliyor. Boylece "hangi derse ne kadar talep var" verisi birikiyor
ve bir dersi acma karari tahminle degil olcumle veriliyor:

```sql
select s.name, count(*) from attempts a
  join subjects s on s.id = a.subject_id
 where a.reject_reason = 'unsupported_subject'
 group by s.name order by count(*) desc;
```

Bir dersi acmak tek satir (+ surec yeniden baslatma, taksonomi bellekte):

```sql
update subjects set supported = true where slug = 'tyt_kimya';
```

**Mesaj tonu onemli.** Desteklenmeyen ders ogrencinin DUZELTEBILECEGI bir sey
degil, o yuzden "fotografi tekrar cek" denmiyor; neyin acik oldugu soyleniyor.
Hata kodu da ayri (`unsupported_subject`), istemci bunu farkli bir ekranda
gostermeli. Taksonomide hic olmayan dersler (Turkce, Tarih) de ayni yola
dusuyor - "bu fotografta soru bulamadim" demek yanlis mesaj olurdu.

**Acik kenar durumu:** dersler arasinda duran sorular. Test fotografimiz
(akciger modeli, basinc) triyajda `solunum_sistemi` olarak etiketlendi, oysa
muhakemesi fizik. Boyle bir soru simdi reddedilir. Eval setine bu tur
sinirdaki sorular DAHIL EDILMELI.

## Fiyatlandirma

Tek ucretli plan. Paket cogaltma (Basic/Pro/Plus) tuzagina dusulmeyecek; video
icerik gelince yeni tier acmak yerine ayni plana eklenecek.

- **Ucretsiz:** gunde 3 soru, kayit gerekmez (anonim)
- **Premium:** aylik + yillik (%40 indirimli), gunde 30 / ayda 150 soru

Limitler `plan_limits` tablosunda. Fiyat politikasi degisirse **sadece orasi**
degisir.

---

# Guvenlik modeli

1. **ANTHROPIC_API_KEY sadece sunucu ortam degiskeninde.** Client'a inmez.
2. **Kota sunucuda ve atomik.** `consume_quota()` plani kendisi okur, istemciden
   limit kabul etmez, `users` satirini kilitler (yarisma kosulu yok). Suresi
   gecmis **veya** `plan_expires_at` bos olan premium her yerde free sayilir.
   Entitlement yalnizca RevenueCat webhook'u tarafindan yazilir; client'in
   "ben premium'um" demesi hicbir yerde dikkate alinmaz.
3. **Gun donumu Turkiye saatinde** (`tr_today()`). UTC sunucuda kota gece
   03:00'te sifirlanmaz.
4. **Token iptali bedava.** JWT imzasi dogrulandiktan sonra kullanici
   veritabanindan yuklenir; silinen hesabin gecerli imzali token'i da aninda ise
   yaramaz hale gelir. Maliyeti birincil anahtar uzerinden tek indeksli okuma.
5. **Yetki kontrolu satir duzeyinde.** Ornek: bir kullanici baskasinin
   `attempt` kaydina cevap yazamaz (sorgu `user_id` ile kisitli, 404 doner).
6. **Hiz siniri iki katmanli:** gunluk kota DB'de (kalici, para ile ilgili),
   dakikalik hiz siniri bellekte (`ratelimit`). Bellekteki limiter tek surecte
   calisir; birden fazla replikaya cikildiginda Redis'e tasinmasi gerekir.
7. **Docker imaji `scratch` tabanli** (~16 MB): kabuk yok, paket yonetici yok,
   arac yok. Kacan bir surecin elinde hicbir sey olmaz.
8. **Hatali konfigurasyonla ayaga kalkmaz.** Eksik `JWT_SECRET` veya
   `DATABASE_URL` ile surec baslamayi reddeder.
9. **Postgres public porta cikmaz.** Uretimde yalnizca Dokploy internal
   network'te goruner. `docker-compose.yml` icindeki 5433 eslemesi sadece yerel
   gelistirme icin.

## Yayin oncesi kapatilmasi ZORUNLU acikler

- **App Attest (iOS) / Play Integrity (Android).** `device_id` su an istemci
  tarafindan uretiliyor ve taklit edilebilir; bir script sinirsiz anonim hesap
  acip gunluk bedava kotayi yakabilir. **Gercek istismar vektoru bu.**
- **EXIF temizligi.** Fotograf yuklenmeden once cihazda konum verisi silinmeli.
- **KVKK.** Kullanici kitlesi buyuk oranda 18 yas alti; yurt disi sunucu icin
  acik riza metni gerekiyor. Mimari hazir (veri minimizasyonu, otomatik silme,
  tek bolge) ama hukuki metinler eksik - **avukat gorusu alinmali**, bu konuda
  tahmin yurutulmemeli.
- **Gizlilik politikasi URL'i.** App Store gonderimi icin zorunlu; bu asamada
  bir domain gerekecek (~10 USD/yil).

---

# Cozum akisi (SSE)

`POST /v1/solve` Server-Sent Events dondurur.

```
event: triage    -> {subject, topic, difficulty, question_text}   (~2. saniye)
event: solution  -> {attempt_id, source, solution, quota}         (~20. saniye)
event: error     -> {code, message, reject_reason, supported_names}
```

**Neden akis?** Beklemenin ~11 saniyesi modelin dusunme fazinda geciyor ve
orada akitacak icerik yok (Opus 5.5'te thinking kapatilamaz, varsayilan
olarak bos gelir). Yani token akitmanin kazanci ~6 saniye. Asil kazanc
**triyaji erken gostermek**: ogrenci 2. saniyede "TYT Fizik - Basinc" goruyor,
spinner degil.

**Hata yonetimi ikiye bolundu - dikkat.** Akis basladigi an HTTP 200 yazilmis
olur ve status kodu degistirilemez. Bu yuzden:

| Ne zaman | Nasil |
|---|---|
| Akis BASLAMADAN once dogrulanabilen (kimlik, format, kota, hiz siniri) | normal HTTP kodu (400/401/402/413/429) |
| Hat calisirken olusan (ret, kapsam disi, model hatasi, zaman asimi) | `error` olayi, HTTP 200 govdesinde |

Istemci her iki yolu da ele almak zorunda. Kota kontrolunu bilerek akistan
ONCE yapiyoruz ki duzgun bir 402 donebilelim.

**ResponseWriter'i saran her ara katman `Flush()` delegasyonu yapmali.**
Gomulu bir arayuz yalnizca kendi metodlarini tasir; `statusWriter` bunu
yapmadigi icin SSE tamamen kirilmisti (istek 500 donuyordu). Yeni bir ara
katman eklerken ayni tuzak var.

**Dokploy/Traefik tamponlamamali.** `X-Accel-Buffering: no` gonderiliyor;
ters vekil bunu dikkate almazsa olaylar istemciye birden duser ve akisin tum
anlami kaybolur. Uretime cikarken DOGRULANMALI.

# Mobil uygulama (mobile/)

Flutter. applicationId `com.soruapp` - urun adi belirlenince degisecek.

```
lib/
  main.dart              acilista anonim giris
  config.dart            iOS simulator -> localhost, Android emulator -> 10.0.2.2
  api/
    sse.dart             SAF DART SSE ayristirici (cihazsiz test edilebilir)
    models.dart          sozlesme tipleri, Go json etiketleriyle birebir
    client.dart          giris, solve akisi, cevap kaydi, sikayet
  screens/
    capture_screen.dart  fotograf cekme/secme
    solving_screen.dart  triyaj + cevap sorusu + bekleme
    solution_screen.dart adimlar, LaTeX, geri bildirim
  widgets/math_text.dart `$...$` araliklarini formul olarak basar
```

Dogrudan bagimlilik bes tane: `http`, `http_parser`, `image_picker`,
`flutter_math_fork`, `shared_preferences`.

## Bekleme nasil dolduruluyor (urunun en onemli ekrani)

`solving_screen.dart` su sirayi kuruyor:

1. ~2. saniye: triyaj gelir, ders ve konu gosterilir
2. 2-20. saniye: ogrenciye **"Sen ne isaretledin?"** sorulur
3. Cozum hazir oldugunda ogrenci cevabini vermisse acilir

Ogrenci cevabini dusunurken model zaten calisiyor - 17 saniyelik olu bekleme
dolu bir etkilesime donusuyor. Ustelik bu soru zaten urunun ikinci fazinin
TEK veri kaynagi.

**Cozum, ogrenci cevabini verene kadar GOSTERILMEZ.** Sira onemli degil
(cozum once gelebilir), gosterilmemesi onemli: gosterilseydi cevap bir
dogruluk sinyali olmaktan cikardi.

## Fotograf isleme

`image_picker` cagrisinda `maxWidth/maxHeight: 1092` + `imageQuality: 85`
native tarafta uc isi birden yapiyor:

1. **HEIC -> JPEG** (Anthropic API'si HEIC kabul etmiyor)
2. **Kucultme**: ham fotograf ~4000 token, bu hali ~750 - maliyetin yarisi
3. Yeniden kodlamada EXIF (konum dahil) genelde dusuyor

3. madde **GARANTI DEGIL**; yayin oncesi dogrulanmali, gerekirse acikca
temizlenmeli.

**Kirpma YOK.** Urun tasarimi kirpma iceriyordu ama henuz yapilmadi; hem
dogruluk hem maliyet icin eklenmeli.

# Altyapi

## Yerel gelistirme

```
make env     # .env olusturur, JWT_SECRET uretir
make db      # Postgres'i ayaga kaldirir, migration'lari kosturur
make run     # API'yi yerelde calistirir (localhost:8080)
```

**Domain veya TLS gerekmiyor.** iOS simulatorunden `localhost:8080`, Android
emulatorunden `10.0.2.2:8080`. Domain ihtiyaci ancak gercek bir telefon mobil
veriyle baglandiginda dogar (iOS ATS ve Android duz HTTP'yi engeller); o noktada
DuckDNS gibi ucretsiz bir subdomain + Let's Encrypt yeterli.

Diger: `make psql`, `make logs`, `make reset` (TUM VERI SILINIR), `make vet`,
`make test`, `make up`.

## Dizin yapisi

```
api/
  cmd/api/main.go
  internal/config/      ortam degiskenleri, fail-fast dogrulama
  internal/store/       tum SQL burada
  internal/httpx/       JSON yanit + sabit hata zarfi
  internal/auth/        OIDC dogrulama (oidc.go) + kendi JWT (token.go)
  internal/ratelimit/   bellekte token kovasi
  internal/server/      yonlendirme, ara katmanlar, handler'lar
  internal/solve/       cozum hattinin veri sozlesmesi
db/
  001_init.sql          tablolar
  002_functions.sql     kota fonksiyonlari, gorunumler, plan limitleri
  003_seed_taxonomy.sql 10 ders, 138 konu
```

Migration'lar Postgres ilk acilista alfabetik sirayla kosar. **Yeni migration
eklerken numara sirasi korunmali**; var olan dosya degistirilmemeli (mevcut
veritabanlarinda tekrar kosmaz).

## Hata zarfi

Sabit: `{"error":{"code":"...","message":"..."}}`. Client dallanmayi **code**
uzerinden yapar; `message` degisebilir, `code` degismez. Kodlar
`internal/httpx/httpx.go` icinde sabit olarak tanimli.

## Dokploy'a dagitim

- API: `api/` dizini Dockerfile ile derlenir.
- Postgres: Dokploy'un kendi servisi, public porta cikmaz.
- Gizli degerler Dokploy secret yonetiminde; dosyada veya repoda degil.
- TLS'i Traefik halleder.

### Yedek: atlanmamasi gereken tek kalem

Tek sunucu tek ariza noktasidir - sunucu olurse uygulama **ve veri** birlikte
gider. Gereken: gecelik `pg_dump`, **sunucu disinda** bir obje depolamaya
(R2 / B2), ve **geri yukleme testi**. Yedek, restore edilene kadar yedek degildir.

---

# Durum

## Bitti ve dogrulandi

**Altyapi**
- Sema: 8 tablo, 2 gorunum (`user_topic_stats`, `daily_cost`)
- Taksonomi: 10 ders, 138 konu
- `consume_quota()` - 5 uc durum test edildi
- Docker imaji: 15.9 MB, `scratch` tabanli

**API**
- Auth: Apple/Google OIDC + anonim cihaz, JWKS onbellegi
- Iki katmanli hiz siniri, panik yakalama, zarif kapanma
- Uclar: solve, answer, flag, topics, me, weak-topics

**Cozum hatti (gercek)**
- Triyaj (Haiku 5.5, effort low) -> onbellek (hash + pg_trgm) -> cozucu
  (Opus 5.5, structured output) -> `solutions` + `attempts` yazimi
- Konu etiketi sema `enum`'u ile garanti: liste disi slug uretilemiyor
- Maliyet takibi: `attempts.cost_micro_usd` token sayilarindan hesaplaniyor
- Her hatada kota iadesi; `context.WithoutCancel` ile istemci baglantiyi
  kesse bile iade calisiyor

**Cozum akisi (SSE)**
- triage -> solution/error olaylari, heartbeat, X-Accel-Buffering
- Hata yonetimi ikiye bolundu: akis oncesi HTTP kodu, akis sonrasi olay
- 5 sozlesme testi (Flutter'in tuketecegi kontrat)

**Mobil (Flutter)**
- Saf Dart SSE ayristirici + sozlesme modelleri
- Uc ekran: cekim, cozuluyor (triyaj + cevap sorusu), cozum
- LaTeX render, bozuk LaTeX'te duz metne duser
- 18 test geciyor, `flutter analyze` temiz
- iOS izinleri ve Android debug cleartext ayarlandi

**Testler**
- 7 entegrasyon testi, GERCEK Postgres + `ai.Fake` saglayici, **sifir API
  maliyeti**: tam eslesme onbellegi, yakin eslesme, sekilli soruda yakin
  eslesmenin devre disi olmasi, ret yolunun pahali modele hic gitmemesi,
  cozucu hatasinin yukari tasinmasi, Turkce'ye duyarli normalize
- Uc kez ust uste kosturularak izolasyon dogrulandi
- HTTP uctan uca: 3 cozum (1 fresh + 2 onbellek), kota dolmasi, ogrenci
  cevabi, zayif konu analizi (%66.7), sikayet ucu

**Canli dogrulama (toplam ~0.07 USD)**
- Triyaj bos goruntuyu `unreadable` ile reddetti
- Gercek soru fotografiyla tam hat: konu dogru (`solunum_sistemi`),
  `has_figure=true` dogru, soru metni eksiksiz cikti, cozum 17.5 sn surdu,
  maliyet 0.033 USD (tahmin 0.043 idi)
- **Prompt caching CALISIYOR**: triyaj sistem promptu (138 konu) 6265 token
  olarak cache'e yazildi. `cache_read` icin 5 dakikalik TTL icinde ikinci
  cagri gerekiyor - henuz olculmedi.

**Dogruluk: ACIK SORU**
- Test sorusunda model E dedi; elle yapilan degerlendirme D diyor.
  Anlasmazlik I. yargida: esnek balonda dengede ic basinc dis basinca esit mi?
  Fiziksel olarak gerilmis lastik ic basinci yukseltir (D); idealize edilmis
  gerilimsiz zar yaklasiminda basinclar esitlenir (E). Ikisi de savunulabilir
  bir ders kitabi okumasi.
- **Effort kadrani bu hatayi cozmuyor:** ayni soru `high` effort ile de E
  dondu. Yani `effortFor()` esiklerini yukseltmek bu sinif hatada para
  harcamaktan baska bir ise yaramaz.
- Cevap anahtari olmadan hangi okumanin dogru oldugu kesinlesmiyor. Tek
  ornek zaten olcum degil - **eval seti bu yuzden pazarliksiz.**

## Bitmedi

- [ ] **Uygulama hic CALISTIRILMADI.** Kod `flutter analyze` ile temiz ve 18
      test geciyor, ama Xcode tam kurulu olmadigi ve Android cmdline-tools
      eksik oldugu icin gercek bir ekranda hic acilmadi. Ilk calistirmada
      duzeltme cikmasi normal.
- [ ] **Gercek fotografla akisin uctan uca denenmesi.** Backend akisi ve
      Flutter istemcisi ayri ayri test edildi, birlikte denenmedi.
- [ ] **Traefik SSE tamponlamasi.** Dokploy'a cikarken dogrulanmali.
- [ ] **Kirpma arayuzu.** Hem dogruluk hem maliyet icin onemli.
- [ ] **EXIF temizligi dogrulamasi.** image_picker'in yeniden kodlamasina
      guveniliyor; olculmedi.
- [ ] **Eval seti** (120-150 cikmis soru) ve model/effort karari.
      `effortFor()` eslemesi su an tahmin. Effort kadraninin dogruluk
      hatalarini COZMEDIGI olculdu - esikleri yukseltmek para harcamaktan
      baska ise yaramaz.
- [ ] **Migration araci** (asagiya bak)
- [ ] Obje depolama: fotograf yukleme + saklama suresi sonunda silme
- [ ] RevenueCat webhook'u (`webhook_events` tablosu hazir)
- [ ] App Attest / Play Integrity
- [ ] Sentry + PostHog
- [ ] `retired` otomasyonu: `flagged_count` esigi gecen cozumler elle
      elden geciriliyor

## Gelistirme notlari

**Anahtarsiz calisma.** `ANTHROPIC_API_KEY` bos ise sunucu `ai.Fake`
saglayicisina duser ve yuksek sesle uyarir - tum akis (kota, onbellek, kayit)
API cagrisi yapmadan kosturulabilir. Uretimde kazara olmasi imkansiz:
`config.Load` prod'da anahtari zorunlu kilar.

**Para harcayan testler build etiketi arkasinda.** `go test ./...` bunlari hic
gormez; `go test -tags smoke ./internal/ai/` ile acikca istenmeli.

**MIGRATION ARACI YOK - dikkat.** `db/*.sql` dosyalari yalnizca Postgres'in
ILK acilisinda kosuyor (`docker-entrypoint-initdb.d`). `004_supported_subjects.sql`
mevcut veritabanina ELLE uygulandi. Uretime cikmadan once gercek bir migration
aracina (goose, tern, dbmate) gecilmeli; aksi halde her sema degisikligi elle
uygulama isi cikaracak ve er gec bir ortam geride kalacak.

**Ortam**
- Go 1.27.3, Flutter 3.38.10 (Dart 3.10.9), Docker/OrbStack
- **Xcode tam kurulumu eksik** (sadece Command Line Tools) - iOS derlemesi
  icin App Store'dan ~10 GB, yalnizca kullanici yapabilir
- **Android cmdline-tools eksik** + lisanslar kabul edilmemis
- Bu ikisi uygulamanin calistirilmasini engelliyor; backend'i etkilemiyor

**Dogrudan bagimliliklar**
- Go (3): `pgx`, `golang-jwt`, `anthropic-sdk-go`
- Dart (5): `http`, `http_parser`, `image_picker`, `flutter_math_fork`,
  `shared_preferences`

Dorduncu/altinci eklenmeden once stdlib ile yapilip yapilamayacagi
dusunulmeli.
