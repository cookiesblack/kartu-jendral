package server

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/cookiesblack/kartu-jendral/internal/duel"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/store"
)

func (p *player) people() people { p.t.Helper(); return *p.must("people").People }

func (p *player) untilDuel(what string, ok func(duel.Message) bool) {
	p.t.Helper()
	for !ok(p.duel) {
		p.read()
	}
}

func (p *player) untilNews(text string) {
	p.t.Helper()
	for !slices.Contains(p.news, text) {
		p.read()
	}
}

func (p *player) refused(code, kind string, extra ...any) {
	p.t.Helper()
	if r := p.ask(kind, extra...); r.OK || r.Code != code {
		p.t.Fatalf("%s: %+v, mau %s", kind, r, code)
	}
}

func names(l []duel.Person) (out []string) {
	for _, p := range l {
		out = append(out, p.Name)
	}
	return out
}

func TestTopTenAndDuel(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.join("Edwin"), e.join("Meiske"), e.join("Jantje")
	mem := e.srv.Players.(*memPlayers)
	mem.top = []store.Record{
		{Player: mem.list[1], Wins: 9, Matches: 12},
		{Player: room.Player{ID: 50, Name: "Jauh", Avatar: "anoa"}, Wins: 4, Matches: 4},
		{Player: mem.list[0], Wins: 1, Matches: 7},
	}
	top := a.people().Top
	if len(top) != 3 || top[0].Name != "Meiske" || top[0].Wins != 9 || top[0].Status != duel.Online || top[1].Status != duel.Offline {
		t.Fatalf("%+v", top)
	}

	a.refused("duel_offline", "challenge", "player", top[1].Code)
	a.refused("duel_offline", "challenge", "player", "salah")
	a.refused("duel_self", "challenge", "player", a.people().Code)
	a.must("challenge", "player", top[0].Code)
	c.must("challenge", "player", top[0].Code)
	b.untilDuel("dua tantangan", func(m duel.Message) bool { return len(m.Incoming) == 2 })
	if b.duel.Incoming[0].With.Name != "Edwin" {
		t.Fatalf("%+v", b.duel)
	}
	b.must("answer", "challenge", b.duel.Incoming[0].ID, "accept", true)
	c.untilNews("Meiske sudah mulai main dengan orang lain.")
	for _, p := range []*player{a, b} {
		p.until("duel berjalan", func(v *room.View) bool { return v.Status == room.StatusPlaying })
		if len(p.room.Seats) != 2 || p.room.Rules.MaxPlayers != 2 || p.room.Mode != room.ModePrivate {
			t.Fatalf("%+v", p.room)
		}
	}
	c.refused("duel_busy", "challenge", "player", top[0].Code)
	c.refused("room_playing", "join", "code", a.room.Code)
	finishMatch(a, b)
	a.must("leave")
	b.must("leave")
	c.must("challenge", "player", a.people().Code)

	// Masuk room lain menggugurkan tantangan.
	c.must("create")
	a.untilNews("Jantje sudah mulai main.")
}

func TestDuelRematchKeepsSeats(t *testing.T) {
	e := newEnv(t)
	a, b := e.join("Edwin"), e.join("Meiske")
	b.must("challenge", "player", a.people().Code)
	a.untilDuel("tantangan", func(m duel.Message) bool { return len(m.Incoming) == 1 })
	a.must("answer", "challenge", a.duel.Incoming[0].ID, "accept", true)
	a.until("main", func(v *room.View) bool { return v.Match != nil })
	b.until("main", func(v *room.View) bool { return v.Match != nil })
	finishMatch(a, b)
	a.must("rematch")
	b.must("rematch")
	a.until("main lagi", func(v *room.View) bool { return v.Match != nil && v.Match.No == 2 })
	// Terputus di tengah duel lalu kembali ke kursi yang sama.
	a.conn.CloseNow()
	again := e.dial(a.token)
	again.until("kembali", func(v *room.View) bool { return v.Match != nil && v.Match.No == 2 })
}

