-- Kembali ke satu token per pemain: yang dipertahankan token paling lama.
-- Pemain tanpa token diberi hash acak, jadi ia tidak bisa masuk lagi.
ALTER TABLE players ADD COLUMN token_hash BINARY(32) NULL AFTER id;

UPDATE players p SET
  p.token_hash = COALESCE(
    (SELECT s.token_hash FROM sessions s WHERE s.player_id = p.id ORDER BY s.created_at, s.token_hash LIMIT 1),
    RANDOM_BYTES(32)),
  p.updated_at = p.updated_at;

ALTER TABLE players
  MODIFY COLUMN token_hash BINARY(32) NOT NULL,
  ADD UNIQUE KEY players_token_hash (token_hash),
  DROP COLUMN google_sub;

DROP TABLE sessions;
