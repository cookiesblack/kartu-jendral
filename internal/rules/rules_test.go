package rules

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func cards(t testing.TB, s string) []Card {
	t.Helper()
	var out []Card
	for _, f := range strings.Fields(s) {
		c, err := ParseCard(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

func config(mut ...func(*Config)) Config {
	c := DefaultConfig()
	for _, m := range mut {
		m(&c)
	}
	return c
}

// anytime membolehkan KARTU JENDRAL di setiap giliran, untuk tes yang tidak
// memeriksa kapan kartu itu boleh keluar.
func anytime(c *Config) { c.FourWhen = FourAnytime }

// newGameFromHands menganggap kartu dibagikan per kursi, mulai dari kursi 0.
func newGameFromHands(cfg Config, hands [][]Card, starter int) (*Game, error) {
	return start(cfg, hands, starter, func(want Card) (seats []int) {
		for seat, hand := range hands {
			for _, card := range hand {
				if card == want {
					seats = append(seats, seat)
				}
			}
		}
		return seats
	})
}

func game(t testing.TB, cfg Config, hands ...string) *Game {
	t.Helper()
	hs := make([][]Card, len(hands))
	for i, h := range hands {
		hs[i] = cards(t, h)
	}
	g, err := newGameFromHands(cfg, hs, -1)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func play(t testing.TB, g *Game, seat int, s string) {
	t.Helper()
	if err := g.Play(seat, cards(t, s)); err != nil {
		t.Fatalf("kursi %d main %q: %v", seat, s, err)
	}
}

func pass(t testing.TB, g *Game, seat int) {
	t.Helper()
	if err := g.Pass(seat); err != nil {
		t.Fatalf("kursi %d pass: %v", seat, err)
	}
}

func wantErr(t testing.TB, err error, code string) {
	t.Helper()
	var re *Error
	if !errors.As(err, &re) || re.Code != code {
		t.Fatalf("mau galat %q, dapat %v", code, err)
	}
}

func TestCardCodeRoundTrip(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range NewDeck(2) {
		got, err := ParseCard(c.String())
		if err != nil || got != c {
			t.Fatalf("%v -> %v, %v", c, got, err)
		}
		seen[c.String()] = true
	}
	if len(seen) != 54 {
		t.Fatalf("dek berisi %d kartu unik, mau 54", len(seen))
	}
	for _, s := range []string{"", "1C", "3X", "JX", "10H", "3c", "3CC"} {
		if _, err := ParseCard(s); err == nil {
			t.Errorf("%q seharusnya ditolak", s)
		}
	}
}

func TestDeckJokers(t *testing.T) {
	for jokers, size := range map[int]int{0: 52, 1: 53, 2: 54} {
		if d := NewDeck(jokers); len(d) != size {
			t.Errorf("%d Joker: %d kartu, mau %d", jokers, len(d), size)
		}
	}
}

func TestDeckPacks(t *testing.T) {
	for _, tc := range []struct {
		packs, jokers int
		each          bool
		size          int
	}{{1, 2, true, 54}, {1, 2, false, 54}, {2, 2, true, 108}, {2, 2, false, 106}, {3, 1, true, 159}, {4, 0, true, 208}} {
		deck := config(func(c *Config) { c.Packs, c.Jokers, c.JokersEach = tc.packs, tc.jokers, tc.each }).Deck()
		if len(deck) != tc.size {
			t.Errorf("%+v: %d kartu", tc, len(deck))
		}
		count := map[Card]int{}
		for _, c := range deck {
			count[c]++
		}
		if n := count[Card{Rank3, Clubs}]; n != tc.packs {
			t.Errorf("%+v: %d lembar 3 keriting", tc, n)
		}
	}
	if d := DefaultConfig(); !slices.Equal(d.Deck(), NewDeck(2)) {
		t.Error("bawaan harus tetap satu pack dengan dua Joker")
	}
}

func TestManyPacksKeepHandsPlayable(t *testing.T) {
	cfg := config(func(c *Config) { c.Packs, c.MaxHand = 2, 0 })
	g, err := NewGame(cfg, 2, cfg.Deck(), 0, -1)
	if err != nil {
		t.Fatal(err)
	}
	if c := g.Counts(); c[0] != HardMaxHand || c[1] != HardMaxHand {
		t.Errorf("kartu terbagi %v, mau %d", c, HardMaxHand)
	}
}

func TestTwinCards(t *testing.T) {
	g := game(t, config(func(c *Config) { c.Packs, c.SuitsMatter = 2, true }), "3C 8C 8C KH", "4C 8C 8C 8D JB", "5C JB 9C")
	wantErr(t, g.Play(0, cards(t, "3C 3C")), "card_not_in_hand")
	play(t, g, 0, "3C")
	play(t, g, 1, "4C")
	play(t, g, 2, "5C")
	play(t, g, 0, "8C")
	if got := g.Hand(0); !slices.Equal(got, cards(t, "8C KH")) {
		t.Fatalf("kembarannya harus tetap di tangan, sisa %v", got)
	}
	wantErr(t, g.Play(1, cards(t, "8C")), "does_not_beat") // kartu yang sama persis
	play(t, g, 1, "JB")
	wantErr(t, g.Play(2, cards(t, "JB")), "does_not_beat")
	pass(t, g, 2)
	pass(t, g, 0)
	play(t, g, 1, "8C 8C 8D") // kembar tetap tiga sama
	if g.Places()[1] != 1 {
		t.Error("kursi 1 seharusnya menang")
	}
}

func TestOpeningCardTwins(t *testing.T) {
	hands := []string{"4C 5C 6C", "3C 7C 8C", "3C 3C 9C"}
	for tie, want := range map[string]int{TieFirstDealt: 1, TieMost: 2} {
		g := game(t, config(func(c *Config) { c.Packs, c.OpeningTie = 3, tie }), hands...)
		if g.Turn() != want {
			t.Errorf("%s: kursi %d mulai, mau %d", tie, g.Turn(), want)
		}
	}
	// Lewat NewGame, urutan pembagian yang menentukan, bukan nomor kursi.
	cfg := config(func(c *Config) { c.Packs, c.MaxHand = 2, 5 })
	deck := cards(t, "4C 5C 3C 3C 6C 7C 8C 9C TC")
	g, err := NewGame(cfg, 3, deck, 0, -1) // 3C pertama ke kursi 2, kedua ke kursi 0
	if err != nil {
		t.Fatal(err)
	}
	if g.Turn() != 2 {
		t.Errorf("kursi %d mulai, mau 2", g.Turn())
	}
}

func TestMoreThanFourSame(t *testing.T) {
	const hand = "3C 7C 7C 7D 7H 7S KS"
	g := game(t, config(anytime, func(c *Config) { c.Packs = 2 }), hand, "4C 5C")
	wantErr(t, g.Play(0, cards(t, "7C 7C 7D 7H 7S")), "invalid_combo")
	if err := g.Declare(0); err != nil {
		t.Fatal(err)
	}
	if got := g.Trick().Combo.Cards; !slices.Equal(got, cards(t, "7C 7D 7H 7S")) {
		t.Errorf("yang keluar %v", got)
	}
	if got := g.Hand(0); !slices.Equal(got, cards(t, "3C 7C KS")) {
		t.Errorf("sisa %v", got)
	}
	g = game(t, config(anytime, func(c *Config) { c.Packs, c.FourSuits = 2, false }), hand, "4C 5C")
	play(t, g, 0, "7C 7C 7D 7H") // kembar boleh ikut kalau diatur begitu
	if g.Reason() != WinFourKind {
		t.Error("empat kartu sama dengan kembar tetap KARTU JENDRAL")
	}
}

// KARTU JENDRAL harus empat simbol lengkap, berapa pun jumlah packnya.
func TestFourSuits(t *testing.T) {
	for packs := 1; packs <= HardMaxPacks; packs++ {
		cfg := config(anytime, func(c *Config) { c.Packs = packs })
		g := game(t, cfg, "3C 7C 7C 7D 7H 7H", "4C 4D 4H 4S 4S")
		wantErr(t, g.Declare(0), "no_four")
		if len(g.Fours(0)) != 0 || len(g.Fours(1)) != 1 {
			t.Errorf("%d pack: Fours %v %v", packs, g.Fours(0), g.Fours(1))
		}
		for _, set := range []string{"7C 7C 7D 7H", "7C 7C 7D 7H 7H"} {
			err := g.Play(0, cards(t, set))
			wantErr(t, err, "invalid_combo")
			if !strings.Contains(err.Error(), "Belum KARTU JENDRAL, kurang ♠.") {
				t.Errorf("%s: %v", set, err)
			}
		}
		play(t, g, 0, "3C")
		if err := g.Play(1, cards(t, "4H 4H 4S 4S")); err == nil {
			t.Error("kartu yang tidak dipegang diterima")
		}
		if err := g.Play(1, cards(t, "4C 4D 4S 4S")); err == nil || !strings.Contains(err.Error(), "kurang ♥") {
			t.Errorf("dapat %v", err)
		}
		play(t, g, 1, "4C 4D 4H 4S")
		if g.Winner() != 1 || g.Reason() != WinFourKind {
			t.Error("empat simbol lengkap harus menang")
		}
	}

	instant := config(anytime, func(c *Config) { c.Packs, c.FourKind = 2, FourInstant })
	if game(t, instant, "3C 7C 7C 7D 7H", "4C 5C").Over() {
		t.Error("menang saat dibagikan juga butuh simbol lengkap")
	}
	bomb := config(anytime, func(c *Config) { c.Packs, c.FourKind = 2, FourBomb })
	if _, ok := bomb.Identify(cards(t, "7C 7C 7D 7H")); ok {
		t.Error("penggebuk juga butuh simbol lengkap")
	}
}

func TestDefaultConfigValidAndJSON(t *testing.T) {
	c := DefaultConfig()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(c)
	var back Config
	if err := json.Unmarshal(b, &back); err != nil || back != c {
		t.Fatalf("JSON tidak bolak-balik: %v %+v", err, back)
	}
}

func TestConfigValidateRejects(t *testing.T) {
	bad := map[string]func(*Config){
		"pemain":  func(c *Config) { c.MinPlayers = 1 },
		"maks":    func(c *Config) { c.MaxPlayers = 7 },
		"pack 0":  func(c *Config) { c.Packs = 0 },
		"pack 5":  func(c *Config) { c.Packs = 5 },
		"kembar":  func(c *Config) { c.OpeningTie = "acak" },
		"joker":   func(c *Config) { c.Jokers = 3 },
		"tangan":  func(c *Config) { c.MaxHand = 3 },
		"pembuka": func(c *Config) { c.OpeningCard = JokerRed },
		"jenis":   func(c *Config) { c.SuitOrder = "CCDH" },
		"seri":    func(c *Config) { c.RunMin = 2 },
		"waktu":   func(c *Config) { c.TurnSeconds = 1 },
		"pilihan": func(c *Config) { c.FourKind = "apa saja" },
	}
	for name, m := range bad {
		if config(m).Validate() == nil {
			t.Errorf("%s: seharusnya ditolak", name)
		}
	}
}

func TestIdentify(t *testing.T) {
	bomb := func(c *Config) { c.FourKind = FourBomb }
	pairs := func(c *Config) { c.AllowPairs = true }
	noFull := func(c *Config) { c.AllowFull = false }
	noTriple := func(c *Config) { c.AllowTriples = false }
	noRun := func(c *Config) { c.AllowRuns = false }
	mixed := func(c *Config) { c.RunOneSuit = false }
	run4 := func(c *Config) { c.RunMin = 4 }
	run2 := func(c *Config) { c.RunWithTwo = true }
	for _, tc := range []struct {
		in   string
		cfg  Config
		kind Kind
	}{
		{"5H", config(), Single},
		{"JB", config(), Single},
		{"5H 5C", config(), ""}, // pasangan saja tidak boleh
		{"5H 5C", config(pairs), Pair},
		{"5H 6C", config(), ""},
		{"JB JR", config(), ""},
		{"5H JR", config(), ""},
		{"5H 5C 5D", config(), Triple},
		{"5H 5C 5D", config(noTriple), ""},
		{"8H 8C 8D 5S 5C", config(), Full},
		{"5S 8C 5C 8D 8H", config(), Full},
		{"2H 2C 2D AS AC", config(), Full},
		{"3H 3C 3D KS KC", config(), Full}, // hanya 333 boleh membawa pasangan lebih tinggi
		{"4S 4C 3H 3C 3D", config(), Full},
		{"3H 3C 3D 2S 2C", config(), Full},
		{"3H 3C 3D KS KC", config(noFull), ""},
		{"4H 4C 4D KS KC", config(), ""},
		{"3H 3C 3D JR JB", config(), ""},
		{"3H 3C 3D KS QC", config(), ""},
		{"3H 3C 3D 3H 3C", config(func(c *Config) { c.Packs = 2 }), ""},
		{"8H 8C 8D 9S 9C", config(), ""}, // pasangan lebih tinggi
		{"8H 8C 8D 5S 5C", config(noFull), ""},
		{"8H 8C 8D 5S 6C", config(), ""},
		{"8H 8C 8D 5S", config(), ""},
		{"8H 8C 8D 8S 5C", config(), ""},
		{"8H 8C 8D JB JR", config(), ""},
		{"5H 5C 5D 5S", config(), ""},
		{"5H 5C 5D 5S", config(bomb), Four},
		{"7C 5C 6C", config(), Run},
		{"7C 5H 6D", config(), ""}, // seri harus satu jenis
		{"7C 5C 6D", config(), ""},
		{"7C 5H 6D", config(mixed), Run},
		{"7C 5C 6C", config(noRun), ""},
		{"7C 5C 6C", config(run4), ""},
		{"TH JH QH KH AH", config(), Run},
		{"TC JH QD KS AC", config(mixed), Run},
		{"KC AC 2C", config(), ""},
		{"KC AC 2C", config(run2), Run},
		{"AC 2C 3C", config(run2), ""},
		{"2C JB JR", config(run2), ""},
		{"5H 6H 8H", config(), ""},
		{"5H 5C 6H 7H", config(), ""},
		{"", config(), ""},
	} {
		got, ok := tc.cfg.Identify(cards(t, tc.in))
		if ok != (tc.kind != "") || got.Kind != tc.kind {
			t.Errorf("%q: dapat %q, mau %q", tc.in, got.Kind, tc.kind)
		}
	}
}

func TestBeats(t *testing.T) {
	suits := func(c *Config) { c.SuitsMatter = true }
	anyColor := func(c *Config) { c.JokerColor = false }
	anySuit := func(c *Config) { c.SingleSuit = false }
	equal := func(c *Config) { c.JokerOrder = JokerEqual }
	anyc := func(c *Config) { c.JokerBeats = JokerBeatsAny }
	longer := func(c *Config) { c.RunLongerBeats = true }
	flush := func(c *Config) { c.FlushRunHigher = true }
	mixed := func(c *Config) { c.RunOneSuit = false }
	anyRun := func(c *Config) { c.RunSameSuit = false }
	bomb := func(c *Config) { c.FourKind = FourBomb }
	pairs := func(c *Config) { c.AllowPairs = true }
	for _, tc := range []struct {
		name, a, b string
		cfg        Config
		want       bool
	}{
		{"sejenis lebih tinggi", "4S", "3S", config(), true},
		{"sejenis jauh lebih tinggi", "KD", "3D", config(), true},
		{"sejenis lebih rendah", "3S", "4S", config(), false},
		{"lebih tinggi tapi beda jenis", "KC", "3S", config(), false},
		{"nilai sama beda jenis", "4S", "4C", config(), false},
		{"nilai sama beda jenis, urutan jenis dihitung", "4S", "4C", config(suits), false},
		{"2 sejenis", "2D", "AD", config(), true},
		{"2 beda jenis", "2C", "3S", config(), false},
		{"Joker hitam lawan keriting", "JB", "2C", config(), true},
		{"Joker hitam lawan wajik", "JB", "3D", config(), false},
		{"Joker hitam lawan hati", "JB", "2H", config(), false},
		{"Joker merah lawan wajik", "JR", "2D", config(), true},
		{"Joker merah lawan hati", "JR", "3H", config(), true},
		{"Joker merah lawan keriting", "JR", "3C", config(), false},
		{"Joker merah lawan sekop", "JR", "2S", config(), false},
		{"Joker merah lawan Joker hitam", "JR", "JB", config(), false},
		{"Joker lawan kembarannya", "JR", "JR", config(), false},
		{"sesuai warna walau jenis bebas", "JR", "3C", config(anySuit), false},
		{"warna bebas, hitam lawan hati", "JB", "3H", config(anyColor), true},
		{"warna bebas, merah lawan sekop", "JR", "2S", config(anyColor), true},
		{"jenis bebas, lebih tinggi", "4C", "3S", config(anySuit), true},
		{"jenis bebas, lebih rendah", "3S", "4C", config(anySuit), false},
		{"jenis bebas, 2 di atas A", "2C", "AS", config(anySuit), true},
		{"jenis bebas, nilai sama", "4S", "4C", config(anySuit), false},
		{"jenis bebas, nilai sama, jenis dihitung", "4S", "4C", config(anySuit, suits), true},
		{"jenis bebas, jenis lebih lemah", "4C", "4S", config(anySuit, suits), false},
		{"A di atas K", "AC", "KC", config(), true},
		{"A tidak mengalahkan 2", "AS", "2C", config(), false},
		{"Joker hitam di atas 2", "JB", "2S", config(), true},
		{"2 tidak mengalahkan Joker", "2S", "JB", config(), false},
		{"Joker merah di atas hitam", "JR", "JB", config(anyColor), true},
		{"Joker hitam di bawah merah", "JB", "JR", config(anyColor), false},
		{"Joker sama kuat", "JR", "JB", config(anyColor, equal), false},
		{"Joker lawan pasangan", "JR", "3C 3D", config(pairs), false},
		{"Joker lawan pasangan, diizinkan", "JR", "3C 3D", config(anyc, pairs), true},
		{"Joker lawan seri, diizinkan", "JB", "3C 4C 5C", config(anyc), true},
		{"pasangan lawan pasangan", "5C 5D", "4C 4D", config(pairs), true},
		{"pasangan lawan satuan", "5C 5D", "4C", config(pairs), false},
		{"satuan lawan pasangan", "2C", "4C 4D", config(pairs), false},
		{"tiga lebih tinggi", "5C 5D 5H", "4C 4D 4H", config(), true},
		{"tiga lebih rendah", "4C 4D 4H", "5C 5D 5H", config(), false},
		{"satuan lawan tiga", "2C", "4C 4D 4H", config(), false},
		{"seri lawan tiga", "7C 8C 9C", "4C 4D 4H", config(), false},
		{"Joker lawan tiga", "JR", "4C 4D 4H", config(), false},
		{"3+2 lebih tinggi", "9C 9D 9H 3C 3D", "8C 8D 8H 7C 7D", config(), true}, // pasangannya tidak ikut dihitung
		{"3+2 lebih rendah", "8C 8D 8H 7C 7D", "9C 9D 9H 3C 3D", config(), false},
		{"3+2 lawan tiga", "9C 9D 9H 3C 3D", "8C 8D 8H", config(), false},
		{"tiga lawan 3+2", "9C 9D 9H", "8C 8D 8H 3C 3D", config(), false},
		{"3+2 lawan satuan", "9C 9D 9H 3C 3D", "8C", config(), false},
		{"3+2 lawan seri 5 kartu", "9C 9D 9H 3C 3D", "3H 4H 5H 6H 7H", config(), false},
		{"seri 5 kartu lawan 3+2", "7H 8H 9H TH JH", "8C 8D 8H 3C 3D", config(), false},
		{"seri sejenis lebih tinggi", "5D 6D 7D", "4D 5D 6D", config(), true},
		{"seri sejenis lebih rendah", "4D 5D 6D", "5D 6D 7D", config(), false},
		{"seri jenis lain", "8D 9D TD", "4C 5C 6C", config(), false},
		{"seri jenis lain, dibolehkan", "8D 9D TD", "4C 5C 6C", config(anyRun), true},
		{"seri jenis lain, nilainya sama", "4D 5D 6D", "4C 5C 6C", config(anyRun), false},
		{"seri lebih panjang", "3C 4C 5C 6C", "7C 8C 9C", config(), false},
		{"seri lebih panjang, diizinkan", "3C 4C 5C 6C", "7C 8C 9C", config(longer), true},
		{"seri lebih panjang tapi jenis lain", "3C 4C 5C 6C", "7H 8H 9H", config(longer), false},
		{"seri lebih pendek", "TC JC QC", "3C 4C 5C 6C", config(longer), false},
		{"campuran lebih tinggi", "5C 6D 7H", "4C 5D 6H", config(mixed), true},
		{"campuran, satu jenis biasa", "3C 4C 5C", "7C 8D 9H", config(mixed), false},
		{"campuran, satu jenis diutamakan", "3C 4C 5C", "7C 8D 9H", config(mixed, flush), true},
		{"campuran lawan satu jenis", "7C 8D 9H", "3C 4C 5C", config(mixed, flush), false},
		{"bom lawan Joker", "3C 3D 3H 3S", "JR", config(bomb), true},
		{"bom lebih tinggi", "4C 4D 4H 4S", "3C 3D 3H 3S", config(bomb), true},
		{"bom lebih rendah", "3C 3D 3H 3S", "4C 4D 4H 4S", config(bomb), false},
		{"Joker lawan bom", "JR", "3C 3D 3H 3S", config(bomb, anyc), false},
	} {
		a, ok1 := tc.cfg.Identify(cards(t, tc.a))
		b, ok2 := tc.cfg.Identify(cards(t, tc.b))
		if !ok1 || !ok2 {
			t.Fatalf("%s: kombinasi tes tidak sah", tc.name)
		}
		if got := tc.cfg.Beats(a, b); got != tc.want {
			t.Errorf("%s: dapat %v", tc.name, got)
		}
	}
}

func TestDealing(t *testing.T) {
	for _, tc := range []struct {
		players, maxHand int
		want             []int
	}{
		{4, 0, []int{13, 14, 14, 13}}, // kartu pertama ke kursi 1
		{4, 18, []int{13, 14, 14, 13}},
		{3, 18, []int{18, 18, 18}},
		{2, 18, []int{18, 18}},
		{2, 0, []int{27, 27}},
		{4, 13, []int{13, 13, 13, 13}},
	} {
		cfg := config(func(c *Config) { c.MaxHand = tc.maxHand })
		g, err := NewGame(cfg, tc.players, NewDeck(2), 1, -1)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[Card]bool{}
		for seat, n := range g.Counts() {
			if n != tc.want[seat] {
				t.Errorf("%d pemain, batas %d: %v, mau %v", tc.players, tc.maxHand, g.Counts(), tc.want)
				break
			}
			for _, c := range g.Hand(seat) {
				if seen[c] {
					t.Fatalf("kartu %v dibagikan dua kali", c)
				}
				seen[c] = true
			}
		}
	}
	if _, err := NewGame(config(), 5, NewDeck(2), 0, -1); err == nil {
		t.Error("lima pemain melebihi batas pengaturan, seharusnya ditolak")
	}
	if _, err := NewGame(config(), 1, NewDeck(2), 0, -1); err == nil {
		t.Error("satu pemain seharusnya ditolak")
	}
}

func TestOpening(t *testing.T) {
	g := game(t, config(), "4C 5C", "3C 3D 8H", "6C 7C")
	if g.Turn() != 1 {
		t.Fatalf("pemegang 3♣ harus mulai, giliran kursi %d", g.Turn())
	}
	wantErr(t, g.Play(1, cards(t, "3D")), "opening_card_required")
	wantErr(t, g.Pass(1), "cannot_pass_lead")
	play(t, g, 1, "3C")
	if g.Opening() != nil {
		t.Error("syarat kartu pembuka harus hilang setelah langkah pertama")
	}

	// 3♣ boleh ikut sebagai pasangan di bawah tiga kartu sama.
	full := game(t, config(), "4C 5C", "3C 3D 8H 8S 8C 9H")
	play(t, full, 1, "8H 8S 8C 3D 3C")

	free := game(t, config(func(c *Config) { c.OpeningMustPlay = false }), "4C 5C", "3C 8H")
	play(t, free, 1, "8H")
}

func TestOpeningCardNotDealt(t *testing.T) {
	g := game(t, config(), "5C 9C", "3H 8H", "3D 9D")
	if g.Turn() != 2 { // 3♦ lebih rendah dari 3♥ menurut urutan CDHS
		t.Fatalf("pemegang kartu terendah harus mulai, giliran kursi %d", g.Turn())
	}
	wantErr(t, g.Play(2, cards(t, "9D")), "opening_card_required")
	play(t, g, 2, "3D")
}

// Pemenang mulai duluan di permainan berikutnya dan bebas memilih kartu.
func TestNextStarter(t *testing.T) {
	hands := func() [][]Card { return [][]Card{cards(t, "4C 5C"), cards(t, "3C 8H"), cards(t, "6C 7C")} }
	if config().NextStarter != StartWinner {
		t.Fatal("bawaannya pemenang mulai")
	}
	for _, tc := range []struct {
		next  string
		ranks []int
		want  int
		why   string
	}{
		{StartWinner, []int{2, 3, 1}, 2, StartWinner},
		{StartWinner, []int{2, 2, 1}, 2, StartWinner}, // sesudah KARTU JENDRAL
		{StartLoser, []int{2, 3, 1}, 1, StartLoser},
		{StartOpeningCard, []int{2, 3, 1}, 1, StartOpeningCard},
		{StartWinner, nil, 1, StartOpeningCard}, // permainan pertama
	} {
		cfg := config(func(c *Config) { c.NextStarter = tc.next })
		g, err := newGameFromHands(cfg, hands(), cfg.NextStarterSeat(tc.ranks))
		if err != nil {
			t.Fatal(err)
		}
		if g.Turn() != tc.want || g.StartedBy() != tc.why {
			t.Errorf("%s %v: kursi %d mulai karena %s", tc.next, tc.ranks, g.Turn(), g.StartedBy())
		}
		if (g.Opening() != nil) != (tc.why == StartOpeningCard) {
			t.Errorf("%s: syarat pembuka salah", tc.next)
		}
	}
	if _, err := NewGame(config(), 2, NewDeck(2), 0, 2); err == nil {
		t.Error("pemula harus salah satu pemain")
	}
	g, _ := newGameFromHands(config(), [][]Card{cards(t, "5C"), cards(t, "4D")}, -1)
	if g.StartedBy() != StartLowestCard {
		t.Error(g.StartedBy())
	}
}

func TestIllegalMoves(t *testing.T) {
	g := game(t, config(), "3C 9C TD", "5D 5H 8H", "6C 7C 4H")
	wantErr(t, g.Play(1, cards(t, "5D")), "not_your_turn")
	wantErr(t, g.Play(0, cards(t, "5D")), "card_not_in_hand")
	wantErr(t, g.Play(0, cards(t, "3C 3C")), "card_not_in_hand")
	wantErr(t, g.Play(0, cards(t, "3C 9C")), "invalid_combo")
	wantErr(t, g.Play(0, nil), "invalid_combo")
	play(t, g, 0, "3C")
	wantErr(t, g.Play(1, cards(t, "5D 5H")), "invalid_combo")
	wantErr(t, g.Pass(0), "not_your_turn")
	if g.Seq() != 1 || g.Counts()[1] != 3 {
		t.Error("langkah yang ditolak tidak boleh mengubah keadaan")
	}
}

func TestPassLocksUntilTableClears(t *testing.T) {
	g := game(t, config(), "3C 9C TD", "5C 8H KH", "6C 7C 4C")
	play(t, g, 0, "3C")
	pass(t, g, 1)
	play(t, g, 2, "4C")
	play(t, g, 0, "9C")
	if g.Turn() != 2 {
		t.Fatalf("kursi 1 sudah pass dan harus dilewati, giliran %d", g.Turn())
	}
	pass(t, g, 2)
	if g.Turn() != 0 || g.Trick() != nil {
		t.Fatal("pemain terakhir harus membuka putaran baru di meja kosong")
	}
	for _, p := range g.Passed() {
		if p {
			t.Fatal("tanda pass harus dibersihkan di putaran baru")
		}
	}
}

func TestPassDoesNotLock(t *testing.T) {
	g := game(t, config(func(c *Config) { c.PassLocks = false }), "3C 9C TD", "5C 8H KH", "6C 7C 4C")
	play(t, g, 0, "3C")
	pass(t, g, 1)
	play(t, g, 2, "4C")
	pass(t, g, 0)
	play(t, g, 1, "5C")
	if g.Turn() != 2 {
		t.Fatalf("giliran %d, mau 2", g.Turn())
	}
	pass(t, g, 2)
	pass(t, g, 0)
	if g.Turn() != 1 || g.Trick() != nil {
		t.Fatal("meja harus bersih setelah semua lawan pass berturut-turut")
	}
}

func TestPassOnlyWhenStuck(t *testing.T) {
	g := game(t, config(func(c *Config) { c.PassRule = PassStuck }), "3C 9C TD", "5D 8C", "4H 4S")
	play(t, g, 0, "3C")
	wantErr(t, g.Pass(1), "must_play")
	play(t, g, 1, "8C")
	pass(t, g, 2)
}

func TestTwoAndJokerInPlay(t *testing.T) {
	g := game(t, config(), "3C 2C 4C", "2D 2C JB 5C", "JR 5H AC")
	play(t, g, 0, "3C")
	wantErr(t, g.Play(1, cards(t, "2D")), "does_not_beat")
	play(t, g, 1, "2C")
	wantErr(t, g.Play(2, cards(t, "AC")), "does_not_beat")
	pass(t, g, 2)
	wantErr(t, g.Play(0, cards(t, "2C")), "does_not_beat")
	pass(t, g, 0)
	if g.Turn() != 1 || g.Trick() != nil {
		t.Fatal("kursi 1 harus membuka putaran baru")
	}
	play(t, g, 1, "JB")
	wantErr(t, g.Play(2, cards(t, "JR")), "does_not_beat") // beda warna, tidak saling mengalahkan
	pass(t, g, 2)
}

func TestFourDeclare(t *testing.T) {
	g := game(t, config(anytime), "3C 9C", "5C 5D 5H 5S 8H", "6C 7C")
	wantErr(t, g.Declare(1), "not_your_turn")
	wantErr(t, g.Declare(0), "no_four")
	play(t, g, 0, "3C")
	if err := g.Declare(1); err != nil {
		t.Fatal(err)
	}
	if !g.Over() || g.Winner() != 1 || g.Reason() != WinFourKind {
		t.Fatalf("empat kartu sama harus langsung menang: %+v", g)
	}
	wantErr(t, g.Play(2, cards(t, "6C")), "match_over")
}

// Aturan Edwin, 30 Desember 2026: kartu berurutan harus sejenis, sedangkan tiga
// sama dan pasangannya boleh campur.
func TestRunsAreOneSuit(t *testing.T) {
	g := game(t, config(), "3C 4C 5C 5H 9S KS", "6C 7C 8C 8D 9H TH JH", "9C TC JC 4D")
	err := g.Play(0, cards(t, "3C 4C 5H"))
	if err != ErrMixedRun {
		t.Fatalf("dapat %v", err)
	}
	play(t, g, 0, "3C 4C 5C")
	err = g.Play(1, cards(t, "9H TH JH"))
	wantErr(t, err, "does_not_beat")
	if err.Error() != "Harus seri ♣ yang lebih tinggi." {
		t.Fatalf("dapat %v", err)
	}
	if err := g.Play(1, cards(t, "6C 7C 8D")); err != ErrMixedRun {
		t.Fatalf("dapat %v", err)
	}
	if moves := g.LegalMoves(1); len(moves) != 1 {
		t.Fatalf("yang ditawarkan %v, mau hanya 6♣ 7♣ 8♣", moves)
	}
	play(t, g, 1, "6C 7C 8C")
	play(t, g, 2, "9C TC JC")
}

// Aturan Edwin, 30 Desember 2026: "joker hanya bisa membunuh sesuai warna".
func TestJokerOnlyBeatsItsColor(t *testing.T) {
	g := game(t, config(), "3C 7H 9D", "JR JB 4D", "5H 6S QS")
	play(t, g, 0, "3C")
	if moves := g.LegalMoves(1); len(moves) != 1 || moves[0].Top() != JokerBlack {
		t.Fatalf("yang ditawarkan %v, mau hanya Joker hitam", moves)
	}
	err := g.Play(1, cards(t, "JR"))
	if err == nil || err.Error() != "Joker merah hanya melawan ♦ dan ♥." {
		t.Fatalf("dapat %v", err)
	}
	for in, want := range map[string]string{
		"JB 3H": "Joker hitam hanya melawan ♣ dan ♠.",
		"JR JB": "Joker tidak bisa dikalahkan kartu satuan.",
		"2S JB": "Joker tidak bisa dikalahkan kartu satuan.",
		"AH 2H": "Hanya Joker merah yang bisa melawan 2♥.",
	} {
		c := cards(t, in)
		if got := config().errSingle(c[0], c[1]).Error(); got != want {
			t.Errorf("%s: %q, mau %q", in, got, want)
		}
	}
	// Dengan satu Joker per pack hanya ada yang merah, jadi kartu hitam aman.
	one := config(func(c *Config) { c.Jokers = 1 })
	if got := one.errSingle(Card{RankAce, Spades}, Card{Rank2, Spades}).Error(); got != "Tidak ada satuan yang bisa melawan 2♠." {
		t.Error(got)
	}
	if one.JokerAgainst(Clubs) != "" || one.JokerAgainst(Hearts) != "Joker merah" {
		t.Error("Joker yang disebut tidak cocok dengan dek")
	}
}

// Aturan Edwin, 30 Desember 2026: satuan hanya dibunuh kartu sejenis yang lebih
// tinggi. Kalau tidak ada yang bisa, pemain terakhir bebas membuka lagi, dan
// kombinasinya dilawan menurut bentuknya, bukan jenisnya.
func TestSingleOnlyBeatenBySameSuit(t *testing.T) {
	g := game(t, config(func(c *Config) { c.OpeningMustPlay = false }),
		"3C 3S 6C 6D 6H 9S", "4S KC KD KH 2C QH", "7D 8D 8H 8S 2D JB")
	play(t, g, 0, "3S")
	for _, card := range []string{"KC", "KH", "2C"} {
		err := g.Play(1, cards(t, card))
		wantErr(t, err, "does_not_beat")
		if err.Error() != "Harus ♠ yang lebih tinggi dari 3♠, atau Joker hitam." {
			t.Fatalf("penjelasan salah: %v", err)
		}
	}
	if moves := g.LegalMoves(1); len(moves) != 1 || moves[0].Top().String() != "4S" {
		t.Fatalf("yang ditawarkan %v, mau hanya 4♠", moves)
	}
	play(t, g, 1, "4S")
	if moves := g.LegalMoves(2); len(moves) != 2 { // 8♠ dan Joker
		t.Fatalf("yang ditawarkan %v", moves)
	}
	play(t, g, 2, "8S")
	play(t, g, 0, "9S")
	if moves := g.LegalMoves(1); len(moves) != 0 {
		t.Fatalf("tidak ada ♠ lagi, tapi ditawarkan %v", moves)
	}
	pass(t, g, 1)
	pass(t, g, 2) // memegang Joker, tapi boleh menyimpannya
	if g.Turn() != 0 || g.Trick() != nil {
		t.Fatal("pemain terakhir harus membuka putaran baru")
	}
	play(t, g, 0, "6C 6D 6H")
	play(t, g, 1, "KC KD KH")
	pass(t, g, 2)
	pass(t, g, 0)
	play(t, g, 1, "2C")
	err := g.Play(2, cards(t, "2D"))
	wantErr(t, err, "does_not_beat")
	if err.Error() != "Hanya Joker hitam yang bisa melawan 2♣." {
		t.Fatalf("penjelasan salah: %v", err)
	}
	play(t, g, 2, "JB")

	free := game(t, config(func(c *Config) { c.SingleSuit = false }), "3C 9C", "4H 5D")
	play(t, free, 0, "3C")
	play(t, free, 1, "4H") // room yang memilih jenis bebas
}

// KARTU JENDRAL: yang mengeluarkan menang, semua yang lain kalah tanpa
// peringkat, berapa pun sisa kartunya.
func TestJendralEndsGameEveryoneElseLoses(t *testing.T) {
	g := game(t, config(anytime), "3C 9C", "5C 5D 5H 5S 8H 9H TH", "6C", "7C JD QD")
	play(t, g, 0, "3C")
	play(t, g, 1, "5S 5C 5H 5D") // memainkan keempat kartunya sama dengan Declare
	if !g.Over() || g.Reason() != WinFourKind {
		t.Fatal("Kartu Jendral harus mengakhiri permainan")
	}
	want := []int{2, 1, 2, 2}
	for i, r := range g.Ranks() {
		if r != want[i] {
			t.Fatalf("peringkat %v, mau %v", g.Ranks(), want)
		}
	}
	last := g.History()[len(g.History())-1]
	if last.Kind != ActDeclare || last.Combo.Kind != Four || len(g.Hand(1)) != 3 {
		t.Fatalf("riwayat atau tangan salah: %+v", last)
	}

	// Mengalahkan apa pun di meja, termasuk Joker dan 3+2, dan boleh di langkah pertama.
	for _, table := range []string{"JR", "8C 8D 8S 4C 4D"} {
		g := game(t, config(anytime, func(c *Config) { c.OpeningMustPlay = false }), "3C 9C "+table, "5C 5D 5H 5S 8H")
		play(t, g, 0, table)
		play(t, g, 1, "5C 5D 5H 5S")
		if g.Winner() != 1 {
			t.Fatalf("Jendral di atas %s tidak menang", table)
		}
	}
	first := game(t, config(anytime), "3C 5C 5D 5H 5S", "4C 8H")
	play(t, first, 0, "5C 5D 5H 5S")

	// Yang sudah lebih dulu habis tetap di peringkatnya, yang mengeluarkan
	// mendapat peringkat berikutnya, dan sisanya kalah.
	all := game(t, config(anytime), "3C", "5C 5D 5H 5S 8H", "6C 7C", "9D TD JD")
	play(t, all, 0, "3C")
	play(t, all, 1, "5C 5D 5H 5S")
	if got := all.Ranks(); !all.Over() || all.Winner() != 0 || !slices.Equal(got, []int{1, 2, 3, 3}) {
		t.Fatalf("peringkat %v", got)
	}
}

func TestJendralWithTwoSetsPlaysChosenOne(t *testing.T) {
	g := game(t, config(anytime), "3C 5C 5D 5H 5S 9C 9D 9H 9S", "4C 8H")
	if n := len(g.Fours(0)); n != 2 {
		t.Fatalf("%d set, mau 2", n)
	}
	play(t, g, 0, "5C 5D 5H 5S")
	if g.Trick().Combo.Top().Rank != 5 {
		t.Fatal("yang dikeluarkan harus yang dipilih")
	}
}

func TestTripleAndFullInPlay(t *testing.T) {
	g := game(t, config(func(c *Config) { c.OpeningMustPlay = false }),
		"3C 4C 4D 4H KC", "6C 6D 6H 3D 3H 9C", "8C 8D 8S 7C 7D TC")
	play(t, g, 0, "4C 4D 4H")
	wantErr(t, g.Play(1, cards(t, "6C 6D 6H 3D 3H")), "does_not_beat")
	play(t, g, 1, "6C 6D 6H")
	play(t, g, 2, "8C 8D 8S")

	f := game(t, config(func(c *Config) { c.OpeningMustPlay = false }),
		"3C 3S 4C 4D 4H KC", "6C 6D 6H 9D 9H 5C 5D", "8C 8D 8S 7C 7D TC")
	wantErr(t, f.Play(0, cards(t, "3C 3S")), "invalid_combo")
	play(t, f, 0, "4C 4D 4H 3C 3S")
	wantErr(t, f.Play(1, cards(t, "6C 6D 6H")), "does_not_beat")
	err := f.Play(1, cards(t, "6C 6D 6H 9D 9H"))
	wantErr(t, err, "invalid_combo")
	if err != ErrPairTooHigh {
		t.Fatalf("penjelasan salah: %v", err)
	}
	play(t, f, 1, "6C 6D 6H 5C 5D")
	play(t, f, 2, "8C 8D 8S 7C 7D")
}

// Aturan Edwin, 30 Desember 2026: KARTU JENDRAL hanya untuk membunuh Joker yang
// ada di meja.
func TestJendralOnlyKillsJoker(t *testing.T) {
	const want = "KARTU JENDRAL hanya bisa dikeluarkan untuk membunuh Joker di meja."
	refused := func(g *Game, seat int, when string) {
		t.Helper()
		for _, err := range []error{g.CheckDeclare(seat), g.Play(seat, cards(t, "5C 5D 5H 5S"))} {
			wantErr(t, err, "four_not_now")
			if err.Error() != want {
				t.Fatalf("%s: %v", when, err)
			}
		}
	}
	g := game(t, config(), "3C 2C JR 9H 9S", "5C 5D 5H 5S 8C 8D", "6C 6D JB 7H")
	play(t, g, 0, "3C")
	refused(g, 1, "melawan satuan")
	play(t, g, 1, "8C")
	pass(t, g, 2)
	play(t, g, 0, "2C")
	refused(g, 1, "melawan 2")
	pass(t, g, 1)
	if g.Turn() != 0 {
		t.Fatalf("giliran %d", g.Turn())
	}
	play(t, g, 0, "JR")
	if g.CheckDeclare(1) != nil {
		t.Fatal("Joker di meja harus bisa dibunuh")
	}
	pass(t, g, 1) // boleh juga tidak memakainya
	pass(t, g, 2)
	play(t, g, 0, "9H")
	pass(t, g, 1)
	pass(t, g, 2)

	for _, joker := range []string{"JR", "JB"} {
		g := game(t, config(func(c *Config) { c.OpeningMustPlay = false }), "3C 9H "+joker, "4C 4D", "5C 5D 5H 5S 8C")
		play(t, g, 0, joker)
		pass(t, g, 1)
		play(t, g, 2, "5C 5D 5H 5S")
		if g.Winner() != 2 || g.Reason() != WinFourKind {
			t.Fatalf("KARTU JENDRAL di atas %s harus menang", joker)
		}
	}

	lead := game(t, config(), "3C 5C 5D 5H 5S", "4C 8H")
	refused(lead, 0, "langkah pertama")
	play(t, lead, 0, "3C")
	pass(t, lead, 1)
	refused(lead, 0, "membuka putaran")
	play(t, lead, 0, "5C 5D 5H") // keempatnya tetap kartu biasa
}

func TestFourWhen(t *testing.T) {
	lead := game(t, config(func(c *Config) { c.FourWhen = FourOnLead }), "3C 9H", "5C 5D 5H 5S 8C")
	play(t, lead, 0, "3C")
	wantErr(t, lead.Declare(1), "four_not_now")
	play(t, lead, 1, "8C")
	pass(t, lead, 0)
	if err := lead.Declare(1); err != nil {
		t.Fatal(err)
	}

	vs := game(t, config(func(c *Config) { c.FourWhen = FourVsSingle; c.AllowPairs = true }), "3C 3D 9C", "5C 5D 5H 5S 8H 8D")
	play(t, vs, 0, "3C 3D")
	wantErr(t, vs.Declare(1), "four_not_now")
	play(t, vs, 1, "8H 8D")
	pass(t, vs, 0)
	wantErr(t, vs.Declare(1), "four_not_now")
}

func TestFourInstant(t *testing.T) {
	cfg := config(func(c *Config) { c.FourKind = FourInstant })
	g := game(t, cfg, "3C 4C 4D 4H 4S", "5C 5D 5H 5S 8H", "6C 7C")
	if !g.Over() || g.Winner() != 1 {
		t.Fatalf("empat kartu tertinggi harus menang sejak pembagian, pemenang %d", g.Winner())
	}
	if game(t, cfg, "3C 4C", "5C 5D").Over() {
		t.Fatal("tanpa empat kartu sama pertandingan harus berjalan")
	}
}

func TestFourBomb(t *testing.T) {
	cfg := config(func(c *Config) { c.FourKind = FourBomb })
	g := game(t, cfg, "3C JB 9H", "5C 5D 5H 5S 8C")
	play(t, g, 0, "3C")
	play(t, g, 1, "8C")
	play(t, g, 0, "JB")
	wantErr(t, g.Declare(1), "no_four")
	play(t, g, 1, "5C 5D 5H 5S")
	if g.Winner() != 1 || g.Reason() != WinEmptyHand {
		t.Fatal("bom mengosongkan tangan, jadi kursi 1 menang biasa")
	}
}

func TestFourOff(t *testing.T) {
	g := game(t, config(func(c *Config) { c.FourKind = FourOff }), "3C 9C", "5C 5D 5H 5S 8H")
	play(t, g, 0, "3C")
	wantErr(t, g.Declare(1), "no_four")
	wantErr(t, g.Play(1, cards(t, "5C 5D 5H 5S")), "invalid_combo")
}

func TestEndFirstOut(t *testing.T) {
	g := game(t, config(func(c *Config) { c.EndMode = EndFirstOut }), "3C", "5D 8H", "6C 7C 9H", "TC JC")
	play(t, g, 0, "3C")
	if !g.Over() || g.Reason() != WinEmptyHand {
		t.Fatal("kartu habis harus mengakhiri pertandingan")
	}
	want := []int{1, 2, 4, 2} // sisa kartu sama berbagi peringkat
	for i, r := range g.Ranks() {
		if r != want[i] {
			t.Fatalf("peringkat %v, mau %v", g.Ranks(), want)
		}
	}
}

// Pertandingan yang ditinggal semua orang tetap punya hasil kalau sudah ada yang
// menang.
func TestSettle(t *testing.T) {
	g := game(t, config(), "3C", "5D 8H", "6D")
	if g.Settle() || g.Over() {
		t.Fatal("belum ada yang habis, jadi belum ada hasil")
	}
	play(t, g, 0, "3C")
	if !g.Settle() || !slices.Equal(g.Ranks(), []int{1, 3, 2}) {
		t.Fatalf("peringkat %v", g.Ranks())
	}
}

func TestEndRankAll(t *testing.T) {
	g := game(t, config(), "3C", "5D 8H", "6D 7C")
	play(t, g, 0, "3C")
	if !slices.Equal(g.Places(), []int{1, 0, 0}) {
		t.Fatalf("tempat %v", g.Places())
	}
	if g.Over() || g.Turn() != 1 {
		t.Fatal("pertandingan harus lanjut untuk mengisi peringkat")
	}
	pass(t, g, 1)
	pass(t, g, 2)
	// Kursi 0 sudah habis, jadi pemain aktif berikutnya yang membuka putaran.
	if g.Turn() != 1 || g.Trick() != nil {
		t.Fatalf("kursi 1 harus membuka putaran, giliran %d", g.Turn())
	}
	play(t, g, 1, "5D")
	play(t, g, 2, "6D")
	pass(t, g, 1)
	play(t, g, 2, "7C")
	want := []int{1, 3, 2}
	for i, r := range g.Ranks() {
		if r != want[i] {
			t.Fatalf("peringkat %v, mau %v", g.Ranks(), want)
		}
	}
}

func randomConfig(r *rand.Rand) Config {
	pick := func(s ...string) string { return s[r.IntN(len(s))] }
	flip := func() bool { return r.IntN(2) == 0 }
	return config(func(c *Config) {
		c.MaxPlayers = 6
		c.Packs = 1 + r.IntN(HardMaxPacks)
		c.Jokers = r.IntN(3)
		c.JokersEach = flip()
		c.OpeningTie = pick(TieFirstDealt, TieMost)
		c.FourSuits = flip()
		c.JokerOrder = pick(JokerRedHigh, JokerEqual)
		c.JokerBeats = pick(JokerBeatsSingle, JokerBeatsAny)
		c.MaxHand = []int{0, 7, 13, 18}[r.IntN(4)]
		c.OpeningMustPlay = flip()
		c.NextStarter = pick(StartOpeningCard, StartWinner, StartLoser)
		c.SingleSuit, c.JokerColor = flip(), flip()
		c.RunOneSuit, c.RunSameSuit = flip(), flip()
		c.SuitsMatter = flip()
		c.SuitOrder = pick("CDHS", "DCHS", "SHDC")
		c.AllowPairs, c.AllowTriples, c.AllowFull, c.AllowRuns = flip(), flip(), flip(), flip()
		c.RunMin = 3 + r.IntN(3)
		c.RunWithTwo, c.RunLongerBeats, c.FlushRunHigher = flip(), flip(), flip()
		c.PassRule = pick(PassFree, PassStuck)
		c.PassLocks = flip()
		c.FourKind = pick(FourDeclare, FourInstant, FourBomb, FourOff)
		c.FourWhen = pick(FourAnytime, FourOnLead, FourVsSingle, FourVsJoker)
		c.JokerAnswers, c.DrawLeftover = flip(), flip()
		c.EndMode = pick(EndFirstOut, EndRankAll)
	})
}

// Setiap gabungan pengaturan harus bisa dimainkan sampai selesai, tanpa kartu
// hilang atau berlipat, dan setiap langkah yang ditawarkan harus diterima.
func TestRandomMatchesAlwaysFinish(t *testing.T) {
	for seed := range uint64(1500) {
		r := rand.New(rand.NewPCG(seed, 7))
		cfg := randomConfig(r)
		n := 2 + r.IntN(5)
		deck := cfg.Deck()
		r.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
		g, err := NewGame(cfg, n, deck, r.IntN(n), -1)
		if err != nil {
			t.Fatal(err)
		}
		dealt := 0
		for _, c := range g.Counts() {
			dealt += c
		}
		if g.Over() { // empat kartu sama sejak pembagian sudah ditunjukkan
			dealt += 4
		}
		pile, draws := g.Pile(), 0
		if want := max(0, len(deck)-dealt); cfg.DrawLeftover && pile != want || !cfg.DrawLeftover && pile != 0 {
			t.Fatalf("seed %d: %d kartu sisa, mau %d", seed, pile, want)
		}
		for step := 0; !g.Over(); step++ {
			if step > 2000 {
				t.Fatalf("seed %d: tidak selesai, %+v", seed, cfg)
			}
			seat := g.Turn()
			moves := g.LegalMoves(seat)
			if g.CheckDeclare(seat) == nil && r.IntN(3) == 0 {
				err = g.Declare(seat)
			} else if g.CheckDraw(seat) == nil && r.IntN(3) == 0 {
				err = g.Draw(seat)
				draws++
			} else if len(moves) > 0 && (g.CheckPass(seat) != nil || r.IntN(4) > 0) {
				err = g.Play(seat, moves[r.IntN(len(moves))].Cards)
			} else {
				err = g.Pass(seat)
			}
			if err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
		}
		total := 0
		for _, c := range g.Counts() {
			total += c
		}
		for _, a := range g.History() {
			if a.Combo != nil {
				total += len(a.Combo.Cards)
			}
		}
		if total != dealt+draws || g.Pile() != pile-draws {
			t.Fatalf("seed %d: %d kartu tercatat, %d dibagikan, %d ditarik", seed, total, dealt, draws)
		}
		if g.Winner() < 0 || g.Ranks()[g.Winner()] != 1 {
			t.Fatalf("seed %d: tidak ada pemenang", seed)
		}
	}
}

// Membandingkan LegalMoves dengan pencarian semua himpunan bagian.
func TestLegalMovesMatchBruteForce(t *testing.T) {
	for seed := range uint64(1200) {
		r := rand.New(rand.NewPCG(seed, 99))
		cfg := randomConfig(r)
		cfg.MaxHand = 10
		cfg.FourKind = []string{FourBomb, FourOff}[r.IntN(2)]
		// Nilai dipersempit supaya pasangan dan seri sering muncul.
		var deck []Card
		for _, c := range cfg.Deck() {
			if c.Rank <= 7 || c.Rank >= RankAce {
				deck = append(deck, c)
			}
		}
		r.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
		g, err := NewGame(cfg, 2, deck, 0, -1)
		if err != nil {
			t.Fatal(err)
		}
		for step := 0; step < 4 && !g.Over(); step++ {
			seat := g.Turn()
			hand := g.Hand(seat)
			want, got := map[Card]bool{}, map[Card]bool{}
			for mask := 1; mask < 1<<len(hand); mask++ {
				var set []Card
				for i := range hand {
					if mask>>i&1 == 1 {
						set = append(set, hand[i])
					}
				}
				if _, err := g.Check(seat, set); err == nil {
					for _, c := range set {
						want[c] = true
					}
				}
			}
			moves := g.LegalMoves(seat)
			for _, m := range moves {
				for _, c := range m.Cards {
					got[c] = true
				}
			}
			if len(got) != len(want) {
				t.Fatalf("seed %d langkah %d: kartu yang bisa dimainkan %v, mau %v\n%+v", seed, step, got, want, cfg)
			}
			if len(moves) == 0 {
				pass(t, g, seat)
			} else if err := g.Play(seat, moves[r.IntN(len(moves))].Cards); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Pilihan room: pemilik Joker yang dikalahkan KARTU JENDRAL boleh membalas
// dengan Joker lain.
func TestJokerAnswersJendral(t *testing.T) {
	if DefaultConfig().JokerAnswers {
		t.Fatal("bawaannya mati")
	}
	on := func(mut ...func(*Config)) Config {
		return config(append(mut, func(c *Config) { c.OpeningMustPlay, c.JokerAnswers = false, true })...)
	}
	ranks := func(g *Game, want ...int) {
		t.Helper()
		if !g.Over() || !slices.Equal(g.Ranks(), want) {
			t.Fatalf("selesai %v, peringkat %v, mau %v", g.Over(), g.Ranks(), want)
		}
	}

	// Dibalas: permainan lanjut, Joker balasan jadi kartu di meja.
	g := game(t, on(), "3C 9H JR JB", "4C 4D 8D", "5C 5D 5H 5S 8C")
	play(t, g, 0, "JR")
	pass(t, g, 1)
	if err := g.Declare(2); err != nil {
		t.Fatal(err)
	}
	if g.Over() || !g.Answering() || g.Turn() != 0 {
		t.Fatalf("pemilik Joker harus ditanya: selesai %v, giliran %d", g.Over(), g.Turn())
	}
	if m := g.LegalMoves(0); len(m) != 1 || m[0].Cards[0] != JokerBlack || g.CheckPass(0) != nil {
		t.Fatalf("%+v", m)
	}
	wantErr(t, g.Play(0, cards(t, "9H")), "answer_with_joker")
	wantErr(t, g.Declare(0), "answer_with_joker")
	wantErr(t, g.Play(2, cards(t, "8C")), "not_your_turn")
	saved := g.Save()
	b, _ := json.Marshal(saved)
	var back Saved
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	resumed, err := Restore(g.Config(), back)
	if err != nil || !resumed.Answering() || resumed.Turn() != 0 {
		t.Fatalf("%v", err)
	}
	play(t, g, 0, "JB") // warna apa saja
	if g.Over() || g.Answering() || g.Turn() != 2 || g.Trick().By != 0 {
		t.Fatalf("giliran %d, meja %+v", g.Turn(), g.Trick())
	}
	pass(t, g, 2) // kursi 1 sudah pass di putaran ini
	if g.Turn() != 0 || g.Trick() != nil {
		t.Fatal("pemilik Joker balasan harus membuka putaran")
	}

	// Menyerah: JENDRAL menang seperti biasa, tanpa kejadian baru di riwayat.
	events := len(resumed.History())
	pass(t, resumed, 0)
	ranks(resumed, 2, 2, 1)
	if resumed.Reason() != WinFourKind || len(resumed.History()) != events {
		t.Fatal("menyerah tidak perlu diumumkan")
	}

	// Tanpa Joker lain, tanpa pilihan ini, atau bukan melawan Joker: langsung selesai.
	for name, g := range map[string]*Game{
		"tidak punya": game(t, on(), "3C 9H JR", "5C 5D 5H 5S 8C"),
		"mati":        game(t, config(func(c *Config) { c.OpeningMustPlay = false }), "3C 9H JR JB", "5C 5D 5H 5S 8C"),
	} {
		play(t, g, 0, "JR")
		if err := g.Declare(1); err != nil || !g.Over() {
			t.Fatalf("%s: %v", name, err)
		}
	}
	single := game(t, on(anytime), "3C 9H JR JB", "5C 5D 5H 5S 8C")
	play(t, single, 0, "3C")
	single.Declare(1)
	ranks(single, 2, 1)

	// Bisa berulang kalau Joker dan KARTU JENDRAL-nya lebih dari satu.
	again := game(t, on(func(c *Config) { c.Packs = 2 }), "3C 9H JR JB JB", "5C 5D 5H 5S 6C 6D 6H 6S 8C")
	play(t, again, 0, "JR")
	play(t, again, 1, "5C 5D 5H 5S")
	play(t, again, 0, "JB")
	again.Declare(1)
	if !again.Answering() {
		t.Fatal("JENDRAL kedua juga bisa dibalas")
	}
	play(t, again, 0, "JB")
	pass(t, again, 1)
	if again.Over() || again.Turn() != 0 {
		t.Fatal("permainan harus lanjut")
	}

	// Empat kartu itu kartu terakhir: yang dibalas tetap selesai lebih dulu,
	// begitu juga yang membalas dengan kartu terakhirnya.
	last := game(t, on(), "JR JB", "4C 4D 8D", "5C 5D 5H 5S", "7C 9C")
	last.turn = 0
	play(t, last, 0, "JR")
	pass(t, last, 1)
	play(t, last, 2, "5C 5D 5H 5S")
	if p := last.Places(); p[2] != 0 {
		t.Fatalf("belum boleh dihitung selesai: %v", p)
	}
	b, _ = json.Marshal(last.Save())
	back = Saved{}
	json.Unmarshal(b, &back)
	if _, err := Restore(last.Config(), back); err != nil {
		t.Fatal(err)
	}
	play(t, last, 0, "JB")
	if p := last.Places(); last.Over() || p[2] != 1 || p[0] != 2 || last.Turn() != 3 {
		t.Fatalf("%v giliran %d", p, last.Turn())
	}

	// Berdua, balasan tidak bisa mengubah hasil, jadi tidak ditanya.
	two := game(t, on(), "3C JR JB", "5C 5D 5H 5S")
	play(t, two, 0, "JR")
	two.Declare(1)
	ranks(two, 2, 1)

	// Semua orang keluar selagi ditanya: JENDRAL yang menang.
	left := game(t, on(), "3C 9H JR JB", "5C 5D 5H 5S 8C")
	play(t, left, 0, "JR")
	left.Declare(1)
	if !left.Settle() {
		t.Fatal("hasilnya harus dikunci")
	}
	ranks(left, 2, 1)
}

// Pilihan room: menarik satu kartu sisa sebagai ganti mengeluarkan kartu.
func TestDrawLeftover(t *testing.T) {
	if DefaultConfig().DrawLeftover {
		t.Fatal("bawaannya mati")
	}
	table := func(pile string, hands ...string) *Game {
		t.Helper()
		g := game(t, config(func(c *Config) { c.OpeningMustPlay, c.DrawLeftover = false, true }), hands...)
		g.pile = cards(t, pile)
		return g
	}
	draw := func(g *Game, seat, turn int) {
		t.Helper()
		pile, hand := g.Pile(), len(g.Hand(seat))
		if err := g.Draw(seat); err != nil {
			t.Fatal(err)
		}
		if g.Pile() != pile-1 || len(g.Hand(seat)) != hand+1 || g.Turn() != turn {
			t.Fatalf("sisa %d, tangan %d, giliran %d, mau giliran %d", g.Pile(), len(g.Hand(seat)), g.Turn(), turn)
		}
		if last := g.History()[len(g.History())-1]; last.Combo != nil {
			t.Fatal("kartu yang ditarik tidak boleh ada di riwayat")
		}
	}

	// Yang menarik masih ikut di putaran itu, dan kartunya dipakai sesudahnya.
	g := table("6H KS", "3C 5H", "4C 4D 9S", "4S 8D 8C")
	play(t, g, 0, "5H")
	draw(g, 1, 2)
	wantErr(t, g.Draw(1), "not_your_turn")
	pass(t, g, 2)
	play(t, g, 1, "6H")
	if g.Trick().By != 1 {
		t.Fatal("kartu yang ditarik harus bisa dipakai di giliran berikutnya")
	}

	// Kalau tinggal dia yang bisa melawan, putarannya selesai.
	g = table("6S 7S KS", "3C 5H", "4C 4D", "4S 8D")
	play(t, g, 0, "5H")
	draw(g, 1, 2)
	draw(g, 2, 1)
	pass(t, g, 1)
	draw(g, 2, 0)
	if g.Trick() != nil || slices.Contains(g.Passed(), true) {
		t.Fatal("putarannya harus selesai")
	}
	wantErr(t, g.Draw(0), "no_leftover")

	// Membuka putaran: pembukaannya pindah, melewati yang sudah habis.
	g = table("6S", "3C", "4C 4D", "4S 8D")
	play(t, g, 0, "3C")
	pass(t, g, 1)
	pass(t, g, 2) // pemenang putaran sudah habis, jadi kursi 1 membuka
	draw(g, 1, 2)
	if g.Trick() != nil {
		t.Fatal("meja harus tetap kosong")
	}
	wantErr(t, g.Pass(2), "cannot_pass_lead")

	// Kartu pembuka yang wajib tetap wajib, dan tangan tidak lebih dari 27.
	g = table("6S", "3C 9H", "4C 4D")
	g.opening = &cards(t, "3C")[0]
	wantErr(t, g.Draw(0), "opening_card_required")
	g.opening = nil
	for len(g.hands[0]) < HardMaxHand {
		g.hands[0] = append(g.hands[0], cards(t, "9H")...)
	}
	wantErr(t, g.Draw(0), "hand_full")
	g.cfg.DrawLeftover = false
	wantErr(t, g.Draw(0), "no_leftover")

	// Kartu sisa ikut tersimpan, dan kartu yang berlipat ditolak.
	cfg := config(func(c *Config) { c.MaxHand, c.DrawLeftover = 7, true })
	deck := cfg.Deck()
	g, err := NewGame(cfg, 3, deck, 0, -1)
	if err != nil {
		t.Fatal(err)
	}
	play(t, g, g.Turn(), g.Opening().String())
	draw(g, g.Turn(), (g.Turn()+1)%3)
	b, _ := json.Marshal(g.Save())
	var s Saved
	json.Unmarshal(b, &s)
	back, err := Restore(cfg, s)
	if err != nil || back.Pile() != 54-21-1 || !slices.Equal(back.pile, deck[22:]) {
		t.Fatalf("%v, sisa %d", err, back.Pile())
	}
	s.Pile[0] = s.Pile[1]
	if _, err := Restore(cfg, s); err == nil {
		t.Fatal("kartu berlipat harus ditolak")
	}
}

// 333 membawa pasangan lebih tinggi, dan kekuatannya tetap dari tiga samanya.
func TestThreesCarryHigherPair(t *testing.T) {
	g := game(t, config(func(c *Config) { c.OpeningMustPlay = false }), "3C 3D 3H KC KD 5S", "4C 4D 4H 3S 6D 6H", "9C 9D 9H 5C 5D TS")
	combo, err := g.Check(0, cards(t, "3C 3D 3H KC KD"))
	if err != nil || combo.Kind != Full || combo.Top().Rank != Rank3 {
		t.Fatalf("%+v %v", combo, err)
	}
	if !slices.ContainsFunc(g.LegalMoves(0), func(c Combo) bool { return c.Kind == Full && c.Cards[3].Rank == RankKing }) {
		t.Fatal("333+KK harus ditawarkan")
	}
	play(t, g, 0, "3C 3D 3H KC KD")
	wantErr(t, g.Play(1, cards(t, "4C 4D 4H 6D 6H")), "invalid_combo")
	pass(t, g, 1)
	play(t, g, 2, "9C 9D 9H 5C 5D")

	full := func(s string) Combo { c, _ := config().Identify(cards(t, s)); return c }
	if config().Beats(full("3C 3D 3H 2C 2D"), full("4C 4D 4H 3S 3C")) || config().Beats(full("3C 3D 3H 2C 2D"), full("3C 3D 3H 4C 4D")) {
		t.Fatal("pasangannya tidak menentukan")
	}
}
