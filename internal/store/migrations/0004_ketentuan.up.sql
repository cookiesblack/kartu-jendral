ALTER TABLE players
  ADD COLUMN terms_version VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NULL COMMENT 'versi ketentuan yang terakhir disetujui' AFTER avatar,
  ADD COLUMN terms_accepted_at DATETIME(3) NULL AFTER terms_version;
