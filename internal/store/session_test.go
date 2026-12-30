package store

import (
	"errors"
	"testing"
)

func TestGoogleLogin(t *testing.T) {
	s, ctx := open(t), t.Context()
	who := func(token string) int64 {
		t.Helper()
		p, err := s.PlayerByToken(ctx, token)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		return p.ID
	}
	guest, old, err := s.CreatePlayer(ctx, "Edwin", "yaki", "v1", "")
	if err != nil || guest.Member {
		t.Fatal(guest, err)
	}
	if _, _, err := s.GoogleLogin(ctx, "sub-A", 0); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}

	// Login pertama menautkan tamu dan mengganti tokennya.
	s.db.ExecContext(ctx, `UPDATE players SET wins = 3, matches = 5 WHERE id = ?`, guest.ID)
	p, phone, err := s.GoogleLogin(ctx, "sub-A", guest.ID)
	if err != nil || p.ID != guest.ID || !p.Member || who(phone) != guest.ID || who(old) != 0 {
		t.Fatal(p, err)
	}
	if top, err := s.Top(ctx, 10, true); err != nil || len(top) != 1 || top[0].Wins != 3 || !top[0].Member {
		t.Fatalf("%+v %v", top, err)
	}

	// HP lain dengan tamu lain masuk ke pemain yang sama, tamunya tidak berubah.
	other, otherToken, _ := s.CreatePlayer(ctx, "Tamu", "anoa", "v1", "")
	s.db.ExecContext(ctx, `UPDATE players SET wins = 9 WHERE id = ?`, other.ID)
	p, tablet, err := s.GoogleLogin(ctx, "sub-A", other.ID)
	if err != nil || p.ID != guest.ID || who(tablet) != guest.ID || who(phone) != guest.ID || who(otherToken) != other.ID {
		t.Fatal(p, err)
	}
	if top, _ := s.Top(ctx, 10, true); len(top) != 1 || top[0].ID != guest.ID {
		t.Fatalf("tamu masuk papan juara: %+v", top)
	}

	// Pemain yang sudah punya akun tidak bisa diambil akun lain. Huruf besar dan
	// kecil di nomor akun dibedakan.
	for _, sub := range []string{"sub-B", "SUB-A"} {
		if _, _, err := s.GoogleLogin(ctx, sub, guest.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal(sub, err)
		}
	}
	made, token, err := s.CreatePlayer(ctx, "Meiske", "anoa", "v1", "sub-B")
	if err != nil || !made.Member || who(token) != made.ID {
		t.Fatal(made, err)
	}
	if _, _, err := s.CreatePlayer(ctx, "Kembar", "anoa", "v1", "sub-B"); err == nil {
		t.Fatal("satu akun punya dua pemain")
	}

	if err := s.Logout(ctx, tablet); err != nil || who(tablet) != 0 || who(phone) != guest.ID {
		t.Fatal(err)
	}
}

// Token yang sudah ada di browser pemain harus tetap berlaku melewati migrasi,
// naik maupun turun.
func TestTokensSurviveMigration(t *testing.T) {
	s, ctx := open(t), t.Context()
	p, token, err := s.CreatePlayer(ctx, "Edwin", "yaki", "v1", "")
	if err != nil {
		t.Fatal(err)
	}
	gone, goneToken, _ := s.CreatePlayer(ctx, "Keluar", "yaki", "v1", "sub")
	if err := s.Logout(ctx, goneToken); err != nil {
		t.Fatal(err)
	}
	for down := ""; down != "0006_akun_google"; {
		var err error
		if down, err = s.MigrateDown(ctx); err != nil || down == "" {
			t.Fatal(down, err)
		}
	}
	if n := count(t, s, `SELECT COUNT(DISTINCT token_hash) FROM players WHERE id IN (?, ?)`, p.ID, gone.ID); n != 2 {
		t.Fatal(n)
	}
	if _, err := s.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	if back, err := s.PlayerByToken(ctx, token); err != nil || back.ID != p.ID || back.Member {
		t.Fatal(back, err)
	}
	if _, err := s.PlayerByToken(ctx, goneToken); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
