package rules

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Error adalah langkah yang ditolak mesin. Code stabil untuk program,
// Message untuk dibaca pemain.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

var (
	ErrOver        = &Error{"match_over", "Pertandingan sudah selesai."}
	ErrNotTurn     = &Error{"not_your_turn", "Belum giliranmu."}
	ErrNotInHand   = &Error{"card_not_in_hand", "Kartu itu tidak ada di tanganmu."}
	ErrBadCombo    = &Error{"invalid_combo", "Kartu itu bukan kombinasi yang sah."}
	ErrLonePair    = &Error{"invalid_combo", "Pasangan harus menyertai tiga kartu sama yang lebih tinggi."}
	ErrPairTooHigh = &Error{"invalid_combo", "Pasangannya harus lebih rendah. Hanya 333 yang boleh membawa pasangan lebih tinggi."}
	ErrMixedRun    = &Error{"invalid_combo", "Seri harus satu simbol, misalnya 5♠ 6♠ 7♠."}
	ErrTooManySame = &Error{"invalid_combo", "Cukup empat kartu bernilai sama, tidak boleh lebih."}
	ErrTooLow      = &Error{"does_not_beat", "Bentuknya harus sama dan nilainya lebih tinggi dari kartu di meja."}
	ErrAnswer      = &Error{"answer_with_joker", "Balas KARTU JENDRAL dengan satu Joker, atau menyerah."}
	ErrLeadPass    = &Error{"cannot_pass_lead", "Kamu yang membuka putaran, jadi harus mengeluarkan kartu."}
	ErrMustPlay    = &Error{"must_play", "Kamu masih punya kartu yang bisa dimainkan, jadi belum boleh pass."}
	ErrNoFour      = &Error{"no_four", "Kamu tidak punya Kartu Jendral, yaitu empat kartu bernilai sama."}
	ErrNoLeftover  = &Error{"no_leftover", "Tidak ada kartu sisa yang bisa ditarik."}
	ErrHandFull    = &Error{"hand_full", fmt.Sprintf("Kartumu sudah %d, jadi belum bisa menarik lagi.", HardMaxHand)}
	errOpeningCode = "opening_card_required"
)

// WinReason menjelaskan bagaimana pertandingan dimenangkan.
type WinReason string

const (
	WinEmptyHand WinReason = "empty_hand"
	WinFourKind  WinReason = "four_kind"
)

// Trick adalah kartu yang sedang harus dikalahkan.
type Trick struct {
	Combo Combo `json:"combo"`
	By    int   `json:"by"`
}

// ActionKind adalah jenis kejadian dalam riwayat.
type ActionKind string

const (
	ActPlay    ActionKind = "play"
	ActPass    ActionKind = "pass"
	ActDeclare ActionKind = "declare"
	ActDraw    ActionKind = "draw"  // menarik satu kartu sisa, kartunya tidak disebut
	ActClear   ActionKind = "clear" // meja dibersihkan, Seat membuka putaran baru
)

// Action adalah satu kejadian publik. Isinya hanya kartu yang memang sudah
// diperlihatkan di meja, jadi aman dikirim ke semua pemain.
type Action struct {
	Kind  ActionKind `json:"kind"`
	Seat  int        `json:"seat"`
	Combo *Combo     `json:"combo,omitempty"`
}

// Game adalah satu pertandingan. Tidak aman dipakai bersamaan dari beberapa
// goroutine; pemanggil (room) yang menguncinya.
type Game struct {
	cfg     Config
	hands   [][]Card
	pile    []Card // kartu sisa yang masih bisa ditarik, tertutup untuk semua
	turn    int
	trick   *Trick
	passed  []bool
	out     []int // kursi yang sudah habis kartunya, berurutan
	opening *Card // kartu yang wajib ikut di langkah pertama
	// startedBy adalah alasan pemain pertama mulai, salah satu dari Start...
	startedBy string
	// answering berarti pemilik giliran sedang ditanya apakah membalas KARTU
	// JENDRAL di meja dengan Joker. Permainannya belum selesai.
	answering bool
	seq       int
	over      bool
	reason    WinReason
	ranks     []int
	history   []Action
}

