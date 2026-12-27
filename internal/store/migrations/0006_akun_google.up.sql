-- Satu pemain bisa masuk dari beberapa HP, jadi token pindah dari players ke
-- tabel sendiri. Token yang sudah beredar di browser pemain tetap berlaku.
CREATE TABLE sessions (
  token_hash BINARY(32)      NOT NULL,
  player_id  BIGINT UNSIGNED NOT NULL,
  created_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (token_hash),
  KEY sessions_player (player_id),
  CONSTRAINT sessions_player_fk FOREIGN KEY (player_id) REFERENCES players (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT INTO sessions (token_hash, player_id, created_at) SELECT token_hash, id, created_at FROM players;

ALTER TABLE players
  DROP COLUMN token_hash,
  ADD COLUMN google_sub VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NULL COMMENT 'nomor akun Google, kosong untuk tamu' AFTER id,
  ADD UNIQUE KEY players_google_sub (google_sub);
