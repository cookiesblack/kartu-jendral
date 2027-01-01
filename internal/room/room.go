// Package room mengelola room, giliran, batas waktu, dan pertandingan. Paket
// ini tidak tahu soal WebSocket maupun MySQL: pemain dihubungi lewat Client
// dan hasil dicatat lewat Recorder.
package room

import (
	"cmp"
	"crypto/rand"
	"fmt"
	mrand "math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/bot"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Mode room.
const (
	ModePrivate  = "private"  // hanya bisa dimasuki lewat kode
	ModePublic   = "public"   // muncul di daftar, kodenya juga bisa dipakai
	ModePractice = "practice" // sendirian lawan bot
)

// Status room.
const (
	StatusLobby    = "lobby"
	StatusPlaying  = "playing"
	StatusFinished = "finished"
)

// Player adalah identitas pemain. ID 0 berarti bot.
type Player struct {
	ID     int64  `json:"-"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	// Member berarti boleh berteman, ditantang duel, dan masuk papan juara.
	Member bool `json:"-"`
}

// Kode pemain adalah nomor pemain yang diacak urutannya, enam huruf. Browser
// memakainya untuk menunjuk seseorang, dan pemain untuk membedakan nama yang
// sama atau menambah teman.
const (
	playerCodeChars = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ" // 32, tanpa 0 1 I O
	playerCodeSpan  = 1 << 30                            // 32 pangkat 6
	playerCodeMul   = 662_409_557                        // ganjil, jadi setiap nomor punya kode sendiri
	playerCodeInv   = 821_552_125                        // kebalikannya
	playerCodeAdd   = 501_239_083
)

// Code adalah kode pemain, kosong untuk bot.
func (p Player) Code() string {
	if p.ID == 0 {
		return ""
	}
	n := (p.ID%playerCodeSpan*playerCodeMul + playerCodeAdd) % playerCodeSpan
	b := make([]byte, 6)
	for i := range b {
		b[i] = playerCodeChars[n%32]
		n /= 32
	}
	return string(b)
}

// PlayerID membaca nomor dari kode pemain. Nomor itu belum tentu ada pemainnya.
func PlayerID(code string) (int64, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 6 {
		return 0, false
	}
	var n int64
	for i := 5; i >= 0; i-- {
		d := strings.IndexByte(playerCodeChars, code[i])
		if d < 0 {
			return 0, false
		}
		n = n*32 + int64(d)
	}
	id := (n - playerCodeAdd + playerCodeSpan) % playerCodeSpan * playerCodeInv % playerCodeSpan
	return id, id != 0
}

// Client adalah sambungan satu pemain. Send tidak boleh menunggu.
type Client interface {
	Send(msg any)
	// Replaced dipanggil saat pemain yang sama membuka sambungan lain.
	Replaced()
}

// RoomRecord dan MatchRecord adalah data yang dicatat ke database.
type RoomRecord struct {
	ID, Code, Mode string
	HostID         int64
	At             time.Time
}

type MatchRecord struct {
	ID, RoomID, Mode   string
	No                 int
	Players            []Player // urut kursi
	Rules              rules.Config
	Ranks              []int // nil kalau pertandingan tidak selesai
	CardsLeft          []int
	Reason             rules.WinReason
	History            []rules.Action
	StartedAt, EndedAt time.Time
}

// Recorder mencatat kejadian penting. Pemanggilnya sedang memegang kunci room,
// jadi implementasinya tidak boleh lambat.
type Recorder interface {
	RoomOpened(RoomRecord)
	RoomClosed(id string, at time.Time)
	// RoomSaved menyimpan keadaan terbaru room. false kalau sedang tidak sempat.
	RoomSaved(SavedRoom) bool
	MatchStarted(MatchRecord)
	MatchEnded(MatchRecord)
}

// Error adalah permintaan yang ditolak room.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }

var (
	ErrRoomNotFound = &Error{"room_not_found", "Room tidak ditemukan. Mungkin sudah ditutup, atau kodenya salah."}
	ErrRoomFull     = &Error{"room_full", "Room sudah penuh."}
	ErrRoomPlaying  = &Error{"room_playing", "Permainan di room ini sudah mulai, jadi belum bisa dimasuki."}
	ErrNotInRoom    = &Error{"not_in_room", "Kamu sedang tidak di dalam room."}
	ErrInRoom       = &Error{"already_in_room", "Kamu masih di room lain. Keluar dulu dari sana."}
	ErrDuelBusy     = &Error{"duel_busy", "Salah satu dari kalian sudah masuk room lain."}
	ErrNotHost      = &Error{"not_host", "Hanya pembuat room yang bisa melakukan itu."}
	ErrNotLobby     = &Error{"not_in_lobby", "Itu hanya bisa dilakukan sebelum pertandingan mulai."}
	ErrNotPlaying   = &Error{"not_playing", "Pertandingan belum berjalan."}
	ErrDealing      = &Error{"dealing", "Kartunya masih dibagikan."}
	ErrNotFinished  = &Error{"not_finished", "Pertandingan belum selesai."}
	ErrStale        = &Error{"stale_action", "Meja sudah berubah, langkah itu tidak dipakai."}
	ErrBadSeat      = &Error{"bad_seat", "Kursi itu tidak bisa dikosongkan."}
	ErrKicked       = &Error{"kicked", "Kamu sudah dikeluarkan dari room ini."}
	ErrBusy         = &Error{"server_full", "Server sedang penuh. Coba lagi nanti."}
	ErrUpdating     = &Error{"updating", "Server sedang diperbarui. Tunggu sebentar."}
)

type seat struct {
	id        int // tetap selama di room, dipakai UI sebagai kunci
	player    Player
	bot       bool
	level     bot.Level // hanya untuk komputer bernama orang, lihat unmarked
	thinking  bool      // sebentar lagi menekan Siap sendiri
	client    Client    // nil kalau bot atau terputus
	left      bool      // keluar di tengah pertandingan, dimainkan bot
	placed    bool      // hasilnya sudah pasti waktu ia keluar
	wantsNext bool
	proposeAt time.Time // kapan boleh mengusulkan kocok ulang lagi
	watching  bool      // animasi pembagian kartu sedang tampil di layarnya
	goneSince time.Time // kapan terputus, kalau client nil
	emotes    float64   // sisa jatah emotikon waktu emotedAt
	emotedAt  time.Time
	idleSince time.Time // terakhir duduk atau mengubah kesiapan, lihat Permanent
	lateSince time.Time // sejak kapan yang lain menunggu ia menekan Siap
}

func (s *seat) human() bool { return !s.bot && !s.left }

// Room adalah satu meja. Semua field dijaga mu.
type Room struct {
	mu   sync.Mutex
	opts *Options

	id, code, mode string
	createdAt      time.Time // urutan di daftar publik, kosong kalau disimpan versi lama
	hostID         int64
	rules          rules.Config
	level          bot.Level // tingkat lawan komputer, hanya untuk ModePractice
	status         string
	seats          []*seat
	nextSeatID     int
	closed         bool
	watchers       map[int64]Client  // penonton menurut nomor pemain
	kicked         map[int64]bool    // tidak boleh masuk lagi, hanya untuk room publik
	name           string            // kosong berarti memakai nama pembuat room
	pin            string            // kosong berarti tanpa PIN
	guesses        map[string]*guess // PIN salah per pemain dan per alamat

	game        *rules.Game
	matchID     string
	matchNo     int
	startedAt   time.Time
	dealer      int // penerima kartu pertama di pertandingan berikutnya
	dealing     bool
	dealFirst   int // penerima kartu pertama di pertandingan ini
	dealTimer   *time.Timer
	scores      map[int64]int // skor di room ini, lihat scoreKey
	prevRanks   []int
	prevSeats   []*seat // yang duduk di pertandingan sebelumnya, sejajar prevRanks
	turnStarted time.Time
	deadline    time.Time // kosong kalau tanpa batas waktu
	timer       *time.Timer
	vote        *vote // usulan kocok ulang yang sedang berjalan
	voteID      int

	permanent      *Permanent  // nil untuk room buatan pemain
	residentsUntil time.Time   // kapan penghuni room permanen yang sepi diganti
	finishedAt     time.Time   // kapan pertandingan terakhir selesai
	startAt        time.Time   // akhir hitungan mundur, kosong kalau tidak berjalan
	countdown      *time.Timer // hitungan mundur sesudah semua siap

	emptySince time.Time // kapan pemain terakhir terputus
	dirty      bool      // berubah sejak terakhir disimpan

	// returning berarti server baru menyala dan pemainnya masih ditunggu.
	returning   bool
	returnTimer *time.Timer
}

func (r *Room) seatOf(playerID int64) (int, *seat) {
	for i, s := range r.seats {
		if !s.bot && s.player.ID == playerID {
			return i, s
		}
	}
	return -1, nil
}

func (r *Room) addSeat(p Player, isBot bool, c Client) {
	r.nextSeatID++
	r.seats = append(r.seats, &seat{id: r.nextSeatID, player: p, bot: isBot, client: c, idleSince: time.Now()})
}

func (r *Room) addBot() error {
	if r.status != StatusLobby {
		return ErrNotLobby
	}
	if len(r.seats) >= r.rules.MaxPlayers {
		return ErrRoomFull
	}
	// Utamakan bot yang avatarnya belum dipakai, supaya mudah dibedakan.
	for _, allowSameAvatar := range []bool{false, true} {
		for _, b := range r.opts.Bots {
			if !r.taken(b, allowSameAvatar) {
				r.addSeat(Player{Name: b.Name, Avatar: b.Avatar}, true, nil)
				return nil
			}
		}
	}
	r.addSeat(Player{Name: fmt.Sprintf("Komputer %d", r.nextSeatID+1), Avatar: r.opts.Bots[0].Avatar}, true, nil)
	return nil
}

func (r *Room) taken(b Player, allowSameAvatar bool) bool {
	for _, s := range r.seats {
		if s.player.Name == b.Name || (!allowSameAvatar && s.player.Avatar == b.Avatar) {
			return true
		}
	}
	return false
}

// removeSeat dipakai di lobi dan sesudah pertandingan.
func (r *Room) removeSeat(i int) {
	r.seats = append(r.seats[:i], r.seats[i+1:]...)
}

func (r *Room) dropLeftSeats() {
	kept := r.seats[:0]
	for _, s := range r.seats {
		if !s.left {
			kept = append(kept, s)
		}
	}
	r.seats = kept
}

func (r *Room) humans() int {
	n := 0
	for _, s := range r.seats {
		if s.human() {
			n++
		}
	}
	return n
}

// passHost memberikan hak pembuat room ke pemain lain kalau yang lama pergi.
// Pemain yang sedang tersambung didahulukan.
func (r *Room) passHost() {
	if r.permanent != nil {
		return // tidak punya pemilik
	}
	if _, s := r.seatOf(r.hostID); s != nil && s.human() {
		return
	}
	for _, needClient := range []bool{true, false} {
		for _, s := range r.seats {
			if s.human() && (s.client != nil || !needClient) {
				r.hostID = s.player.ID
				return
			}
		}
	}
}

// hostGone melaporkan apakah pembuat room sudah terputus lebih lama dari
// batas, sementara ada pemain lain yang menunggu.
func (r *Room) hostGone(limit time.Duration) bool {
	_, host := r.seatOf(r.hostID)
	return host != nil && host.client == nil && time.Since(host.goneSince) > limit && r.online() > 0
}

// online menghitung pemain yang sedang tersambung.
func (r *Room) online() int {
	n := 0
	for _, s := range r.seats {
		if s.client != nil {
			n++
		}
	}
	return n
}

// nextStarter adalah kursi yang mulai duluan karena hasil pertandingan
// sebelumnya. Dia tetap mulai walaupun pemain lain keluar atau masuk, juga kalau
// dia sendiri sempat keluar lalu kembali. Kalau dia tidak ada, hasilnya -1.
func (r *Room) nextStarter() int {
	i := r.rules.NextStarterSeat(r.prevRanks)
	if i < 0 {
		return -1
	}
	was := r.prevSeats[i]
	return slices.IndexFunc(r.seats, func(s *seat) bool {
		return s == was || !s.bot && !was.bot && s.player.ID == was.player.ID
	})
}

func (r *Room) startMatch() error {
	if r.permanent != nil {
		r.rules = r.permanent.Rules // aturan bawaan bisa berubah sejak permainan sebelumnya
	}
	if len(r.seats) < r.rules.MinPlayers {
		return &Error{"not_enough_players", fmt.Sprintf("Butuh minimal %d pemain. Ajak teman atau tambah komputer.", r.rules.MinPlayers)}
	}
	if len(r.seats) > r.rules.MaxPlayers {
		return &Error{"too_many_players", fmt.Sprintf("Aturan ini hanya untuk %d pemain.", r.rules.MaxPlayers)}
	}
	deck := r.rules.Deck()
	r.opts.Shuffle(deck)

	first := r.dealer % len(r.seats)
	game, err := rules.NewGame(r.rules, len(r.seats), deck, first, r.nextStarter())
	if err != nil {
		return &Error{"cannot_start", err.Error()}
	}
	r.dealer++
	r.dealFirst = first
	r.game = game
	r.matchNo++
	r.matchID = rand.Text()
	r.startedAt = time.Now()
	r.status = StatusPlaying
	for _, s := range r.seats {
		s.wantsNext, s.placed, s.lateSince = false, false, time.Time{}
	}
	r.stopReturning()
	r.opts.Recorder.MatchStarted(r.record())
	r.startDealing()
	r.afterMove()
	r.save()
	return nil
}

// startDealing menahan giliran pertama selama kartu dikocok dan dibagikan di
// layar pemain. Kartunya sendiri sudah terbagi. Layar yang lambat atau diam
// paling lama menahan meja sampai DealLimit.
func (r *Room) startDealing() {
	r.stopDealing()
	if r.opts.DealLimit < 0 {
		return
	}
	for _, s := range r.seats {
		s.watching = s.client != nil
		r.dealing = r.dealing || s.watching
	}
	if !r.dealing {
		return
	}
	match := r.matchNo
	r.dealTimer = time.AfterFunc(r.opts.DealLimit, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.closed || !r.dealing || r.matchNo != match {
			return
		}
		r.endDealing()
		r.broadcast()
	})
}

func (r *Room) stopDealing() {
	if r.dealTimer != nil {
		r.dealTimer.Stop()
	}
	r.dealing = false
	for _, s := range r.seats {
		s.watching = false
	}
}

// dealSeen mencatat layar s tidak lagi menampilkan pembagian kartu, dan memulai
// giliran pertama kalau tidak ada lagi yang ditunggu.
func (r *Room) dealSeen(s *seat) {
	s.watching = false
	if !r.dealing {
		return
	}
	for _, s := range r.seats {
		if s.watching {
			return
		}
	}
	r.endDealing()
}

func (r *Room) endDealing() {
	r.stopDealing()
	if r.status == StatusPlaying {
		r.turnStarted = time.Now()
		r.schedule()
	}
}

func (r *Room) record() MatchRecord {
	m := MatchRecord{
		ID: r.matchID, RoomID: r.id, Mode: r.mode, No: r.matchNo,
		Rules: r.rules, StartedAt: r.startedAt,
	}
	for _, s := range r.seats {
		m.Players = append(m.Players, s.player)
	}
	return m
}

// afterMove menjadwalkan giliran berikutnya atau menutup pertandingan.
func (r *Room) afterMove() {
	r.maybeEmote(emoteAfterMove)
	if !r.game.Over() {
		r.turnStarted = time.Now()
		r.schedule()
		return
	}
	r.stopTimer()
	r.status, r.finishedAt = StatusFinished, time.Now()
	r.prevRanks = r.game.Ranks()
	r.prevSeats = slices.Clone(r.seats)
	r.addScores(r.prevRanks)
	r.recordResult()
	r.passHost()
	r.save() // tepat sesudah hasilnya, supaya tidak dimainkan dua kali
}

func (r *Room) recordResult() {
	m := r.record()
	m.Ranks, m.CardsLeft = r.game.Ranks(), r.game.Counts()
	m.Reason, m.History, m.EndedAt = r.game.Reason(), r.game.History(), time.Now()
	r.opts.Recorder.MatchEnded(m)
}

func (r *Room) stopTimer() {
	if r.timer != nil {
		r.timer.Stop()
	}
	r.deadline = time.Time{}
}

// schedule memasang batas waktu untuk giliran sekarang. Batas dihitung dari
// awal giliran, jadi putus-sambung tidak menambah waktu.
func (r *Room) schedule() {
	r.stopTimer()
	if r.dealing || r.vote != nil || r.returning {
		return // dijadwalkan endDealing, cancelVote, atau resume
	}
	s := r.seats[r.game.Turn()]
	match, seq := r.matchNo, r.game.Seq()

	if s.bot || s.left {
		delay := r.opts.BotDelay()
		if s.unmarked() {
			delay = r.opts.ThinkDelay()
			if r.rules.TurnSeconds > 0 { // jamnya tampil seperti giliran lain
				limit := time.Duration(r.rules.TurnSeconds) * time.Second
				delay, r.deadline = min(delay, limit/2), r.turnStarted.Add(limit)
			}
		}
		if !r.playersLeft() {
			delay /= 4 // semua orang tinggal menonton
		}
		r.timer = time.AfterFunc(delay, func() { r.autoMove(match, seq, true) })
		return
	}
	if r.rules.TurnSeconds > 0 {
		r.deadline = r.turnStarted.Add(time.Duration(r.rules.TurnSeconds) * time.Second)
	}
	if s.client == nil {
		grace := time.Now().Add(r.opts.DisconnectGrace)
		if r.deadline.IsZero() || grace.Before(r.deadline) {
			r.deadline = grace
		}
	}
	if !r.deadline.IsZero() {
		r.timer = time.AfterFunc(time.Until(r.deadline), func() { r.autoMove(match, seq, false) })
	}
}

// playersLeft melaporkan apakah masih ada orang yang memegang kartu.
func (r *Room) playersLeft() bool {
	for i, n := range r.game.Counts() {
		if n > 0 && r.seats[i].human() {
			return true
		}
	}
	return false
}

// autoMove dijalankan pewaktu: langkah bot, atau pengganti pemain yang
// kehabisan waktu. Pemain yang kehabisan waktu pass kalau boleh.
func (r *Room) autoMove(match, seq int, asBot bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.status != StatusPlaying || r.vote != nil || r.matchNo != match || r.game.Seq() != seq {
		return // sudah didahului langkah lain
	}
	turn := r.game.Turn()
	view := bot.ViewOf(r.game)
	var err error
	if !asBot && view.CanPass {
		err = r.game.Pass(turn)
	} else {
		view.CanDeclare = view.CanDeclare && asBot // kemenangan harus dipilih pemainnya sendiri
		err = r.apply(turn, r.choose(view, r.levelOf(r.seats[turn], asBot)))
	}
	if err != nil {
		// Tidak seharusnya terjadi: pilihan bot selalu diambil dari langkah sah.
		r.opts.Log("langkah otomatis ditolak", "room", r.code, "error", err)
		return
	}
	r.afterMove()
	r.broadcast()
}

// levelOf adalah tingkat permainan kursi s: miliknya sendiri, atau milik room
// untuk lawan komputer. Pengganti pemain yang keluar atau kehabisan waktu selalu
// bermain sedang.
func (r *Room) levelOf(s *seat, asBot bool) bot.Level {
	if !asBot || !s.bot {
		return bot.Medium
	}
	return cmp.Or(s.level, r.level, bot.Medium)
}

func (r *Room) choose(v bot.View, level bot.Level) bot.Decision {
	if level == bot.Medium {
		return bot.Choose(v)
	}
	if level == bot.Hard {
		// Tingkat sulit berpikir belasan milidetik. Kalau semua prosesor sudah
		// terpakai, langkah ini dimainkan sedang supaya room lain tidak menunggu.
		select {
		case r.opts.thinking <- struct{}{}:
			defer func() { <-r.opts.thinking }()
		default:
			return bot.Choose(v)
		}
	}
	return bot.ChooseLevel(v, level, mrand.New(mrand.NewPCG(mrand.Uint64(), mrand.Uint64())))
}

func (r *Room) apply(turn int, d bot.Decision) error {
	switch {
	case d.Declare:
		return r.game.Declare(turn)
	case d.Draw:
		return r.game.Draw(turn)
	case len(d.Cards) > 0:
		return r.game.Play(turn, d.Cards)
	}
	return r.game.Pass(turn)
}

// tryNextMatch memulai pertandingan ulang kalau semua pemain yang masih
// tersambung sudah setuju.
func (r *Room) tryNextMatch() error {
	if r.status != StatusFinished || r.returning || r.permanent != nil {
		return nil
	}
	voted := 0
	for _, s := range r.seats {
		if !s.human() {
			continue
		}
		if s.wantsNext {
			voted++
		} else if s.client != nil {
			return nil
		}
	}
	if voted == 0 {
		return nil
	}
	remaining := 0
	for _, s := range r.seats {
		if !s.left {
			remaining++
		}
	}
	if remaining < r.rules.MinPlayers {
		return &Error{"not_enough_players", "Pemain yang tersisa kurang. Kembali ke room untuk mengajak teman atau menambah komputer."}
	}
	r.dropLeftSeats()
	return r.startMatch()
}

func (r *Room) broadcast() {
	r.dirty = true
	for i, s := range r.seats {
		if s.client != nil {
			s.client.Send(RoomMessage{Type: "room", Room: r.view(i)})
		}
	}
	if len(r.watchers) > 0 {
		msg := RoomMessage{Type: "room", Room: r.view(watcherSeat)}
		for _, c := range r.watchers {
			c.Send(msg)
		}
	}
}
