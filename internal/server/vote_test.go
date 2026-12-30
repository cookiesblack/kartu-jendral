package server

import (
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

func voting(v *room.View) bool   { return v.Match != nil && v.Match.Vote != nil }
func noVote(v *room.View) bool   { return v.Match != nil && v.Match.Vote == nil }
func second(v *room.View) bool   { return v.Match != nil && v.Match.No == 2 }
func voteID(p *player) int       { return p.room.Match.Vote.ID }
func (p *player) propose() reply { return p.ask("reshuffle", "turn", p.turn()) }

func playing(e *env, n int, mut func(*rules.Config)) []*player {
	ps := table(e, n, mut)
	ps[0].must("start")
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	return ps
}

func (e *env) endedRanks(i int) []int {
	e.rec.mu.Lock()
	defer e.rec.mu.Unlock()
	return e.rec.ended[i].Ranks
}

func TestReshuffleNeedsEveryone(t *testing.T) {
	e := newEnv(t)
	ps := playing(e, 3, nil)
	turn := ps[ps[0].room.Match.Turn]
	if r := ps[1].ask("reshuffle", "turn", room.Turn{Match: 9}); r.Code != "stale_action" {
		t.Fatalf("%+v", r)
	}
	if r := ps[1].propose(); !r.OK {
		t.Fatalf("%+v", r)
	}
	for _, p := range ps {
		p.until("usulan", voting)
		if v := p.room.Match.Vote; v.By != 1 || !v.Agreed[1] || v.Agreed[0] || v.Agreed[2] || v.TimeLeftMS < 15000 {
			t.Fatalf("%+v", v)
		}
	}
	if r := turn.ask("play", "turn", turn.turn(), "cards", cards("3C")); r.Code != "voting" {
		t.Fatalf("meja harus berhenti: %+v", r)
	}
	if r := turn.ask("pass", "turn", turn.turn()); r.Code != "voting" {
		t.Fatalf("meja harus berhenti: %+v", r)
	}
	id := voteID(ps[0])
	ps[0].must("vote", "vote", id, "accept", true)
	ps[2].until("satu setuju", func(v *room.View) bool { return voting(v) && v.Match.Vote.Agreed[0] })
	if ps[2].room.Match.No != 1 {
		t.Fatal("belum semua setuju")
	}
	ps[2].must("vote", "vote", id, "accept", true)
	for _, p := range ps {
		p.until("kartu baru", second)
		if m := p.room.Match; m.Vote != nil || m.Seq != 0 || m.StartedBy != rules.StartOpeningCard {
			t.Fatalf("%+v", m)
		}
	}
	if e.endedRanks(0) != nil {
		t.Fatal("permainan yang batal tidak boleh punya pemenang")
	}
	if r := ps[2].ask("vote", "vote", id, "accept", false); r.Code != "vote_over" {
		t.Fatalf("jawaban terlambat: %+v", r)
	}

	// Pemenang tetap mulai kalau permainan berikutnya yang dikocok ulang.
	finishMatch(ps...)
	for _, p := range ps {
		p.must("rematch")
	}
	for _, p := range ps {
		p.until("main lagi", func(v *room.View) bool { return v.Match != nil && v.Match.No == 3 })
	}
	starter := ps[0].room.Match.Turn
	ps[0].propose()
	for _, p := range ps[1:] {
		p.until("usulan", voting)
		p.must("vote", "vote", voteID(p), "accept", true)
	}
	ps[0].until("kocok lagi", func(v *room.View) bool { return v.Match != nil && v.Match.No == 4 })
	if m := ps[0].room.Match; m.Turn != starter || m.StartedBy != rules.StartWinner {
		t.Fatalf("kursi %d mulai karena %s, mau %d", m.Turn, m.StartedBy, starter)
	}
}

func TestReshuffleRefused(t *testing.T) {
	e := newEnv(t)
	ps := playing(e, 3, func(c *rules.Config) { c.TurnSeconds = 60 })
	before := ps[0].room.Match
	time.Sleep(300 * time.Millisecond)
	ps[0].propose()
	ps[1].until("usulan", voting)
	if ps[1].room.Match.TimeLeftMS != 0 {
		t.Fatal("waktu giliran harus berhenti")
	}
	time.Sleep(700 * time.Millisecond)
	ps[1].must("vote", "vote", voteID(ps[1]), "accept", false)
	for _, p := range ps {
		p.until("usulan", func(v *room.View) bool { return voting(v) || p == ps[1] })
		p.until("lanjut", noVote)
		if m := p.room.Match; m.No != 1 || m.Turn != before.Turn || m.Seq != 0 {
			t.Fatalf("%+v", m)
		}
	}
	// Terpakai 0,3 detik sebelum usulan; 0,7 detik menunggu jawaban tidak dihitung.
	if left := ps[1].room.Match.TimeLeftMS; left < 59300 || left > 59750 {
		t.Fatalf("sisa waktu %d ms", left)
	}
	if r := ps[0].propose(); r.Code != "vote_wait" {
		t.Fatalf("harus menunggu dulu: %+v", r)
	}
	if r := ps[2].propose(); !r.OK { // orang lain masih boleh
		t.Fatalf("%+v", r)
	}
	ps[2].must("vote", "vote", voteID(ps[2]), "accept", false) // pengusul membatalkan
	ps[2].until("batal", noVote)
	finishMatch(ps...)
	if e.endedRanks(0) == nil {
		t.Fatal("permainan yang lanjut harus tetap punya pemenang")
	}
	if r := ps[1].propose(); r.Code != "not_playing" {
		t.Fatalf("sesudah selesai: %+v", r)
	}
}

func TestReshuffleTimesOutAndSurvivesReconnect(t *testing.T) {
	e := newEnv(t, func(o *room.Options) { o.VoteTime, o.VoteCooldown = 300*time.Millisecond, 50*time.Millisecond })
	ps := playing(e, 2, nil)
	ps[1].conn.CloseNow()
	ps[0].until("terputus", func(v *room.View) bool { return !v.Seats[1].Connected })
	ps[0].propose()
	ps[0].until("usulan", voting)
	if ps[0].room.Match.Vote.Agreed[1] {
		t.Fatal("yang terputus belum setuju")
	}
	ps[0].until("habis waktu", noVote)
	if ps[0].room.Match.No != 1 {
		t.Fatal("tidak menjawab berarti menolak")
	}
	time.Sleep(60 * time.Millisecond)
	ps[0].propose()
	back := e.dial(ps[1].token)
	back.until("melihat usulan sesudah kembali", voting)
	back.must("vote", "vote", voteID(back), "accept", true)
	back.until("kartu baru", second)
}

func TestReshuffleWhenPlayersLeave(t *testing.T) {
	e := newEnv(t)
	ps := playing(e, 3, nil)
	ps[0].propose()
	ps[1].until("usulan", voting)
	ps[0].must("leave")
	ps[1].until("pengusul keluar", noVote)
	if ps[1].room.Match.No != 1 {
		t.Fatal("usulan harus ikut batal")
	}
	// Yang keluar tidak ditunggu lagi.
	if r := ps[1].propose(); !r.OK {
		t.Fatalf("%+v", r)
	}
	ps[2].until("usulan kedua", func(v *room.View) bool { return voting(v) && v.Match.Vote.By == 1 })
	ps[2].must("vote", "vote", voteID(ps[2]), "accept", true)
	ps[2].until("kartu baru", second)

	ps[1].until("kartu baru", second)
	if r := ps[1].propose(); !r.OK {
		t.Fatalf("%+v", r)
	}
	ps[2].until("usulan ketiga", voting)
	ps[2].must("leave")
	ps[1].until("tinggal sendiri", func(v *room.View) bool { return v.Match.No == 3 })
}

// Lawan komputer langsung dikocok, dan yang sudah habis kartunya tetap ditanya.
func TestReshuffleBotsAndFinishedPlayers(t *testing.T) {
	e := newEnv(t)
	p := e.join("Edwin")
	p.must("practice", "bots", 3)
	p.until("mulai", dealt)
	if r := p.propose(); !r.OK {
		t.Fatalf("%+v", r)
	}
	p.until("kartu baru", second)

	for range 20 {
		e := newEnv(t)
		ps := playing(e, 3, nil)
		first := -1
		for first < 0 && !finished(ps[0].room) {
			p := ps[ps[0].room.Match.Turn]
			p.until("giliran", myTurn)
			seq := p.room.Match.Seq
			p.playOne()
			for _, q := range ps {
				q.until("langkah", func(v *room.View) bool { return v.Match.Seq > seq })
			}
			for i, n := range ps[0].room.Match.Places {
				if n == 1 {
					first = i
				}
			}
		}
		if finished(ps[0].room) {
			continue
		}
		ps[(first+1)%3].propose()
		ps[first].until("yang sudah habis ditanya", voting)
		other := ps[(first+2)%3]
		other.until("usulan", voting)
		other.must("vote", "vote", voteID(other), "accept", true)
		if other.room.Match.No != 1 {
			t.Fatal("yang sudah menang harus ditanya")
		}
		ps[first].must("vote", "vote", voteID(ps[first]), "accept", true)
		ps[first].until("kartu baru", second)
		if e.endedRanks(0) != nil {
			t.Fatal("kemenangannya ikut batal")
		}
		return
	}
	t.Fatal("tidak pernah ada pemenang")
}

func TestNoReshuffleWhileDealing(t *testing.T) {
	e := newEnv(t, dealLimit(time.Minute))
	ps := table(e, 2, nil)
	ps[0].must("start")
	ps[0].until("pembagian", watching)
	if r := ps[0].propose(); r.Code != "dealing" {
		t.Fatalf("%+v", r)
	}
}
