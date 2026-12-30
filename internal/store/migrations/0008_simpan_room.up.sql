CREATE TABLE room_states (
  room_id  CHAR(26) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  state    MEDIUMTEXT NOT NULL COMMENT 'keadaan room untuk diteruskan sesudah server menyala lagi, termasuk kartu pemain',
  saved_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (room_id),
  CONSTRAINT room_states_room_fk FOREIGN KEY (room_id) REFERENCES rooms (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
