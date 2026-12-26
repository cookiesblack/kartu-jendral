package bot

import (
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Yang diterima setiap tingkat hanyalah View. Kalau kartu lawan ditukar dengan
// kartu lain yang belum terlihat, View harus tetap sama persis.
func TestLevelsCannotSeeOpponentCards(t *testing.T) {
	for seed := range uint64(24) {
		r := rand.New(rand.NewPCG(seed, 5))
		g := newGame(t, r, 4, func(c *rules.Config) { c.Packs = 1 + int(seed%2); c.FourKind = rules.FourOff })
		for range r.IntN(20) {
			if g.Over() {
				break
			}
			if err := apply(g, Choose(ViewOf(g))); err != nil {
				t.Fatal(err)
			}
		}
		if g.Over() {
			continue
		}
		v := ViewOf(g)
		other := rules.Position{Turn: g.Turn(), Trick: g.Trick(), Passed: g.Passed(), Opening: g.Opening()}
		other.Hands = v.guess(v.unseen(), r)
		w := ViewOf(rules.Resume(g.Config(), other))
		w.History = v.History
		if !reflect.DeepEqual(v, w) {
			t.Fatalf("seed %d: View berubah mengikuti kartu lawan", seed)
		}
		for _, l := range []Level{Easy, Medium, Hard} {
			a := ChooseLevel(v, l, rand.New(rand.NewPCG(seed, 6)))
			b := ChooseLevel(w, l, rand.New(rand.NewPCG(seed, 6)))
			if !reflect.DeepEqual(a, b) {
				t.Fatalf("seed %d: %s memilih %v lalu %v", seed, l, a, b)
			}
		}
	}
}

func TestUnseenLeavesOutPlayedCards(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	g := newGame(t, r, 3, func(c *rules.Config) { c.Packs = 2; c.FourKind = rules.FourOff })
	played := 0
	for range 12 {
		d := Choose(ViewOf(g))
		played += len(d.Cards)
		if err := apply(g, d); err != nil {
			t.Fatal(err)
		}
	}
	v := ViewOf(g)
	if n := len(v.unseen()); n != 108-len(v.Hand)-played {
		t.Errorf("%d kartu belum terlihat, mau %d", n, 108-len(v.Hand)-played)
	}
	hands := v.guess(v.unseen(), r)
	for seat, n := range v.Counts {
		if len(hands[seat]) != n {
			t.Errorf("kursi %d ditebak %d kartu, mau %d", seat, len(hands[seat]), n)
		}
	}
	if !slices.Equal(hands[v.Seat], v.Hand) {
		t.Error("tangan sendiri berubah")
	}
}

// winRate menghitung kemenangan satu pemain bertingkat a melawan b, dengan
// kursi dan giliran mulai yang digilir.
func winRate(t *testing.T, games, players int, a, b Level) float64 {
	t.Helper()
	var wins atomic.Int64
	var wg sync.WaitGroup
	seeds := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for seed := range seeds {
				r := rand.New(rand.NewPCG(uint64(seed), 42))
				g := newGame(t, r, players, func(c *rules.Config) { c.Packs = 1 + seed%2 })
				me := seed % players
				for !g.Over() {
					l := b
					if g.Turn() == me {
						l = a
					}
					if err := apply(g, ChooseLevel(ViewOf(g), l, r)); err != nil {
						t.Errorf("seed %d, %s: %v", seed, l, err)
						return
					}
				}
				if g.Winner() == me {
					wins.Add(1)
				}
			}
		})
	}
	for seed := range games {
		seeds <- seed
	}
	close(seeds)
	wg.Wait()
	return float64(wins.Load()) / float64(games)
}

func TestHigherLevelsWinMore(t *testing.T) {
	for _, tc := range []struct {
		games, players int
		a, b           Level
		atLeast        float64
	}{
		{1000, 2, Medium, Easy, 0.75},
		{1000, 4, Medium, Easy, 0.50},
		{100, 2, Hard, Medium, 0.55},
	} {
		got := winRate(t, tc.games, tc.players, tc.a, tc.b)
		t.Logf("%d pemain, %s lawan %s: %.0f%%", tc.players, tc.a, tc.b, 100*got)
		if got < tc.atLeast {
			t.Errorf("%d pemain, %s lawan %s hanya %.0f%%", tc.players, tc.a, tc.b, 100*got)
		}
	}
}
