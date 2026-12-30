package rules

import (
	"errors"
	"fmt"
	"sort"
)

// Pilihan untuk pengaturan yang berbentuk teks.
const (
	JokerRedHigh = "red_high" // Joker merah mengalahkan Joker hitam
	JokerEqual   = "equal"    // kedua Joker sama kuat

	JokerBeatsSingle = "single" // Joker hanya melawan kartu satuan
	JokerBeatsAny    = "any"    // satu Joker boleh melawan kombinasi apa pun

	StartOpeningCard = "opening_card" // pemegang kartu pembuka selalu mulai
	StartLowestCard  = "lowest_card"  // kartu pembuka tidak terbagi; bukan pilihan aturan
	StartWinner      = "winner"       // pemenang sebelumnya mulai
	StartLoser       = "loser"        // yang kalah sebelumnya mulai

	PassFree  = "free"  // boleh pass kapan saja saat melawan kartu
	PassStuck = "stuck" // hanya boleh pass kalau tidak punya kartu yang sah

	FourDeclare = "declare" // KARTU JENDRAL: dikeluarkan, permainan selesai, yang lain kalah
	FourInstant = "instant" // langsung menang begitu kartu selesai dibagikan
	FourBomb    = "bomb"    // tidak langsung menang, tapi mengalahkan apa pun
	FourOff     = "off"     // tidak punya arti khusus

	FourAnytime  = "anytime"   // kapan saja pada giliran sendiri
	FourOnLead   = "lead"      // hanya saat membuka putaran
	FourVsSingle = "vs_single" // hanya saat melawan kartu satuan
	FourVsJoker  = "vs_joker"  // hanya untuk membunuh Joker di meja

	TieFirstDealt = "first_dealt" // kartu pembuka yang lebih dulu dibagikan
	TieMost       = "most"        // pemegang kartu pembuka terbanyak

	EndFirstOut = "first_out" // selesai begitu satu pemain menang
	EndRankAll  = "rank_all"  // lanjut sampai tersisa satu pemain yang kalah
)

// Batas jumlah pemain yang didukung mesin.
const (
	HardMinPlayers = 2
	HardMaxPlayers = 6
	// HardMaxHand adalah kartu terbanyak yang masih bisa dipegang di layar HP.
	// Satu pack berdua membagi tepat 27, jadi ini baru terasa pada 2 pack.
	HardMaxHand  = 27
	HardMaxPacks = 4
)

// Config memuat semua aturan yang belum dipastikan. Setiap room membawa
// salinannya sendiri. Penjelasan tiap pilihan ada di docs/ATURAN.md.
type Config struct {
	MinPlayers int `json:"min_players"`
	MaxPlayers int `json:"max_players"`

	// Packs adalah jumlah pack kartu yang dicampur.
	Packs int `json:"packs"`

	// Jokers adalah jumlah Joker di satu pack. Kalau JokersEach false, hanya
	// satu pack yang membawa Joker, berapa pun jumlah packnya.
	Jokers     int  `json:"jokers"`
	JokersEach bool `json:"jokers_each"`
	// JokerColor membuat Joker hanya melawan kartu satuan sewarna: hitam untuk
	// keriting dan sekop, merah untuk wajik dan hati. Kedua Joker beda warna,
	// jadi tidak saling mengalahkan dan JokerOrder tidak berpengaruh.
	JokerColor bool   `json:"joker_color"`
	JokerOrder string `json:"joker_order"`
	JokerBeats string `json:"joker_beats"`

	// MaxHand membatasi kartu per pemain. 0 berarti dibagi habis, tetap paling
	// banyak HardMaxHand.
	MaxHand int `json:"max_hand"`
	// DrawLeftover mengizinkan pemain menarik satu kartu yang tidak ikut
	// dibagikan sebagai ganti mengeluarkan kartu. Hanya berarti kalau ada sisanya.
	DrawLeftover bool `json:"draw_leftover"`

	OpeningCard     Card `json:"opening_card"`
	OpeningMustPlay bool `json:"opening_must_play"`
	// OpeningTie memilih yang mulai kalau kartu pembuka ada lebih dari satu.
	OpeningTie string `json:"opening_tie"`
	// NextStarter memilih yang mulai di pertandingan berikutnya. Yang mulai
	// karena menang atau kalah bebas mengeluarkan kartu apa saja. Pertandingan
	// pertama selalu dimulai kartu pembuka.
	NextStarter string `json:"next_starter"`

	// SingleSuit membuat kartu satuan hanya bisa dilawan kartu sejenis yang
	// lebih tinggi. Joker tidak punya jenis, jadi tetap melawan semuanya.
	SingleSuit bool `json:"single_suit"`

	// SuitsMatter membuat jenis kartu menentukan kalau nilainya sama.
	SuitsMatter bool `json:"suits_matter"`
	// SuitOrder adalah urutan jenis kartu dari yang paling lemah.
	SuitOrder string `json:"suit_order"`

	// AllowPairs mengizinkan pasangan berdiri sendiri. Pasangan yang menyertai
	// tiga kartu sama diatur AllowFull.
	AllowPairs     bool `json:"allow_pairs"`
	AllowTriples   bool `json:"allow_triples"`
	AllowFull      bool `json:"allow_full"`
	AllowRuns      bool `json:"allow_runs"`
	RunMin         int  `json:"run_min"`
	RunWithTwo     bool `json:"run_with_two"`
	RunLongerBeats bool `json:"run_longer_beats"`
	// RunOneSuit mengharuskan semua kartu seri satu jenis. RunSameSuit membuat
	// seri seperti itu hanya kalah oleh seri dari jenis yang sama.
	RunOneSuit  bool `json:"run_one_suit"`
	RunSameSuit bool `json:"run_same_suit"`
	// FlushRunHigher hanya berarti kalau seri campuran juga boleh.
	FlushRunHigher bool `json:"flush_run_higher"`

	PassRule  string `json:"pass_rule"`
	PassLocks bool   `json:"pass_locks"`

	FourKind string `json:"four_kind"`
	FourWhen string `json:"four_when"`
	// FourSuits mensyaratkan empat simbol lengkap. Dengan satu pack selalu
	// begitu; dengan lebih, kartu kembar jadi tidak dihitung.
	FourSuits bool `json:"four_suits"`
	// JokerAnswers memberi pemilik Joker yang dikalahkan KARTU JENDRAL satu
	// kesempatan membalas dengan Joker lain. Kalau dibalas, permainan lanjut.
	JokerAnswers bool `json:"joker_answers"`

	EndMode string `json:"end_mode"`

	// ShowScore menampilkan jumlah kemenangan tiap pemain selama di room.
	// Skornya tetap dihitung walaupun tidak ditampilkan.
	ShowScore bool `json:"show_score"`

	// Watchable membolehkan orang lain menonton. Hanya berarti di room publik.
	Watchable bool `json:"watchable"`

	// TurnSeconds adalah batas waktu per giliran. 0 berarti tanpa batas.
	TurnSeconds int `json:"turn_seconds"`
}

