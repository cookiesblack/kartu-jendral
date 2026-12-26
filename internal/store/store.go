// Package store menyimpan pemain, aturan, room, dan hasil pertandingan di MySQL.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/cookiesblack/kartu-jendral/internal/config"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// ErrNotFound berarti barisnya tidak ada.
var ErrNotFound = errors.New("data tidak ditemukan")

// Store adalah akses ke database.
type Store struct{ db *sql.DB }

// Open menyambung ke MySQL dan memastikan sambungannya hidup.
func Open(ctx context.Context, c config.Config) (*Store, error) {
	mc := mysql.NewConfig()
	mc.Net = "tcp"
	mc.Addr = net.JoinHostPort(c.DBHost, c.DBPort)
	mc.User, mc.Passwd, mc.DBName = c.DBUser, c.DBPassword, c.DBName
	mc.ParseTime = true
	mc.Loc = time.UTC
	mc.Collation = "utf8mb4_0900_ai_ci"
	mc.Params = map[string]string{"time_zone": "'+00:00'"}
	connector, err := mysql.NewConnector(mc)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("tidak bisa menyambung ke MySQL %s: %w", mc.Addr, err)
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// CreatePlayer membuat pemain tamu. Token hanya dikembalikan sekali; yang
// disimpan hanya hash-nya. terms adalah versi ketentuan yang ia setujui.
func (s *Store) CreatePlayer(ctx context.Context, name, avatar, terms string) (room.Player, string, error) {
	token := rand.Text() + rand.Text()
	hash := sha256.Sum256([]byte(token))
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO players (token_hash, display_name, avatar, terms_version, terms_accepted_at)
		 VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP(3))`, hash[:], name, avatar, terms)
	if err != nil {
		return room.Player{}, "", err
	}
	id, err := res.LastInsertId()
	return room.Player{ID: id, Name: name, Avatar: avatar}, token, err
}

// PlayerByToken mencari pemain dari token, atau ErrNotFound.
func (s *Store) PlayerByToken(ctx context.Context, token string) (room.Player, error) {
	hash := sha256.Sum256([]byte(token))
	return s.player(ctx, `token_hash = ?`, hash[:])
}

// PlayerByID mencari pemain dari nomornya, atau ErrNotFound.
func (s *Store) PlayerByID(ctx context.Context, id int64) (room.Player, error) {
	return s.player(ctx, `id = ?`, id)
}

func (s *Store) player(ctx context.Context, where string, arg any) (room.Player, error) {
	var p room.Player
	err := s.db.QueryRowContext(ctx,
		`SELECT id, display_name, avatar FROM players WHERE `+where, arg).Scan(&p.ID, &p.Name, &p.Avatar)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// UpdatePlayer mengganti nama dan avatar.
func (s *Store) UpdatePlayer(ctx context.Context, p room.Player) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE players SET display_name = ?, avatar = ? WHERE id = ?`, p.Name, p.Avatar, p.ID)
	return err
}

// AcceptedTerms membaca versi ketentuan yang terakhir disetujui pemain, atau
// teks kosong kalau belum pernah.
func (s *Store) AcceptedTerms(ctx context.Context, id int64) (string, error) {
	var v sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT terms_version FROM players WHERE id = ?`, id).Scan(&v)
	return v.String, err
}

// AcceptTerms mencatat persetujuan pemain atas satu versi ketentuan.
func (s *Store) AcceptTerms(ctx context.Context, id int64, version string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE players SET terms_version = ?, terms_accepted_at = CURRENT_TIMESTAMP(3) WHERE id = ?`, version, id)
	return err
}

