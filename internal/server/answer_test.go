package server

import (
	"slices"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// stacked membagikan kartu yang disebut lebih dulu ke tiap kursi, sisanya urut.
func stacked(hands ...[]string) func(*room.Options) {
	return func(o *room.Options) {
		o.Shuffle = func(d []rules.Card) {
			n := len(hands)
			for seat, hand := range hands {
				for i, code := range cards(hand...) {
					at := slices.Index(d, code)
					to := i*n + seat
					d[at], d[to] = d[to], d[at]
				}
			}
		}
	}
}

// asked menyiapkan meja sampai pemain pertama ditanya apakah membalas.
func asked(t *testing.T, seconds int, mut ...func(*room.Options)) (*env, []*player) {
	t.Helper()
	deal := stacked([]string{"JR", "JB", "3C", "9H"}, []string{"5C", "5D", "5H", "5S"}, []string{"4C", "4D", "4H", "6S"})
	e := newEnv(t, append(mut, deal)...)
	ps := playing(e, 3, func(c *rules.Config) {
		c.JokerAnswers, c.OpeningMustPlay, c.TurnSeconds = true, false, seconds
	})
	ps[0].must("play", "turn", ps[0].turn(), "cards", cards("JR"))
	ps[1].until("Joker di meja", func(v *room.View) bool { return v.Match.Seq == 1 })
	ps[1].must("declare", "turn", ps[1].turn())
	for i, p := range ps {
		p.until("ditanya", func(v *room.View) bool { return v.Match.Seq == 2 })
		m := p.room.Match
		if !m.Answering || m.Turn != 0 || m.Result != nil || m.Mine.CanPass != (i == 0) || m.Mine.CanDeclare {
			t.Fatalf("%+v", m)
		}
	}
	if m := ps[0].room.Match.Mine; len(m.Playable) != 1 || m.Playable[0] != rules.JokerBlack {
		t.Fatalf("%+v", m.Playable)
	}
	return e, ps
}

func TestAnswerJendralWithJoker(t *testing.T) {
	e, ps := asked(t, 0)
	// Server dinyalakan ulang di tengah pertanyaan.
	e, _ = e.restart()
	ps = e.back(ps...)
	if r := ps[0].ask("play", "turn", ps[0].turn(), "cards", cards("9H")); r.Code != "answer_with_joker" {
		t.Fatalf("%+v", r)
	}
	if h := ps[0].must("hint"); !slices.Equal(h.Cards, cards("JB")) {
		t.Fatalf("%+v", h)
	}
	// Usulan kocok ulang menahan pertanyaannya, lalu dilanjutkan.
	ps[2].propose()
	ps[0].until("usulan", voting)
	ps[0].must("vote", "vote", voteID(ps[0]), "accept", false)
	ps[0].until("lanjut", noVote)
	if !ps[0].room.Match.Answering {
		t.Fatal("pertanyaannya harus tetap ada")
	}
	ps[0].must("play", "turn", ps[0].turn(), "cards", cards("JB"))
	ps[1].until("dibalas", func(v *room.View) bool { return v.Match.Seq == 3 })
	if m := ps[1].room.Match; m.Answering || m.Result != nil || m.Turn != 1 {
		t.Fatalf("%+v", m)
	}
	finishMatch(ps...)
}

func TestAnswerTimesOut(t *testing.T) {
	e, ps := asked(t, 5)
	for !finished(ps[2].room) {
		ps[0].must("ping") // menjaga sambungan, tapi tidak menjawab
		ps[2].must("ping")
		time.Sleep(50 * time.Millisecond)
	}
	m := ps[2].room.Match
	if m.Result.Reason != rules.WinFourKind || m.Result.Ranks[1] != 1 || len(m.Recent) != 2 {
		t.Fatalf("%+v %+v", m.Result, m.Recent)
	}
	if r := e.endedRanks(0); r[1] != 1 {
		t.Fatalf("%v", r)
	}
}

// Yang keluar digantikan komputer, dan komputer selalu membalas.
func TestLeaverAnswersAsBot(t *testing.T) {
	_, ps := asked(t, 0)
	ps[0].must("leave")
	ps[1].until("dibalas komputer", func(v *room.View) bool { return v.Match.Seq >= 3 })
	if m := ps[1].room.Match; m.Recent[2].Combo == nil || m.Recent[2].Combo.Cards[0] != rules.JokerBlack {
		t.Fatalf("%+v", m.Recent)
	}
	finishMatch(ps[1], ps[2])
}
