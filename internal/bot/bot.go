// Package bot memilih langkah untuk lawan komputer dan tombol saran. Bot hanya
// menerima View, yaitu hal yang juga bisa dilihat pemain biasa di kursi itu,
// jadi bot tidak mungkin mengintip kartu lawan.
package bot

import (
	"strings"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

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
	CanDraw    bool
	Answering  bool // bisa membalas KARTU JENDRAL dengan Joker, atau kalah
}

// Decision adalah langkah pilihan. Cards kosong tanpa Declare atau Draw berarti
// pass.
type Decision struct {
	Declare bool
	Draw    bool // menarik kartu sisa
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
		CanDraw:    g.CheckDraw(seat) == nil,
		Answering:  g.Answering(),
	}
	for s, n := range g.Counts() {
		if s != seat && n > 0 {
			v.Opponents = append(v.Opponents, n)
		}
	}
	return v
}

// Choose menilai setiap langkah dari sisa kartu yang ditinggalkannya: makin
// sedikit langkah lagi untuk habis makin baik, dan kartu terkuat disimpan
// selama belum ada lawan yang hampir habis. Kartu sisa tidak pernah ditarik: di
// ribuan permainan percobaan, menariknya tidak pernah menambah kemenangan.
func Choose(v View) Decision {
	if v.CanDeclare {
		return Decision{Declare: true}
	}
	if v.Answering { // menyerah pasti kalah
		return Decision{Cards: v.Moves[0].Cards}
	}
	danger := false
	for _, n := range v.Opponents {
		danger = danger || n <= 3
	}

	// Angka di bawah dipilih dengan mencobanya di ribuan permainan. Kalau satuan
	// harus sejenis, 2 dan Joker hanya berguna melawan sebagian kartu, jadi tidak
	// ada gunanya ditahan sekuat saat keduanya mengalahkan semua satuan.
	perRank, joker, two := 0.4, 20.0, 14.0
	if v.Rules.SingleSuit {
		perRank, joker, two = 1, 0, 0
	}
	best, bestCost := -1, 0.0
	for i, m := range v.Moves {
		rest := rules.Without(v.Hand, m.Cards)
		if len(rest) == 0 {
			return Decision{Cards: m.Cards}
		}
		top := m.Top().Rank
		cost := 10*float64(turnsLeft(v.Rules, rest)) + perRank*float64(top)
		switch {
		case danger && !v.Leading:
			// Lawan hampir habis: rebut putaran, kartu kuat boleh keluar.
		case danger && len(m.Cards) == 1:
			cost += 0.8 * float64(rules.RankJokerRed-top) // jangan buka satuan kecil
		case top >= rules.RankJokerBlack:
			cost += joker
		case top == rules.Rank2:
			cost += two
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
	var count ranks
	for _, c := range hand {
		count[c.Rank]++
	}
	groups := func(count ranks) int {
		n, pairs := 0, 0 // pairs: pasangan lebih rendah yang belum menumpang
		threes := 0      // tiga sama bernilai 3, yang boleh membawa pasangan lebih tinggi
		for r, k := range count {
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
			if rules.Rank(r) == rules.Rank3 && cfg.AllowFull {
				threes = n
			}
			switch {
			case k == 2 && threes > 0 && rules.Rank(r) > rules.Rank3 && rules.Rank(r) <= rules.Rank2:
				threes-- // keluar bersama 333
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

	if !cfg.RunOneSuit {
		runs := takeRuns(cfg, &count)
		return min(plain, runs+groups(count))
	}
	// Seri satu jenis dicari di tiap jenis, lalu sisanya dikumpulkan lagi.
	var held [4]ranks
	var rest ranks
	for _, c := range hand {
		if i := strings.IndexByte("CDHS", byte(c.Suit)); i >= 0 {
			held[i][c.Rank]++
		} else {
			rest[c.Rank]++
		}
	}
	runs := 0
	for i := range held {
		runs += takeRuns(cfg, &held[i])
		for r, k := range held[i] {
			rest[r] += k
		}
	}
	return min(plain, runs+groups(rest))
}

// ranks menghitung kartu menurut nilainya.
type ranks [rules.RankJokerRed + 1]int

// takeRuns membuang seri sepanjang mungkin dari count dan menghitung banyaknya.
func takeRuns(cfg rules.Config, count *ranks) int {
	runs := 0
	for lo := rules.Rank3; lo <= rules.RankAce; {
		hi := lo
		for hi <= rules.RankAce && count[hi] > 0 {
			hi++
		}
		if int(hi-lo) < cfg.RunMin {
			lo = hi + 1
			continue
		}
		for r := lo; r < hi; r++ {
			count[r]--
		}
		runs++
	}
	return runs
}
