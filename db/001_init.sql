-- =============================================================================
--  TYT/AYT soru cozucu - temel sema
--  Postgres 14+  |  eklentiler: pgcrypto (uuid), pg_trgm (yakin-kopya cache)
--
--  Tasarim kurallari:
--   1) Client bu veritabanini ASLA dogrudan gormez. Tum erisim Go API uzerinden.
--   2) Postgres'e ozgu olmayan, tasinabilir SQL. Tek eklenti bagimliligi pg_trgm.
--   3) Entitlement (plan) yalnizca RevenueCat webhook'u tarafindan yazilir.
--      Client'in "ben premium'um" demesi hicbir yerde dikkate alinmaz.
-- =============================================================================

create extension if not exists pgcrypto;
create extension if not exists pg_trgm;

-- -----------------------------------------------------------------------------
-- Ders ve konu taksonomisi
--
-- KRITIK: triyaj modeli konuyu SERBEST METIN olarak uretmez; bu tablodaki
-- kapali listeden bir slug secer. Aksi halde "2. derece denklem" / "ikinci
-- dereceden denklemler" / "parabol" uc ayri konu olur ve eksik analizi coper.
-- -----------------------------------------------------------------------------
create table subjects (
    id         smallint primary key,
    slug       text     not null unique,
    name       text     not null,
    exam       text     not null check (exam in ('tyt', 'ayt', 'both')),
    sort_order smallint not null default 0
);

create table topics (
    id         smallint primary key,
    subject_id smallint not null references subjects (id),
    slug       text     not null unique,
    name       text     not null,
    parent_id  smallint references topics (id),
    sort_order smallint not null default 0
);

create index topics_subject_idx on topics (subject_id);

-- -----------------------------------------------------------------------------
-- Kullanicilar
--
-- SIFRE YOK. Sadece Apple Sign In, Google Sign In ve anonim cihaz girisi.
-- Boylece: sifre sifirlama akisi yok, e-posta gonderimi yok, hash yonetimi yok,
-- hesap kurtarma yok. Auth yuzeyinin %80'i bu kararla ortadan kalkiyor.
-- -----------------------------------------------------------------------------
create table users (
    id         uuid        primary key default gen_random_uuid(),
    created_at timestamptz not null default now(),
    last_seen_at timestamptz not null default now(),

    -- kimlik (en az biri dolu olmak zorunda)
    apple_sub  text unique,          -- Apple ID token 'sub' claim
    google_sub text unique,          -- Google ID token 'sub' claim
    device_id  text unique,          -- anonim kullanici; cihaz basina tek hesap
    email      text,                 -- Apple/Google'dan gelirse; opsiyonel

    -- abonelik: SADECE RevenueCat webhook'u yazar
    plan            text not null default 'free' check (plan in ('free', 'premium')),
    plan_expires_at timestamptz,
    rc_app_user_id  text unique,     -- RevenueCat app user id

    -- kisiselleştirme icin
    exam_track text check (exam_track in ('tyt', 'ayt_say', 'ayt_ea', 'ayt_soz', 'ayt_dil')),
    grade      smallint check (grade between 9 and 13),  -- 13 = mezun

    -- cihaz dogrulama (App Attest / Play Integrity)
    attest_key_id text,

    deleted_at timestamptz,

    constraint users_has_identity check (
        apple_sub is not null or google_sub is not null or device_id is not null
    )
);

create index users_plan_idx on users (plan) where deleted_at is null;

-- -----------------------------------------------------------------------------
-- Cozum onbellegi  (maliyeti kiran yer)
--
-- Iki kademeli eslesme:
--   a) text_hash  -> normalize edilmis soru metninin sha256'si, TAM eslesme
--   b) pg_trgm    -> yakin eslesme (OCR varyansi). has_figure=true ise
--                    yakin eslesme KULLANILMAZ; sekilli sorularda metin
--                    benzerligi yanlis pozitif uretir.
-- -----------------------------------------------------------------------------
create table solutions (
    id         uuid        primary key default gen_random_uuid(),
    created_at timestamptz not null default now(),

    text_hash     bytea not null unique,   -- sha256(normalize(question_text))
    question_text text  not null,
    has_figure    boolean not null default false,

    subject_id smallint references subjects (id),
    topic_id   smallint references topics (id),
    difficulty smallint check (difficulty between 1 and 3),

    -- modelin structured output'u; uygulama bunu native komponentlerle basar
    payload jsonb not null,
    answer  text,                          -- 'A'..'E' (hizli karsilastirma icin)

    -- uretim izi
    model  text not null,
    effort text,

    -- kalite / kullanim
    hit_count     integer not null default 0,
    flagged_count integer not null default 0,  -- "bu cozum yanlis" bildirimi
    verified      boolean not null default false,
    retired       boolean not null default false  -- hatali bulundu, artik servis etme
);

create index solutions_trgm_idx  on solutions using gin (question_text gin_trgm_ops);
create index solutions_lookup_idx on solutions (subject_id, has_figure)
    where retired = false;

-- -----------------------------------------------------------------------------
-- Denemeler  (kisiselleştirmenin tum verisi burada)
--
-- URUN NOTU: cozumu GOSTERMEDEN once ogrenciye "sen ne isaretledin?" diye
-- soruyoruz. Bu sayede student_answer/is_correct gercek bir dogruluk sinyali
-- olur. Sormazsak elimizde yalnizca "hangi konuyu SORDU" verisi olur,
-- "hangi konuda YANILDI" verisi olmaz - premium ozelligin tum degeri bu ikinci
-- bilgide. asked_before_solution=false olan satirlar analize dahil edilmez.
-- -----------------------------------------------------------------------------
create table attempts (
    id         uuid        primary key default gen_random_uuid(),
    user_id    uuid        not null references users (id) on delete cascade,
    created_at timestamptz not null default now(),

    solution_id uuid references solutions (id),
    source      text not null check (source in ('fresh', 'cache_exact', 'cache_near')),

    subject_id smallint references subjects (id),
    topic_id   smallint references topics (id),
    difficulty smallint,

    -- ogrencinin kendi cevabi
    student_answer         text check (student_answer is null or student_answer in ('A','B','C','D','E')),
    is_correct             boolean,
    asked_before_solution  boolean not null default false,

    -- operasyonel
    image_path     text,     -- obje depolama anahtari; saklama suresi sonunda null'lanir
    latency_ms     integer,
    cost_micro_usd integer,  -- milyonda bir dolar; maliyet takibi
    status         text not null default 'ok' check (status in ('ok', 'rejected', 'error')),
    reject_reason  text      -- 'not_a_question' | 'multiple_questions' | 'unreadable' ...
);

create index attempts_user_time_idx  on attempts (user_id, created_at desc);
create index attempts_user_topic_idx on attempts (user_id, topic_id)
    where is_correct is not null;
create index attempts_cost_idx on attempts (created_at) where status = 'ok';

-- -----------------------------------------------------------------------------
-- Kota
-- -----------------------------------------------------------------------------
create table plan_limits (
    plan             text     primary key,
    daily_questions  integer  not null,
    monthly_questions integer
);

create table quota_usage (
    user_id uuid    not null references users (id) on delete cascade,
    day     date    not null,
    used    integer not null default 0,
    primary key (user_id, day)
);

-- -----------------------------------------------------------------------------
-- RevenueCat webhook idempotency
-- Ayni olay iki kere gelirse iki kere islenmesin.
-- -----------------------------------------------------------------------------
create table webhook_events (
    id          text        primary key,   -- RevenueCat event id
    received_at timestamptz not null default now(),
    kind        text,
    payload     jsonb       not null
);
