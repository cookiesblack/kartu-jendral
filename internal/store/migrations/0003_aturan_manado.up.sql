-- Aturan yang masih persis bawaan lama diganti isian kosong atau selisihnya
-- saja, sehingga selalu mengikuti DefaultConfig di kode. Aturan yang sudah
-- diubah sendiri tidak disentuh.
UPDATE rule_presets
SET config = '{}', description = 'Tiga sama, tiga sama + pasangan, dan seri. Empat kartu sama adalah KARTU JENDRAL.'
WHERE slug = 'manado' AND config = CAST('{"min_players":2,"max_players":4,"jokers":2,"joker_order":"red_high","joker_beats":"single","max_hand":18,"opening_card":"3C","opening_must_play":true,"next_starter":"opening_card","suits_matter":false,"suit_order":"CDHS","allow_pairs":true,"allow_triples":true,"allow_runs":true,"run_min":3,"run_with_two":false,"run_longer_beats":false,"flush_run_higher":false,"pass_rule":"free","pass_locks":true,"four_kind":"declare","four_when":"anytime","end_mode":"first_out","turn_seconds":30}' AS JSON);
UPDATE rule_presets
SET config = '{"allow_pairs":true,"end_mode":"rank_all","flush_run_higher":true,"four_kind":"bomb","min_players":3,"next_starter":"loser"}'
WHERE slug = 'umum' AND config = CAST('{"min_players":3,"max_players":4,"jokers":2,"joker_order":"red_high","joker_beats":"single","max_hand":18,"opening_card":"3C","opening_must_play":true,"next_starter":"loser","suits_matter":false,"suit_order":"CDHS","allow_pairs":true,"allow_triples":true,"allow_runs":true,"run_min":3,"run_with_two":false,"run_longer_beats":false,"flush_run_higher":true,"pass_rule":"free","pass_locks":true,"four_kind":"bomb","four_when":"anytime","end_mode":"rank_all","turn_seconds":30}' AS JSON);
