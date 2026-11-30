-- =============================================================================
--  Kota ve analiz fonksiyonlari
-- =============================================================================

-- Gun donumu Turkiye saatine gore olmali. Aksi halde UTC sunucuda kota
-- gece 03:00'te sifirlanir ve ogrenci icin anlamsiz davranir.
create or replace function tr_today() returns date
    language sql stable
as $$
    select (now() at time zone 'Europe/Istanbul')::date
$$;

-- -----------------------------------------------------------------------------
-- consume_quota: ATOMIK kota dusumu.
--
-- Limit client'tan GELMEZ; fonksiyon plani kendisi okur. Suresi gecmis premium
-- otomatik free sayilir. users satiri kilitlendigi icin ayni kullanicinin es
-- zamanli istekleri siraya girer - yarisma kosulu ile cift harcama olmaz.
-- -----------------------------------------------------------------------------
create or replace function consume_quota(p_user_id uuid)
returns table (allowed boolean, remaining integer, daily_limit integer, effective_plan text)
    language plpgsql
as $$
declare
    v_plan    text;
    v_expires timestamptz;
    v_limit   integer;
    v_used    integer;
    v_day     date := tr_today();
begin
    select u.plan, u.plan_expires_at
      into v_plan, v_expires
      from users u
     where u.id = p_user_id and u.deleted_at is null
       for update;

    if not found then
        return query select false, 0, 0, 'none'::text;
        return;
    end if;

    if v_plan = 'premium' and (v_expires is null or v_expires <= now()) then
        v_plan := 'free';
    end if;

    select pl.daily_questions into v_limit from plan_limits pl where pl.plan = v_plan;
    v_limit := coalesce(v_limit, 0);

    insert into quota_usage (user_id, day, used)
         values (p_user_id, v_day, 0)
    on conflict (user_id, day) do nothing;

    select q.used into v_used
      from quota_usage q
     where q.user_id = p_user_id and q.day = v_day;

    if v_used >= v_limit then
        return query select false, 0, v_limit, v_plan;
        return;
    end if;

    update quota_usage set used = used + 1
     where user_id = p_user_id and day = v_day;

    return query select true, v_limit - v_used - 1, v_limit, v_plan;
end;
$$;

-- Bizim hatamizda (model hatasi, timeout) kotayi geri ver.
create or replace function refund_quota(p_user_id uuid) returns void
    language sql
as $$
    update quota_usage
       set used = greatest(used - 1, 0)
     where user_id = p_user_id and day = tr_today();
$$;

-- -----------------------------------------------------------------------------
-- user_topic_stats: premium "eksik analizi" ozelliginin temeli.
--
-- asked_before_solution = true filtresi kritik: cozumu gordukten sonra
-- girilen cevap dogruluk sinyali degildir, analizi kirletir.
-- -----------------------------------------------------------------------------
create or replace view user_topic_stats as
select a.user_id,
       a.topic_id,
       t.subject_id,
       count(*)                                     as total,
       count(*) filter (where a.is_correct)         as correct,
       round(100.0 * count(*) filter (where a.is_correct) / count(*), 1) as success_pct,
       max(a.created_at)                            as last_attempt_at
  from attempts a
  join topics t on t.id = a.topic_id
 where a.is_correct is not null
   and a.asked_before_solution = true
   and a.status = 'ok'
 group by a.user_id, a.topic_id, t.subject_id;

-- -----------------------------------------------------------------------------
-- Gunluk maliyet ozeti (operasyon takibi)
-- -----------------------------------------------------------------------------
create or replace view daily_cost as
select (created_at at time zone 'Europe/Istanbul')::date as day,
       count(*)                                          as attempts,
       count(*) filter (where source = 'fresh')           as fresh,
       count(*) filter (where source <> 'fresh')          as cached,
       round(100.0 * count(*) filter (where source <> 'fresh') / nullif(count(*), 0), 1) as cache_hit_pct,
       sum(cost_micro_usd) / 1e6                          as usd
  from attempts
 where status = 'ok'
 group by 1
 order by 1 desc;

-- -----------------------------------------------------------------------------
-- Plan limitleri. Fiyat politikasi degisirse SADECE burasi degisir.
-- -----------------------------------------------------------------------------
insert into plan_limits (plan, daily_questions, monthly_questions) values
    ('free',     3,   null),
    ('premium', 30,   150)
on conflict (plan) do update
    set daily_questions   = excluded.daily_questions,
        monthly_questions = excluded.monthly_questions;
