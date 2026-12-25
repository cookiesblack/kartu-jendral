package store

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/config"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Tes ini memakai MySQL sungguhan dan MENGHAPUS isi databasenya, jadi hanya
// jalan kalau TEST_DB_NAME diisi nama database khusus tes.
func open(t *testing.T) *Store {
	t.Helper()
	name := os.Getenv("TEST_DB_NAME")
	if name == "" {
		t.Skip("TEST_DB_NAME kosong")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = name
	s, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for {
		down, err := s.MigrateDown(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if down == "" {
			break
		}
	}
	if _, err := s.MigrateUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

func count(t *testing.T, s *Store, query string, args ...any) (n int) {
	t.Helper()
	if err := s.db.QueryRowContext(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrateUpDown(t *testing.T) {
	s := open(t)
	if again, err := s.MigrateUp(t.Context()); err != nil || len(again) != 0 {
		t.Fatalf("migrasi kedua harus kosong: %v %v", again, err)
	}
	all, err := s.MigrationStatus(t.Context())
	if err != nil || len(all) == 0 || all[0].AppliedAt == nil {
		t.Fatalf("status: %+v %v", all, err)
	}
	// Turun dengan room publik di dalamnya: datanya tidak boleh menghalangi.
	p, _, err := s.CreatePlayer(t.Context(), "Edwin", "yaki")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.roomOpened(t.Context(), room.RoomRecord{ID: "r1", Code: "ABCDE", Mode: room.ModePublic, HostID: p.ID, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for range all {
		if _, err := s.MigrateDown(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, s, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name <> 'schema_migrations'`); n != 0 {
		t.Fatalf("%d tabel tertinggal setelah migrate down", n)
	}
}

func TestSeed(t *testing.T) {
	s := open(t)
	ctx := t.Context()
	for range 2 {
		if err := s.Seed(ctx, false); err != nil {
			t.Fatal(err)
		}
	}
	presets, err := s.Presets(ctx)
	if err != nil || len(presets) != 2 || presets[0].Slug != "manado" || presets[0].Config != rules.DefaultConfig() {
		t.Fatalf("%+v %v", presets, err)
	}
	if bots, err := s.Bots(ctx); err != nil || len(bots) != len(room.DefaultBots()) {
		t.Fatalf("%v %v", bots, err)
	}

	// Perubahan aturan di database bertahan, sampai diminta kembali.
	if _, err := s.db.ExecContext(ctx, `UPDATE rule_presets SET config = '{"jokers":1}' WHERE slug = 'manado'`); err != nil {
		t.Fatal(err)
	}
	s.Seed(ctx, false)
	if presets, err = s.Presets(ctx); err != nil || presets[0].Config.Jokers != 1 || presets[0].Config.MaxHand != 18 {
		t.Fatalf("aturan sebagian harus dilengkapi bawaan: %+v %v", presets, err)
	}
	s.Seed(ctx, true)
	if presets, _ = s.Presets(ctx); presets[0].Config.Jokers != 2 {
		t.Fatal("--force harus mengembalikan aturan")
	}
	s.db.ExecContext(ctx, `UPDATE rule_presets SET config = '{"jokers":9}' WHERE slug = 'manado'`)
	if _, err = s.Presets(ctx); err == nil {
		t.Fatal("aturan rusak di database harus ketahuan")
	}
}

func TestPlayersAndMatches(t *testing.T) {
	s := open(t)
	ctx := t.Context()
	p, token, err := s.CreatePlayer(ctx, "Edu 🃏", "yaki")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.PlayerByToken(ctx, token); err != nil || got != p {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.PlayerByToken(ctx, token+"x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("token salah: %v", err)
	}
	p.Name = "Edwin"
	if err := s.UpdatePlayer(ctx, p); err != nil {
		t.Fatal(err)
	}

	// Satu pertandingan sungguhan lewat Manager dan Recorder.
	rec := NewRecorder(s)
	rooms := room.NewManager(room.Options{Recorder: rec, BotDelay: func() time.Duration { return time.Millisecond }})
	done := make(chan room.View, 1000)
	c := clientFunc(func(msg any) {
		if m, ok := msg.(room.RoomMessage); ok && m.Room != nil {
			done <- *m.Room
		}
	})
	if err := rooms.Create(p, c, room.ModePractice, rules.DefaultConfig(), 3); err != nil {
		t.Fatal(err)
	}
	var last room.View
	for last = range done {
		if last.Status == room.StatusFinished {
			break
		}
		if last.Match.Turn != last.You {
			continue
		}
		turn := room.Turn{Match: last.Match.No, Seq: last.Match.Seq}
		d, err := rooms.Hint(p)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case d.Declare:
			err = rooms.Declare(p, turn)
		case len(d.Cards) > 0:
			err = rooms.Play(p, turn, d.Cards)
		default:
			err = rooms.Pass(p, turn)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := rooms.Rematch(p); err != nil { // dibatalkan oleh Shutdown
		t.Fatal(err)
	}
	rooms.Shutdown()
	rec.Close()

	if n := count(t, s, `SELECT COUNT(*) FROM matches WHERE status = 'finished' AND win_reason IS NOT NULL AND JSON_LENGTH(history) > 3 AND ended_at >= started_at`); n != 1 {
		t.Fatalf("%d pertandingan selesai tercatat, mau 1", n)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM match_players mp JOIN matches m ON m.id = mp.match_id WHERE m.match_no = 1 AND final_rank BETWEEN 1 AND 4`); n != 4 {
		t.Fatalf("%d peringkat tercatat, mau 4", n)
	}
	wantWins := 0
	if last.Match.Result.Ranks[last.You] == 1 {
		wantWins = 1
	}
	if n := count(t, s, `SELECT COUNT(*) FROM matches WHERE winner_id = ?`, p.ID); n != wantWins {
		t.Fatalf("pemenang tercatat %d, mau %d", n, wantWins)
	}
	if n := count(t, s, `SELECT matches FROM players WHERE id = ?`, p.ID); n != 0 {
		t.Fatal("latihan tidak boleh masuk statistik")
	}
	if n := count(t, s, `SELECT COUNT(*) FROM matches WHERE status = 'aborted'`); n != 1 {
		t.Fatalf("%d pertandingan batal, mau 1", n)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM rooms WHERE status = 'closed' AND closed_at IS NOT NULL`); n != 1 {
		t.Fatalf("%d room tertutup, mau 1", n)
	}

	// Pertandingan dengan orang lain menambah statistik.
	now := time.Now()
	m := room.MatchRecord{ID: "m2", RoomID: "r2", Mode: room.ModePublic, No: 1, Players: []room.Player{p, {Name: "Utu"}}, Rules: rules.DefaultConfig(), StartedAt: now}
	if err := errors.Join(s.roomOpened(ctx, room.RoomRecord{ID: "r2", Code: "ABCDE", Mode: room.ModePrivate, HostID: p.ID, At: now}), s.matchStarted(ctx, m)); err != nil {
		t.Fatal(err)
	}
	m.Ranks, m.CardsLeft, m.EndedAt = []int{1, 2}, []int{0, 3}, now
	if err := s.matchEnded(ctx, m); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT matches * 10 + wins FROM players WHERE id = ?`, p.ID); n != 11 {
		t.Fatalf("statistik %d, mau 11", n)
	}
}

type clientFunc func(any)

func (f clientFunc) Send(m any) { f(m) }
func (clientFunc) Replaced()    {}
