package server

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// rows adalah room yang tersimpan sekarang.
func (e *env) rows() (out []room.SavedRoom) {
	e.rec.mu.Lock()
	defer e.rec.mu.Unlock()
	for id, b := range e.rec.saved {
		out = append(out, room.SavedRoom{ID: id, State: b})
	}
	return out
}

// restart mematikan server lalu menyalakan yang baru dengan pemain yang sama.
func (e *env) restart(mut ...func(*room.Options)) (*env, room.Kept) {
	e.srv.Rooms.Shutdown()
	e.srv.Stop(time.Second)
	for _, r := range e.rows() {
		if strings.Contains(string(r.State), "0071007100") {
			e.t.Fatal("PIN tidak boleh tertulis apa adanya")
		}
	}
	return e.revive(e.rows(), mut...)
}

// revive menyalakan server baru dari keadaan yang tersimpan.
func (e *env) revive(rows []room.SavedRoom, mut ...func(*room.Options)) (*env, room.Kept) {
	e.t.Helper()
	n := newEnv(e.t, mut...)
	n.srv.Players, n.rec.saved = e.srv.Players, map[string][]byte{}
	srv := httptest.NewServer(n.srv.Handler())
	e.t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	n.url = srv.URL
	return n, n.srv.Rooms.Restore(rows)
}

func (e *env) back(ps ...*player) (out []*player) {
	for _, p := range ps {
		q := e.dial(p.token)
		q.until("kembali ke room", func(*room.View) bool { return true })
		out = append(out, q)
	}
	return out
}

func TestRestartKeepsLobby(t *testing.T) {
	e := newEnv(t)
	a, b := e.join("Edwin"), e.join("Meiske")
	a.must("create", "public", true, "name", "Malam Minggu", "pin", "0071007100", "max_players", 5)
	code := a.room.Code
	b.must("join", "code", code, "pin", "0071007100")
	a.must("add_bot")
	rule := a.room.Rules
	rule.TurnSeconds = 15
	a.must("rules", "rules", rule)

	for range 2 { // dua kali berturut-turut
		e, _ = e.restart()
		ps := e.back(a, b)
		a, b = ps[0], ps[1]
		if v := a.room; v.Code != code || v.Name != "Malam Minggu" || v.PIN != "0071007100" || v.Host != v.You || len(v.Seats) != 3 ||
			v.Status != room.StatusLobby || v.Rules != rule || v.Mode != room.ModePublic || !v.Seats[2].Bot {
			t.Fatalf("%+v", v)
		}
		if b.room.PIN != "" {
			t.Fatal("tamu tidak boleh melihat PIN")
		}
	}
	c := e.join("Baru")
	if r := c.ask("join", "code", code, "pin", "1111"); r.Code != "pin_wrong" {
		t.Fatalf("%+v", r)
	}
	if l := c.must("list").Rooms; len(l) != 1 || l[0].Name != "Malam Minggu" || !l[0].Locked {
		t.Fatalf("%+v", l)
	}
	c.must("join", "code", code, "pin", "0071007100")
	a.must("start")
	a.until("mulai", dealt)
}