// Preset adalah paket aturan siap pakai.
type Preset struct {
	Slug        string       `json:"slug"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Config      rules.Config `json:"config"`
}

// Presets membaca semua paket aturan. Yang pertama dipakai sebagai bawaan.
// Kolom JSON boleh memuat sebagian pengaturan saja; sisanya memakai bawaan.
func (s *Store) Presets(ctx context.Context) ([]Preset, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT slug, name, description, config FROM rule_presets ORDER BY sort_order, slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Preset
	for rows.Next() {
		p := Preset{Config: rules.DefaultConfig()}
		var raw []byte
		if err := rows.Scan(&p.Slug, &p.Name, &p.Description, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &p.Config); err != nil {
			return nil, fmt.Errorf("aturan %q: %w", p.Slug, err)
		}
		if err := p.Config.Validate(); err != nil {
			return nil, fmt.Errorf("aturan %q: %w", p.Slug, err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Bots membaca nama dan avatar lawan komputer.
func (s *Store) Bots(ctx context.Context) ([]room.Player, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT display_name, avatar FROM bots ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []room.Player
	for rows.Next() {
		var p room.Player
		if err := rows.Scan(&p.Name, &p.Avatar); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AbortUnfinished menutup room dan pertandingan yang tertinggal karena server
// berhenti di tengah permainan. Keadaan meja hanya ada di memori.
func (s *Store) AbortUnfinished(ctx context.Context) error {
	for _, q := range []string{
		`UPDATE matches SET status = 'aborted', ended_at = CURRENT_TIMESTAMP(3) WHERE status = 'playing'`,
		`UPDATE rooms SET status = 'closed', closed_at = CURRENT_TIMESTAMP(3) WHERE status = 'open'`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) roomOpened(ctx context.Context, r room.RoomRecord) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO rooms (id, room_code, mode, host_id, created_at) VALUES (?, ?, ?, ?, ?)`,
		r.ID, r.Code, r.Mode, r.HostID, r.At.UTC())
	return err
}

func (s *Store) roomClosed(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE rooms SET status = 'closed', closed_at = ? WHERE id = ?`, at.UTC(), id)
	return err
}

func (s *Store) matchStarted(ctx context.Context, m room.MatchRecord) error {
	cfg, err := json.Marshal(m.Rules)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO matches (id, room_id, match_no, rules_config, started_at) VALUES (?, ?, ?, ?, ?)`,
			m.ID, m.RoomID, m.No, cfg, m.StartedAt.UTC()); err != nil {
			return err
		}
		for seat, p := range m.Players {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO match_players (match_id, seat, player_id, display_name) VALUES (?, ?, ?, ?)`,
				m.ID, seat, nullID(p.ID), p.Name); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) matchEnded(ctx context.Context, m room.MatchRecord) error {
	if m.Ranks == nil {
		_, err := s.db.ExecContext(ctx,
			`UPDATE matches SET status = 'aborted', ended_at = ? WHERE id = ?`, m.EndedAt.UTC(), m.ID)
		return err
	}
	history, err := json.Marshal(m.History)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var winner any
		people := 0
		for _, p := range m.Players {
			if p.ID != 0 {
				people++
			}
		}
		for seat, p := range m.Players {
			if m.Ranks[seat] == 1 {
				winner = nullID(p.ID)
			}
			if _, err := tx.ExecContext(ctx,
				`UPDATE match_players SET final_rank = ?, cards_left = ? WHERE match_id = ? AND seat = ?`,
				m.Ranks[seat], m.CardsLeft[seat], m.ID, seat); err != nil {
				return err
			}
			// Menang lawan komputer saja tidak dihitung, di room mana pun, supaya
			// papan juara tidak bisa diisi sendirian.
			if p.ID != 0 && people >= 2 {
				if _, err := tx.ExecContext(ctx,
					`UPDATE players SET matches = matches + 1, wins = wins + ? WHERE id = ?`,
					m.Ranks[seat] == 1, p.ID); err != nil {
					return err
				}
			}
		}
		_, err := tx.ExecContext(ctx,
			`UPDATE matches SET status = 'finished', winner_id = ?, win_reason = ?, history = ?, ended_at = ? WHERE id = ?`,
			winner, m.Reason, history, m.EndedAt.UTC(), m.ID)
		return err
	})
}

func (s *Store) tx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
