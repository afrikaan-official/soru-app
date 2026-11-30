# Supabase Gecisi Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Go API + kendi Postgres'i, Supabase Free (Postgres + anonim Auth + tek `api` Edge Function, TypeScript) ile degistirmek; davranis aynen korunur, ustune gunluk ucretsiz butce bekcisi ve fatura-cikmaz guvenceleri eklenir.

**Architecture:** Flutter, Supabase Auth'a REST ile anonim giris yapar ve tek bir Edge Function'i (`api`) cagirir. `api` JWT'deki `sub` ile kullaniciyi tanir, Postgres'e `npm:postgres` ile duz SQL atar, Anthropic'i `npm:@anthropic-ai/sdk` ile cagirir ve `/v1/solve`'u SSE ile akitir. Istemci tablolara hic dokunmaz; RLS acik ve politikasiz, `anon`/`authenticated` yetkileri geri alinmis.

**Tech Stack:** Supabase CLI 2.x, Deno 2.x (Edge Runtime), `npm:postgres@3`, `npm:@anthropic-ai/sdk`, `jsr:@std/assert`, Postgres 17 + pg_trgm, Flutter 3.38 (`http` paketi), GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-11-30-supabase-gecis-design.md`

## Global Constraints

- Kod yorumlari Turkce ve **ASCII**; yorum "neden"i anlatir. Prompt metinleri ve kullaniciya giden mesajlar Go'dakiyle birebir ayni kalir.
- Duz SQL, ORM yok, supabase-js ile tablo erisimi yok. DB'ye tek yol: `npm:postgres`.
- Deno tarafinda dogrudan bagimlilik yalnizca `npm:postgres`, `npm:@anthropic-ai/sdk`, `jsr:@std/assert` (test). Flutter'a yeni paket EKLENMEZ.
- Modeller: triyaj `claude-haiku-5-5` (effort `low`), cozucu `claude-opus-5-5`. Fiyatlar (USD/MTok): opus 4.00/20.00/cacheRead 0.20, sonnet 2.00/10.00/0.20, haiku 0.10/0.50/0.01; cache yazimi girdi x1.25.
- Plan limitleri: free gunde 3; premium gunde 30, ayda 150. Gun donumu `Europe/Istanbul`.
- Gunluk ucretsiz butce: `3_300_000` micro-USD, `app_settings` tablosunda.
- Sabitler: yakin eslesme esigi `0.90`, `maxQuestionRunes = 2000`, fotograf ust siniri `6 MiB`, cozum zaman asimi `110 s`, SSE heartbeat `10 s`, hiz siniri kullanici basina `10 solve / 60 s`, sanitize sinirlari: adim 8, celdirici 4, baslik 120, govde 1200, kural 400, why_wrong 400 (rune).
- Hata zarfi `{"error":{"code","message"}}`; kodlar: `bad_request, unauthorized, not_found, quota_exceeded, rate_limited, image_rejected, unsupported_subject, upstream_error, internal_error, payload_too_large` + YENI `free_capacity`.
- Desteklenen medya: `image/jpeg, image/png, image/gif, image/webp`. HEIC reddedilir.
- Bolge: `eu-central-1`; istemci her istekte `x-region: eu-central-1` gonderir.
- Uretimde odeme yontemi yok, plan yukseltme yok (dokumante edilir, kodla zorlanmaz).

## Review Focus

1. **Istemci akis ortasinda baglantiyi keser, sonra cozucu hata verir** -> kota yine iade edilmeli (Task 6, `refund survives client disconnect`).
2. **Ayni kullanicidan kota sinirinda iki eszamanli solve** -> tam olarak biri gecmeli (Task 1, `consume_quota concurrent`).
3. **Anon anahtarli (sub'siz, role=anon) ya da bozuk bir JWT `api`'ye ulasir** -> 401, `users` satiri olusmaz (Task 6, `rejects anon key jwt`).
4. **Butce dolmusken premium kullanici** -> gecer; ucretsiz kullanici kendi kotasi dolmamis olsa da `free_capacity` alir ve kotasi DUSMEZ (Task 1, `budget guard`).
5. **TR gun donumu:** UTC 21:30 (TR 00:30) atilan deneme ertesi TR gunune sayilir - hem kota hem butce (Task 1, `tr day boundary`).

---

## Dosya yapisi

```
supabase/
  config.toml                       anonim giris acik, api: verify_jwt=true
  migrations/
    20261130000001_schema.sql       tablolar (001 + 004 katlanmis, users sadelesmis)
    20261130000002_functions.sql    tr_today, ensure_user, consume_quota(+butce), refund_quota, gorunumler, limitler
    20261130000003_seed_taxonomy.sql  003 birebir
    20261130000004_hardening.sql    RLS + revoke (roller yoksa atla)
  tests/
    harness.ts                      freshDb(): her test icin sifir veritabani
    00_supabase_roles.sql           anon/authenticated rollerini taklit eder
    db_test.ts                      SQL fonksiyon testleri
  functions/
    _shared/
      types.ts        Solution, Step, Distractor, Ref, QuotaInfo, SolveResponse, TriageResult
      normalize.ts    normalizeQuestion, questionHash
      sanitize.ts     truncate, sanitize
      prompts.ts      triageSystem, topicListPrompt, triageSchema, solverSystem, solverSchema
      ai.ts           Provider, AnthropicProvider, Usage, usageFrom, effortFor, mediaTypeSupported
      fake.ts         FakeProvider
      store.ts        tum SQL
      taxonomy.ts     Taxonomy
      pipeline.ts     runPipeline, RejectedError
      http.ts         jsonResponse, errorResponse, kodlar, rejectMessage
      sse.ts          sseStream
      handler.ts      createHandler(deps)
      *_test.ts
    api/index.ts      Deno.serve(createHandler(prodDeps))
