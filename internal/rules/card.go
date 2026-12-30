// Package rules adalah mesin aturan Jendral. Paket ini murni: tidak tahu soal
// jaringan, database, waktu, maupun tampilan, sehingga aturan lokal bisa
// diubah dan diuji tanpa menyentuh bagian lain.
package rules

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Rank adalah nilai kartu. Angkanya langsung menyatakan kekuatan:
// 3 paling rendah, lalu naik sampai A, 2, Joker hitam, dan Joker merah.
type Rank int8

const (
	Rank3          Rank = 3
	RankJack       Rank = 11
	RankQueen      Rank = 12
	RankKing       Rank = 13
	RankAce        Rank = 14
	Rank2          Rank = 15
	RankJokerBlack Rank = 16
	RankJokerRed   Rank = 17
)

// Suit adalah jenis kartu.
type Suit byte

const (
	Clubs    Suit = 'C' // keriting
	Diamonds Suit = 'D' // wajik
	Hearts   Suit = 'H' // hati
	Spades   Suit = 'S' // sekop
	NoSuit   Suit = 0   // Joker
)

// Card adalah satu kartu. Nilai kosongnya bukan kartu yang sah.
type Card struct {
	Rank Rank
	Suit Suit
}

var (
	JokerBlack = Card{Rank: RankJokerBlack}
	JokerRed   = Card{Rank: RankJokerRed}
)

var suitSign = map[Suit]string{Clubs: "♣", Diamonds: "♦", Hearts: "♥", Spades: "♠"}

const rankChars = "3456789TJQKA2"

// IsJoker melaporkan apakah kartu ini Joker.
func (c Card) IsJoker() bool { return c.Rank >= RankJokerBlack }

func (c Card) red() bool { return c == JokerRed || c.Suit == Diamonds || c.Suit == Hearts }

// JokerAgainst menyebut Joker yang bisa melawan kartu satuan berjenis s,
// misalnya "Joker merah". Kosong kalau tidak ada.
func (c Config) JokerAgainst(s Suit) string {
	joker := JokerRed
	if !(Card{Suit: s}).red() {
		joker = JokerBlack
	}
	switch {
	case c.Jokers == 0 || c.JokerColor && c.Jokers == 1 && joker == JokerBlack: // satu Joker selalu yang merah
		return ""
	case !c.JokerColor:
		return "Joker"
	}
	return joker.Label()
}

// String memakai kode dua huruf: "3C", "TH", "2S", "JB" (Joker hitam),
// dan "JR" (Joker merah).
func (c Card) String() string {
	switch {
	case c == JokerBlack:
		return "JB"
	case c == JokerRed:
		return "JR"
	case c.Rank < Rank3 || c.Rank > Rank2:
		return "??"
	}
	return string(rankChars[c.Rank-Rank3]) + string(rune(c.Suit))
}

// ParseCard membaca kode dua huruf yang dihasilkan String.
func ParseCard(s string) (Card, error) {
	switch s {
	case "JB":
		return JokerBlack, nil
	case "JR":
		return JokerRed, nil
	}
	if len(s) == 2 {
		r := strings.IndexByte(rankChars, s[0])
		if r >= 0 && strings.IndexByte("CDHS", s[1]) >= 0 {
			return Card{Rank: Rank3 + Rank(r), Suit: Suit(s[1])}, nil
		}
	}
	return Card{}, fmt.Errorf("kode kartu tidak dikenal: %q", s)
}

func (c Card) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }

func (c *Card) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	parsed, err := ParseCard(s)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}

// NewDeck membuat satu pack berisi 52 kartu ditambah Joker sebanyak yang diminta (0-2).
// Kalau hanya satu Joker dipakai, yang masuk adalah Joker merah.
func NewDeck(jokers int) []Card {
	deck := make([]Card, 0, 54)
	for r := Rank3; r <= Rank2; r++ {
		for _, s := range []Suit{Clubs, Diamonds, Hearts, Spades} {
			deck = append(deck, Card{Rank: r, Suit: s})
		}
	}
	if jokers >= 1 {
		deck = append(deck, JokerRed)
	}
	if jokers >= 2 {
		deck = append(deck, JokerBlack)
	}
	return deck
}

// Deck menyusun semua kartu yang dipakai pengaturan ini, belum diacak. Dengan
// lebih dari satu pack, kartu yang sama persis muncul lebih dari sekali.
func (c Config) Deck() []Card {
	var deck []Card
	for i := range c.Packs {
		jokers := c.Jokers
		if i > 0 && !c.JokersEach {
			jokers = 0
		}
		deck = append(deck, NewDeck(jokers)...)
	}
	return deck
}

// suitStrength memberi urutan jenis kartu menurut pengaturan, 0 paling lemah.
func (c Config) suitStrength(s Suit) int {
	return strings.IndexByte(c.SuitOrder, byte(s))
}

// SortCards mengurutkan kartu dari yang paling lemah.
func (c Config) SortCards(cards []Card) {
	slices.SortFunc(cards, func(a, b Card) int {
		return cmp.Or(cmp.Compare(a.Rank, b.Rank), cmp.Compare(c.suitStrength(a.Suit), c.suitStrength(b.Suit)))
	})
}

func (c Config) lowerCard(a, b Card) bool {
	if a.Rank != b.Rank {
		return a.Rank < b.Rank
	}
	return c.suitStrength(a.Suit) < c.suitStrength(b.Suit)
}

// containsAll melaporkan apakah semua kartu di want ada di hand. Kartu kembar
// dihitung, jadi meminta dua butuh dua di tangan.
func containsAll(hand, want []Card) bool {
	return len(Without(hand, want)) == len(hand)-len(want)
}

func contains(cards []Card, want Card) bool {
	for _, c := range cards {
		if c == want {
			return true
		}
	}
	return false
}

// Without mengembalikan hand tanpa kartu di remove. Satu kartu di remove hanya
// membuang satu kartu, sehingga kembarannya tetap di tangan.
func Without(hand, remove []Card) []Card {
	drop := make(map[Card]int, len(remove))
	for _, c := range remove {
		drop[c]++
	}
	out := make([]Card, 0, len(hand))
	for _, c := range hand {
		if drop[c] > 0 {
			drop[c]--
			continue
		}
		out = append(out, c)
	}
	return out
}

// Label adalah nama kartu untuk dibaca pemain, misalnya "3♣".
func (c Card) Label() string {
	switch c {
	case JokerBlack:
		return "Joker hitam"
	case JokerRed:
		return "Joker merah"
	}
	face := c.String()[:1]
	if face == "T" {
		face = "10"
	}
	return face + suitSign[c.Suit]
}
