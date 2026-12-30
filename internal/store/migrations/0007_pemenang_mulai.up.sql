-- Paket "umum" ikut bawaan baru: pemenang mulai duluan di permainan berikutnya.
-- Hanya aturan seed yang belum diubah sendiri.
UPDATE rule_presets
SET config = '{"allow_pairs":true,"flush_run_higher":true,"four_kind":"bomb","min_players":3}'
WHERE slug = 'umum' AND (
  config = CAST('{"allow_pairs":true,"end_mode":"rank_all","flush_run_higher":true,"four_kind":"bomb","min_players":3,"next_starter":"loser"}' AS JSON) OR
  config = CAST('{"allow_pairs":true,"flush_run_higher":true,"four_kind":"bomb","min_players":3,"next_starter":"loser"}' AS JSON)
);