// NewGame membagikan deck (sudah diacak pemanggil) ke players pemain.
// firstDealt adalah kursi yang menerima kartu pertama. starter adalah kursi yang
// mulai karena hasil pertandingan sebelumnya, lihat NextStarterSeat, atau -1
// kalau kartu pembuka yang menentukan.
func NewGame(cfg Config, players int, deck []Card, firstDealt, starter int) (*Game, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if players < cfg.MinPlayers || players > cfg.MaxPlayers {
		return nil, fmt.Errorf("jumlah pemain %d di luar batas %d-%d", players, cfg.MinPlayers, cfg.MaxPlayers)
	}
	if starter >= players {
		return nil, fmt.Errorf("kursi pemula %d tidak ada", starter)
	}
	limit := HardMaxHand
	if cfg.MaxHand > 0 {
		limit = cfg.MaxHand
	}
	var pile []Card
	if n := min(len(deck), limit*players); cfg.DrawLeftover {
		deck, pile = deck[:n], slices.Clone(deck[n:])
	} else {
		deck = deck[:n]
	}
	hands := make([][]Card, players)
	for i, card := range deck {
		seat := (firstDealt + i) % players
		hands[seat] = append(hands[seat], card)
	}
	g, err := start(cfg, hands, starter, func(want Card) (seats []int) {
		for i, card := range deck {
			if card == want {
				seats = append(seats, (firstDealt+i)%players)
			}
		}
		return seats
	})
	if err != nil {
		return nil, err
	}
	g.pile = pile
	return g, nil
}

// Position adalah keadaan meja di tengah permainan.
type Position struct {
	Hands   [][]Card
	Turn    int
	Trick   *Trick
	Passed  []bool
	Opening *Card
	// Answering lihat Game.
	Answering bool
}

// Resume melanjutkan permainan dari sebuah keadaan. Dipakai komputer untuk
// mencoba langkah dengan tangan lawan yang ditebak, tanpa menyentuh permainan
// yang sebenarnya. Pengaturan dianggap sudah diperiksa.
func Resume(cfg Config, p Position) *Game {
	g := &Game{cfg: cfg, turn: p.Turn, trick: p.Trick, passed: slices.Clone(p.Passed), opening: p.Opening, answering: p.Answering}
	for seat, hand := range p.Hands {
		hand = slices.Clone(hand)
		cfg.SortCards(hand)
		g.hands = append(g.hands, hand)
		if len(hand) == 0 && !(p.Answering && seat == p.Trick.By) { // yang masih bisa dibalas belum dihitung selesai
			g.out = append(g.out, seat)
		}
	}
	return g
}

// start memulai permainan dari kartu yang sudah terbagi. holders menyebut kursi
// penerima setiap lembar sebuah kartu, urut pembagian.
func start(cfg Config, hands [][]Card, starter int, holders func(Card) []int) (*Game, error) {
	g := &Game{cfg: cfg, hands: hands, passed: make([]bool, len(hands))}
	for seat := range hands {
		if len(hands[seat]) == 0 {
			return nil, fmt.Errorf("kursi %d tidak mendapat kartu", seat)
		}
		cfg.SortCards(hands[seat])
	}
	g.chooseStarter(starter, holders)

	if cfg.FourKind == FourInstant {
		best, bestRank := -1, Rank(0)
		for seat, hand := range hands {
			if fr := cfg.fourRanks(hand); len(fr) > 0 && fr[len(fr)-1] > bestRank {
				best, bestRank = seat, fr[len(fr)-1]
			}
		}
		if best >= 0 {
			g.playFour(best, pickFour(g.hands[best], bestRank))
		}
	}
	return g, nil
}

