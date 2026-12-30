package rules

import "slices"

// Kind adalah bentuk kartu yang dimainkan.
type Kind string

const (
	Single Kind = "single"
	Pair   Kind = "pair"
	Triple Kind = "triple"
	Full   Kind = "full" // tiga sama ditambah pasangan, lihat pairFits
	Run    Kind = "run"
	Four   Kind = "four"
)

// Combo adalah sekumpulan kartu yang sudah dikenali bentuknya.
// Cards urut dari terlemah, kecuali Full yang mendahulukan tiga samanya.
type Combo struct {
	Kind  Kind   `json:"kind"`
	Cards []Card `json:"cards"`
	Flush bool   `json:"flush,omitempty"`
}

// Top adalah kartu yang menentukan kekuatan kombinasi.
func (c Combo) Top() Card {
	if c.Kind == Full {
		return c.Cards[0]
	}
	return c.Cards[len(c.Cards)-1]
}

func (c Combo) isJoker() bool { return c.Kind == Single && c.Cards[0].IsJoker() }

// Identify mengenali bentuk kartu. Hasil keduanya false kalau kartu itu bukan
// kombinasi yang diizinkan pengaturan.
func (c Config) Identify(cards []Card) (Combo, bool) {
	if len(cards) == 0 {
		return Combo{}, false
	}
	sorted := append([]Card(nil), cards...)
	c.SortCards(sorted)
	combo := Combo{Cards: sorted}

	if len(sorted) == 1 {
		combo.Kind = Single
		return combo, true
	}
	if sorted[len(sorted)-1].IsJoker() {
		return Combo{}, false // Joker hanya dimainkan satuan
	}

	if sameRank(sorted) {
		switch {
		case len(sorted) == 2 && c.AllowPairs:
			combo.Kind = Pair
		case len(sorted) == 3 && c.AllowTriples:
			combo.Kind = Triple
		case c.FourKind == FourBomb && c.isFour(sorted):
			combo.Kind = Four
		default:
			return Combo{}, false
		}
		return combo, true
	}

	// Pasangan yang lebih rendah berada di depan setelah diurutkan.
	if len(sorted) == 5 {
		triple, pair := sorted[2:], sorted[:2]
		if sameRank(sorted[:3]) {
			triple, pair = sorted[:3], sorted[3:]
		}
		if sameRank(triple) && sameRank(pair) {
			if !c.AllowFull || !pairFits(triple[0].Rank, pair[0].Rank) {
				return Combo{}, false
			}
			return Combo{Kind: Full, Cards: slices.Concat(triple, pair)}, true
		}
	}

	if !c.AllowRuns || len(sorted) < c.RunMin {
		return Combo{}, false
	}
	combo.Flush = true
	for i, card := range sorted {
		if card.Rank == Rank2 && !c.RunWithTwo {
			return Combo{}, false
		}
		if i > 0 && card.Rank != sorted[i-1].Rank+1 {
			return Combo{}, false
		}
		if card.Suit != sorted[0].Suit {
			combo.Flush = false
		}
	}
	if c.RunOneSuit && !combo.Flush {
		return Combo{}, false
	}
	combo.Kind = Run
	return combo, true
}

// pairFits melaporkan apakah tiga sama bernilai triple boleh membawa pasangan
// bernilai pair. Pasangannya harus lebih rendah, kecuali untuk 333, karena tidak
// ada yang lebih rendah dari 3.
func pairFits(triple, pair Rank) bool {
	return pair < triple || triple == Rank3 && pair > Rank3
}

func sameRank(cards []Card) bool {
	for _, card := range cards {
		if card.Rank != cards[0].Rank {
			return false
		}
	}
	return true
}

// isFour melaporkan apakah cards tepat empat kartu sama menurut pengaturan.
func (c Config) isFour(cards []Card) bool {
	return len(cards) == 4 && sameRank(cards) && !cards[0].IsJoker() && (!c.FourSuits || suitCount(cards) == 4)
}

func suitCount(cards []Card) int {
	suits := map[Suit]bool{}
	for _, card := range cards {
		suits[card.Suit] = true
	}
	return len(suits)
}

// Beats melaporkan apakah a sah dimainkan untuk melawan b.
func (c Config) Beats(a, b Combo) bool {
	if a.Kind == Four || b.Kind == Four {
		if a.Kind == b.Kind {
			return a.Top().Rank > b.Top().Rank
		}
		return a.Kind == Four
	}
	if a.isJoker() && b.Kind != Single {
		return c.JokerBeats == JokerBeatsAny
	}
	if a.Kind != b.Kind {
		return false
	}
	if a.isJoker() && c.JokerColor && a.Top().red() != b.Top().red() {
		return false
	}
	if a.isJoker() && b.isJoker() {
		return c.JokerOrder == JokerRedHigh && a.Top().Rank > b.Top().Rank
	}
	if a.Kind == Single && !a.isJoker() && !b.isJoker() && c.SingleSuit && a.Top().Suit != b.Top().Suit {
		return false
	}
	if a.Kind == Run {
		if c.RunOneSuit && c.RunSameSuit && a.Top().Suit != b.Top().Suit {
			return false
		}
		if len(a.Cards) != len(b.Cards) {
			return c.RunLongerBeats && len(a.Cards) > len(b.Cards)
		}
		if c.FlushRunHigher && a.Flush != b.Flush {
			return a.Flush
		}
	}
	if a.Top().Rank != b.Top().Rank {
		return a.Top().Rank > b.Top().Rank
	}
	return c.SuitsMatter && c.suitStrength(a.Top().Suit) > c.suitStrength(b.Top().Suit)
}