// DefaultConfig adalah aturan Jendral Manado. Yang sudah dipastikan Edwin dan
// yang masih dugaan dipisahkan di docs/ATURAN.md.
func DefaultConfig() Config {
	return Config{
		MinPlayers:      2,
		MaxPlayers:      4,
		Packs:           1,
		Jokers:          2,
		JokersEach:      true,
		JokerColor:      true,
		JokerOrder:      JokerRedHigh,
		JokerBeats:      JokerBeatsSingle,
		MaxHand:         0, // dibagi habis
		OpeningCard:     Card{Rank: Rank3, Suit: Clubs},
		OpeningMustPlay: true,
		OpeningTie:      TieFirstDealt,
		NextStarter:     StartWinner,
		SingleSuit:      true,
		SuitsMatter:     false,
		SuitOrder:       "CDHS",
		AllowPairs:      false,
		AllowTriples:    true,
		AllowFull:       true,
		AllowRuns:       true,
		RunMin:          3,
		RunOneSuit:      true,
		RunSameSuit:     true,
		PassRule:        PassFree,
		PassLocks:       true,
		FourKind:        FourDeclare,
		FourWhen:        FourVsJoker,
		FourSuits:       true,
		EndMode:         EndRankAll,
		TurnSeconds:     30,
		ShowScore:       true,
		Watchable:       true,
	}
}

// Validate menolak pengaturan yang tidak bisa dijalankan mesin.
func (c Config) Validate() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	oneOf := func(name, v string, allowed ...string) {
		for _, a := range allowed {
			if v == a {
				return
			}
		}
		bad("%s: pilihan %q tidak dikenal", name, v)
	}

	if c.MinPlayers < HardMinPlayers || c.MaxPlayers > HardMaxPlayers || c.MinPlayers > c.MaxPlayers {
		bad("jumlah pemain harus %d-%d dan minimum tidak melebihi maksimum", HardMinPlayers, HardMaxPlayers)
	}
	if c.Packs < 1 || c.Packs > HardMaxPacks {
		bad("jumlah pack harus 1-%d", HardMaxPacks)
	}
	if c.Jokers < 0 || c.Jokers > 2 {
		bad("jumlah Joker per pack harus 0-2")
	}
	if c.MaxHand != 0 && (c.MaxHand < 5 || c.MaxHand > HardMaxHand) {
		bad("batas kartu per pemain harus 0 (habis dibagi) atau 5-%d", HardMaxHand)
	}
	if c.OpeningCard.IsJoker() || c.OpeningCard.String() == "??" {
		bad("kartu pembuka tidak sah")
	}
	suits := []byte(c.SuitOrder)
	sort.Slice(suits, func(i, j int) bool { return suits[i] < suits[j] })
	if string(suits) != "CDHS" {
		bad("urutan jenis kartu harus memuat C, D, H, S masing-masing sekali")
	}
	if c.RunMin < 3 || c.RunMin > 13 {
		bad("panjang seri minimum harus 3-13")
	}
	if c.TurnSeconds != 0 && (c.TurnSeconds < 5 || c.TurnSeconds > 300) {
		bad("waktu giliran harus 0 (tanpa batas) atau 5-300 detik")
	}
	oneOf("joker_order", c.JokerOrder, JokerRedHigh, JokerEqual)
	oneOf("joker_beats", c.JokerBeats, JokerBeatsSingle, JokerBeatsAny)
	oneOf("opening_tie", c.OpeningTie, TieFirstDealt, TieMost)
	oneOf("next_starter", c.NextStarter, StartOpeningCard, StartWinner, StartLoser)
	oneOf("pass_rule", c.PassRule, PassFree, PassStuck)
	oneOf("four_kind", c.FourKind, FourDeclare, FourInstant, FourBomb, FourOff)
	oneOf("four_when", c.FourWhen, FourAnytime, FourOnLead, FourVsSingle, FourVsJoker)
	oneOf("end_mode", c.EndMode, EndFirstOut, EndRankAll)
	return errors.Join(errs...)
}