scripts/
  quota-check.sql                   gece uyarisi sorgusu
.github/workflows/nightly.yml       yedek + kota uyarisi
mobile/lib/config.dart, mobile/lib/api/auth.dart (yeni), mobile/lib/api/client.dart, mobile/lib/api/models.dart
```

Testler: `TEST_DATABASE_URL` (superuser) ile calisir; `docker compose up -d db` yerel Postgres 17 saglar (initdb mount'u kaldirilir, semayi harness kurar).
Komut: `deno test -A supabase/` (Makefile: `make test`).

---

### Task 1: Sema, SQL fonksiyonlari ve test duzenegi

**Files:**
- Create: `supabase/config.toml`, `supabase/migrations/2026113000000{1..4}_*.sql`, `supabase/tests/harness.ts`, `supabase/tests/00_supabase_roles.sql`, `supabase/tests/db_test.ts`, `deno.json`
- Modify: `docker-compose.yml` (sadece `db`, initdb mount'u yok, `api` servisi silinir), `Makefile` (`test`)

**Interfaces:**
- Produces: `freshDb(): Promise<postgres.Sql>` (yeni bir veritabani yaratir, roller + migration'lari sirayla uygular, `sql.end()` sonrasi siler); SQL: `ensure_user(uuid)`, `consume_quota(uuid) returns table(allowed bool, remaining int, daily_limit int, effective_plan text, reason text)` - reason in `ok | daily_limit | free_capacity | no_user`; `refund_quota(uuid)`; tablolar `app_settings(id bool pk default true check(id), free_daily_budget_micro_usd int not null)`, `request_counts(day date pk, n int not null)`.

Sema farklari (eski `db/`'ye gore): `users.id uuid primary key` (default yok, JWT `sub`; auth.users'a FK YOK - sema duz Postgres'te de kurulabilsin); `apple_sub, google_sub, device_id, email, users_has_identity` kalkar; `subjects.supported` dogrudan tabloda; `attempts_cost_idx` predikatsiz `(created_at)` olur (butce reddedilenlerin triyaj maliyetini de sayar). Hardening: tum public tablolarda `enable row level security`, politika yok; `anon`/`authenticated` varsa tum tablo, gorunum ve fonksiyonlardan `revoke all`; gorunumler `security_invoker = true`.

Butce kurali `consume_quota` icinde, plan okunduktan sonra ve kota dusulmeden once: efektif plan `free` ise ve `tr_today()` gunune ait tum `attempts.cost_micro_usd` toplami `>= free_daily_budget_micro_usd` ise `(false, 0, limit, 'free', 'free_capacity')` don.

- [ ] **Step 1: Test duzenegini ve basarisiz testleri yaz** (`supabase/tests/db_test.ts`)

```ts
Deno.test("free user gets 3 per TR day", async () => {
  const sql = await freshDb(); const u = crypto.randomUUID();
  await sql`select ensure_user(${u})`;
  for (let i = 0; i < 3; i++) assertEquals((await sql`select * from consume_quota(${u})`)[0].allowed, true);
  const [q] = await sql`select * from consume_quota(${u})`;
  assertEquals([q.allowed, q.reason, q.daily_limit], [false, "daily_limit", 3]);
  await sql.end();
});
Deno.test("expired premium counts as free", ...);        // plan=premium, plan_expires_at=now()-1h -> daily_limit 3
Deno.test("refund gives one back, never below 0", ...);
Deno.test("consume_quota concurrent", ...);               // used=2, iki paralel cagri -> allowed sayisi tam 1
Deno.test("budget guard", async () => {
  // attempts'e bugun 3_300_000 micro-USD yaz (status rejected olanlar dahil)
  // free: allowed=false, reason='free_capacity', quota_usage.used DEGISMEDI
  // premium (plan_expires_at = now()+1d): allowed=true, reason='ok'
});
Deno.test("tr day boundary", ...);                        // created_at = TR gunu dunun 23:59 -> bugunun butcesine girmez; TR 00:30 -> girer
Deno.test("anon role cannot read tables", async () => {
  // set role anon; select from users / attempts / user_topic_stats -> permission denied (42501)
});
Deno.test("ensure_user is idempotent", ...);
```

- [ ] **Step 2: Calistir, basarisiz oldugunu gor**
Run: `docker compose up -d db && TEST_DATABASE_URL=postgres://soruapp:devpass@localhost:5433/postgres deno test -A supabase/tests/`
Expected: FAIL (migration dosyalari yok).