// NextStarterSeat menyebut kursi yang mulai di pertandingan berikutnya menurut
// peringkat pertandingan sebelumnya, atau -1 kalau kartu pembuka yang
// menentukan.
func (c Config) NextStarterSeat(ranks []int) int {
	if len(ranks) == 0 {
		return -1
	}
	switch c.NextStarter {
	case StartWinner:
		return slices.Index(ranks, 1)
	case StartLoser:
		return slices.Index(ranks, slices.Max(ranks))
	}
	return -1
}

func (g *Game) chooseStarter(starter int, holders func(Card) []int) {
	if starter >= 0 {
		g.turn, g.startedBy = starter, g.cfg.NextStarter
		return
	}
	g.startedBy = StartOpeningCard
	// Kalau kartu pembuka tidak ikut dibagikan, pemegang kartu terendah mulai.
	card := g.cfg.OpeningCard
	if len(holders(card)) == 0 {
		g.startedBy = StartLowestCard
		card = g.hands[0][0]
		for _, hand := range g.hands {
			if g.cfg.lowerCard(hand[0], card) {
				card = hand[0]
			}
		}
	}
	// Dengan beberapa pack, kartu itu bisa dipegang lebih dari satu orang.
	seats := holders(card)
	g.turn = seats[0]
	if g.cfg.OpeningTie == TieMost {
		count := make([]int, len(g.hands))
		for _, seat := range seats {
			count[seat]++
		}
		for _, seat := range seats {
			if count[seat] > count[g.turn] {
				g.turn = seat
			}
		}
	}
	if g.cfg.OpeningMustPlay {
		g.opening = &card
	}
}

// StartedBy adalah alasan pemain pertama mulai duluan.
func (g *Game) StartedBy() string { return g.startedBy }

// Check memvalidasi langkah tanpa mengubah keadaan.
func (g *Game) Check(seat int, cards []Card) (Combo, error) {
	if err := g.checkTurn(seat); err != nil {
		return Combo{}, err
	}
	if !containsAll(g.hands[seat], cards) {
		return Combo{}, ErrNotInHand
	}
	if g.answering {
		if len(cards) != 1 || !cards[0].IsJoker() {
			return Combo{}, ErrAnswer
		}
		return Combo{Kind: Single, Cards: cards}, nil
	}
	if g.isJendral(cards) {
		if err := g.CheckDeclare(seat); err != nil {
			return Combo{}, err
		}
		return Combo{Kind: Four, Cards: cards}, nil
	}
	combo, ok := g.cfg.Identify(cards)
	if !ok {
		return Combo{}, g.cfg.explain(cards)
	}
	if err := g.checkCombo(combo); err != nil {
		return Combo{}, err
	}
	return combo, nil
}

// isJendral melaporkan apakah cards adalah KARTU JENDRAL menurut aturan ini.
func (g *Game) isJendral(cards []Card) bool {
	return g.cfg.FourKind == FourDeclare && g.cfg.isFour(cards)
}

// explain memilih penjelasan untuk kartu yang bukan kombinasi sah.
func (c Config) explain(cards []Card) error {
	sorted := append([]Card(nil), cards...)
	c.SortCards(sorted)
	four := len(sorted) >= 4 && sameRank(sorted) && !sorted[0].IsJoker() && (c.FourKind == FourDeclare || c.FourKind == FourBomb)
	switch {
	case four && c.FourSuits && suitCount(sorted) < 4:
		return c.errMissingSuits(sorted)
	case four:
		return ErrTooManySame
	case len(sorted) == 2 && sameRank(sorted) && c.AllowFull && !sorted[0].IsJoker():
		return ErrLonePair
	case len(sorted) == 5 && c.AllowFull && sameRank(sorted[:3]) && sameRank(sorted[3:]):
		return ErrPairTooHigh
	}
	mixed := c
	mixed.RunOneSuit = false
	if combo, ok := mixed.Identify(cards); ok && combo.Kind == Run {
		return ErrMixedRun
	}
	return ErrBadCombo
}

