package bot

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Level adalah tingkat kemampuan lawan komputer.
type Level string

const (
	Easy   Level = "easy"
	Medium Level = "medium"
	Hard   Level = "hard"
)

func (l Level) Valid() bool { return l == Easy || l == Medium || l == Hard }

// ChooseLevel memilih langkah menurut tingkat. Semua tingkat hanya memakai
// View, jadi tidak ada yang tahu kartu lawan.
func ChooseLevel(v View, l Level, r *rand.Rand) Decision {
	if v.Answering {
		return Choose(v)
	}
	switch l {
	case Easy:
		return chooseEasy(v, r)
	case Hard:
		return chooseHard(v, r)
	}
	return Choose(v)
}

// chooseEasy bermain seperti pemula: sering mengeluarkan kartu sekenanya,
// kadang pass padahal bisa melawan, menarik kartu sisa, dan bisa lupa punya
// KARTU JENDRAL.
func chooseEasy(v View, r *rand.Rand) Decision {
	if v.CanDeclare && r.IntN(3) == 0 {
		return Decision{Declare: true}
	}
	if len(v.Moves) == 0 && v.CanDraw && r.IntN(3) == 0 {
		return Decision{Draw: true}
	}
	if len(v.Moves) == 0 || v.CanPass && r.IntN(4) == 0 {
		if v.CanPass || !v.CanDeclare {
			return Decision{}
		}
		return Decision{Declare: true}
	}
	if r.IntN(2) == 0 {
		return Decision{Cards: v.Moves[r.IntN(len(v.Moves))].Cards}
	}
	return Decision{Cards: slices.MinFunc(v.Moves, func(a, b rules.Combo) int {
		return cmp.Compare(a.Top().Rank, b.Top().Rank)
	}).Cards}
}

const (
	hardSamples    = 48 // berapa kali tangan lawan ditebak
	hardCandidates = 5  // langkah terbaik menurut Choose yang dicoba
	hardMaxSteps   = 400
)

// chooseHard menghitung kartu yang sudah keluar, menebak pembagian sisanya di
// tangan lawan, lalu memainkan setiap calon langkah sampai selesai di atas
// tebakan yang sama. Yang paling sering menang dipilih.
func chooseHard(v View, r *rand.Rand) Decision {
	base := Choose(v)
	if base.Declare || len(v.Moves) == 0 || len(base.Cards) == len(v.Hand) {
		return base
	}
	options := candidates(v, base)
	if len(options) == 1 {
		return options[0]
	}
	unseen := v.unseen()
	score := make([]float64, len(options))
	// Dengan kartu lebih dari satu pack, tebakannya dikurangi supaya tetap cepat.
	cards := 0
	for _, n := range v.Counts {
		cards += n
	}
	for range hardSamples * 54 / max(54, cards) {
		hands := v.guess(unseen, r)
		for i, d := range options {
			score[i] += v.playOut(hands, d)
		}
	}
	best := 0
	for i := range score {
		if score[i] > score[best] {
			best = i
		}
	}
	return options[best]
}

// candidates mendahulukan pilihan Choose, supaya menang kalau nilainya seri.
func candidates(v View, base Decision) []Decision {
	type option struct {
		cards []rules.Card
		cost  float64
	}
	var all []option
	seen := map[string]bool{v.shape(base.Cards): true}
	for _, m := range v.Moves {
		if key := v.shape(m.Cards); !seen[key] {
			seen[key] = true
			rest := rules.Without(v.Hand, m.Cards)
			all = append(all, option{m.Cards, 10*float64(turnsLeft(v.Rules, rest)) + 0.4*float64(m.Top().Rank)})
		}
	}
	slices.SortStableFunc(all, func(a, b option) int { return cmp.Compare(a.cost, b.cost) })
	out := []Decision{base}
	for _, o := range all[:min(len(all), hardCandidates-1)] {
		out = append(out, Decision{Cards: o.cards})
	}
	if v.CanPass && len(base.Cards) > 0 {
		out = append(out, Decision{})
	}
	return out
}

