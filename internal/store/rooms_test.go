package store

import (
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

type lastView struct{ views chan room.View }

func (l lastView) Send(msg any) {
	if m, ok := msg.(room.RoomMessage); ok && m.Room != nil {
		l.views <- *m.Room
	}
}
func (l lastView) Replaced() {}

// Room, permainan yang berjalan, dan pertandingannya di database diteruskan
// sesudah server mati, dua kali berturut-turut. Yang tidak terbaca ditutup.
func TestRoomsSurviveRestart(t *testing.T) {
	s, ctx := open(t), t.Context()
	player := func(name string) room.Player {
		p, _, err := s.CreatePlayer(ctx, name, "yaki", "v1", "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b, c := player("Edwin"), player("Meiske"), player("Rusak")
	start := func() (*room.Manager, *Recorder, room.Kept) {
		saved, err := s.SavedRooms(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rec := NewRecorder(s)
		m := room.NewManager(room.Options{Recorder: rec, DealLimit: -1, SaveEvery: 20 * time.Millisecond, Secret: []byte("rahasia")})
		kept := m.Restore(saved)
		if err := s.CloseOthers(ctx, kept); err != nil {
			t.Fatal(err)
		}
		return m, rec, kept
	}
	stop := func(m *room.Manager, rec *Recorder) { m.Shutdown(); rec.Close() }

	m, rec, _ := start()
	ca := lastView{make(chan room.View, 1000)}
	cb := lastView{make(chan room.View, 1000)}
	if err := m.Create(a, ca, room.ModePublic, rules.DefaultConfig(), 0, "", "Malam Minggu 🃏", "0071007100"); err != nil {
		t.Fatal(err)
	}
	code := (<-ca.views).Code
	if err := m.Join(b, cb, code, "0071007100", ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(a); err != nil {
		t.Fatal(err)
	}
	if err := m.Create(c, lastView{make(chan room.View, 1000)}, room.ModePrivate, rules.DefaultConfig(), 0, "", "", ""); err != nil {
		t.Fatal(err)
	}
	stop(m, rec)
	if n := count(t, s, `SELECT COUNT(*) FROM room_states`); n != 2 {
		t.Fatalf("%d room tersimpan, mau 2", n)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM room_states WHERE state LIKE '%0071007100%'`); n != 0 {
		t.Fatal("PIN terbaca di database")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE room_states st JOIN rooms r ON r.id = st.room_id SET st.state = 'rusak' WHERE r.host_id = ?`, c.ID); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		var kept room.Kept
		m, rec, kept = start()
		if len(kept.Rooms) != 1 || len(kept.Matches) != 1 {
			t.Fatalf("%+v", kept)
		}
		if n := count(t, s, `SELECT COUNT(*) FROM matches WHERE status = 'playing'`); n != 1 {
			t.Fatal("pertandingannya harus tetap berjalan")
		}
		if n := count(t, s, `SELECT COUNT(*) FROM rooms WHERE status = 'open'`); n != 1 {
			t.Fatal("room yang rusak harus ditutup")
		}
		ca = lastView{make(chan room.View, 1000)}
		m.Connect(a, ca)
		if v := <-ca.views; v.Code != code || v.Name != "Malam Minggu 🃏" || v.PIN != "0071007100" || v.Status != room.StatusPlaying {
			t.Fatalf("%+v", v)
		}
		stop(m, rec)
	}

	m, rec, _ = start()
	m.Leave(a)
	m.Leave(b)
	stop(m, rec)
	if n := count(t, s, `SELECT COUNT(*) FROM room_states`); n != 0 {
		t.Fatal("room yang ditutup tidak boleh tersimpan")
	}
}

// Hasil yang sama hanya dihitung sekali, walaupun permainannya diteruskan dari
// keadaan sebelum hasil itu tercatat.
func TestMatchCountsOnce(t *testing.T) {
	s, ctx := open(t), t.Context()
	a, _, _ := s.CreatePlayer(ctx, "Edwin", "yaki", "v1", "")
	b, _, _ := s.CreatePlayer(ctx, "Meiske", "yaki", "v1", "")
	now := time.Now()
	if err := s.roomOpened(ctx, room.RoomRecord{ID: "r", Code: "ABCDE", Mode: room.ModePublic, HostID: a.ID, At: now}); err != nil {
		t.Fatal(err)
	}
	rec := room.MatchRecord{ID: "m", RoomID: "r", No: 1, Players: []room.Player{a, b}, Rules: rules.DefaultConfig(), StartedAt: now, EndedAt: now}
	if err := s.matchStarted(ctx, rec); err != nil {
		t.Fatal(err)
	}
	rec.Reason, rec.CardsLeft = rules.WinEmptyHand, []int{0, 3}
	for _, ranks := range [][]int{{1, 2}, {2, 1}, nil} {
		rec.Ranks = ranks
		if err := s.matchEnded(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, s, `SELECT SUM(wins) * 10 + SUM(matches) FROM players`); n != 12 {
		t.Fatalf("menang dan main %d, mau 12", n)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM matches WHERE status = 'finished' AND winner_id = ?`, a.ID); n != 1 {
		t.Fatal("hasil pertama yang berlaku")
	}
}

// Room permanen baru punya baris di database selama ada orangnya.
func TestPermanentRoomRows(t *testing.T) {
	s, ctx := open(t), t.Context()
	a, _, _ := s.CreatePlayer(ctx, "Edwin", "yaki", "v1", "")
	b, _, _ := s.CreatePlayer(ctx, "Meiske", "yaki", "v1", "")
	start := func() (*room.Manager, *Recorder, room.Kept) {
		saved, err := s.SavedRooms(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rec := NewRecorder(s)
		m := room.NewManager(room.Options{
			Recorder: rec, DealLimit: -1, SaveEvery: 10 * time.Millisecond, Countdown: time.Millisecond,
			Permanent: room.DefaultPermanent(rules.DefaultConfig()),
		})
		kept := m.Restore(saved)
		if err := s.CloseOthers(ctx, kept); err != nil {
			t.Fatal(err)
		}
		return m, rec, kept
	}
	open := func() int { return count(t, s, `SELECT COUNT(*) FROM rooms WHERE status = 'open'`) }
	m, rec, _ := start()
	time.Sleep(50 * time.Millisecond)
	m.Shutdown()
	rec.Close()
	if n := count(t, s, `SELECT COUNT(*) FROM rooms`); n != 0 {
		t.Fatalf("room kosong tercatat: %d", n)
	}

	m, rec, _ = start()
	ca, cb := lastView{make(chan room.View, 1000)}, lastView{make(chan room.View, 1000)}
	for i, p := range []room.Player{a, b} {
		if err := m.Join(p, []lastView{ca, cb}[i], "BREBO", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []room.Player{a, b} {
		if err := m.Ready(p, true); err != nil {
			t.Fatal(err)
		}
	}
	for v := range ca.views {
		if v.Status == room.StatusPlaying {
			break
		}
	}
	m.Shutdown()
	rec.Close()
	if n := open(); n != 1 {
		t.Fatalf("%d room terbuka", n)
	}

	m, rec, kept := start()
	if len(kept.Rooms) != 1 || len(kept.Matches) != 1 {
		t.Fatalf("%+v", kept)
	}
	m.Leave(a)
	m.Leave(b)
	if l := m.PublicRooms(a); len(l) != 3 || l[0].Players != 0 || !l[0].CanJoin {
		t.Fatalf("%+v", l)
	}
	m.Shutdown()
	rec.Close()
	if n := open() + count(t, s, `SELECT COUNT(*) FROM room_states`); n != 0 {
		t.Fatal("room yang ditinggal harus ditutup")
	}
}