// errMissingSuits menjelaskan kenapa empat kartu sama belum dihitung.
func (c Config) errMissingSuits(cards []Card) error {
	var missing []string
	for _, s := range []Suit{Clubs, Diamonds, Hearts, Spades} {
		if !slices.ContainsFunc(cards, func(card Card) bool { return card.Suit == s }) {
			missing = append(missing, suitSign[s])
		}
	}
	name := "KARTU JENDRAL"
	if c.FourKind != FourDeclare {
		name = "empat kartu sama yang sah"
	}
	return &Error{"invalid_combo", "Belum " + name + ", kurang " + strings.Join(missing, " ") + "."}
}

// errSingle menjelaskan kenapa satuan card tidak bisa melawan table.
func (c Config) errSingle(card, table Card) error {
	msg, joker := "", c.JokerAgainst(table.Suit)
	switch {
	case table.IsJoker() && c.JokerColor:
		msg = "Joker tidak bisa dikalahkan kartu satuan"
	case card == JokerBlack && c.JokerColor:
		msg = "Joker hitam hanya melawan ♣ dan ♠"
	case card == JokerRed && c.JokerColor:
		msg = "Joker merah hanya melawan ♦ dan ♥"
	case table.IsJoker() || !c.SingleSuit:
		return ErrTooLow
	case table.Rank == Rank2 && joker != "":
		msg = "Hanya " + joker + " yang bisa melawan " + table.Label()
	case table.Rank == Rank2:
		msg = "Tidak ada satuan yang bisa melawan " + table.Label()
	default:
		msg = "Harus " + suitSign[table.Suit] + " yang lebih tinggi dari " + table.Label()
		if joker != "" {
			msg += ", atau " + joker
		}
	}
	return &Error{ErrTooLow.Code, msg + "."}
}

func (g *Game) checkCombo(combo Combo) error {
	if g.opening != nil && !contains(combo.Cards, *g.opening) {
		return &Error{errOpeningCode, "Langkah pertama harus memakai " + g.opening.Label() + "."}
	}
	if g.trick != nil && !g.cfg.Beats(combo, g.trick.Combo) {
		table := g.trick.Combo
		if combo.Kind == Single && table.Kind == Single {
			return g.cfg.errSingle(combo.Top(), table.Top())
		}
		if suit := table.Top().Suit; combo.Kind == Run && table.Kind == Run && g.cfg.RunOneSuit && g.cfg.RunSameSuit && combo.Top().Suit != suit {
			return &Error{ErrTooLow.Code, "Harus seri " + suitSign[suit] + " yang lebih tinggi."}
		}
		return ErrTooLow
	}
	return nil
}

func (g *Game) checkTurn(seat int) error {
	if g.over {
		return ErrOver
	}
	if seat != g.turn {
		return ErrNotTurn
	}
	return nil
}

// Play mengeluarkan kartu untuk kursi yang sedang mendapat giliran.
func (g *Game) Play(seat int, cards []Card) error {
	combo, err := g.Check(seat, cards)
	if err != nil {
		return err
	}
	if g.isJendral(combo.Cards) {
		g.playFour(seat, combo.Cards)
		return nil
	}
	answered := g.answering
	if answered {
		g.answering = false
		if beaten := g.trick.By; len(g.hands[beaten]) == 0 {
			g.out = append(g.out, beaten) // empat kartu itu kartu terakhirnya
		}
	}
	g.hands[seat] = Without(g.hands[seat], combo.Cards)
	g.trick = &Trick{Combo: combo, By: seat}
	g.opening = nil
	g.record(Action{Kind: ActPlay, Seat: seat, Combo: &combo})
	if !g.cfg.PassLocks {
		clear(g.passed)
	}
	if len(g.hands[seat]) == 0 {
		g.out = append(g.out, seat)
	}
	if out := len(g.out); g.cfg.EndMode == EndFirstOut && out > 0 || out >= len(g.hands)-1 {
		g.finish()
		return nil
	}
	g.advance()
	return nil
}