// Permainan berjalan diteruskan: kartu, giliran, meja, dan peringkat sama.
func TestRestartContinuesGame(t *testing.T) {
	e := newEnv(t)
	ps := playing(e, 3, func(c *rules.Config) { c.TurnSeconds = 30 })
	for range 5 {
		p := ps[ps[0].room.Match.Turn]
		p.until("giliran", myTurn)
		seq := p.room.Match.Seq
		p.playOne()
		for _, q := range ps {
			q.until("langkah", func(v *room.View) bool { return v.Match.Seq > seq })
		}
	}
	before := []room.MatchView{}
	for _, p := range ps {
		before = append(before, *p.room.Match)
	}
	for _, p := range ps {
		p.conn.CloseNow()
	}
	n, kept := e.restart()
	if len(kept.Rooms) != 1 || len(kept.Matches) != 1 {
		t.Fatalf("%+v", kept)
	}
	if len(e.rec.ended) != 0 {
		t.Fatal("pertandingan tidak boleh dicatat batal")
	}
	first := n.back(ps[0])[0]
	if m := first.room.Match; !m.Paused || m.TimeLeftMS != 0 {
		t.Fatalf("waktu harus menunggu semua pemain: %+v", m)
	}
	ps = append([]*player{first}, n.back(ps[1:]...)...)
	for i, p := range ps {
		p.until("lengkap", func(v *room.View) bool { return !v.Match.Paused })
		got, want := *p.room.Match, before[i]
		if i == got.Turn && got.TimeLeftMS < 28000 {
			t.Fatalf("waktu giliran harus segar: %d", got.TimeLeftMS)
		}
		got.TimeLeftMS, want.TimeLeftMS = 0, 0
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		if string(a) != string(b) {
			t.Fatalf("keadaan berubah:\n%s\n%s", a, b)
		}
	}
	finishMatch(ps...)
	if len(n.rec.ended) != 1 || n.rec.ended[0].Ranks == nil || n.rec.ended[0].ID != e.rec.started[0].ID {
		t.Fatalf("%+v", n.rec.ended)
	}

	// Menunggu main lagi: yang sudah setuju tidak perlu menekan lagi, dan
	// pemenang tetap mulai.
	first1 := slices.Index(ps[0].room.Match.Result.Ranks, 1)
	ps[0].must("rematch")
	n2, _ := n.restart()
	ps = n2.back(ps...)
	if !finished(ps[0].room) || !ps[0].room.Seats[0].WantsNext || ps[0].room.Match.Result == nil {
		t.Fatalf("%+v", ps[0].room)
	}
	ps[1].must("rematch")
	ps[2].must("rematch")
	ps[0].until("main lagi", second)
	if m := ps[0].room.Match; m.Turn != first1 || m.StartedBy != rules.StartWinner {
		t.Fatalf("%+v", m)
	}
}

// Yang tidak pernah kembali hanya ditunggu sebentar, lalu berlaku aturan biasa.
func TestRestartWithoutOnePlayer(t *testing.T) {
	e := newEnv(t)
	ps := playing(e, 2, nil)
	n, _ := e.restart(func(o *room.Options) { o.ReturnGrace = 150 * time.Millisecond })
	p := n.back(ps[0])[0]
	p.until("berhenti menunggu", func(v *room.View) bool { return !v.Match.Paused })
	finishMatch(p) // giliran yang terputus dilewati otomatis
}

func TestRestartWithNobodyBackClosesRoom(t *testing.T) {
	e := newEnv(t)
	a := e.join("Edwin")
	a.must("create", "public", true)
	b := e.join("Meiske")
	b.must("create")
	n, kept := e.restart(func(o *room.Options) {
		o.ReturnGrace, o.SeatGrace, o.IdleTTL = 100*time.Millisecond, 50*time.Millisecond, 200*time.Millisecond
	})
	if len(kept.Rooms) != 2 {
		t.Fatalf("%+v", kept)
	}
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		n.rec.mu.Lock()
		closed := len(n.rec.closed)
		n.rec.mu.Unlock()
		if closed == 2 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("%d room ditutup, mau 2", closed)
		}
	}
}

func TestRestartWithBots(t *testing.T) {
	e := newEnv(t, func(o *room.Options) { o.BotDelay = func() time.Duration { return 30 * time.Millisecond } })
	p := e.join("Edwin")
	p.must("practice", "bots", 3, "level", "hard")
	p.until("mulai", dealt)
	p.until("giliran sendiri", myTurn)
	p.playOne()
	hand := p.room.Match.Mine.Hand
	n, _ := e.restart()
	p = n.back(p)[0]
	if v := p.room; v.Mode != room.ModePractice || v.Level != "hard" || len(v.Match.Mine.Hand) > len(hand) {
		t.Fatalf("%+v", v)
	}
	finishMatch(p)
	p.must("rematch")
}

