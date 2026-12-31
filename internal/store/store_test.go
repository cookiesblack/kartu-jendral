package store

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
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
	p, _, err := s.CreatePlayer(t.Context(), "Edwin", "yaki", "v1", "")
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
	if presets, err = s.Presets(ctx); err != nil || presets[0].Config.Jokers != 1 || presets[0].Config.TurnSeconds != 30 {
		t.Fatalf("aturan sebagian harus dilengkapi bawaan: %+v %v", presets, err)
	}
	// Aturan ubahan yang tidak menyebut syarat simbol ikut bawaan; yang sengaja
	// membolehkan kartu kembar tetap.
	for config, want := range map[string]bool{`{}`: true, `{"packs":2}`: true, `{"packs":2,"four_suits":false}`: false} {
		s.db.ExecContext(ctx, `UPDATE rule_presets SET config = ? WHERE slug = 'manado'`, config)
		s.Seed(ctx, false)
		if presets, err = s.Presets(ctx); err != nil || presets[0].Config.FourSuits != want {
			t.Fatalf("%s: %+v %v", config, presets, err)
		}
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

// Database yang diisi seed versi lama harus mendapat aturan baru lewat migrate
// biasa, kecuali aturan yang sudah diubah sendiri.
func TestOldPresetsAreUpdatedByMigration(t *testing.T) {
	const manado = `{"min_players":2,"max_players":4,"jokers":2,"joker_order":"red_high","joker_beats":"single","max_hand":18,"opening_card":"3C","opening_must_play":true,"next_starter":"opening_card","suits_matter":false,"suit_order":"CDHS","allow_pairs":true,"allow_triples":true,"allow_runs":true,"run_min":3,"run_with_two":false,"run_longer_beats":false,"flush_run_higher":false,"pass_rule":"free","pass_locks":true,"four_kind":"declare","four_when":"anytime","end_mode":"first_out","turn_seconds":30}`
	umum := strings.NewReplacer(`"min_players":2`, `"min_players":3`, `"four_kind":"declare"`, `"four_kind":"bomb"`,
		`"end_mode":"first_out"`, `"end_mode":"rank_all"`, `"next_starter":"opening_card"`, `"next_starter":"loser"`,
		`"flush_run_higher":false`, `"flush_run_higher":true`).Replace(manado)
	changed := strings.Replace(manado, `"jokers":2`, `"jokers":1`, 1)

	for _, tc := range []struct {
		name, manado string
		check        func(rules.Config) bool
	}{
		{"belum diubah", manado, func(c rules.Config) bool { return c == rules.DefaultConfig() }},
		{"sudah diubah", changed, func(c rules.Config) bool { return c.Jokers == 1 && c.AllowPairs && c.FourSuits }},
	} {
		s := open(t)
		ctx := t.Context()
		for { // mundur sampai sebelum 0003
			down, err := s.MigrateDown(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if down == "0003_aturan_manado" {
				break
			}
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO rule_presets (slug, name, description, sort_order, config) VALUES ('manado','Jendral Manado','lama',0,?), ('umum','Jendral umum','lama',1,?)`, tc.manado, umum); err != nil {
			t.Fatal(err)
		}
		if _, err := s.MigrateUp(ctx); err != nil {
			t.Fatal(err)
		}
		if err := s.Seed(ctx, false); err != nil {
			t.Fatal(err)
		}
		got, err := s.Presets(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !tc.check(got[0].Config) {
			t.Errorf("%s: %+v", tc.name, got[0].Config)
		}
		if got[1].Config != SeedPresets()[1].Config {
			t.Errorf("%s: aturan umum %+v", tc.name, got[1].Config)
		}
	}
}

func TestPlayersAndMatches(t *testing.T) {
	s := open(t)
	ctx := t.Context()
	p, token, err := s.CreatePlayer(ctx, "Edu 🃏", "yaki", "v1", "")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.PlayerByToken(ctx, token); err != nil || got != p {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.PlayerByToken(ctx, token+"x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("token salah: %v", err)
	}
	if v, err := s.AcceptedTerms(ctx, p.ID); err != nil || v != "v1" {
		t.Fatalf("ketentuan %q %v", v, err)
	}
	if err := s.AcceptTerms(ctx, p.ID, "v2"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.AcceptedTerms(ctx, p.ID); v != "v2" {
		t.Fatalf("ketentuan %q, mau v2", v)
	}
	// Pemain dari sebelum ada ketentuan.
	s.db.ExecContext(ctx, `UPDATE players SET terms_version = NULL WHERE id = ?`, p.ID)
	if v, err := s.AcceptedTerms(ctx, p.ID); err != nil || v != "" {
		t.Fatalf("pemain lama: %q %v", v, err)
	}
	p.Name = "Edwin"
	if err := s.UpdatePlayer(ctx, p); err != nil {
		t.Fatal(err)
	}

	// Satu pertandingan sungguhan lewat Manager dan Recorder.
	rec := NewRecorder(s)
	rooms := room.NewManager(room.Options{Recorder: rec, BotDelay: func() time.Duration { return time.Millisecond }, DealLimit: -1})
	done := make(chan room.View, 1000)
	c := clientFunc(func(msg any) {
		if m, ok := msg.(room.RoomMessage); ok && m.Room != nil {
			done <- *m.Room
		}
	})
	if err := rooms.Create(p, c, room.ModePractice, rules.DefaultConfig(), 3, "", "", ""); err != nil {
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
	if err := rooms.Rematch(p); err != nil { // batal karena ditinggal
		t.Fatal(err)
	}
	if err := rooms.Leave(p); err != nil {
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

	// Hanya pertandingan dengan minimal dua orang yang menambah statistik.
	q, _, err := s.CreatePlayer(ctx, "Meiske", "anoa", "v1", "")
	if err != nil {
		t.Fatal(err)
	}
	s.play(t, "melawan-bot", p, room.Player{Name: "Utu"})
	if n := count(t, s, `SELECT matches * 10 + wins FROM players WHERE id = ?`, p.ID); n != 0 {
		t.Fatalf("menang lawan komputer terhitung: %d", n)
	}
	s.play(t, "berdua", p, q)
	s.play(t, "bertiga", q, room.Player{Name: "Utu"}, p)
	for _, x := range []room.Player{p, q} {
		if n := count(t, s, `SELECT matches * 10 + wins FROM players WHERE id = ?`, x.ID); n != 21 {
			t.Fatalf("statistik %s %d, mau 21", x.Name, n)
		}
	}
}

// play mencatat satu pertandingan selesai yang dimenangkan pemain pertama.
func (s *Store) play(t *testing.T, id string, players ...room.Player) {
	t.Helper()
	now := time.Now()
	m := room.MatchRecord{ID: id, RoomID: id, Mode: room.ModePrivate, No: 1, Players: players, Rules: rules.DefaultConfig(), StartedAt: now, EndedAt: now}
	host := players[0].ID
	err := errors.Join(s.roomOpened(t.Context(), room.RoomRecord{ID: id, Code: "ABCDE", Mode: m.Mode, HostID: host, At: now}), s.matchStarted(t.Context(), m))
	for i := range players {
		m.Ranks, m.CardsLeft = append(m.Ranks, i+1), append(m.CardsLeft, i)
	}
	if err := errors.Join(err, s.matchEnded(t.Context(), m)); err != nil {
		t.Fatal(err)
	}
}

func (s *Store) people(t *testing.T, names ...string) (out []room.Player) {
	t.Helper()
	for _, n := range names {
		p, _, err := s.CreatePlayer(t.Context(), n, "yaki", "v1", "")
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func TestTop(t *testing.T) {
	s := open(t)
	if top, err := s.Top(t.Context(), 10, false); err != nil || len(top) != 0 {
		t.Fatalf("%v %v", top, err)
	}
	ps := s.people(t, "A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L")
	for i, p := range ps {
		s.db.Exec(`UPDATE players SET wins = ?, matches = ? WHERE id = ?`, i, 30, p.ID)
	}
	s.db.Exec(`UPDATE players SET wins = 11, matches = 20 WHERE id = ?`, ps[4].ID) // sama banyak menang, lebih sedikit main
	top, err := s.Top(t.Context(), 10, false)
	if err != nil || len(top) != 10 {
		t.Fatalf("%v %v", top, err)
	}
	got := ""
	for _, r := range top {
		got += r.Name
	}
	if got != "ELKJIHGFDC" || top[0].Wins != 11 || top[0].Matches != 20 {
		t.Fatalf("%s %+v", got, top[0])
	}
}

// Angka lama disusun ulang oleh migrasi dari catatan pertandingan.
func TestStatsRebuiltByMigration(t *testing.T) {
	s := open(t)
	p := s.people(t, "Edwin", "Meiske")
	s.play(t, "m1", p[0], p[1])
	s.play(t, "m2", p[0], room.Player{Name: "Utu"})
	s.db.Exec(`UPDATE players SET wins = 7, matches = 9`) // hitungan versi lama
	for {
		down, err := s.MigrateDown(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(down, "0005") {
			break
		}
	}
	if _, err := s.MigrateUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{11, 10} {
		if n := count(t, s, `SELECT matches * 10 + wins FROM players WHERE id = ?`, p[i].ID); n != want {
			t.Errorf("%s %d, mau %d", p[i].Name, n, want)
		}
	}
}

func TestFriendships(t *testing.T) {
	s := open(t)
	ctx := t.Context()
	ps := s.people(t, "A", "B", "C")
	a, b, c := ps[0].ID, ps[1].ID, ps[2].ID
	step := func(from, to int64, accepted, changed bool) {
		t.Helper()
		if x, y, err := s.Befriend(ctx, from, to); err != nil || x != accepted || y != changed {
			t.Fatalf("%v %v %v", x, y, err)
		}
	}
	links := func(id int64, want ...Link) {
		t.Helper()
		if got, err := s.Links(ctx, id); err != nil || !slices.Equal(got, want) {
			t.Fatalf("%+v %v, mau %+v", got, err, want)
		}
	}
	step(b, a, false, true) // nomor besar ke kecil
	step(b, a, false, false)
	links(a, Link{ps[1], false, false})
	links(b, Link{ps[0], false, true})
	if err := s.AcceptFriend(ctx, b, a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("peminta mengonfirmasi sendiri: %v", err)
	}
	if err := s.AcceptFriend(ctx, a, b); err != nil {
		t.Fatal(err)
	}
	if err := s.AcceptFriend(ctx, a, b); !errors.Is(err, ErrNotFound) {
		t.Fatalf("diterima dua kali: %v", err)
	}
	step(a, b, true, false)
	links(a, Link{ps[1], true, false})

	step(a, c, false, true)
	step(c, a, true, true) // bersilangan
	links(a, Link{ps[1], true, false}, Link{ps[2], true, true})
	if err := errors.Join(s.RemoveFriend(ctx, c, a), s.RemoveFriend(ctx, a, b)); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveFriend(ctx, a, b); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	links(a)
	if _, _, err := s.Befriend(ctx, a, a); err == nil {
		t.Fatal("berteman dengan diri sendiri")
	}

	// Permintaan bersilangan pada saat yang sama selalu berakhir berteman.
	for range 100 {
		var wg sync.WaitGroup
		var e1, e2 error
		wg.Go(func() { _, _, e1 = s.Befriend(ctx, a, b) })
		wg.Go(func() { _, _, e2 = s.Befriend(ctx, b, a) })
		wg.Wait()
		if accepted, _, err := s.Befriend(ctx, a, b); errors.Join(e1, e2, err) != nil || !accepted {
			t.Fatalf("%v, %v %v %v", accepted, e1, e2, err)
		}
		s.RemoveFriend(ctx, a, b)
	}

	// Batas permintaan per pemain; yang ke-201 tidak tersimpan.
	many := make([]string, MaxLinks+1)
	for i := range many {
		many[i] = fmt.Sprint("Teman ", i)
	}
	for i, p := range s.people(t, many...) {
		if _, _, err := s.Befriend(ctx, a, p.ID); (i == MaxLinks) != errors.Is(err, ErrTooManyLinks) || (i < MaxLinks && err != nil) {
			t.Fatalf("permintaan ke-%d: %v", i+1, err)
		}
	}
	if n := count(t, s, `SELECT COUNT(*) FROM friendships`); n != MaxLinks {
		t.Fatalf("%d tersimpan", n)
	}
}

func TestSeenIP(t *testing.T) {
	s := open(t)
	p := s.people(t, "A", "B")
	for _, ip := range []string{"203.0.113.9", "2001:db8:1111:2222:3333:4444:5555:6666", "203.0.113.9"} {
		if err := s.SeenIP(t.Context(), p[0].ID, ip); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SeenIP(t.Context(), p[1].ID, "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM player_ips`); n != 3 {
		t.Fatalf("%d baris", n)
	}
	if n := count(t, s, `SELECT times FROM player_ips WHERE player_id = ? AND ip = '203.0.113.9' AND last_seen >= first_seen`, p[0].ID); n != 2 {
		t.Fatalf("%d kali", n)
	}
}

type clientFunc func(any)

func (f clientFunc) Send(m any) { f(m) }
func (clientFunc) Replaced()    {}

func TestUsedNames(t *testing.T) {
	s := open(t)
	for _, n := range []string{"michael", "Edwin", "TTTT"} {
		if _, _, err := s.CreatePlayer(t.Context(), n, "yaki", "1", ""); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.UsedNames(t.Context(), room.ComputerNames())
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"TTTT", "michael"}) {
		t.Fatal(got, err)
	}
}
