package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

// SeenIP mencatat alamat yang dipakai pemain: satu baris per pasangan pemain
// dan alamat, dengan waktu pertama, waktu terakhir, dan berapa kali.
func (s *Store) SeenIP(ctx context.Context, id int64, ip string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO player_ips (player_id, ip) VALUES (?, ?)
		 ON DUPLICATE KEY UPDATE last_seen = CURRENT_TIMESTAMP(3), times = times + 1`, id, ip)
	return err
}

// Record adalah catatan menang seorang pemain. Yang dihitung hanya
// pertandingan dengan minimal dua orang.
type Record struct {
	room.Player
	Wins, Matches int
}

// Top membaca pemain dengan kemenangan terbanyak. Kalau sama, yang mainnya
// lebih sedikit di atas. members membatasinya ke pemain yang masuk dengan
// Google.
func (s *Store) Top(ctx context.Context, limit int, members bool) ([]Record, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, display_name, avatar, google_sub IS NOT NULL, wins, matches FROM players
		 WHERE wins > 0 AND (google_sub IS NOT NULL OR NOT ?) ORDER BY wins DESC, matches, id LIMIT ?`, members, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.ID, &r.Name, &r.Avatar, &r.Member, &r.Wins, &r.Matches); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Link adalah hubungan pertemanan dilihat dari satu pemain.
type Link struct {
	room.Player
	Accepted bool
	Mine     bool // permintaannya dari pemain itu sendiri
}

// MaxLinks membatasi teman dan permintaan terkirim per pemain.
const MaxLinks = 200

// ErrTooManyLinks berarti daftar teman dan permintaan pemain sudah penuh.
var ErrTooManyLinks = errors.New("daftar teman penuh")

// Links membaca semua teman dan permintaan pertemanan pemain, urut nama.
func (s *Store) Links(ctx context.Context, id int64) ([]Link, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.display_name, p.avatar, p.google_sub IS NOT NULL, f.accepted_at IS NOT NULL, f.requested_by = ?
		 FROM (
		   SELECT high_id AS other, accepted_at, requested_by FROM friendships WHERE low_id = ?
		   UNION ALL
		   SELECT low_id, accepted_at, requested_by FROM friendships WHERE high_id = ?
		 ) f JOIN players p ON p.id = f.other
		 ORDER BY p.display_name, p.id LIMIT ?`, id, id, id, 3*MaxLinks)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		if err := rows.Scan(&l.ID, &l.Name, &l.Avatar, &l.Member, &l.Accepted, &l.Mine); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Befriend mengirim permintaan dari from ke to. Kalau to ternyata sudah lebih
// dulu meminta, keduanya langsung berteman. Hasilnya keadaan sesudahnya, dan
// changed false kalau tidak ada yang berubah.
func (s *Store) Befriend(ctx context.Context, from, to int64) (accepted, changed bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		low, high := min(from, to), max(from, to)
		// Baris yang sudah ada hanya disentuh kalau permintaan itu dari lawan.
		res, err := tx.ExecContext(ctx,
			`INSERT INTO friendships (low_id, high_id, requested_by) VALUES (?, ?, ?)
			 ON DUPLICATE KEY UPDATE accepted_at =
			   IF(accepted_at IS NULL AND requested_by <> ?, CURRENT_TIMESTAMP(3), accepted_at)`,
			low, high, from, from)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected() // 1 baris baru, 2 berubah, 0 tetap
		if err != nil {
			return err
		}
		changed = n > 0
		if n == 1 {
			var links int
			if err := tx.QueryRowContext(ctx,
				`SELECT COUNT(*) FROM friendships WHERE (low_id = ? OR high_id = ?) AND (requested_by = ? OR accepted_at IS NOT NULL)`,
				from, from, from).Scan(&links); err != nil {
				return err
			}
			if links > MaxLinks {
				return ErrTooManyLinks
			}
		}
		return tx.QueryRowContext(ctx,
			`SELECT accepted_at IS NOT NULL FROM friendships WHERE low_id = ? AND high_id = ?`, low, high).Scan(&accepted)
	})
	return accepted, changed, err
}

// AcceptFriend menerima permintaan dari from, atau ErrNotFound kalau
// permintaannya sudah tidak ada.
func (s *Store) AcceptFriend(ctx context.Context, id, from int64) error {
	return s.oneLink(ctx,
		`UPDATE friendships SET accepted_at = CURRENT_TIMESTAMP(3)
		 WHERE low_id = ? AND high_id = ? AND accepted_at IS NULL AND requested_by = ?`,
		min(id, from), max(id, from), from)
}

// RemoveFriend menghapus pertemanan atau permintaan antara dua pemain, dari
// pihak mana pun. ErrNotFound kalau memang tidak ada.
func (s *Store) RemoveFriend(ctx context.Context, id, other int64) error {
	return s.oneLink(ctx, `DELETE FROM friendships WHERE low_id = ? AND high_id = ?`, min(id, other), max(id, other))
}

func (s *Store) oneLink(ctx context.Context, query string, args ...any) error {
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// UsedNames memilih nama yang sedang dipakai pemain. Huruf besar kecil dianggap
// sama.
func (s *Store) UsedNames(ctx context.Context, names []string) ([]string, error) {
	args := make([]any, len(names))
	for i, n := range names {
		args[i] = n
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT display_name FROM players WHERE display_name IN (?`+strings.Repeat(", ?", len(names)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
