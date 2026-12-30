package server

import (
	"slices"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

func dealLimit(d time.Duration) func(*room.Options) {
	return func(o *room.Options) { o.DealLimit = d }
}

func dealt(v *room.View) bool    { return v.Match != nil && v.Match.Deal == nil }
func watching(v *room.View) bool { return v.Match != nil && v.Match.Deal != nil && v.Match.Deal.Watch }

func (p *player) seen(match int) { p.t.Helper(); p.must("dealt", "turn", room.Turn{Match: match}) }

func (p *player) stillDealing(after time.Duration) {
	p.t.Helper()
	time.Sleep(after)
	p.must("ping")
	if m := p.room.Match; m.Deal == nil || m.Seq != 0 || m.TimeLeftMS != 0 {
		p.t.Fatalf("permainan sudah berjalan sebelum kartu selesai dibagikan: %+v", m)
	}
}

func TestMatchWaitsForDealing(t *testing.T) {
	e := newEnv(t, unshuffled, dealLimit(time.Minute))
	ps := table(e, 2, func(c *rules.Config) { c.TurnSeconds = 30 })
	ps[0].must("add_bot")
	ps[0].must("start")
	for _, p := range ps {
		p.until("pembagian", watching)
		if p.room.Match.Deal.First != 0 {
			t.Fatal("pertandingan pertama dibagikan mulai kursi 0")
		}
	}
	// Kursi 0 memegang 3♣, tapi belum boleh mengeluarkannya.
	if r := ps[0].ask("play", "turn", ps[0].turn(), "cards", cards("3C")); r.Code != "dealing" {
		t.Fatalf("langkah saat kartu dibagikan: %+v", r)
	}
	ps[0].seen(99) // pertandingan lain tidak dihitung
	ps[0].seen(1)
	ps[0].stillDealing(30 * time.Millisecond)
	if ps[0].room.Match.Deal.Watch {
		t.Fatal("pemain 1 sudah selesai melihat")
	}
	ps[1].seen(1)
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	if ms := ps[0].room.Match.TimeLeftMS; ms < 29_000 || ms > 30_000 {
		t.Fatalf("waktu giliran harus utuh sesudah pembagian, sisa %d ms", ms)
	}
	ps[0].must("play", "turn", ps[0].turn(), "cards", cards("3C"))
	ps[1].seen(1) // terlambat, tidak berpengaruh
}

func TestDealingLimitAndDisconnect(t *testing.T) {
	t.Run("layar yang diam", func(t *testing.T) {
		e := newEnv(t, dealLimit(100*time.Millisecond))
		ps := table(e, 2, nil)
		start := time.Now()
		ps[0].must("start")
		ps[0].seen(1)
		ps[0].until("mulai", dealt)
		if d := time.Since(start); d < 90*time.Millisecond {
			t.Fatalf("mulai sesudah %v", d)
		}
	})
	t.Run("pemain terputus lalu kembali", func(t *testing.T) {
		e := newEnv(t, dealLimit(time.Minute), func(o *room.Options) { o.DisconnectGrace = time.Minute })
		ps := table(e, 2, nil)
		ps[0].must("start")
		ps[1].until("pembagian", watching)
		ps[1].conn.CloseNow()
		ps[0].until("terputus", func(v *room.View) bool { return !v.Seats[1].Connected })
		back := e.dial(ps[1].token)
		back.until("kembali", func(v *room.View) bool { return v.Match != nil })
		if d := back.room.Match.Deal; d == nil || d.Watch {
			t.Fatalf("yang menyambung ulang tidak mengulang animasi: %+v", d)
		}
		ps[0].seen(1)
		back.until("mulai", dealt)
	})
	t.Run("pemain keluar", func(t *testing.T) {
		e := newEnv(t, dealLimit(time.Minute))
		ps := table(e, 2, nil)
		ps[0].must("start")
		ps[0].seen(1)
		ps[1].must("leave")
		ps[0].until("mulai", dealt)
	})
}

// Lawan komputer, sampai selesai, lalu main lagi: pembagian muncul lagi.
func TestDealingEveryMatch(t *testing.T) {
	e := newEnv(t, dealLimit(time.Minute))
	p := e.join("Edwin")
	cfg := rules.DefaultConfig()
	cfg.TurnSeconds = 0
	p.must("practice", "bots", 3, "rules", cfg)
	for match := 1; match <= 3; match++ {
		p.until("pembagian", watching)
		if p.room.Match.No != match || p.room.Match.Deal.First != (match-1)%4 {
			t.Fatalf("pertandingan %d: %+v", match, p.room.Match.Deal)
		}
		p.stillDealing(20 * time.Millisecond) // komputer juga menunggu
		p.seen(match)
		finishMatch(p)
		p.must("rematch")
	}
	if len(e.decks) != 4 || slices.Equal(e.decks[0], e.decks[1]) || slices.Equal(e.decks[1], e.decks[2]) {
		t.Fatal("setiap pertandingan harus dikocok ulang")
	}
}

// Empat kartu sama yang menang saat dibagi: hasilnya ada, animasinya tetap, dan
// kembali ke lobi di tengahnya tidak meninggalkan sisa.
func TestInstantWinWhileDealing(t *testing.T) {
	fours := func(o *room.Options) {
		o.Shuffle = func(d []rules.Card) { d[1], d[4], d[3], d[6] = d[4], d[1], d[6], d[3] } // kursi 0 memegang keempat 3
	}
	e := newEnv(t, fours, dealLimit(50*time.Millisecond))
	ps := table(e, 2, func(c *rules.Config) { c.FourKind = rules.FourInstant })
	ps[0].must("start")
	ps[1].until("pembagian", watching)
	if !finished(ps[1].room) || ps[1].room.Match.Result == nil {
		t.Fatal("susunan dek ini harus menang saat dibagi")
	}
	ps[1].until("selesai dibagikan", func(v *room.View) bool { return finished(v) && dealt(v) })
	ps[0].must("lobby")
	ps[0].until("lobi", func(v *room.View) bool { return v.Status == room.StatusLobby })
	ps[0].must("start")
	ps[0].until("pembagian lagi", func(v *room.View) bool { return watching(v) && v.Match.No == 2 })
	ps[0].must("lobby")
	time.Sleep(80 * time.Millisecond)
	ps[0].must("ping")
	if ps[0].room.Status != room.StatusLobby || ps[0].room.Match != nil {
		t.Fatalf("lobi berubah: %+v", ps[0].room)
	}
}
