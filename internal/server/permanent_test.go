package server

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

func permanent(mut ...func(*room.Options)) func(*room.Options) {
	return func(o *room.Options) {
		cfg := rules.DefaultConfig()
		cfg.TurnSeconds = 0
		o.Permanent = room.DefaultPermanent(cfg)
		o.Countdown, o.ReadyTime, o.ResultTime = 60*time.Millisecond, time.Minute, time.Minute
		for _, m := range mut {
			m(o)
		}
	}
}

const brene, gorak = "BREBO", "GORAK"

func (p *player) ready(on bool) { p.t.Helper(); p.must("ready", "accept", on) }

func counting(v *room.View) bool { return v.StartInMS > 0 }

func sit(e *env, code string, names ...string) (ps []*player) {
	e.t.Helper()
	for _, n := range names {
		p := e.join("Pemain " + n)
		p.must("join", "code", code)
		ps = append(ps, p)
	}
	return ps
}

func seats(n int) func(*room.View) bool {
	return func(v *room.View) bool { return v.Status == room.StatusLobby && len(v.Seats) == n }
}

// Room permanen selalu ada di bawah room buatan pemain, juga saat kosong dan saat
// tidak bisa dimasuki.
func TestPermanentRoomsListedLast(t *testing.T) {
	e := newEnv(t, permanent(func(o *room.Options) { o.MaxRooms = 1 }))
	a := e.join("Edwin")
	l := a.list()
	want := room.Listing{Code: brene, Name: "Room Brenebon", Max: 6, Packs: 1, State: room.ListingOpen, CanJoin: true, CanWatch: true, Permanent: true}
	if len(l) != 3 || l[0] != want || l[1].Name != "Room Goraka" || l[1].Code != gorak {
		t.Fatalf("%+v", l)
	}
	publicTable(e, 2, watchable) // room permanen tidak memakai jatah MaxRooms
	ps := sit(e, brene, "A", "B")
	ps[0].ready(true)
	ps[1].ready(true)
	ps[0].until("mulai", dealt)
	l = a.list()
	if len(l) != 4 || l[0].Permanent || l[1].Code != brene || l[1].CanJoin || !l[1].CanWatch || l[1].State != room.ListingPlaying || l[2].Code != gorak {
		t.Fatalf("%+v", l)
	}
	if r := a.ask("join", "code", brene); r.Code != "room_playing" {
		t.Fatalf("%+v", r)
	}
}

func TestPermanentRoomHasNoOwner(t *testing.T) {
	e := newEnv(t, permanent())
	ps := sit(e, gorak, "A", "B")
	v := ps[0].room
	if v.Host != -1 || !v.Permanent || v.Mode != room.ModePublic || v.Name != "Room Goraka" || v.Rules.MaxPlayers != 6 || v.Locked {
		t.Fatalf("%+v", v)
	}
	for _, kind := range []string{"start", "lobby", "add_bot", "kick", "rules", "pin", "name"} {
		if r := ps[0].ask(kind, "seat", ps[1].room.Seats[1].ID, "rules", v.Rules, "pin", "123", "name", "x"); r.Code != "no_owner" {
			t.Errorf("%s: %+v", kind, r)
		}
	}
	// Room biasa tidak punya tombol Siap.
	c := e.join("Pemain C")
	c.must("create", "public", true)
	if r := c.ask("ready", "accept", true); r.Code != "no_ready" {
		t.Fatalf("%+v", r)
	}
}

// Hitungan mundur hanya berjalan selama semua yang duduk siap.
func TestPermanentCountdown(t *testing.T) {
	e := newEnv(t, permanent(func(o *room.Options) { o.Countdown = 300 * time.Millisecond }))
	ps := sit(e, brene, "A", "B")
	a, b := ps[0], ps[1]
	a.ready(true)
	if counting(a.room) {
		t.Fatal("satu orang belum cukup")
	}
	b.ready(true)
	a.until("hitungan", counting)

	stopped := func(v *room.View) bool { return v.Status == room.StatusLobby && !counting(v) }
	b.ready(false)
	a.until("batal siap", stopped)
	b.ready(true)
	a.until("hitungan", counting)
	c := sit(e, brene, "C")[0]
	a.until("ada yang duduk", stopped)
	c.ready(true)
	a.until("hitungan", counting)
	c.conn.CloseNow()
	a.until("terputus", func(v *room.View) bool { return stopped(v) && !v.Seats[2].Connected && !v.Seats[2].WantsNext })
	c = e.back(c)[0]
	if c.room.Seats[2].WantsNext {
		t.Fatal("harus menekan Siap lagi")
	}
	c.must("leave")
	a.until("yang pergi tidak ditunggu", func(v *room.View) bool { return len(v.Seats) == 2 && counting(v) })
	time.Sleep(100 * time.Millisecond)
	e.rec.mu.Lock()
	n := len(e.rec.started)
	e.rec.mu.Unlock()
	if n != 0 {
		t.Fatal("hitungan diulang dari awal")
	}
	a.until("mulai", dealt)
	b.until("mulai", dealt)
	if len(a.room.Seats) != 2 || a.room.Seats[0].WantsNext {
		t.Fatalf("%+v", a.room.Seats)
	}
}