// combosIn mendaftar kombinasi yang bisa dibentuk dari hand. Untuk seri, kartu
// bernilai sama yang saling menggantikan tidak dijabarkan satu per satu: untuk
// setiap seri dan setiap kartu c, daftar memuat versi terlemah dan terkuat yang
// memakai c. Itu cukup untuk menjawab "kartu mana yang bisa dipakai" dan "apa
// langkah termurah" tanpa ledakan jumlah kombinasi. Kalau must diisi, seri yang
// melewati nilai must selalu memakai kartu itu. fits menyaring jumlah kartu, supaya
// bentuk yang sudah pasti tidak sah tidak ikut disusun.
func (c Config) combosIn(hand []Card, must *Card, fits func(size int) bool) []Combo {
	sorted := append([]Card(nil), hand...)
	c.SortCards(sorted)
	var byRank [RankJokerRed + 1][]Card
	for i, card := range sorted {
		if i == 0 || card.Rank != sorted[i-1].Rank {
			byRank[card.Rank] = sorted[i:i]
		}
		byRank[card.Rank] = byRank[card.Rank][:len(byRank[card.Rank])+1]
	}

	var out []Combo
	seen := map[uint64]bool{}
	add := func(cards []Card) {
		key := uint64(0)
		for _, card := range cards {
			key += card.hash()
		}
		if !fits(len(cards)) || seen[key] {
			return
		}
		seen[key] = true
		if combo, ok := c.Identify(cards); ok {
			out = append(out, combo)
		}
	}

	for _, card := range sorted {
		add([]Card{card})
	}
	for r := Rank3; r <= Rank2; r++ {
		for size := 2; size <= min(4, len(byRank[r])); size++ {
			if !fits(size) {
				continue
			}
			for _, set := range subsets(byRank[r], size) {
				add(set)
			}
		}
		if !c.AllowFull || !fits(5) {
			continue
		}
		for _, triple := range subsets(byRank[r], 3) {
			for q := Rank3; q <= Rank2; q++ {
				if !pairFits(r, q) {
					continue
				}
				for _, pair := range subsets(byRank[q], 2) {
					add(slices.Concat(triple, pair))
				}
			}
		}
	}
	if !c.AllowRuns {
		return out
	}

	last := RankAce
	if c.RunWithTwo {
		last = Rank2
	}
	pick := func(q Rank, i int) Card {
		if must != nil && must.Rank == q && contains(byRank[q], *must) {
			return *must
		}
		return byRank[q][i]
	}
	for lo := Rank3; lo <= last; lo++ {
		for hi := lo; hi <= last && len(byRank[hi]) > 0; hi++ {
			if size := int(hi-lo) + 1; size < c.RunMin || !fits(size) {
				continue
			}
			for r := lo; r <= hi && !c.RunOneSuit; r++ {
				for _, card := range byRank[r] {
					low, high := []Card{card}, []Card{card}
					for q := lo; q <= hi; q++ {
						if q != r {
							low = append(low, pick(q, 0))
							high = append(high, pick(q, len(byRank[q])-1))
						}
					}
					add(low)
					add(high)
				}
			}
			for _, s := range []Suit{Clubs, Diamonds, Hearts, Spades} {
				flush := []Card{}
				for q := lo; q <= hi && contains(byRank[q], Card{q, s}); q++ {
					flush = append(flush, Card{q, s})
				}
				if len(flush) == int(hi-lo)+1 {
					add(flush)
				}
			}
		}
	}
	return out
}

// hash membuat penjumlahan beberapa kartu tetap khas untuk isinya, apa pun
// urutannya.
func (c Card) hash() uint64 {
	x := (uint64(c.Rank)<<8 | uint64(c.Suit) + 1) * 0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

// subsets mendaftar himpunan bagian cards berukuran size. cards harus sudah
// urut; pilihan yang hanya berbeda kembarannya disebut sekali.
func subsets(cards []Card, size int) [][]Card {
	if size == 0 {
		return [][]Card{nil}
	}
	var out [][]Card
	for i := 0; i+size <= len(cards); i++ {
		if i > 0 && cards[i] == cards[i-1] {
			continue
		}
		for _, rest := range subsets(cards[i+1:], size-1) {
			out = append(out, append([]Card{cards[i]}, rest...))
		}
	}
	return out
}

// fourRanks mendaftar nilai yang empat kartu samanya ada di hand, dari terlemah.
func (c Config) fourRanks(hand []Card) []Rank {
	byRank := map[Rank][]Card{}
	for _, card := range hand {
		byRank[card.Rank] = append(byRank[card.Rank], card)
	}
	var out []Rank
	for r := Rank3; r <= Rank2; r++ {
		if len(byRank[r]) >= 4 && (!c.FourSuits || suitCount(byRank[r]) == 4) {
			out = append(out, r)
		}
	}
	return out
}

// HasFour melaporkan apakah hand memuat empat kartu sama yang dihitung aturan.
func (c Config) HasFour(hand []Card) bool { return len(c.fourRanks(hand)) > 0 }

// pickFour mengambil empat kartu bernilai rank dari hand, sebisanya berbeda
// jenis supaya terlihat lengkap.
func pickFour(hand []Card, rank Rank) []Card {
	var four, twins []Card
	for _, card := range hand {
		switch {
		case card.Rank != rank:
		case slices.ContainsFunc(four, func(o Card) bool { return o.Suit == card.Suit }):
			twins = append(twins, card)
		default:
			four = append(four, card)
		}
	}
	return append(four, twins...)[:4]
}