// Pass melewatkan giliran.
func (g *Game) Pass(seat int) error {
	if err := g.CheckPass(seat); err != nil {
		return err
	}
	if g.answering { // menyerah, tidak perlu diumumkan
		g.answering = false
		g.winByFour()
		return nil
	}
	g.passed[seat] = true
	g.record(Action{Kind: ActPass, Seat: seat})
	g.advance()
	return nil
}

// CheckPass memvalidasi pass tanpa mengubah keadaan.
func (g *Game) CheckPass(seat int) error {
	if err := g.checkTurn(seat); err != nil {
		return err
	}
	if g.answering {
		return nil
	}
	if g.trick == nil {
		return ErrLeadPass
	}
	if g.cfg.PassRule == PassStuck && len(g.LegalMoves(seat)) > 0 {
		return ErrMustPlay
	}
	return nil
}

// Draw menarik satu kartu sisa sebagai ganti mengeluarkan kartu. Gilirannya
// selesai, tapi ia tetap ikut di putaran ini. Kalau tidak ada lagi pemain lain
// yang bisa melawan kartu di meja, putarannya selesai seperti sesudah pass. Yang
// menarik saat membuka putaran menyerahkan pembukaannya ke pemain berikutnya.
func (g *Game) Draw(seat int) error {
	if err := g.CheckDraw(seat); err != nil {
		return err
	}
	hand := append(slices.Clone(g.hands[seat]), g.pile[0])
	g.cfg.SortCards(hand)
	g.hands[seat], g.pile = hand, g.pile[1:]
	g.record(Action{Kind: ActDraw, Seat: seat})
	g.advance()
	return nil
}

// CheckDraw memvalidasi Draw tanpa mengubah keadaan.
func (g *Game) CheckDraw(seat int) error {
	if err := g.checkTurn(seat); err != nil {
		return err
	}
	switch {
	case g.answering:
		return ErrAnswer
	case !g.cfg.DrawLeftover || len(g.pile) == 0:
		return ErrNoLeftover
	case g.opening != nil:
		return &Error{errOpeningCode, "Langkah pertama harus memakai " + g.opening.Label() + "."}
	case len(g.hands[seat]) >= HardMaxHand:
		return ErrHandFull
	}
	return nil
}

// Declare mengeluarkan KARTU JENDRAL, yaitu empat kartu bernilai sama. Sama
// dengan memainkan keempat kartunya lewat Play.
func (g *Game) Declare(seat int) error {
	if err := g.CheckDeclare(seat); err != nil {
		return err
	}
	fr := g.cfg.fourRanks(g.hands[seat])
	g.playFour(seat, pickFour(g.hands[seat], fr[len(fr)-1]))
	return nil
}

func errFourNotNow(when string) error {
	return &Error{"four_not_now", "KARTU JENDRAL hanya bisa dikeluarkan " + when + "."}
}

// CheckDeclare memvalidasi Declare tanpa mengubah keadaan.
func (g *Game) CheckDeclare(seat int) error {
	if err := g.checkTurn(seat); err != nil {
		return err
	}
	if g.answering {
		return ErrAnswer
	}
	if g.cfg.FourKind != FourDeclare || len(g.cfg.fourRanks(g.hands[seat])) == 0 {
		return ErrNoFour
	}
	switch {
	case g.cfg.FourWhen == FourOnLead && g.trick != nil:
		return errFourNotNow("saat membuka putaran")
	case g.cfg.FourWhen == FourVsSingle && (g.trick == nil || g.trick.Combo.Kind != Single):
		return errFourNotNow("untuk melawan kartu satuan")
	case g.cfg.FourWhen == FourVsJoker && (g.trick == nil || !g.trick.Combo.isJoker()):
		return errFourNotNow("untuk membunuh Joker di meja")
	}
	return nil
}

// playFour mengeluarkan KARTU JENDRAL dan mengakhiri permainan, kecuali kalau
// pemilik Joker yang dikalahkannya masih bisa membalas.
func (g *Game) playFour(seat int, cards []Card) {
	beaten := g.trick
	four := Combo{Kind: Four, Cards: cards}
	g.hands[seat] = Without(g.hands[seat], four.Cards)
	g.trick = &Trick{Combo: four, By: seat}
	g.record(Action{Kind: ActDeclare, Seat: seat, Combo: &four})
	g.opening = nil
	if beaten != nil && g.canAnswer(seat, *beaten) {
		g.turn, g.answering = beaten.By, true
		return
	}
	g.winByFour()
}

