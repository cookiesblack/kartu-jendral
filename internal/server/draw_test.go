package server

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// drawing menyiapkan meja bertiga dengan 5 kartu per orang dan 39 kartu sisa.
func drawing(t *testing.T, seconds int, mut ...func(*room.Options)) (*env, []*player) {
	t.Helper()
	deal := stacked([]string{"3C", "9H", "JH", "KS", "4D"}, []string{"5C", "7D", "8S", "TH", "QD"}, []string{"6C", "7S", "9D", "JC", "QS"})
	e := newEnv(t, append(mut, deal)...)
	return e, playing(e, 3, func(c *rules.Config) {
		c.MaxHand, c.DrawLeftover, c.TurnSeconds = 5, true, seconds
	})
}

func TestDrawLeftoverCard(t *testing.T) {
	e, ps := drawing(t, 0)
	if m := ps[0].room.Match; m.Pile != 39 || m.Mine.CanDraw {
		t.Fatalf("%+v", m)
	}
	if r := ps[0].ask("draw", "turn", ps[0].turn()); r.Code != "opening_card_required" {
		t.Fatalf("%+v", r)
	}
	ps[0].must("play", "turn", ps[0].turn(), "cards", cards("3C"))
	ps[1].until("giliran", myTurn)
	old := ps[1].turn()
	raw := len(ps[2].raw)
	ps[1].must("draw", "turn", old)
	if r := ps[1].ask("draw", "turn", old); r.Code != "stale_action" {
		t.Fatalf("%+v", r)
	}
	got := rules.Without(ps[1].room.Match.Mine.Hand, cards("5C", "7D", "8S", "TH", "QD"))
	if want := e.decks[0][15]; len(got) != 1 || got[0] != want {
		t.Fatalf("menarik %v, mau %v", got, want)
	}
	ps[2].until("giliran", myTurn)
	if m := ps[2].room.Match; m.Pile != 38 || m.Counts[1] != 6 || m.Recent[len(m.Recent)-1].Kind != rules.ActDraw || m.Passed[1] {
		t.Fatalf("%+v", m)
	}
	for _, s := range ps[2].raw[raw:] {
		if strings.Contains(s, `"`+got[0].String()+`"`) {
			t.Fatal("lawan melihat kartu yang ditarik")
		}
	}

	// Yang menarik mendapat giliran lagi, juga sesudah server dinyalakan ulang.
	ps[2].must("pass", "turn", ps[2].turn())
	e, _ = e.restart()
	ps = e.back(ps...)
	ps[1].until("giliran lagi", myTurn)
	if m := ps[1].room.Match; m.Pile != 38 || !m.Mine.CanDraw || !slices.Contains(m.Mine.Hand, got[0]) {
		t.Fatalf("%+v", m)
	}

	// Kocok ulang mengembalikan semua kartu.
	ps[0].propose()
	for _, p := range ps[1:] {
		p.until("usulan", voting)
		if p == ps[1] {
			if r := p.ask("draw", "turn", p.turn()); r.Code != "voting" {
				t.Fatalf("%+v", r)
			}
		}
		p.must("vote", "vote", voteID(p), "accept", true)
	}
	for _, p := range ps {
		p.until("dibagi lagi", func(v *room.View) bool { return second(v) && dealt(v) })
		if p.room.Match.Pile != 39 {
			t.Fatalf("%+v", p.room.Match)
		}
	}
	finishMatch(ps...)
}

// Yang kehabisan waktu pass atau mengeluarkan kartu, tidak pernah menarik.
func TestTimeoutNeverDraws(t *testing.T) {
	_, ps := drawing(t, 5)
	ps[0].must("play", "turn", ps[0].turn(), "cards", cards("3C"))
	for ps[1].room.Match.Seq < 2 {
		for _, p := range ps {
			p.must("ping")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if m := ps[1].room.Match; m.Pile != 39 || !m.Passed[1] {
		t.Fatalf("%+v", m)
	}
}
