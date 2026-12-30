package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/duel"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

func watchable(c *rules.Config) { c.Watchable, c.TurnSeconds = true, 0 }

// publicTable membuka room publik berisi n pemain.
func publicTable(e *env, n int, mut func(*rules.Config), extra ...any) []*player {
	e.t.Helper()
	cfg := rules.DefaultConfig()
	mut(&cfg)
	ps := []*player{e.join("Pemain 1")}
	ps[0].must("create", append([]any{"public", true, "rules", cfg}, extra...)...)
	for i := 2; i <= n; i++ {
		p := e.join("Pemain " + string(rune('0'+i)))
		p.must("join", append([]any{"code", ps[0].room.Code}, extra...)...)
		ps = append(ps, p)
	}
	return ps
}

func (p *player) gone(what string) {
	p.t.Helper()
	for p.room != nil {
		p.read()
	}
}

// Setiap pesan mentah ke penonton hanya boleh memuat kartu yang sudah dibuka.
func TestWatcherNeverSeesHands(t *testing.T) {
	e := newEnv(t)
	ps := publicTable(e, 3, func(c *rules.Config) {
		watchable(c)
		c.MaxHand, c.DrawLeftover, c.JokerAnswers = 13, true, true
	})
	w := e.join("Penonton")
	if l := w.list(); len(l) != 1 || !l[0].CanWatch || !l[0].CanJoin {
		t.Fatalf("%+v", l)
	}
	w.must("watch", "code", ps[0].room.Code)
	if v := w.room; !v.Watching || v.You != -1 || v.Watchers != 1 || v.Match != nil || len(v.Seats) != 3 {
		t.Fatalf("%+v", v)
	}
	ps[0].must("start")
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	// Semua perintah permainan ditolak.
	for _, kind := range []string{"play", "pass", "declare", "draw", "hint", "check", "reshuffle", "vote", "rematch", "start", "lobby", "add_bot", "kick", "rules", "pin", "name", "dealt"} {
		if r := w.ask(kind, "turn", ps[0].turn(), "cards", cards("3C"), "rules", ps[0].room.Rules); r.Code != "not_in_room" {
			t.Errorf("%s: %+v", kind, r)
		}
	}
	finishMatch(ps...)
	w.until("selesai", finished)
	checked := 0
	for _, raw := range w.raw {
		var msg map[string]any
		json.Unmarshal([]byte(raw), &msg)
		r, _ := msg["room"].(map[string]any)
		if r == nil {
			continue
		}
		delete(r, "rules")
		m, _ := r["match"].(map[string]any)
		if m == nil {
			continue
		}
		mine := m["mine"].(map[string]any)
		if len(mine["hand"].([]any))+len(mine["playable"].([]any)) > 0 || mine["opening"] != nil || mine["can_pass"] == true || mine["can_declare"] == true || mine["can_draw"] != nil {
			t.Fatalf("%+v", mine)
		}
		open := map[string]bool{}
		for _, a := range e.rec.ended[0].History[:int(m["seq"].(float64))] {
			if a.Combo != nil {
				for _, c := range a.Combo.Cards {
					open[c.String()] = true
				}
			}
		}
		b, _ := json.Marshal(msg)
		for _, f := range cardCode.FindAllStringSubmatch(string(b), -1) {
			checked++
			if !open[f[1]] {
				t.Fatalf("penonton melihat %s: %s", f[1], raw)
			}
		}
	}
	if checked < 50 {
		t.Fatalf("hanya %d kartu diperiksa", checked)
	}
	// Penonton tidak ditunggu untuk main lagi.
	for _, p := range ps {
		p.must("rematch")
	}
	w.until("main lagi", func(v *room.View) bool { return second(v) })
	if len(w.room.Seats) != 3 {
		t.Fatalf("%+v", w.room)
	}
	w.must("leave")
	w.gone("berhenti")
	ps[0].until("tanpa penonton", func(v *room.View) bool { return v.Watchers == 0 })
}