// shape menyamakan langkah yang hanya berbeda jenis kartu, kecuali kalau jenis
// itu menentukan siapa yang bisa melawan.
func (v View) shape(cards []rules.Card) string {
	b := make([]byte, len(cards), len(cards)+1)
	for i, c := range cards {
		b[i] = byte(c.Rank)
	}
	sameSuit := len(cards) > 0 && !slices.ContainsFunc(cards, func(c rules.Card) bool { return c.Suit != cards[0].Suit })
	if sameSuit && (len(cards) == 1 && v.Rules.SingleSuit || len(cards) > 1 && v.Rules.RunOneSuit) {
		b = append(b, byte(cards[0].Suit))
	}
	return string(b)
}

// unseen adalah kartu yang belum pernah terlihat dari kursi ini: di tangan
// lawan, atau tidak terbagi.
func (v View) unseen() []rules.Card {
	rest := rules.Without(v.Rules.Deck(), v.Hand)
	for _, a := range v.History {
		if a.Combo != nil {
			rest = rules.Without(rest, a.Combo.Cards)
		}
	}
	return rest
}

// guess membagikan kartu yang belum terlihat ke tangan lawan secara acak.
// Lawan yang sudah pernah mendapat giliran tanpa mengeluarkan KARTU JENDRAL
// dianggap tidak punya, jadi tebakan seperti itu diulang beberapa kali.
func (v View) guess(unseen []rules.Card, r *rand.Rand) [][]rules.Card {
	acted := make([]bool, len(v.Counts))
	if v.Rules.FourKind == rules.FourDeclare && v.Rules.FourWhen == rules.FourAnytime {
		for _, a := range v.History {
			acted[a.Seat] = acted[a.Seat] || a.Kind != rules.ActClear
		}
	}
	hands := make([][]rules.Card, len(v.Counts))
	for try := 0; ; try++ {
		r.Shuffle(len(unseen), func(i, j int) { unseen[i], unseen[j] = unseen[j], unseen[i] })
		at, ok := 0, true
		for seat, n := range v.Counts {
			if seat == v.Seat {
				hands[seat] = v.Hand
				continue
			}
			hands[seat] = unseen[at : at+n]
			at += n
			ok = ok && !(acted[seat] && v.Rules.HasFour(hands[seat]))
		}
		if ok || try == 8 {
			return hands
		}
	}
}

// playOut memainkan d lalu sisanya dengan Choose, dan menilai hasilnya untuk
// kursi ini: 1 untuk menang, 0 untuk peringkat terakhir. Sisa permainan sesudah
// kursi ini habis kartunya tidak perlu dimainkan, karena peringkatnya sudah pasti.
func (v View) playOut(hands [][]rules.Card, d Decision) float64 {
	g := rules.Resume(v.Rules, rules.Position{Hands: hands, Turn: v.Seat, Trick: v.Trick, Passed: v.Passed, Opening: v.Opening, Answering: v.Answering})
	for step := 0; !g.Over() && g.Places()[v.Seat] == 0 && step < hardMaxSteps; step++ {
		var err error
		switch turn := g.Turn(); {
		case d.Declare:
			err = g.Declare(turn)
		case len(d.Cards) > 0:
			err = g.Play(turn, d.Cards)
		default:
			err = g.Pass(turn)
		}
		if err != nil {
			return 0
		}
		if !g.Over() {
			d = Choose(ViewOf(g))
		}
	}
	rank := g.Places()[v.Seat]
	if g.Over() {
		rank = g.Ranks()[v.Seat]
	} else if rank == 0 {
		return 0
	}
	if rank == 1 {
		return 1
	}
	if v.Rules.EndMode == rules.EndFirstOut {
		return 0
	}
	return float64(len(hands)-rank) / float64(len(hands)-1) * 0.8
}