// Room yang rusak dilewati, dan permainan yang tidak cocok lagi kembali ke lobi.
func TestRestartWithBadState(t *testing.T) {
	e := newEnv(t)
	ps := playing(e, 3, nil)
	ps[2].must("leave")
	ps[0].until("digantikan", func(v *room.View) bool { return v.Seats[2].Left })
	other := e.join("Aman")
	other.must("create")
	e.srv.Rooms.Shutdown()
	var game, lobby room.SavedRoom
	for _, r := range e.rows() {
		if strings.Contains(string(r.State), `"game"`) {
			game = r
		} else {
			lobby = r
		}
	}
	edit := func(f func(m, g map[string]any)) room.SavedRoom {
		var m map[string]any
		json.Unmarshal(game.State, &m)
		f(m, m["game"].(map[string]any))
		b, _ := json.Marshal(m)
		return room.SavedRoom{ID: game.ID, State: b}
	}
	for name, tc := range map[string]struct {
		row  room.SavedRoom
		want string // kosong berarti dilewati
	}{
		"utuh":            {game, room.StatusPlaying},
		"versi permainan": {edit(func(m, _ map[string]any) { m["game_version"] = 99 }), room.StatusLobby},
		"kartu ganda": {edit(func(_, g map[string]any) {
			h := g["hands"].([]any)
			h[0] = append(h[0].([]any), h[1].([]any)[0])
		}), room.StatusLobby},
		"giliran aneh":  {edit(func(_, g map[string]any) { g["turn"] = 7 }), room.StatusLobby},
		"tangan hilang": {edit(func(_, g map[string]any) { g["hands"] = nil }), room.StatusLobby},
		"aturan rusak":  {edit(func(m, _ map[string]any) { m["rules"] = map[string]any{"jokers": 9} }), room.StatusLobby},
		"aturan baru":   {edit(func(m, _ map[string]any) { delete(m["rules"].(map[string]any), "next_starter") }), room.StatusPlaying},
		"versi room":    {edit(func(m, _ map[string]any) { m["version"] = 99 }), ""},
		"bukan json":    {room.SavedRoom{ID: game.ID, State: []byte(`{"version":1,"code`)}, ""},
		"kosong":        {room.SavedRoom{ID: game.ID, State: []byte(`{}`)}, ""},
		"tanpa kursi":   {edit(func(m, _ map[string]any) { m["seats"] = nil }), ""},
	} {
		n, kept := e.revive([]room.SavedRoom{tc.row, lobby})
		if want := 1 + min(1, len(tc.want)); len(kept.Rooms) != want {
			t.Fatalf("%s: %+v", name, kept)
		}
		o := n.back(other)[0]
		if o.room == nil || o.room.Code != other.room.Code {
			t.Fatalf("%s: room lain ikut hilang", name)
		}
		p := n.dial(ps[0].token)
		if tc.want == "" {
			if r := p.ask("ping"); !r.OK || p.room != nil {
				t.Fatalf("%s: %+v", name, p.room)
			}
			continue
		}
		p.until("room", func(v *room.View) bool { return v.Status == tc.want })
		if tc.want == room.StatusLobby && (len(p.room.Seats) != 2 || p.room.Match != nil || p.room.Code != ps[0].room.Code) {
			t.Fatalf("%s: %+v", name, p.room)
		}
	}
}

// Kunci penyandi berubah: room tidak boleh jadi terbuka tanpa PIN.
func TestRestartWithNewSecret(t *testing.T) {
	x := newEnv(t)
	a := x.join("Edwin")
	a.must("create", "pin", "12345")
	n, _ := x.restart(func(o *room.Options) { o.Secret = []byte("lain") })
	b := n.back(a)[0]
	if v := b.room; !v.Locked || len(v.PIN) != 6 || v.PIN == "12345" {
		t.Fatalf("%+v", v)
	}
}

// Pemain diberi tahu server sedang diperbarui, bukan bahwa room-nya hilang.
func TestStopTellsPlayers(t *testing.T) {
	e := newEnv(t)
	a := e.join("Edwin")
	a.must("create")
	e.srv.Rooms.Shutdown()
	if r := a.ask("start"); r.Code != "updating" {
		t.Fatalf("%+v", r)
	}
	if r := a.ask("leave"); r.Code != "updating" {
		t.Fatalf("%+v", r)
	}
	go e.srv.Stop(time.Second)
	_, _, err := a.conn.Read(t.Context())
	if websocket.CloseStatus(err) != websocket.StatusServiceRestart {
		t.Fatalf("%v", err)
	}
	if a.room == nil {
		t.Fatal("tidak boleh dikabari keluar dari room")
	}
}

// Keadaan tersimpan sendiri tanpa menunggu server dimatikan.
func TestRoomsAreSavedWhileRunning(t *testing.T) {
	e := newEnv(t, func(o *room.Options) { o.SaveEvery = 20 * time.Millisecond })
	ps := playing(e, 2, nil)
	p := ps[ps[0].room.Match.Turn]
	p.playOne()
	time.Sleep(100 * time.Millisecond)
	n, kept := e.revive(e.rows()) // server lama mati mendadak, tanpa Shutdown
	if len(kept.Matches) != 1 {
		t.Fatalf("%+v", kept)
	}
	if q := n.back(p)[0]; q.room.Match.Seq != p.room.Match.Seq || q.room.Match.Seq == 0 {
		t.Fatalf("%+v", q.room.Match)
	}
}