func TestWatchRules(t *testing.T) {
	e := newEnv(t)
	ps := publicTable(e, 2, watchable, "pin", "0071")
	code := ps[0].room.Code
	w := e.join("Penonton")
	if r := w.ask("watch", "code", code); r.Code != "pin_required" {
		t.Fatalf("%+v", r)
	}
	if r := w.ask("watch", "code", code, "pin", "1111"); r.Code != "pin_wrong" {
		t.Fatalf("%+v", r)
	}
	w.must("watch", "code", code, "pin", "0071")
	if w.room.PIN != "" || !w.room.Locked {
		t.Fatalf("%+v", w.room)
	}
	ps[0].until("ada penonton", func(v *room.View) bool { return v.Watchers == 1 })

	// Tab kedua orang yang sama menggantikan yang pertama, tidak menambah jumlah.
	w2 := e.dial(w.token)
	w2.must("watch", "code", code, "pin", "0071")
	if w2.room.Watchers != 1 {
		t.Fatalf("%+v", w2.room)
	}
	if w.closeCode() != closeReplaced {
		t.Fatal("tab lama harus ditutup")
	}

	// Pemain yang menonton lewat tab lain kembali ke kursinya.
	b := e.dial(ps[1].token)
	b.must("watch", "code", code)
	if b.room.Watching || b.room.You != 1 {
		t.Fatalf("%+v", b.room)
	}

	// Mematikan pilihan mengeluarkan penonton.
	rule := ps[0].room.Rules
	rule.Watchable = false
	ps[0].must("rules", "rules", rule)
	w2.gone("dikeluarkan")
	if r := w2.ask("watch", "code", code, "pin", "0071"); r.Code != "not_watchable" {
		t.Fatalf("%+v", r)
	}
	if l := w2.list(); l[0].CanWatch {
		t.Fatalf("%+v", l)
	}
	rule.Watchable = true
	ps[0].must("rules", "rules", rule)

	// Penonton bisa ikut main, dan yang dikeluarkan tidak bisa menonton lagi.
	w2.must("watch", "code", code, "pin", "0071")
	w2.must("join", "code", code, "pin", "0071")
	if w2.room.Watching || w2.room.You != 2 || w2.room.Watchers != 0 {
		t.Fatalf("%+v", w2.room)
	}
	ps[0].until("bertiga", func(v *room.View) bool { return len(v.Seats) == 3 })
	ps[0].must("kick", "seat", ps[0].room.Seats[2].ID)
	w2.gone("dikeluarkan")
	if r := w2.ask("watch", "code", code, "pin", "0071"); r.Code != "kicked" {
		t.Fatalf("%+v", r)
	}

	// Room privat tidak bisa ditonton walaupun aturannya membolehkan.
	c := e.join("Privat")
	c.must("create", "rules", rule)
	x := e.join("Lain")
	if r := x.ask("watch", "code", c.room.Code); r.Code != "not_watchable" {
		t.Fatalf("%+v", r)
	}
	if r := c.ask("watch", "code", code, "pin", "0071"); r.Code != "already_in_room" {
		t.Fatalf("%+v", r)
	}
}

func TestWatchersAreLimitedAndSwitchRooms(t *testing.T) {
	e := newEnv(t)
	a, b := publicTable(e, 1, watchable)[0], publicTable(e, 1, watchable)[0]
	w := e.join("Penonton")
	w.must("watch", "code", a.room.Code)
	w.must("watch", "code", b.room.Code)
	a.until("ditinggal", func(v *room.View) bool { return v.Watchers == 0 })
	b.until("ditonton", func(v *room.View) bool { return v.Watchers == 1 })
	// Membuka room sendiri berhenti menonton, dan keadaan room lama tidak menimpa.
	w.must("practice", "bots", 1)
	b.until("ditinggal", func(v *room.View) bool { return v.Watchers == 0 })
	b.must("add_bot")
	w.must("ping")
	if w.room.Mode != room.ModePractice {
		t.Fatalf("%+v", w.room)
	}
	visitor := func() *player { // langsung didaftarkan, karena pendaftaran dibatasi per alamat
		_, token, err := e.srv.Players.CreatePlayer(t.Context(), "Ramai", "yaki", e.srv.Terms.Version, "")
		if err != nil {
			t.Fatal(err)
		}
		return e.dial(token)
	}
	for range 20 {
		visitor().must("watch", "code", a.room.Code)
	}
	if r := visitor().ask("watch", "code", a.room.Code); r.Code != "watch_full" {
		t.Fatalf("%+v", r)
	}
}

