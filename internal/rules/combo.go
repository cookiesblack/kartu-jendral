package rules

// Kind adalah bentuk kartu yang dimainkan.
type Kind string

const (
	Single Kind = "single"
	Pair   Kind = "pair"
	Triple Kind = "triple"
	Run    Kind = "run"
	Four   Kind = "four"
)

// Combo adalah sekumpulan kartu yang sudah dikenali bentuknya.
type Combo struct {
	Kind  Kind   `json:"kind"`
	Cards []Card `json:"cards"`
	Flush bool   `json:"flush,omitempty"`
}

func (c Combo) top() Card { return c.Cards[len(c.Cards)-1] }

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
		case len(sorted) == 4 && c.FourKind == FourBomb:
			combo.Kind = Four
		default:
			return Combo{}, false
		}
		return combo, true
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
	combo.Kind = Run
	return combo, true
}

func sameRank(cards []Card) bool {
	for _, card := range cards {
		if card.Rank != cards[0].Rank {
			return false
		}
	}
	return true
}

// Beats melaporkan apakah a sah dimainkan untuk melawan b.
func (c Config) Beats(a, b Combo) bool {
	if a.Kind == Four || b.Kind == Four {
		if a.Kind == b.Kind {
			return a.top().Rank > b.top().Rank
		}
		return a.Kind == Four
	}
	if a.isJoker() && b.Kind != Single {
		return c.JokerBeats == JokerBeatsAny
	}
	if a.Kind != b.Kind {
		return false
	}
	if a.isJoker() && b.isJoker() {
		return c.JokerOrder == JokerRedHigh && a.top().Rank > b.top().Rank
	}
	if a.Kind == Run {
		if len(a.Cards) != len(b.Cards) {
			return c.RunLongerBeats && len(a.Cards) > len(b.Cards)
		}
		if c.FlushRunHigher && a.Flush != b.Flush {
			return a.Flush
		}
	}
	if a.top().Rank != b.top().Rank {
		return a.top().Rank > b.top().Rank
	}
	return c.SuitsMatter && c.suitStrength(a.top().Suit) > c.suitStrength(b.top().Suit)
}

// combosIn mendaftar kombinasi yang bisa dibentuk dari hand. Kartu bernilai
// sama yang saling menggantikan tidak dijabarkan satu per satu: untuk setiap
// bentuk dan setiap kartu c, daftar memuat versi terlemah dan terkuat yang
// memakai c. Itu cukup untuk menjawab "kartu mana yang bisa dipakai" dan
// "apa langkah termurah" tanpa ledakan jumlah kombinasi.
func (c Config) combosIn(hand []Card) []Combo {
	sorted := append([]Card(nil), hand...)
	c.SortCards(sorted)
	byRank := map[Rank][]Card{}
	for _, card := range sorted {
		byRank[card.Rank] = append(byRank[card.Rank], card)
	}

	var out []Combo
	seen := map[string]bool{}
	add := func(cards []Card) {
		combo, ok := c.Identify(cards)
		if !ok {
			return
		}
		key := ""
		for _, card := range combo.Cards {
			key += card.String()
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, combo)
		}
	}

	for _, card := range sorted {
		add([]Card{card})
	}
	for r := Rank3; r <= Rank2; r++ {
		group := byRank[r]
		for size := 2; size <= len(group); size++ {
			for _, card := range group {
				rest := without(group, []Card{card})
				add(append([]Card{card}, rest[:size-1]...))
				add(append([]Card{card}, rest[len(rest)-(size-1):]...))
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
	for lo := Rank3; lo <= last; lo++ {
		for hi := lo; hi <= last && len(byRank[hi]) > 0; hi++ {
			if int(hi-lo)+1 < c.RunMin {
				continue
			}
			for r := lo; r <= hi; r++ {
				for _, card := range byRank[r] {
					low, high := []Card{card}, []Card{card}
					for q := lo; q <= hi; q++ {
						if q != r {
							low = append(low, byRank[q][0])
							high = append(high, byRank[q][len(byRank[q])-1])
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

// fourRanks mendaftar nilai yang keempat kartunya ada di hand, dari terlemah.
func fourRanks(hand []Card) []Rank {
	count := map[Rank]int{}
	for _, card := range hand {
		count[card.Rank]++
	}
	var out []Rank
	for r := Rank3; r <= Rank2; r++ {
		if count[r] == 4 {
			out = append(out, r)
		}
	}
	return out
}