// Sesudah permainan semua menekan Siap lagi, dan orang baru bisa ikut duduk.
func TestPermanentNextGame(t *testing.T) {
	e := newEnv(t, permanent(func(o *room.Options) { o.Countdown = 200 * time.Millisecond }))
	ps := sit(e, brene, "A", "B")
	c := e.join("Pemain C")
	for _, p := range ps {
		p.ready(true)
	}
	ps[0].until("mulai", dealt)
	ps[1].until("mulai", dealt)
	finishMatch(ps...)
	if r := c.ask("join", "code", brene); r.Code != "room_result" {
		t.Fatalf("%+v", r)
	}
	ps[0].must("rematch")
	if ps[0].room.Status != room.StatusFinished {
		t.Fatal("masih menunggu yang satu lagi")
	}
	ps[1].must("rematch")
	ps[0].until("hitungan di lobi", counting)
	c.must("join", "code", brene)
	ps[0].until("orang baru ditunggu", func(v *room.View) bool { return len(v.Seats) == 3 && !counting(v) && v.Seats[0].WantsNext })
	c.ready(true)
	for _, p := range append(ps, c) {
		p.until("permainan kedua", func(v *room.View) bool { return dealt(v) && v.Match.No == 2 && len(v.Seats) == 3 })
	}
	total := 0
	for _, s := range c.room.Seats {
		total += *s.Score
	}
	if total != 1 {
		t.Fatalf("skor tetap: %+v", c.room.Seats)
	}
}

func TestPermanentResultCloses(t *testing.T) {
	e := newEnv(t, permanent(func(o *room.Options) { o.ResultTime = 100 * time.Millisecond }))
	ps := sit(e, brene, "A", "B")
	for _, p := range ps {
		p.ready(true)
	}
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	finishMatch(ps...)
	ps[0].until("kembali ke lobi sendiri", seats(2))
	sit(e, brene, "C")
}

// Yang tidak menekan Siap jadi penonton, dan bisa duduk lagi.
func TestPermanentAbsentPlayerWatches(t *testing.T) {
	e := newEnv(t, permanent(func(o *room.Options) { o.ReadyTime = 200 * time.Millisecond }))
	ps := sit(e, brene, "A", "B", "C")
	a, b, c := ps[0], ps[1], ps[2]
	a.ready(true)
	time.Sleep(400 * time.Millisecond)
	a.must("ping")
	if len(a.room.Seats) != 3 {
		t.Fatal("dua orang yang belum siap tidak diburu satu orang")
	}
	b.ready(true)
	c.until("diminta", func(v *room.View) bool { return v.You == 2 && v.Seats[2].LateInMS > 0 })
	c.until("jadi penonton", func(v *room.View) bool { return v.Watching && v.You == -1 && len(v.Seats) == 2 })
	a.until("mulai tanpa C", dealt)
	c.until("menonton", dealt)
	if len(c.room.Match.Mine.Hand) != 0 {
		t.Fatal("penonton tidak punya kartu")
	}
	if r := c.ask("join", "code", brene); r.Code != "room_playing" {
		t.Fatalf("%+v", r)
	}
}

// Satu orang yang diam sendirian tidak diusir, tapi room penuh yang diam dibuka.
func TestPermanentFullIdleRoomOpens(t *testing.T) {
	e := newEnv(t, permanent(func(o *room.Options) { o.ReadyTime = 60 * time.Millisecond }))
	a := sit(e, brene, "A")[0]
	time.Sleep(500 * time.Millisecond)
	a.must("ping")
	if a.room == nil || a.room.Watching {
		t.Fatal("masih boleh duduk")
	}
	sit(e, brene, "B", "C", "D", "E", "F")
	a.until("kursi dilepas", func(v *room.View) bool { return v.Watching })
	g := e.join("Pemain G")
	g.listUntil("terbuka", func(l []room.Listing) bool { return l[0].CanJoin })
}

// Dua orang berebut kursi terakhir.
func TestPermanentLastSeat(t *testing.T) {
	e := newEnv(t, permanent())
	sit(e, brene, "A", "B", "C", "D", "E")
	x, y := e.join("Pemain X"), e.join("Pemain Y")
	var wg sync.WaitGroup
	codes := make([]string, 2)
	for i, p := range []*player{x, y} {
		wg.Go(func() { codes[i] = p.ask("join", "code", brene).Code })
	}
	wg.Wait()
	slices.Sort(codes)
	if codes[0] != "" || codes[1] != "room_full" {
		t.Fatal(codes)
	}
}