// Penonton tidak membuat room tetap hidup, dan ikut diberi tahu saat ditutup.
func TestWatchersDoNotKeepRoomAlive(t *testing.T) {
	e := newEnv(t, func(o *room.Options) { o.IdleTTL, o.SeatGrace = 80*time.Millisecond, time.Minute })
	a := publicTable(e, 1, watchable)[0]
	w := e.join("Penonton")
	w.must("watch", "code", a.room.Code)
	a.conn.CloseNow()
	w.gone("ditutup")
	if !strings.Contains(w.raw[len(w.raw)-1], "Room ditutup.") {
		t.Fatal(w.raw[len(w.raw)-1])
	}
}

func TestWatchAfterRestartAndDisconnect(t *testing.T) {
	e := newEnv(t)
	ps := publicTable(e, 2, watchable)
	code := ps[0].room.Code
	w := e.join("Penonton")
	w.must("watch", "code", code)
	w.conn.CloseNow()
	ps[0].until("terputus", func(v *room.View) bool { return v.Watchers == 0 })
	ps[0].must("start")
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	e, _ = e.restart()
	w = e.dial(w.token)
	w.must("watch", "code", code) // sebelum pemainnya kembali
	if !w.room.Match.Paused {
		t.Fatalf("%+v", w.room.Match)
	}
	ps = e.back(ps...)
	finishMatch(ps...)
	w.until("selesai", finished)
}

// Penonton bisa ditantang duel, dan duelnya mengakhiri tontonannya.
func TestWatcherCanStartDuel(t *testing.T) {
	e := newEnv(t)
	host := publicTable(e, 1, watchable)[0]
	a, w := e.join("Edwin"), e.join("Penonton")
	w.must("watch", "code", host.room.Code)
	a.must("challenge", "player", w.people().Code)
	w.untilDuel("tantangan", func(m duel.Message) bool { return len(m.Incoming) == 1 })
	w.must("answer", "challenge", w.duel.Incoming[0].ID, "accept", true)
	w.until("duel berjalan", func(v *room.View) bool { return !v.Watching && v.Status == room.StatusPlaying })
	host.until("ditinggal", func(v *room.View) bool { return v.Watchers == 0 })
}

// Room publik boleh ditonton sejak dibuat, juga room yang disimpan sebelum
// pilihannya ada. Yang dimatikan pembuatnya tetap mati.
func TestPublicRoomsAreWatchableByDefault(t *testing.T) {
	e := newEnv(t)
	a, b := e.join("Edwin"), e.join("Meiske")
	a.must("create", "public", true)
	rule := rules.DefaultConfig()
	rule.Watchable = false
	b.must("create", "public", true, "rules", rule)
	c := e.join("Privat")
	c.must("create")
	e.srv.Rooms.Shutdown()
	rows := e.rows()
	for i := range rows { // seperti disimpan versi sebelum pilihannya ada
		rows[i].State = []byte(strings.Replace(string(rows[i].State), `"watchable":true,`, "", 1))
	}
	n, _ := e.revive(rows)
	n.back(a, b, c)
	w := n.join("Penonton")
	w.must("watch", "code", a.room.Code)
	w.must("leave")
	for _, p := range []*player{b, c} {
		if r := w.ask("watch", "code", p.room.Code); r.Code != "not_watchable" {
			t.Fatalf("%+v", r)
		}
	}
}
