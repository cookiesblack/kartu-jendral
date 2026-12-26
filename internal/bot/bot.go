// Package bot memilih langkah untuk lawan komputer dan tombol saran. Bot hanya
// menerima View, yaitu hal yang juga bisa dilihat pemain biasa di kursi itu,
// jadi bot tidak mungkin mengintip kartu lawan.
package bot

import "github.com/cookiesblack/kartu-jendral/internal/rules"

// View adalah semua yang diketahui satu pemain pada gilirannya.
type View struct {
	Rules      rules.Config
	Seat       int
	Hand       []rules.Card
	Counts     []int          // sisa kartu tiap kursi
	Passed     []bool         // siapa yang sudah pass di putaran ini
	Trick      *rules.Trick   // kartu yang harus dilawan
	Opening    *rules.Card    // kartu yang wajib ikut di langkah pertama
	History    []rules.Action // semua yang pernah terjadi di meja
	Moves      []rules.Combo  // langkah yang sah
	Leading    bool           // membuka putaran, tidak ada kartu yang dilawan
	Opponents  []int          // sisa kartu lawan yang masih bermain
	CanPass    bool
	CanDeclare bool
}

// Decision adalah langkah pilihan. Cards kosong tanpa Declare berarti pass.
type Decision struct {
	Declare bool
	Cards   []rules.Card
}

// ViewOf menyusun View untuk kursi yang sedang mendapat giliran.
func ViewOf(g *rules.Game) View {
	seat := g.Turn()
	v := View{
		Rules:      g.Config(),
		Seat:       seat,
		Counts:     g.Counts(),
		Passed:     g.Passed(),
		Trick:      g.Trick(),
		Opening:    g.Opening(),
		History:    g.History(),
		Hand:       g.Hand(seat),
		Moves:      g.LegalMoves(seat),
		Leading:    g.Trick() == nil,
		CanPass:    g.CheckPass(seat) == nil,
		CanDeclare: g.CheckDeclare(seat) == nil,
	}
	for s, n := range g.Counts() {
		if s != seat && n > 0 {
			v.Opponents = append(v.Opponents, n)
		}
	}
	return v
}

// Choose menilai setiap langkah dari sisa kartu yang ditinggalkannya: makin
// sedikit langkah lagi untuk habis makin baik, dan 2 serta Joker disimpan
// selama belum ada lawan yang hampir habis.
func Choose(v View) Decision {
	if v.CanDeclare {
		return Decision{Declare: true}
	}
	danger := false
	for _, n := range v.Opponents {
		danger = danger || n <= 3
	}

	best, bestCost := -1, 0.0
	for i, m := range v.Moves {
		rest := rules.Without(v.Hand, m.Cards)
		if len(rest) == 0 {
			return Decision{Cards: m.Cards}
		}
		top := m.Top().Rank
		cost := 10*float64(turnsLeft(v.Rules, rest)) + 0.4*float64(top)
		switch {
		case danger && !v.Leading:
			// Lawan hampir habis: rebut putaran, kartu kuat boleh keluar.
		case danger && len(m.Cards) == 1:
			cost += 0.8 * float64(rules.RankJokerRed-top) // jangan buka satuan kecil
		case top >= rules.RankJokerBlack:
			cost += 20
		case top == rules.Rank2:
			cost += 14
		}
		if best < 0 || cost < bestCost {
			best, bestCost = i, cost
		}
	}
	if best < 0 {
		return Decision{}
	}
	if v.CanPass && bestCost > 10*float64(turnsLeft(v.Rules, v.Hand))+5 && !danger {
		return Decision{}
	}
	return Decision{Cards: v.Moves[best].Cards}
}

// turnsLeft menaksir berapa kali lagi harus mengeluarkan kartu sampai habis,
// yaitu yang terkecil antara "kumpulkan seri dulu" dan "nilai sama dulu".
func turnsLeft(cfg rules.Config, hand []rules.Card) int {
	var count [rules.RankJokerRed + 1]int
	for _, c := range hand {
		count[c.Rank]++
	}
	groups := func(count [rules.RankJokerRed + 1]int) int {
		n, pairs := 0, 0 // pairs: pasangan lebih rendah yang belum menumpang
		for _, k := range count {
			for cfg.AllowTriples && k >= 3 { // bisa berulang dengan beberapa pack
				n++
				k -= 3
				if cfg.AllowFull && pairs > 0 { // ikut keluar bersama tiga sama ini
					pairs--
					n--
					if !cfg.AllowPairs {
						n--
					}
				}
			}
			switch {
			case k == 2 && cfg.AllowPairs:
				n++
				pairs++
			case k == 2:
				n += 2
				pairs++
			default:
				n += k
			}
		}
		return n
	}
	plain := groups(count)
	if !cfg.AllowRuns {
		return plain
	}

	runs := 0
	for lo := rules.Rank3; lo <= rules.RankAce; {
		hi := lo
		for hi <= rules.RankAce && count[hi] > 0 {
			hi++
		}
		if hi-lo < 3 {
			lo = hi + 1
			continue
		}
		for r := lo; r < hi; r++ {
			count[r]--
		}
		runs++
	}
	return min(plain, runs+groups(count))
}