// Begitu orang terakhir pergi, semuanya mulai dari awal dan penonton tetap ada.
func TestPermanentStartsAfresh(t *testing.T) {
	e := newEnv(t, permanent())
	w := e.join("Penonton")
	w.must("watch", "code", brene)
	if v := w.room; !v.Watching || v.Seats == nil || len(v.Seats) != 0 || v.Host != -1 {
		t.Fatalf("%+v", v)
	}
	ps := sit(e, brene, "A", "B")
	for _, p := range ps {
		p.ready(true)
	}
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	finishMatch(ps...)
	ps[0].must("leave")
	ps[1].must("leave")
	w.until("kosong lagi", seats(0))
	e.rec.mu.Lock()
	n := len(e.rec.closed)
	e.rec.mu.Unlock()
	if n != 1 {
		t.Fatal(n)
	}
	c := sit(e, brene, "C")[0]
	if v := c.room; len(v.Seats) != 1 || *v.Seats[0].Score != 0 || v.Match != nil || v.Watchers != 1 {
		t.Fatalf("%+v", v)
	}
	ps[0].must("join", "code", brene)
	if *ps[0].room.Seats[1].Score != 0 {
		t.Fatal("skor lama terbawa")
	}
	// Ditinggal di tengah permainan juga membuka room lagi.
	c.ready(true)
	ps[0].ready(true)
	c.until("mulai", dealt)
	c.must("leave")
	ps[0].must("leave")
	w.until("kosong lagi", seats(0))
	if l := w.list(); l[0].Players != 0 || !l[0].CanJoin {
		t.Fatalf("%+v", l)
	}
	w.must("join", "code", brene)
	if w.room.Watching || w.room.Watchers != 0 {
		t.Fatalf("%+v", w.room)
	}
}

// Yang terputus kehilangan kursi, dan room yang ditinggal semua orang kosong lagi.
func TestPermanentDisconnected(t *testing.T) {
	e := newEnv(t, permanent(func(o *room.Options) { o.SeatGrace = 80 * time.Millisecond }))
	ps := sit(e, brene, "A", "B")
	ps[1].conn.CloseNow()
	ps[0].until("kursi B lepas", seats(1))
	ps[0].conn.CloseNow()
	c := e.join("Pemain C")
	c.listUntil("kosong", func(l []room.Listing) bool { return l[0].Players == 0 && l[0].Permanent })
}

func TestPermanentSurvivesRestart(t *testing.T) {
	e := newEnv(t, permanent())
	ps := sit(e, brene, "A", "B")
	for _, p := range ps {
		p.ready(true)
	}
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	ps[ps[0].room.Match.Turn].playOne()
	seq := 1
	lobby := sit(e, gorak, "C", "D")
	lobby[0].ready(true)

	// Aturan bawaan berubah bersama update server.
	changed := permanent(func(o *room.Options) {
		for i := range o.Permanent {
			o.Permanent[i].Rules.Packs = 2
		}
	})
	e, kept := e.restart(changed)
	if len(kept.Rooms) != 2 || len(kept.Matches) != 1 {
		t.Fatalf("%+v", kept)
	}
	ps, lobby = e.back(ps...), e.back(lobby...)
	if v := ps[0].room; v.Code != brene || !v.Permanent || v.Host != -1 || v.Match == nil || v.Match.Seq < seq || v.Rules.Packs != 1 {
		t.Fatalf("%+v", v)
	}
	if v := lobby[0].room; v.Code != gorak || v.Rules.Packs != 2 || v.Seats[0].WantsNext || len(v.Seats) != 2 {
		t.Fatalf("%+v", v)
	}
	if l := e.join("Pemain E").list(); len(l) != 3 {
		t.Fatalf("%+v", l)
	}
	ps[0].until("lanjut", func(v *room.View) bool { return !v.Match.Paused })
	ps[1].until("lanjut", func(v *room.View) bool { return !v.Match.Paused })
	finishMatch(ps...)
	for _, p := range ps {
		p.must("rematch")
	}
	ps[0].until("aturan baru di permainan berikutnya", func(v *room.View) bool { return dealt(v) && v.Match.No == 2 && v.Rules.Packs == 2 })

	// Room kosong tidak disimpan, tapi tetap ada sesudah server menyala.
	for _, p := range append(ps, lobby...) {
		p.must("leave")
	}
	e, kept = e.restart(permanent())
	if len(kept.Rooms) != 0 {
		t.Fatalf("%+v", kept)
	}
	if l := e.join("Pemain F").list(); len(l) != 3 || l[0].Players != 0 {
		t.Fatalf("%+v", l)
	}
}
