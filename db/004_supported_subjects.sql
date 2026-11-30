-- =============================================================================
--  Desteklenen dersler
--
--  Baslangic kapsami: matematik, geometri, fizik. Kimya ve biyoloji
--  taksonomide KALIR ama cozulmez.
--
--  Neden silmiyoruz da isaretliyoruz: triyaj bu sorulari yine dogru
--  etiketliyor ve attempts'e yaziliyor. Boylece "hangi derse ne kadar talep
--  var" verisi birikiyor ve bir dersi acma karari tahminle degil olcumle
--  veriliyor. Desteklenmeyen dersin sorusu reddedilir, ama once sayilir.
--
--  Bir dersi acmak icin tek satir yeter:
--    update subjects set supported = true where slug = 'tyt_kimya';
--  (API surecinin yeniden baslatilmasi gerekir - taksonomi bellekte tutuluyor)
-- =============================================================================

alter table subjects
    add column if not exists supported boolean not null default true;

update subjects set supported = false
 where slug in ('tyt_kimya', 'tyt_biyoloji', 'ayt_kimya', 'ayt_biyoloji');

update subjects set supported = true
 where slug in ('tyt_matematik', 'tyt_geometri', 'tyt_fizik',
                'ayt_matematik', 'ayt_geometri', 'ayt_fizik');
