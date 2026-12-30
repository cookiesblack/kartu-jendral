package room

import (
	"math"
	"testing"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Setiap kartu harus sama seringnya jatuh di setiap posisi, tidak bergantung
// pada urutan awal maupun kartu sebelahnya. Batasnya enam simpangan baku, jadi
// kocokan yang benar praktis tidak pernah gagal di sini.
func TestSecureShuffleIsFair(t *testing.T) {
	deck := rules.DefaultConfig().Deck()
	n, rounds := len(deck), 200_000
	index := map[rules.Card]int{}
	for i, c := range deck {
		index[c] = i
	}
	if len(index) != n {
		t.Fatal("kartu satu pack harus berbeda semua")
	}
	position, follows := make([]int, n*n), make([]int, n*n)
	kept := 0 // kartu yang tetap di tempatnya
	d := make([]rules.Card, n)
	for range rounds {
		copy(d, deck)
		SecureShuffle(d)
		prev := -1
		for at, c := range d {
			i := index[c]
			position[i*n+at]++
			if i == at {
				kept++
			}
			if prev >= 0 {
				follows[prev*n+i]++
			}
			prev = i
		}
	}

	check := func(name string, counts []int, expected float64, freedom int, skip func(int) bool) {
		chi := 0.0
		for i, c := range counts {
			if !skip(i) {
				chi += (float64(c) - expected) * (float64(c) - expected) / expected
			}
		}
		z := (chi - float64(freedom)) / math.Sqrt(2*float64(freedom))
		t.Logf("%s: chi2 %.0f untuk derajat bebas %d, menyimpang %.2f simpangan baku", name, chi, freedom, z)
		if math.Abs(z) > 6 {
			t.Errorf("%s tidak rata", name)
		}
	}
	check("posisi kartu", position, float64(rounds)/float64(n), (n-1)*(n-1), func(int) bool { return false })
	check("kartu yang berurutan", follows, float64(rounds)/float64(n), (n-1)*(n-1), func(i int) bool { return i/n == i%n })
	if average := float64(kept) / float64(rounds); math.Abs(average-1) > 6/math.Sqrt(float64(rounds)) {
		t.Errorf("rata-rata %.4f kartu tetap di tempat, seharusnya 1", average)
	}
}

func TestSecureShuffleNeverRepeats(t *testing.T) {
	seen := map[string]bool{}
	cfg := rules.DefaultConfig()
	for range 50_000 {
		d := cfg.Deck()
		SecureShuffle(d)
		key := ""
		for _, c := range d {
			key += c.String()
		}
		if seen[key] {
			t.Fatal("dua kocokan menghasilkan urutan yang sama")
		}
		seen[key] = true
	}
}