- [ ] **Step 3: Migration'lari ve harness'i yaz.** `003_seed_taxonomy.sql` birebir kopyalanir; diger dosyalar yukaridaki farklarla eski `db/`'den uyarlanir, yorumlardaki gerekceler tasinir. Hardening migration'i rolleri `do $$ ... if exists (select from pg_roles where rolname='anon')` ile kosullu uygular.

- [ ] **Step 4: Testleri gecir.** Ayni komut, Expected: tum `db_test.ts` PASS.

- [ ] **Step 5: `supabase db reset` ile yerel Supabase'de de kuruldugunu dogrula** (docker varsa). Expected: hatasiz; `select count(*) from topics` = 138.

- [ ] **Step 6: Commit** - `feat(db): supabase semasi, butce bekcisi ve sertlestirme`

---

### Task 2: Saf yardimcilar - tipler, normalize, sanitize, prompt'lar

**Files:**
- Create: `supabase/functions/_shared/{types,normalize,sanitize,prompts}.ts`, `normalize_test.ts`, `sanitize_test.ts`, `prompts_test.ts`

**Interfaces:**
- Produces: `types.ts` - Go `solve` paketi ve `ai.TriageResult` ile ayni JSON alan adlari (`Solution{answer, steps[{title, body}], rule?, distractors?[{option, why_wrong}]}`, `Ref{id, slug, name}`, `QuotaInfo{remaining, daily_limit}`, `SolveResponse{attempt_id, source, subject?, topic?, difficulty?, solution, quota}`, `TriageResult{is_question, reject_reason, subject_slug, topic_slug, difficulty, question_text, has_figure}`, `TopicOption{subjectSlug, topicSlug, topicName}`); `normalizeQuestion(s: string): string`; `questionHash(n: string): Promise<Uint8Array>` (sha256, `crypto.subtle`); `truncate(s: string, maxRunes: number): string`; `sanitize(s: Solution): Solution`; `triageSystem`, `solverSystem` (Go'dan birebir), `topicListPrompt(t: TopicOption[]): string`, `triageSchema(t: TopicOption[]): object`, `solverSchema: object`.

- [ ] **Step 1: Basarisiz testler**

```ts
assertEquals(normalizeQuestion("IŞIK  İçin\n\tSoru"), "ışık için soru");
assertEquals(normalizeQuestion("a".repeat(2500)).length, 2000);
assertEquals(truncate("ğüşiöç".repeat(10), 5), "ğüşiö...");    // rune'a gore, gecerli UTF-8
assertEquals(sanitize({answer:"A", steps: Array(12).fill({title:"t", body:"b"})}).steps.length, 8);
// prompts_test: triageSchema ve solverSchema icinde hicbir derinlikte
// minimum|maximum|multipleOf|minLength|maxLength|minItems|maxItems anahtari yok;
// her "type":"object" dugumunde additionalProperties === false;
// triageSchema.properties.topic_slug.enum[0] === "" ve verilen tum slug'lar enum'da.
assertEquals(toHex(await questionHash("abc")), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
```

- [ ] **Step 2:** `deno test -A supabase/functions/_shared/` -> FAIL (moduller yok).
- [ ] **Step 3:** Uygula. `truncate` `Array.from(s)` ile kod noktasi sayar; Turkce kucultme Go'daki gibi once `İ->i`, `I->ı` degistirip sonra `toLowerCase()`; bosluk birlestirme `split(/\s+/).filter(Boolean).join(" ")`.
- [ ] **Step 4:** Ayni komut -> PASS.
- [ ] **Step 5: Commit** - `feat(edge): saf yardimcilar ve prompt'lar`

---

### Task 3: AI saglayicisi

**Files:**
- Create: `supabase/functions/_shared/{ai,fake}.ts`, `ai_test.ts`, `ai_live_test.ts`

**Interfaces:**
- Consumes: Task 2 tipleri ve prompt'lari.
- Produces:
  - `interface Usage { model: string; inputTokens: number; outputTokens: number; cacheReadTokens: number; cacheWriteTokens: number; microUsd: number }`, `addUsage(a, b): Usage`
  - `interface Image { mediaType: string; base64: string }`
  - `interface Provider { triage(img: Image, topics: TopicOption[], signal: AbortSignal): Promise<{result: TriageResult; usage: Usage}>; solve(img: Image, t: TriageResult, signal: AbortSignal): Promise<{solution: Solution; usage: Usage}> }`
  - `class RefusedError extends Error`, `mediaTypeSupported(ct: string): boolean`, `usageFrom(model, apiUsage): Usage`, `effortFor(d: number): "low"|"medium"|"high"`
  - `class AnthropicProvider implements Provider` (`new AnthropicProvider(apiKey)`), `class FakeProvider implements Provider` - alanlar `triageOut?, solveOut?, triageErr?, solveErr?, triageCalls, solveCalls`; varsayilan usage'lar Go'daki gibi (triyaj 210, cozucu 43600 micro-USD).

Istek govdeleri Go'dakiyle ayni: triyaj `max_tokens 4000`, sistem promptu `cache_control: {type:"ephemeral"}`, `output_config: {effort:"low", format:{type:"json_schema", schema}}`; cozucu `max_tokens 16000`, `effort: effortFor(difficulty)`, triyaj konusu baglayici olmayan metin blogu olarak eklenir. `stop_reason === "refusal"` -> `RefusedError`; `"max_tokens"` -> hata; bos `answer` veya bos `steps` -> hata; donen cozum `sanitize`'dan gecer. SDK'nin tip adlari surumden surume degisebilir; alan adlari API'ninkiyle ayni olmali.

- [ ] **Step 1: Basarisiz testler** (`ai_test.ts`)

```ts
assertEquals(usageFrom("claude-opus-5-5", {input_tokens:1000, output_tokens:0, cache_read_input_tokens:0, cache_creation_input_tokens:0}).microUsd, 4000);
assertEquals(usageFrom("claude-opus-5-5", {input_tokens:0, output_tokens:0, cache_read_input_tokens:0, cache_creation_input_tokens:1000}).microUsd, 5000);
assertEquals(usageFrom("bilinmeyen", {input_tokens:999, output_tokens:1, cache_read_input_tokens:0, cache_creation_input_tokens:0}).microUsd, 0);
assertEquals([effortFor(1), effortFor(2), effortFor(3), effortFor(0)], ["low","medium","high","medium"]);
assertEquals(mediaTypeSupported("image/HEIC"), false);
assertEquals(mediaTypeSupported("image/jpeg; charset=x"), true);
```

- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS.
- [ ] **Step 5: Canli duman testi** `ai_live_test.ts`: `ANTHROPIC_API_KEY` ve `SMOKE_QUESTION_IMAGE` yoksa `ignore: true`. Elle: `SMOKE_QUESTION_IMAGE=testdata/soru.png deno test -A supabase/functions/_shared/ai_live_test.ts` -> triyaj `is_question=true`, cozum `answer` A-E. (~0.04 USD; plan yurutulurken CALISTIRILMAZ, Kaan'a birakilir.)
- [ ] **Step 6: Commit** - `feat(edge): anthropic saglayicisi ve sahtesi`

---

### Task 4: Store (tum SQL)

**Files:**
- Create: `supabase/functions/_shared/store.ts`, `store_test.ts`

**Interfaces:**
- Consumes: `freshDb()` (Task 1).
- Produces: `class Store(sql: postgres.Sql)` metodlari:
  `ensureUser(id)`, `getUser(id): Promise<User|null>` (`User{id, plan, plan_expires_at, created_at}` - effektif plan hesaplanmis olarak `plan`), `consumeQuota(id): Promise<{allowed, remaining, dailyLimit, effectivePlan, reason}>`, `refundQuota(id)`, `recentSolveCount(id, seconds): Promise<number>`, `listTopics(): Promise<Topic[]>` (Go `store.Topic` alanlari), `weakestTopics(id, minAttempts, limit)`, `createAttempt(a: NewAttempt): Promise<string>`, `setStudentAnswer(attemptId, userId, answer, askedBefore): Promise<boolean|null>` (bulunamazsa `NotFoundError`), `findSolutionByHash(hash)`, `findSolutionNear(text, subjectId|null, threshold)`, `insertSolution(n): Promise<string>`, `bumpSolutionHit(id)`, `flagSolutionByAttempt(attemptId, userId)` (bulunamazsa `NotFoundError`), `countRequest()` (`request_counts` bugune UPSERT +1).
  Bulunamayan cache sorgulari `null` doner. SQL metinleri Go `store` paketinden aynen tasinir (yorumlar dahil); `bytea` icin `Uint8Array`.

- [ ] **Step 1: Basarisiz testler**

```ts
Deno.test("answer on someone else's attempt -> NotFoundError", ...);
Deno.test("flag on someone else's attempt -> NotFoundError", ...);
Deno.test("answer without solution keeps answer, is_correct null", ...);
Deno.test("insertSolution conflict returns existing id", ...);
Deno.test("near match ignores has_figure rows and retired rows", ...);
Deno.test("recentSolveCount counts only last N seconds for that user", ...);
Deno.test("countRequest increments today's row", ...);
Deno.test("weakestTopics excludes asked_before_solution=false and < minAttempts", ...);
```

- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS (`deno test -A supabase/functions/_shared/store_test.ts`).
- [ ] **Step 5: Commit** - `feat(edge): store`

---

### Task 5: Taksonomi ve cozum hatti

**Files:**
- Create: `supabase/functions/_shared/{taxonomy,pipeline}.ts`, `pipeline_test.ts`

**Interfaces:**
- Consumes: `Store` (Task 4), `Provider`/`FakeProvider` (Task 3), `normalizeQuestion/questionHash` (Task 2).
- Produces:
  - `class Taxonomy { static load(store): Promise<Taxonomy>; options(): TopicOption[]; supported(subjectSlug): boolean; supportedNames(): string[]; resolve(subjectSlug, topicSlug): {subjectId, topicId, subjectRef, topicRef} }`; modul duzeyinde `getTaxonomy(store)` worker basina bir kez yukler.
  - `class RejectedError extends Error { reason: string; subject?: Ref; supportedNames?: string[] }`
  - `interface TriageInfo { subject?: Ref; topic?: Ref; difficulty?: number; question_text: string }`
  - `runPipeline(deps: {store, provider, taxonomy}, userId: string, img: Image, onTriage: (t: TriageInfo) => void, signal: AbortSignal): Promise<PipelineResult>` - `PipelineResult{attemptId, source, subject?, topic?, difficulty, solution, usage}`
  Akis, sira ve yorumlar Go `pipeline.Run` ile ayni (ret kayitlari, iki kapidan sonra onTriage, tam -> yakin (sekilsiz) -> cozucu, onbellek hatasi istegi oldurmez).

- [ ] **Step 1: Basarisiz testler** - Go `pipeline_test.go`'daki 7 vakanin karsiliklari + 1 yeni:

```ts
"exact cache hit does not call solver"            // ikinci ayni soru: solveCalls 1 kalir, source cache_exact
"near cache hit for OCR variance"                 // tek harf farki, source cache_near
"figure question never near-matches"              // has_figure=true -> solveCalls 2
"not a question is rejected, solver never called" // RejectedError reason, attempt status rejected
"unsupported subject recorded with subject then rejected" // tyt_kimya -> attempts.subject_id dolu, reason unsupported_subject, onTriage cagrilmadi
"solver error propagates"
"turkish normalize hits cache"                    // "IŞIK" ve "ışık" ayni hash
"attempt cost recorded"                           // fresh: 210+43600, cache: 210
```

- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS.
- [ ] **Step 5: Commit** - `feat(edge): cozum hatti`

---

### Task 6: HTTP katmani, SSE ve `api` fonksiyonu

**Files:**
- Create: `supabase/functions/_shared/{http,sse,handler}.ts`, `handler_test.ts`, `supabase/functions/api/index.ts`

**Interfaces:**
- Consumes: Task 3-5.
- Produces: `createHandler(deps: {store: Store; provider: Provider; taxonomy: () => Promise<Taxonomy>; heartbeatMs?: number; timeoutMs?: number; now?: () => number}): (req: Request) => Promise<Response>`.
  Yol `/api` onekinden arindirilir; rotalar `POST /v1/solve`, `GET /v1/me`, `GET /v1/topics`, `GET /v1/me/weak-topics`, `POST /v1/attempts/:id/answer`, `POST /v1/attempts/:id/flag`; digerleri 404 `not_found`.
  Kimlik: `Authorization: Bearer <jwt>` payload'i base64url cozulur (imzayi gateway dogruladi, `verify_jwt=true`); `role !== "authenticated"` veya `sub` UUID degilse 401 `unauthorized`. Gecerliyse `ensureUser(sub)` + `countRequest()`.
  `/v1/solve` sirasi: multipart `image` (yok -> 400; tip desteklenmiyorsa 400 "Desteklenen formatlar: JPEG, PNG, WebP, GIF."; > 6 MiB -> 413) -> hiz siniri (`recentSolveCount(id, 60) >= 10` -> 429) -> `consumeQuota` (`daily_limit` -> 402 `quota_exceeded` + `quota`; `free_capacity` -> 402 `free_capacity`, mesaj "Bugunluk ucretsiz kontenjan doldu, yarin sifirlaniyor.") -> SSE.
  SSE: `text/event-stream; charset=utf-8`, `Cache-Control: no-cache, no-transform`, `X-Accel-Buffering: no`; olaylar `triage`, `solution` (`SolveResponse`), `error` (`{code, message, reject_reason?, supported_names?}`); `heartbeatMs` (vars. 10000) aralikla `: ping`; `timeoutMs` (vars. 110000) -> `upstream_error` "Cozum cok uzun surdu. Tekrar dene.". Hata -> `refundQuota` (istek iptalinden BAGIMSIZ; hat `req.signal`'a bagli degil, kendi timeout sinyaline bagli). Ret mesajlari Go `rejectMessage` ile birebir. `index.ts`: `Deno.serve(createHandler({store: new Store(postgres(Deno.env.get("SUPABASE_DB_URL"), {prepare: false})), provider: new AnthropicProvider(Deno.env.get("ANTHROPIC_API_KEY")), taxonomy: ...}))`; `ANTHROPIC_API_KEY` yoksa `FakeProvider` + yuksek sesli uyari, ancak `SUPABASE_URL` yerel degilse (127.0.0.1/localhost/kong) baslamayi reddet.

- [ ] **Step 1: Basarisiz testler** (gercek DB + FakeProvider, `handler(new Request(...))` ile)

```ts
"solve streams triage then solution"                    // olay adlari sirasi ["triage","solution"], quota.remaining 2
"quota exceeded -> 402 quota_exceeded before stream"
"free capacity -> 402 free_capacity, quota not consumed"
"premium bypasses free capacity"
"rate limit -> 429 after 10 solves in 60s"
"heic -> 400, quota untouched"
"image over 6 MiB -> 413"
"rejected photo -> error event image_rejected, quota refunded"
"unsupported subject -> error event unsupported_subject with supported_names"
"solver error -> error event, quota refunded"
"refund survives client disconnect"                      // triage olayini oku, body reader'i cancel et, solveErr ile; sonra quota_usage.used == 0
"timeout -> upstream_error"                              // timeoutMs: 50, saglayici bekletir
"heartbeat comment sent"                                 // heartbeatMs: 10, yavas saglayici -> ": ping"
"rejects anon key jwt"                                   // role=anon, sub yok -> 401, users bos
"rejects malformed bearer" -> 401
"answer/flag on other user's attempt -> 404"
"answer returns is_correct"
"weak-topics returns sorted stats"
"every authenticated request counts once"                // request_counts.n artar
"unknown route -> 404 not_found envelope"
```

- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS (`deno test -A supabase/`).
- [ ] **Step 5: Yerel uctan uca** (docker varsa): `supabase start && supabase functions serve api`; anonim token al (`curl -X POST $URL/auth/v1/signup -H "apikey: $ANON" -d '{}'`), `curl -N -F image=@testdata/soru.png -H "Authorization: Bearer $TOKEN" $URL/functions/v1/api/v1/solve` -> `ANTHROPIC_API_KEY` bos iken sahte saglayiciyla `event: triage` ve `event: solution` akar.
- [ ] **Step 6: Commit** - `feat(edge): api fonksiyonu ve SSE`

---

### Task 7: Flutter istemcisi - Supabase anonim giris

**Files:**
- Create: `mobile/lib/api/auth.dart`, `mobile/test/auth_test.dart`
- Modify: `mobile/lib/config.dart`, `mobile/lib/api/client.dart`, `mobile/lib/api/models.dart` (`ErrorCodes.freeCapacity = 'free_capacity'`), kotayi gosteren ekran (`quota_exceeded` dalinin yanina `free_capacity` mesaji), `mobile/lib/main.dart`

**Interfaces:**
- Produces:
  - `config.dart`: `String supabaseUrl()` (`--dart-define=SUPABASE_URL`, yoksa Android `http://10.0.2.2:54321`, diger `http://127.0.0.1:54321`), `String supabaseAnonKey()` (`--dart-define=SUPABASE_ANON_KEY`), `String apiBaseUrl() => '${supabaseUrl()}/functions/v1/api'`, `const region = 'eu-central-1'`.
  - `class SupabaseAuth { SupabaseAuth({required String url, required String anonKey, http.Client? client, DateTime Function()? now}); Future<String> accessToken(); Future<void> invalidate(); }` - `accessToken()`: kayitli token `expires_at - 60 s` sonrasina kadar gecerliyse ag cagrisi YOK; suresi dolmussa `POST /auth/v1/token?grant_type=refresh_token`; yenileme 4xx ise ya da hic token yoksa `POST /auth/v1/signup` govde `{}`. Her istekte `apikey` basligi. `access_token`, `refresh_token`, `expires_at` `shared_preferences`'ta.
  - `SoruappApi(baseUrl, auth)`: tum cagrilar `Authorization: Bearer ${await auth.accessToken()}` ve `x-region: eu-central-1` gonderir; 401 gelirse bir kez `invalidate()` + tekrar dener. Yollar ayni (`$baseUrl/v1/...`). Eski `device_id`/`/v1/auth/device` kodu ve acilistaki `/v1/me` kontrolu silinir.

- [ ] **Step 1: Basarisiz testler** (`package:http/testing.dart` `MockClient` - `http` paketinin parcasi, yeni bagimlilik degil)

```dart
test('ilk acilista anonim signup yapar ve saklar', ...);           // tek istek: POST /auth/v1/signup, apikey basligi var
test('gecerli token varken ag cagrisi yok', ...);                    // istek sayisi 0
test('suresi dolunca refresh eder', ...);                            // grant_type=refresh_token
test('refresh 400 donerse yeni signup', ...);
test('api 401 donerse bir kez yenileyip tekrar dener', ...);
test('free_capacity hata kodu cozulur', ...);                        // ApiError.fromJson -> code == ErrorCodes.freeCapacity
```

- [ ] **Step 2:** `cd mobile && flutter test` -> FAIL.
- [ ] **Step 3:** Uygula. **Step 4:** `flutter test` -> tum testler (eski 18 + yeniler) PASS; `flutter analyze` temiz.
- [ ] **Step 5: Commit** - `feat(mobile): supabase anonim giris`

Not: bu ortamda Flutter SDK yoksa adimlar Kaan'in makinesinde calistirilir; plan yurutucusu bunu acikca raporlar, "gecti" demez.

---

### Task 8: Gece isi - yedek ve kota uyarisi

**Files:**
- Create: `.github/workflows/nightly.yml`, `scripts/quota-check.sql`, `supabase/tests/quota_check_test.ts`

**Interfaces:**
- Produces: `scripts/quota-check.sql` tek satir doner: `requests_this_month bigint, db_bytes bigint, over boolean`; `over` = ay basindan (TR) beri `request_counts.n` toplami `> 250000` VEYA `pg_database_size(current_database()) > 262144000` (250 MB). Workflow: `schedule: cron "17 1 * * *"` (UTC; TR 04:17) + `workflow_dispatch`; adimlar: `pg_dump "$SUPABASE_DB_URL" --no-owner --no-privileges | gpg --batch --symmetric --cipher-algo AES256 --passphrase "$BACKUP_PASSPHRASE" > backup.sql.gpg`, `actions/upload-artifact` (`retention-days: 30`), sonra `psql -tA -f scripts/quota-check.sql` -> `over` true ise `exit 1`. Sirlar: `SUPABASE_DB_URL`, `BACKUP_PASSPHRASE`. Postgres istemci surumu sunucuyla uyumlu (17) kurulur.

- [ ] **Step 1: Basarisiz test** (`quota_check_test.ts`): bos DB -> `over=false`; `request_counts`'a bu ay 250001 -> `over=true`; gecen ayin satirlari sayilmaz.
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS.
- [ ] **Step 5:** `actionlint .github/workflows/nightly.yml` (kurulabiliyorsa) -> hata yok. Geri yukleme komutu README'ye: `gpg -d backup.sql.gpg | psql "$HEDEF_DB_URL"`.
- [ ] **Step 6: Commit** - `ops: gece yedegi ve kota uyarisi`

---

### Task 9: Go'nun kaldirilmasi ve belgeler

**Files:**
- Delete: `api/`, `db/`, `scripts/dev-env.sh`
- Modify: `Makefile`, `.env.example`, `.gitignore` (`supabase/.temp`, `supabase/.branches`), `README.md`, `CLAUDE.md`

**Interfaces:** yok.

- [ ] **Step 1: On kosul** - `deno test -A supabase/` tamamen PASS ve Task 6 Step 5'in yerel uctan uca akisi en az bir kez gorulmus olmali; degilse bu task BEKLER.
- [ ] **Step 2:** Sil ve guncelle. Makefile hedefleri: `db` (test Postgres'i), `test`, `start` (`supabase start`), `serve` (`supabase functions serve api`), `deploy` (`supabase db push && supabase functions deploy api`). `.env.example`: `ANTHROPIC_API_KEY`, `TEST_DATABASE_URL`. README: yerel gelistirme, "Yayina alma" (Frankfurt'ta proje, anonim girisi ac, `supabase secrets set ANTHROPIC_API_KEY=...`, GitHub sirlari, odeme yontemi EKLEMEME uyarisi, Anthropic'te otomatik yukleme KAPALI). CLAUDE.md: Mimari kararlar 1 ve 3'e "2026-11-30: Supabase'e gecildi" notu ve gerekce; Guvenlik modeli maddeleri 6-9 yeni duruma gore; "Cozum akisi" ve "Mobil" bolumlerinde adres/auth; "Durum" guncellenir (migration araci kapandi, Dokploy/Traefik maddesi kalkti, butce bekcisi eklendi, ortam bolumune Android derlemesinin calistigi notu).
- [ ] **Step 3:** `grep -rn "Dokploy\|go test\|/v1/auth/device" --exclude-dir=.git .` -> yalnizca CLAUDE.md'deki tarihsel notlar.
- [ ] **Step 4:** `deno test -A supabase/` -> PASS.
- [ ] **Step 5: Commit** - `chore: go backend kaldirildi, belgeler guncellendi`
