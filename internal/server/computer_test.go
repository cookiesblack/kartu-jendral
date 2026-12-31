package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/duel"
	"github.com/cookiesblack/kartu-jendral/internal/room"
)

const panada = "ROPAN"

func quick(o *room.Options) {
	o.ThinkDelay = func() time.Duration { return time.Millisecond }
	o.ReadyDelay = func() time.Duration { return 20 * time.Millisecond }
	o.EmoteChance = -1
}

func panadaOf(l []room.Listing) room.Listing {
	for _, x := range l {
		if x.Code == panada {
			return x
		}
	}
	return room.Listing{}
}

// Room Panada selalu berpenghuni, dan penghuninya tidak ditandai selain lewat
// pemberitahuan di room itu.
func TestPanadaListed(t *testing.T) {
	counts := map[int]bool{}
	for range 12 {
		e := newEnv(t, permanent(quick))
		l := e.join("Edwin").list()
		p := panadaOf(l)
		if p.Name != "Room Panada" || !p.Permanent || !p.Computers || !p.CanJoin || !p.CanWatch || p.Max != 6 || p.Players < 2 || p.Players > 3 {
			t.Fatalf("%+v", p)
		}
		if l[0].Computers || l[1].Computers || l[0].Players != 0 || l[1].Players != 0 {
			t.Fatalf("room lain tetap tanpa komputer: %+v", l)
		}
		counts[p.Players] = true
	}
	if len(counts) != 2 {
		t.Error("jumlahnya harus acak")
	}
}

func TestPanadaPlaysWithOnePerson(t *testing.T) {
	e := newEnv(t, permanent(quick))
	a := sit(e, panada, "A")[0]
	v := a.room
	n := len(v.Seats)
	if !v.Computers || n < 3 || v.Host != -1 {
		t.Fatalf("%+v", v)
	}
	for _, s := range v.Seats {
		if s.Bot || !s.Connected || s.Left {
			t.Fatalf("%+v", s)
		}
	}
	first := v.Seats[0].Name
	others := func(v *room.View) bool {
		for i, s := range v.Seats {
			if i != v.You && !s.WantsNext {
				return false
			}
		}
		return true
	}
	a.until("penghuni siap sendiri", others)
	time.Sleep(150 * time.Millisecond)
	a.must("ping")
	if a.room.Status != room.StatusLobby || counting(a.room) || a.room.Seats[a.room.You].LateInMS != 0 {
		t.Fatal("orangnya belum siap, jadi tidak boleh mulai atau diburu")
	}
	for game := 1; game <= 3; game++ {
		a.ready(true)
		a.until("mulai", func(v *room.View) bool { return dealt(v) && v.Match.No == game })
		finishMatch(a)
		if len(a.room.Seats) != n || a.room.Seats[0].Name != first {
			t.Fatalf("%+v", a.room.Seats)
		}
	}
	e.rec.mu.Lock()
	for _, m := range e.rec.ended {
		people := 0
		for _, p := range m.Players {
			if p.ID != 0 {
				people++
			}
		}
		if people != 1 || m.Ranks == nil {
			t.Errorf("%+v", m)
		}
	}
	e.rec.mu.Unlock()

	// Ditinggal di tengah permainan: penghuninya tetap, mejanya terbuka lagi.
	a.ready(true)
	a.until("mulai", func(v *room.View) bool { return dealt(v) && v.Match.No == 4 })
	a.must("leave")
	if p := panadaOf(a.list()); p.Players != n-1 || !p.CanJoin {
		t.Fatalf("%+v", p)
	}
	a.must("join", "code", panada)
	if a.room.Seats[0].Name != first || a.room.Match != nil {
		t.Fatalf("%+v", a.room)
	}
}