// canAnswer melaporkan apakah pemilik kartu beaten boleh membalas KARTU JENDRAL
// yang baru dikeluarkan seat.
func (g *Game) canAnswer(seat int, beaten Trick) bool {
	if !g.cfg.JokerAnswers || g.cfg.FourKind != FourDeclare || !beaten.Combo.isJoker() ||
		!slices.ContainsFunc(g.hands[beaten.By], Card.IsJoker) {
		return false
	}
	// Kalau empat kartu itu kartu terakhir seat dan tinggal mereka berdua,
	// balasannya tidak mengubah apa pun: seat tetap selesai lebih dulu.
	ends := g.cfg.EndMode == EndFirstOut || len(g.out)+1 >= len(g.hands)-1
	return len(g.hands[seat]) > 0 || !ends
}

// winByFour mengakhiri permainan untuk pemilik KARTU JENDRAL di meja. Yang sudah
// lebih dulu habis tetap di peringkatnya, ia mendapat peringkat berikutnya, dan
// yang masih memegang kartu kalah tanpa peringkat di antara mereka.
func (g *Game) winByFour() {
	seat := g.trick.By
	g.over, g.reason = true, WinFourKind
	g.ranks = make([]int, len(g.hands))
	for i := range g.ranks {
		g.ranks[i] = len(g.out) + 2
	}
	for i, s := range g.out {
		g.ranks[s] = i + 1
	}
	g.ranks[seat] = len(g.out) + 1
}

// advance memindahkan giliran, dan membersihkan meja kalau tidak ada lagi yang
// bisa melawan pemain terakhir.
func (g *Game) advance() {
	n := len(g.hands)
	for i := 1; i < n; i++ {
		seat := (g.turn + i) % n
		if g.active(seat) && !g.passed[seat] && (g.trick == nil || seat != g.trick.By) {
			g.turn = seat
			return
		}
	}
	lead := g.trick.By
	for !g.active(lead) { // pemenang putaran sudah habis kartunya
		lead = (lead + 1) % n
	}
	g.trick = nil
	clear(g.passed)
	g.turn = lead
	g.record(Action{Kind: ActClear, Seat: lead})
}

func (g *Game) active(seat int) bool { return len(g.hands[seat]) > 0 }

func (g *Game) record(a Action) {
	g.seq++
	g.history = append(g.history, a)
}

// finish mengunci hasil setelah ada yang kartunya habis. Pemain yang masih memegang kartu diurutkan menurut
// sisa kartu; jumlah yang sama berbagi peringkat.
func (g *Game) finish() {
	g.over = true
	g.reason = WinEmptyHand
	g.opening = nil
	g.ranks = make([]int, len(g.hands))
	for i, seat := range g.out {
		g.ranks[seat] = i + 1
	}
	var rest []int
	for seat, rank := range g.ranks {
		if rank == 0 {
			rest = append(rest, seat)
		}
	}
	sort.SliceStable(rest, func(i, j int) bool { return len(g.hands[rest[i]]) < len(g.hands[rest[j]]) })
	for i, seat := range rest {
		g.ranks[seat] = len(g.out) + i + 1
		if i > 0 && len(g.hands[seat]) == len(g.hands[rest[i-1]]) {
			g.ranks[seat] = g.ranks[rest[i-1]]
		}
	}
}

// Settle menutup pertandingan yang tidak akan dilanjutkan. Kalau sudah ada yang
// habis kartunya atau mengeluarkan KARTU JENDRAL, hasilnya dikunci dan Settle mengembalikan true.
func (g *Game) Settle() bool {
	switch {
	case g.over:
	case g.answering:
		g.answering = false
		g.winByFour()
	case len(g.out) > 0:
		g.finish()
	}
	return g.over
}

