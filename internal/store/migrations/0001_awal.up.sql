CREATE TABLE players (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  token_hash   BINARY(32)      NOT NULL,
  display_name VARCHAR(20)     NOT NULL,
  avatar       VARCHAR(20)     NOT NULL,
  rating       INT             NOT NULL DEFAULT 1000,
  matches      INT UNSIGNED    NOT NULL DEFAULT 0,
  wins         INT UNSIGNED    NOT NULL DEFAULT 0,
  created_at   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY players_token_hash (token_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE bots (
  id           INT UNSIGNED NOT NULL AUTO_INCREMENT,
  display_name VARCHAR(20)  NOT NULL,
  avatar       VARCHAR(20)  NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY bots_display_name (display_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE rule_presets (
  slug        VARCHAR(40)      NOT NULL,
  name        VARCHAR(60)      NOT NULL,
  description VARCHAR(255)     NOT NULL,
  sort_order  TINYINT UNSIGNED NOT NULL DEFAULT 0,
  config      JSON             NOT NULL,
  updated_at  DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE rooms (
  id           CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  room_code    CHAR(5)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  mode         ENUM('private','practice') NOT NULL,
  host_id      BIGINT UNSIGNED NOT NULL,
  status       ENUM('open','closed') NOT NULL DEFAULT 'open',
  created_at   DATETIME(3) NOT NULL,
  closed_at    DATETIME(3) NULL,
  PRIMARY KEY (id),
  KEY rooms_room_code (room_code),
  KEY rooms_status (status),
  CONSTRAINT rooms_host_fk FOREIGN KEY (host_id) REFERENCES players (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE matches (
  id           CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  room_id      CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  match_no     INT UNSIGNED NOT NULL,
  status       ENUM('playing','finished','aborted') NOT NULL DEFAULT 'playing',
  rules_config JSON NOT NULL,
  winner_id    BIGINT UNSIGNED NULL COMMENT 'kosong kalau pemenangnya bot',
  win_reason   VARCHAR(20) NULL,
  history      JSON NULL COMMENT 'riwayat langkah, hanya kartu yang pernah dibuka di meja',
  started_at   DATETIME(3) NOT NULL,
  ended_at     DATETIME(3) NULL,
  PRIMARY KEY (id),
  UNIQUE KEY matches_room_no (room_id, match_no),
  KEY matches_status (status),
  KEY matches_winner (winner_id),
  CONSTRAINT matches_room_fk FOREIGN KEY (room_id) REFERENCES rooms (id),
  CONSTRAINT matches_winner_fk FOREIGN KEY (winner_id) REFERENCES players (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE match_players (
  match_id     CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  seat         TINYINT UNSIGNED NOT NULL,
  player_id    BIGINT UNSIGNED NULL COMMENT 'kosong untuk bot',
  display_name VARCHAR(20) NOT NULL,
  final_rank   TINYINT UNSIGNED NULL,
  cards_left   TINYINT UNSIGNED NULL,
  PRIMARY KEY (match_id, seat),
  KEY match_players_player (player_id),
  CONSTRAINT match_players_match_fk FOREIGN KEY (match_id) REFERENCES matches (id) ON DELETE CASCADE,
  CONSTRAINT match_players_player_fk FOREIGN KEY (player_id) REFERENCES players (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
