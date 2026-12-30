package rules

import (
	"errors"
	"fmt"
	"slices"
)

// SavedVersion naik setiap kali arti isi Saved berubah, atau aturan mesin
// berubah sehingga permainan lama tidak bisa diteruskan.
const SavedVersion = 1

// Saved adalah keadaan lengkap sebuah pertandingan untuk disimpan. Isinya
// memuat kartu semua pemain, jadi tidak boleh dikirim ke pemain atau dicatat ke
// log.
type Saved struct {
	Hands     [][]Card  `json:"hands"`
	Pile      []Card    `json:"pile,omitempty"`
	Turn      int       `json:"turn"`
	Trick     *Trick    `json:"trick,omitempty"`
	Passed    []bool    `json:"passed"`
	Out       []int     `json:"out,omitempty"`
	Opening   *Card     `json:"opening,omitempty"`
	StartedBy string    `json:"started_by"`
	Answering bool      `json:"answering,omitempty"`
	Seq       int       `json:"seq"`
	Over      bool      `json:"over,omitempty"`
	Reason    WinReason `json:"reason,omitempty"`
	Ranks     []int     `json:"ranks,omitempty"`
	History   []Action  `json:"history,omitempty"`
}

// Save menyalin keadaan pertandingan. Hasilnya dipakai sebelum permainan
// bergerak lagi, karena sebagian isinya masih dipakai bersama.
func (g *Game) Save() Saved {
	return Saved{g.hands, g.pile, g.turn, g.trick, g.passed, g.out, g.opening, g.startedBy, g.answering, g.seq, g.over, g.reason, g.ranks, g.history}
}

// Restore melanjutkan pertandingan yang disimpan. Keadaan yang tidak masuk akal
// ditolak, supaya meja tidak pernah macet.
func Restore(cfg Config, s Saved) (*Game, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	n := len(s.Hands)
	seat := func(i int) bool { return i >= 0 && i < n }
	if n < 2 || n > HardMaxPlayers || len(s.Passed) != n || !seat(s.Turn) || s.Seq != len(s.History) {
		return nil, errors.New("bentuk permainan tidak cocok")
	}
	deck := map[Card]int{}
	for _, c := range cfg.Deck() {
		deck[c]++
	}
	take := func(cards []Card) error {
		for _, c := range cards {
			if deck[c]--; deck[c] < 0 {
				return errors.New("kartunya tidak cocok dengan deknya")
			}
		}
		return nil
	}
	hands := make([][]Card, n)
	for i, h := range s.Hands {
		if err := take(h); err != nil {
			return nil, err
		}
		hands[i] = slices.Clone(h)
		cfg.SortCards(hands[i])
		if gone := slices.Contains(s.Out, i); !s.Over && gone != (len(h) == 0) && !(s.Answering && s.Trick != nil && i == s.Trick.By && !gone) {
			return nil, fmt.Errorf("kursi %d tidak cocok dengan daftar yang sudah habis", i)
		}
	}
	if err := take(s.Pile); err != nil {
		return nil, err
	}
	for _, a := range s.History {
		played := a.Kind == ActPlay || a.Kind == ActDeclare
		if !seat(a.Seat) || played != (a.Combo != nil) || played && len(a.Combo.Cards) == 0 {
			return nil, errors.New("riwayat tidak terbaca")
		}
		if played {
			if err := take(a.Combo.Cards); err != nil {
				return nil, err
			}
		}
	}
	if s.Trick != nil && (!seat(s.Trick.By) || len(s.Trick.Combo.Cards) == 0) {
		return nil, errors.New("kartu di meja tidak terbaca")
	}
	if len(s.Out) > n || slices.ContainsFunc(s.Out, func(i int) bool { return !seat(i) }) {
		return nil, errors.New("daftar yang sudah habis tidak terbaca")
	}
	if s.Answering && (s.Over || s.Trick == nil || s.Trick.Combo.Kind != Four || s.Trick.By == s.Turn || !slices.ContainsFunc(s.Hands[s.Turn], Card.IsJoker)) {
		return nil, errors.New("balasan Joker tidak cocok")
	}
	if s.Over {
		if len(s.Ranks) != n || !slices.Contains(s.Ranks, 1) {
			return nil, errors.New("peringkat tidak terbaca")
		}
	} else if len(s.Out) > n-2 || len(hands[s.Turn]) == 0 || s.Passed[s.Turn] || s.Ranks != nil ||
		s.Opening != nil && !slices.Contains(hands[s.Turn], *s.Opening) {
		return nil, errors.New("giliran tidak cocok")
	}
	return &Game{
		cfg: cfg, hands: hands, pile: s.Pile, turn: s.Turn, trick: s.Trick, passed: s.Passed, out: s.Out, opening: s.Opening,
		startedBy: s.StartedBy, answering: s.Answering, seq: s.Seq, over: s.Over, reason: s.Reason, ranks: s.Ranks, history: s.History,
	}, nil
}
