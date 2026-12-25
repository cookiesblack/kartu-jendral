package store

import (
	"context"
	"encoding/json"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// SeedPresets adalah paket aturan awal.
func SeedPresets() []Preset {
	umum := rules.DefaultConfig()
	umum.MinPlayers = 3
	umum.FourKind = rules.FourBomb
	umum.EndMode = rules.EndRankAll
	umum.NextStarter = rules.StartLoser
	umum.FlushRunHigher = true
	return []Preset{
		{"manado", "Jendral Manado", "Pembuka 3 keriting, empat kartu sama langsung menang.", rules.DefaultConfig()},
		{"umum", "Jendral umum", "Empat kartu sama jadi penggebuk Joker, dan main lanjut sampai semua dapat peringkat.", umum},
	}
}

// Seed mengisi aturan dan bot. Aman dijalankan berulang: baris yang sudah ada
// dibiarkan, kecuali force meminta aturan dikembalikan ke isi awal.
func (s *Store) Seed(ctx context.Context, force bool) error {
	onDuplicate := `slug = slug`
	if force {
		onDuplicate = `name = VALUES(name), description = VALUES(description), sort_order = VALUES(sort_order), config = VALUES(config)`
	}
	for i, p := range SeedPresets() {
		cfg, err := json.Marshal(p.Config)
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO rule_presets (slug, name, description, sort_order, config) VALUES (?, ?, ?, ?, ?)
			 ON DUPLICATE KEY UPDATE `+onDuplicate, p.Slug, p.Name, p.Description, i, cfg); err != nil {
			return err
		}
	}
	for _, b := range room.DefaultBots() {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO bots (display_name, avatar) VALUES (?, ?) ON DUPLICATE KEY UPDATE id = id`,
			b.Name, b.Avatar); err != nil {
			return err
		}
	}
	return nil
}
