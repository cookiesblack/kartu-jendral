package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

// Token pemain hanya dikembalikan sekali ke browsernya; yang disimpan hanya
// hash-nya. Satu pemain punya satu sesi per browser.

func openSession(ctx context.Context, tx *sql.Tx, playerID int64) (token string, err error) {
	token = rand.Text() + rand.Text()
	hash := sha256.Sum256([]byte(token))
	_, err = tx.ExecContext(ctx, `INSERT INTO sessions (token_hash, player_id) VALUES (?, ?)`, hash[:], playerID)
	return token, err
}

// CreatePlayer membuat pemain baru beserta sesi pertamanya. googleSub kosong
// berarti tamu. terms adalah versi ketentuan yang ia setujui.
func (s *Store) CreatePlayer(ctx context.Context, name, avatar, terms, googleSub string) (p room.Player, token string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO players (google_sub, display_name, avatar, terms_version, terms_accepted_at)
			 VALUES (NULLIF(?, ''), ?, ?, ?, CURRENT_TIMESTAMP(3))`, googleSub, name, avatar, terms)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		p = room.Player{ID: id, Name: name, Avatar: avatar, Member: googleSub != ""}
		token, err = openSession(ctx, tx, id)
		return err
	})
	return p, token, err
}

// PlayerByToken mencari pemain dari token, atau ErrNotFound.
func (s *Store) PlayerByToken(ctx context.Context, token string) (room.Player, error) {
	hash := sha256.Sum256([]byte(token))
	return readPlayer(ctx, s.db, `id = (SELECT player_id FROM sessions WHERE token_hash = ?)`, hash[:])
}

// GoogleLogin membuka sesi baru untuk pemilik akun Google sub. guest adalah
// pemain yang sedang dipakai browser itu, 0 kalau belum ada.
//
// Akun yang sudah punya pemain selalu masuk ke pemain itu, dan guest tidak
// disentuh. Akun yang belum punya pemain mengambil guest beserta kemenangan dan
// temannya. Kalau tidak ada guest yang bisa diambil, hasilnya ErrNotFound.
func (s *Store) GoogleLogin(ctx context.Context, sub string, guest int64) (p room.Player, token string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		p, err = readPlayer(ctx, tx, `google_sub = ?`, sub)
		if errors.Is(err, ErrNotFound) {
			res, err := tx.ExecContext(ctx, `UPDATE players SET google_sub = ? WHERE id = ? AND google_sub IS NULL`, sub, guest)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 {
				return errors.Join(err, ErrNotFound)
			}
			// Token tamu diganti, supaya salinan lamanya tidak ikut naik menjadi
			// kunci sebuah akun.
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE player_id = ?`, guest); err != nil {
				return err
			}
			if p, err = readPlayer(ctx, tx, `id = ?`, guest); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		token, err = openSession(ctx, tx, p.ID)
		return err
	})
	return p, token, err
}

// Logout menghapus satu sesi. Pemain dan sesinya di HP lain tidak berubah.
func (s *Store) Logout(ctx context.Context, token string) error {
	hash := sha256.Sum256([]byte(token))
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash[:])
	return err
}
