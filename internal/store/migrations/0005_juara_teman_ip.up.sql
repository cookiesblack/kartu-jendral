-- low_id selalu lebih kecil dari high_id, jadi satu pasang pemain hanya punya
-- satu baris, siapa pun yang meminta duluan.
CREATE TABLE friendships (
  low_id       BIGINT UNSIGNED NOT NULL,
  high_id      BIGINT UNSIGNED NOT NULL,
  requested_by BIGINT UNSIGNED NOT NULL,
  created_at   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  accepted_at  DATETIME(3)     NULL COMMENT 'kosong selama belum dikonfirmasi',
  PRIMARY KEY (low_id, high_id),
  KEY friendships_high (high_id),
  CONSTRAINT friendships_low_fk FOREIGN KEY (low_id) REFERENCES players (id),
  CONSTRAINT friendships_high_fk FOREIGN KEY (high_id) REFERENCES players (id),
  CONSTRAINT friendships_order CHECK (low_id < high_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE player_ips (
  player_id  BIGINT UNSIGNED NOT NULL,
  ip         VARCHAR(45) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  first_seen DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  last_seen  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  times      INT UNSIGNED    NOT NULL DEFAULT 1,
  PRIMARY KEY (player_id, ip),
  KEY player_ips_ip (ip),
  CONSTRAINT player_ips_player_fk FOREIGN KEY (player_id) REFERENCES players (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

ALTER TABLE players ADD KEY players_top (wins DESC, matches, id);

-- Mulai versi ini hanya pertandingan dengan minimal dua orang yang dihitung,
-- jadi angka lama disusun ulang dari catatan pertandingan.
UPDATE players p
LEFT JOIN (
  SELECT mp.player_id, COUNT(*) AS matches, SUM(mp.final_rank = 1) AS wins
  FROM match_players mp
  JOIN matches m ON m.id = mp.match_id AND m.status = 'finished'
  JOIN rooms r ON r.id = m.room_id AND r.mode <> 'practice'
  JOIN (SELECT match_id FROM match_players GROUP BY match_id HAVING COUNT(player_id) >= 2) h ON h.match_id = m.id
  WHERE mp.player_id IS NOT NULL
  GROUP BY mp.player_id
) s ON s.player_id = p.id
SET p.matches = COALESCE(s.matches, 0), p.wins = COALESCE(s.wins, 0), p.updated_at = p.updated_at;