func TestPanadaWithTwoPeopleAndWatcher(t *testing.T) {
	e := newEnv(t, permanent(quick, func(o *room.Options) { o.ReadyTime = 300 * time.Millisecond }))
	w := e.join("Penonton")
	w.must("watch", "code", panada)
	if !w.room.Computers {
		t.Fatal("penonton juga diberi tahu")
	}
	ps := sit(e, panada, "A", "B")
	ps[0].ready(true)
	ps[1].until("yang belum siap jadi penonton", func(v *room.View) bool { return v.Watching })
	ps[0].until("mulai tanpa B", dealt)
	w.until("ikut melihat", dealt)
	finishMatch(ps[0])
}

func TestPanadaSurvivesRestart(t *testing.T) {
	slow := func(o *room.Options) { quick(o); o.ThinkDelay = func() time.Duration { return 30 * time.Millisecond } }
	e := newEnv(t, permanent(slow))
	a := sit(e, panada, "A")[0]
	a.ready(true)
	a.until("mulai", dealt)
	was := a.room.Seats
	e, kept := e.restart(permanent(slow))
	if len(kept.Matches) != 1 {
		t.Fatalf("%+v", kept)
	}
	a = e.back(a)[0]
	for i, s := range a.room.Seats {
		if s.Name != was[i].Name || s.Bot {
			t.Fatalf("%+v", a.room.Seats)
		}
	}
	a.until("lanjut", func(v *room.View) bool { return !v.Match.Paused })
	finishMatch(a)
	a.must("rematch")
	a.until("permainan berikutnya", func(v *room.View) bool { return dealt(v) && v.Match.No == 2 })
	a.must("leave")

	// Tanpa orang tidak ada yang disimpan, dan penghuninya baru lagi.
	e, kept = e.restart(permanent(slow))
	if len(kept.Rooms) != 0 {
		t.Fatalf("%+v", kept)
	}
	if p := panadaOf(e.join("Pemain B").list()); p.Players < 2 {
		t.Fatalf("%+v", p)
	}
}

func TestComputersEmote(t *testing.T) {
	e := newEnv(t, permanent(quick, func(o *room.Options) { o.EmoteChance = 1000 }))
	a := sit(e, panada, "A")[0]
	a.ready(true)
	a.until("mulai", dealt)
	a.must("emote", "emoji", "👍")
	seat := a.room.Seats[a.room.You].ID
	for {
		_, b, err := a.conn.Read(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var m room.EmoteMessage
		if json.Unmarshal(b, &m) == nil && m.Type == "emote" && m.Seat != seat {
			return
		}
	}
}

func TestDuelWithActiveComputer(t *testing.T) {
	e := newEnvWith(t, func(s *Server) {
		s.Computers, s.AnswerDelay = true, func() time.Duration { return 50 * time.Millisecond }
	}, permanent(quick))
	a := e.join("Edwin")
	r := a.must("active", "seed", 7).Active
	if !r.Computers || len(r.Players) < 3 || len(r.Players) > 5 {
		t.Fatalf("%+v", r)
	}
	rival := r.Players[0]
	a.refused("no_such_player", "befriend", "player", rival.Code)
	a.must("challenge", "player", rival.Code)
	a.untilDuel("menunggu jawaban", func(m duel.Message) bool { return m.Outgoing != nil && m.Outgoing.With.Name == rival.Name })
	a.until("diterima", dealt)
	v := a.room
	if len(v.Seats) != 2 || v.Seats[1].Name != rival.Name || v.Seats[1].Bot || v.Seats[1].Code != "" || v.Mode != room.ModePrivate {
		t.Fatalf("%+v", v)
	}
	finishMatch(a)
	a.must("rematch")
	a.until("main lagi", func(v *room.View) bool { return dealt(v) && v.Match.No == 2 })
	finishMatch(a)
	a.must("leave")
	for _, p := range a.must("active", "seed", 7).Active.Players {
		if p.Code == rival.Code {
			t.Fatal("yang sudah duel diganti orang lain")
		}
	}
	e.rec.mu.Lock()
	defer e.rec.mu.Unlock()
	for _, m := range e.rec.ended {
		if m.Players[1].ID != 0 || strings.TrimSpace(m.Players[1].Name) == "" {
			t.Fatalf("%+v", m.Players)
		}
	}
}