func TestFriendsNeedConfirmation(t *testing.T) {
	e := newEnv(t)
	a, b, c := e.join("Edwin"), e.join("Edwin"), e.join("Jantje") // dua nama sama
	codeA, codeB := a.people().Code, b.people().Code
	if codeA == codeB {
		t.Fatal("kode sama")
	}
	a.refused("friend_self", "befriend", "player", codeA)
	a.refused("no_such_player", "befriend", "player", room.Player{ID: 999}.Code())
	a.refused("no_such_player", "befriend", "player", "")
	a.must("befriend", "player", strings.ToLower(codeB))
	b.untilNews("Edwin ingin berteman denganmu.")
	a.refused("already_asked", "befriend", "player", codeB)
	a.refused("request_gone", "accept_friend", "player", codeB) // peminta tidak bisa mengonfirmasi sendiri
	if pa, pb := a.people(), b.people(); len(pa.Friends)+len(pb.Friends)+len(pa.Requests)+len(pb.Sent) != 0 || pa.Sent[0].Code != codeB || pb.Requests[0].Code != codeA {
		t.Fatalf("%+v %+v", pa, pb)
	}
	b.must("accept_friend", "player", codeA)
	a.untilNews("Edwin sekarang temanmu.")
	if f := a.people().Friends; len(f) != 1 || f[0].Code != codeB || f[0].Status != duel.Online {
		t.Fatalf("%+v", f)
	}
	a.refused("already_friends", "befriend", "player", codeB)

	// Menolak menghapus permintaan, dan menghapus teman berlaku untuk keduanya.
	c.must("befriend", "player", codeA)
	a.must("unfriend", "player", c.people().Code)
	if s := c.people().Sent; len(s) != 0 {
		t.Fatalf("%+v", s)
	}
	b.must("unfriend", "player", codeA)
	b.refused("request_gone", "unfriend", "player", codeA)
	if f := a.people().Friends; len(f) != 0 {
		t.Fatalf("%+v", f)
	}

	// Permintaan yang bersilangan langsung menjadi pertemanan.
	a.must("befriend", "player", c.people().Code)
	c.must("befriend", "player", codeA)
	if f := names(a.people().Friends); !slices.Equal(f, []string{"Jantje"}) {
		t.Fatalf("%v", f)
	}
}

func TestIPsRecordedButNeverSent(t *testing.T) {
	e := newEnv(t)
	e.srv.TrustProxy = true
	mem := e.srv.Players.(*memPlayers)
	for header, want := range map[string]string{
		"":                             "127.0.0.1",
		"203.0.113.9":                  "203.0.113.9",
		"6.6.6.6, 203.0.113.10":        "203.0.113.10", // yang kiri bisa dipalsukan
		"::ffff:203.0.113.11":          "203.0.113.11",
		"2001:DB8:0::1":                "2001:db8::1",
		"<script>":                     "127.0.0.1",
		"203.0.113.9, tidak diketahui": "127.0.0.1",
	} {
		r, _ := http.NewRequest("GET", "/", nil)
		r.RemoteAddr = "[::ffff:127.0.0.1]:5000"
		if header != "" {
			r.Header.Set("X-Forwarded-For", header)
		}
		if got := e.srv.clientIP(r); got != want {
			t.Errorf("%q: %s, mau %s", header, got, want)
		}
	}

	a, b := e.join("Edwin"), e.join("Meiske")
	b.must("befriend", "player", a.people().Code)
	b.must("challenge", "player", a.people().Code)
	a.untilDuel("tantangan", func(m duel.Message) bool { return len(m.Incoming) == 1 })
	a.must("answer", "challenge", a.duel.Incoming[0].ID, "accept", true)
	a.people()
	// Sekali saat mendaftar dan sekali saat tersambung.
	if want := []string{"1 127.0.0.1", "1 127.0.0.1", "2 127.0.0.1", "2 127.0.0.1"}; !slices.Equal(mem.ips, want) {
		t.Fatalf("%v", mem.ips)
	}
	for _, raw := range append(a.raw, b.raw...) {
		if strings.Contains(raw, "127.0.0.1") {
			t.Fatalf("IP terkirim ke pemain: %s", raw)
		}
	}
}

func TestActivePlayers(t *testing.T) {
	e := newEnv(t)
	a := e.join("Edwin")
	if got := a.must("active", "seed", 1).Active; got == nil || got.Players == nil || len(got.Players) != 0 || got.More {
		t.Fatalf("%+v", got)
	}
	others := map[string]*player{}
	for _, name := range []string{"Ani", "Budi", "Cici", "Dedi", "Evi", "Fani", "Gani"} {
		others[name] = e.join(name)
		others[name].must("ping") // dijawab sesudah ia tercatat online
	}
	got := a.must("active", "seed", 1).Active
	if len(got.Players) != 5 || !got.More || slices.Contains(names(got.Players), "Edwin") {
		t.Fatalf("%+v", got)
	}
	all := a.must("active", "seed", 1, "limit", 10).Active
	if len(all.Players) != 7 || all.More || !slices.Equal(names(all.Players)[:5], names(got.Players)) {
		t.Fatalf("%+v", all)
	}
	// Yang masuk room hilang dari daftar, dan sisanya bisa langsung ditantang.
	others["Ani"].must("create")
	all = a.must("active", "seed", 1, "limit", 10).Active
	if len(all.Players) != 6 || slices.Contains(names(all.Players), "Ani") {
		t.Fatalf("%+v", all)
	}
	rival := others[all.Players[0].Name]
	a.must("challenge", "player", all.Players[0].Code)
	rival.untilDuel("tantangan", func(m duel.Message) bool { return len(m.Incoming) == 1 })
}