// LegalMoves mendaftar langkah sah untuk seat (lihat catatan di combosIn).
func (g *Game) LegalMoves(seat int) []Combo {
	if g.checkTurn(seat) != nil {
		return nil
	}
	if g.answering {
		var out []Combo
		for _, c := range g.hands[seat] {
			if c.IsJoker() && (len(out) == 0 || out[len(out)-1].Cards[0] != c) {
				out = append(out, Combo{Kind: Single, Cards: []Card{c}})
			}
		}
		return out
	}
	fits := func(int) bool { return true }
	if g.trick != nil {
		top := g.trick.Combo
		fits = func(size int) bool {
			return size == len(top.Cards) ||
				size == 1 && g.cfg.JokerBeats == JokerBeatsAny ||
				size == 4 && g.cfg.FourKind == FourBomb ||
				size > len(top.Cards) && top.Kind == Run && g.cfg.RunLongerBeats
		}
	}
	var out []Combo
	for _, combo := range g.cfg.combosIn(g.hands[seat], g.opening, fits) {
		if g.checkCombo(combo) == nil {
			out = append(out, combo)
		}
	}
	return out
}

// Fours mendaftar kartu di tangan seat yang bisa ikut KARTU JENDRAL, dikumpulkan
// per nilai dari yang terlemah. Dengan beberapa pack, satu nilai bisa lebih dari
// empat kartu.
func (g *Game) Fours(seat int) []Combo {
	var out []Combo
	for _, rank := range g.cfg.fourRanks(g.hands[seat]) {
		out = append(out, Combo{Kind: Four, Cards: slices.DeleteFunc(g.Hand(seat), func(c Card) bool { return c.Rank != rank })})
	}
	return out
}

// Hand mengembalikan salinan kartu milik satu kursi. Hanya untuk pemiliknya.
func (g *Game) Hand(seat int) []Card { return append([]Card{}, g.hands[seat]...) }

// Counts mengembalikan sisa kartu tiap kursi.
func (g *Game) Counts() []int {
	out := make([]int, len(g.hands))
	for i, h := range g.hands {
		out[i] = len(h)
	}
	return out
}

// Pile adalah banyaknya kartu sisa yang masih bisa ditarik.
func (g *Game) Pile() int { return len(g.pile) }

func (g *Game) Config() Config    { return g.cfg }
func (g *Game) Players() int      { return len(g.hands) }
func (g *Game) Turn() int         { return g.turn }
func (g *Game) Seq() int          { return g.seq }
func (g *Game) Over() bool        { return g.over }
func (g *Game) Reason() WinReason { return g.reason }
func (g *Game) Trick() *Trick     { return g.trick }
func (g *Game) Passed() []bool    { return append([]bool{}, g.passed...) }

// Answering melaporkan apakah pemilik giliran sedang memilih membalas KARTU
// JENDRAL dengan Joker atau menyerah.
func (g *Game) Answering() bool { return g.answering }

// Opening adalah kartu yang wajib ikut di langkah pertama, atau nil.
func (g *Game) Opening() *Card { return g.opening }

// Ranks adalah peringkat tiap kursi (1 = menang), atau nil sebelum selesai.
func (g *Game) Ranks() []int { return append([]int(nil), g.ranks...) }

// History adalah riwayat publik. Pemanggil tidak boleh mengubahnya.
func (g *Game) History() []Action { return g.history }

// Places adalah urutan habisnya kartu tiap kursi selama permainan: 1 untuk yang
// pertama, 0 untuk yang masih bermain.
func (g *Game) Places() []int {
	places := make([]int, len(g.hands))
	for i, seat := range g.out {
		places[seat] = i + 1
	}
	return places
}

// Winner adalah kursi peringkat pertama, atau -1 sebelum selesai.
func (g *Game) Winner() int {
	for seat, rank := range g.ranks {
		if rank == 1 {
			return seat
		}
	}
	return -1
}
