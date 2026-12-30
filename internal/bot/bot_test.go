package bot

import (
	"math/rand/v2"
	"testing"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

func newGame(t *testing.T, r *rand.Rand, players int, mut func(*rules.Config)) *rules.Game {
	t.Helper()
	cfg := rules.DefaultConfig()
	if mut != nil {
		mut(&cfg)
	}
	deck := cfg.Deck()
	r.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	g, err := rules.NewGame(cfg, players, deck, 0, -1)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func apply(g *rules.Game, d Decision) error {
	switch {
	case d.Declare:
		return g.Declare(g.Turn())
	case d.Draw:
		return g.Draw(g.Turn())
	case len(d.Cards) > 0:
		return g.Play(g.Turn(), d.Cards)
	}
	return g.Pass(g.Turn())
}

func TestBotsAlwaysPlayLegalMoves(t *testing.T) {
	for seed := range uint64(400) {
		r := rand.New(rand.NewPCG(seed, 1))
		g := newGame(t, r, 2+int(seed%3), func(c *rules.Config) {
			c.Packs = 1 + int(seed%5%4)
			c.PassRule = []string{rules.PassFree, rules.PassStuck}[seed%2]
			c.EndMode = []string{rules.EndFirstOut, rules.EndRankAll}[seed/2%2]
			c.FourKind = []string{rules.FourDeclare, rules.FourBomb, rules.FourOff}[seed%3]
			c.JokerAnswers = seed%4 < 3
			c.DrawLeftover, c.MaxHand = seed%7 < 5, []int{0, 7, 13}[seed/3%3]
		})
		for step := 0; !g.Over(); step++ {
			if step > 1000 {
				t.Fatalf("seed %d: bot tidak menyelesaikan pertandingan", seed)
			}
			if err := apply(g, Choose(ViewOf(g))); err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
		}
	}
}

// Bot harus lebih baik daripada pemain yang memilih langkah acak.
func TestBotBeatsRandomPlayer(t *testing.T) {
	wins, games := 0, 600
	for seed := range uint64(games) {
		r := rand.New(rand.NewPCG(seed, 2))
		g := newGame(t, r, 2, func(c *rules.Config) { c.FourKind = rules.FourOff })
		me := int(seed % 2)
		for !g.Over() {
			d := Decision{}
			if g.Turn() == me {
				d = Choose(ViewOf(g))
			} else if moves := g.LegalMoves(g.Turn()); len(moves) > 0 {
				d.Cards = moves[r.IntN(len(moves))].Cards
			}
			if err := apply(g, d); err != nil {
				t.Fatal(err)
			}
		}
		if g.Winner() == me {
			wins++
		}
	}
	t.Logf("bot menang %d dari %d", wins, games)
	if wins*100 < games*65 {
		t.Errorf("bot hanya menang %d dari %d lawan pemain acak", wins, games)
	}
}
