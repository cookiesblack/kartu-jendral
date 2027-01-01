package room

import (
	"cmp"
	crand "crypto/rand"
	"log/slog"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/bot"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Options mengatur Manager. Field kosong diisi nilai bawaan.
type Options struct {
	Recorder Recorder
	Bots     []Player
	// Shuffle mengacak dek. Tes boleh menggantinya.
	Shuffle func([]rules.Card)
	// BotDelay adalah jeda sebelum bot melangkah.
	BotDelay func() time.Duration
	// ThinkDelay dan ReadyDelay adalah jeda komputer bernama orang sebelum
	// melangkah dan sebelum menekan Siap.
	ThinkDelay, ReadyDelay func() time.Duration
	// EmoteChance mengalikan peluang mereka mengirim emotikon, bawaannya 1.
	// Negatif berarti tidak pernah.
	EmoteChance float64
	// TakenNames adalah nama yang tidak boleh mereka pakai.
	TakenNames []string
	// DealLimit adalah waktu paling lama menunggu animasi pembagian kartu di
	// layar pemain. Negatif berarti tidak menunggu.
	DealLimit time.Duration
	// VoteTime adalah waktu menjawab usulan kocok ulang. Setelah ditolak,
	// pengusulnya menunggu VoteCooldown sebelum bisa mengusulkan lagi.
	VoteTime, VoteCooldown time.Duration
	// DisconnectGrace adalah waktu tunggu pemain terputus pada gilirannya.
	DisconnectGrace time.Duration
	// HostGrace adalah waktu tunggu sebelum hak pembuat room yang terputus
	// berpindah ke pemain lain. Tidak berlaku saat pertandingan berjalan.
	HostGrace time.Duration
	// SeatGrace adalah waktu tunggu sebelum pemain yang terputus kehilangan
	// kursinya di room publik yang sedang tidak bermain.
	SeatGrace time.Duration
	// Permanent adalah room yang selalu ada. Countdown adalah hitungan mundurnya
	// sesudah semua siap, ReadyTime waktu tunggu untuk yang belum menekan Siap,
	// dan ResultTime lamanya hasil permainan tampil sebelum kembali ke lobi.
	Permanent                        []Permanent
	Countdown, ReadyTime, ResultTime time.Duration
	// IdleTTL menutup room yang tidak punya pemain tersambung.
	IdleTTL time.Duration
	// PINLock adalah lama percobaan PIN dikunci setelah terlalu banyak salah.
	PINLock time.Duration
	// SaveEvery adalah jeda menyimpan room yang berubah.
	SaveEvery time.Duration
	// ReturnGrace adalah waktu tunggu pemain kembali sesudah server menyala.
	ReturnGrace time.Duration
	// Secret menyandikan PIN room yang disimpan.
	Secret   []byte
	MaxRooms int
	Log      func(msg string, args ...any)

	thinking  chan struct{} // jatah berpikir tingkat sulit
	computers *computers
}

// DefaultBots adalah lawan komputer bawaan, memakai panggilan akrab Manado.
func DefaultBots() []Player {
	return []Player{
		{Name: "Utu", Avatar: "anoa"},
		{Name: "Keke", Avatar: "maleo"},
		{Name: "Ungke", Avatar: "yaki"},
		{Name: "Noni", Avatar: "penyu"},
		{Name: "Nyong", Avatar: "babirusa"},
		{Name: "Tole", Avatar: "tarsius"},
	}
}

// SecureShuffle mengacak dek dengan benih dari sumber acak sistem.
func SecureShuffle(deck []rules.Card) {
	var seed [32]byte
	crand.Read(seed[:])
	rand.New(rand.NewChaCha8(seed)).Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
}

// Manager memegang semua room yang sedang hidup.
//
// Urutan kunci: Manager.mu dulu, baru Room.mu. Kode yang memegang Room.mu
// tidak boleh memanggil Manager.
type Manager struct {
	opts Options

	mu       sync.Mutex
	rooms    map[string]*Room // menurut kode
	byPlayer map[int64]*Room
	watching map[int64]*Room // room yang ditonton, lihat Room.watchers
	stopped  bool
	stop     chan struct{}
}

func NewManager(o Options) *Manager {
	if o.Bots == nil {
		o.Bots = DefaultBots()
	}
	if o.Shuffle == nil {
		o.Shuffle = SecureShuffle
	}
	if o.BotDelay == nil {
		o.BotDelay = func() time.Duration { return time.Duration(900+rand.IntN(900)) * time.Millisecond }
	}
	if o.ThinkDelay == nil {
		o.ThinkDelay = thinkDelay
	}
	if o.ReadyDelay == nil {
		o.ReadyDelay = func() time.Duration { return 1500*time.Millisecond + rand.N(4*time.Second) }
	}
	if o.EmoteChance == 0 {
		o.EmoteChance = 1
	}
	if o.DealLimit == 0 {
		o.DealLimit = 7 * time.Second // animasinya sendiri paling lama 5 detik
	}
	if o.VoteTime == 0 {
		o.VoteTime = 20 * time.Second
	}
	if o.VoteCooldown == 0 {
		o.VoteCooldown = 2 * time.Minute
	}
	if o.DisconnectGrace == 0 {
		o.DisconnectGrace = 20 * time.Second
	}
	if o.HostGrace == 0 {
		o.HostGrace = 30 * time.Second
	}
	if o.SeatGrace == 0 {
		o.SeatGrace = time.Minute
	}
	if o.Countdown == 0 {
		o.Countdown = 5 * time.Second
	}
	if o.ReadyTime == 0 {
		o.ReadyTime = time.Minute
	}
	if o.ResultTime == 0 {
		o.ResultTime = 25 * time.Second // pesta kemenangannya sendiri beberapa detik
	}
	if o.IdleTTL == 0 {
		o.IdleTTL = 10 * time.Minute
	}
	if o.PINLock == 0 {
		o.PINLock = 5 * time.Minute
	}
	if o.SaveEvery == 0 {
		o.SaveEvery = 2 * time.Second
	}
	if o.ReturnGrace == 0 {
		o.ReturnGrace = time.Minute
	}
	if o.MaxRooms == 0 {
		o.MaxRooms = 2000
	}
	o.computers = newComputers(o.TakenNames)
	o.thinking = make(chan struct{}, runtime.GOMAXPROCS(0))
	if o.Log == nil {
		o.Log = slog.Warn
	}
	m := &Manager{opts: o, rooms: map[string]*Room{}, byPlayer: map[int64]*Room{}, watching: map[int64]*Room{}, stop: make(chan struct{})}
	for i := range o.Permanent {
		m.rooms[o.Permanent[i].Code] = m.emptyPermanent(&m.opts.Permanent[i], nil)
	}
	go m.janitor()
	go m.saver()
	return m
}

func (m *Manager) janitor() {
	shortest := min(m.opts.IdleTTL, m.opts.HostGrace, m.opts.SeatGrace)
	every := shortest / 6
	if len(m.opts.Permanent) > 0 {
		every = min(every, time.Second, m.opts.ReadyTime/6, m.opts.ResultTime/6)
	}
	tick := time.NewTicker(max(every, 10*time.Millisecond))
	defer tick.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-tick.C:
			m.sweep()
		}
	}
}

// sweep merapikan room yang ditinggal: menutup yang kosong, mengosongkan kursi
// room publik yang pemiliknya hilang, dan memindahkan hak pembuat room.
func (m *Manager) sweep() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rooms {
		r.mu.Lock()
		m.sweepRoom(r)
		r.mu.Unlock()
	}
}

func (m *Manager) sweepRoom(r *Room) {
	if !r.emptySince.IsZero() && time.Since(r.emptySince) > m.opts.IdleTTL {
		m.closeRoom(r)
		return
	}
	if r.status == StatusPlaying {
		return
	}
	for r.mode == ModePublic {
		i := slices.IndexFunc(r.seats, func(s *seat) bool {
			return s.human() && s.client == nil && time.Since(s.goneSince) > m.opts.SeatGrace
		})
		if i < 0 {
			break
		}
		m.detach(r, i)
		// Pertandingan ulang bisa langsung mulai begitu kursi itu lepas.
		if r.closed || r.status == StatusPlaying {
			return
		}
	}
	if r.permanent != nil {
		m.sweepPermanent(r)
		return
	}
	if r.hostGone(m.opts.HostGrace) {
		for _, s := range r.seats {
			if s.client != nil {
				r.hostID = s.player.ID
				break
			}
		}
		r.broadcast()
	}
}

// Shutdown menghentikan semua room dan menyimpannya, supaya Restore bisa
// meneruskannya. Sesudah ini semua permintaan ditolak.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return
	}
	m.stopped = true
	close(m.stop)
	for _, r := range m.rooms {
		r.mu.Lock()
		r.closed = true
		r.stopTimer()
		r.stopDealing()
		r.stopVote()
		r.stopReturning()
		r.stopCountdown()
		for range 500 { // antrean penyimpanan yang penuh ditunggu paling lama 5 detik
			if r.save() {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		r.mu.Unlock()
	}
	clear(m.rooms)
	clear(m.byPlayer)
	clear(m.watching)
}

// closeRoom dipanggil dengan kedua kunci dipegang.
func (m *Manager) closeRoom(r *Room) {
	if r.closed {
		return
	}
	r.closed = true
	r.stopTimer()
	r.stopDealing()
	r.stopVote()
	r.stopReturning()
	r.stopCountdown()
	if r.status == StatusPlaying && r.game.Settle() {
		r.recordResult() // sudah ada pemenangnya, jadi kemenangan itu tetap dihitung
	} else if r.status == StatusPlaying {
		rec := r.record()
		rec.EndedAt = time.Now()
		m.opts.Recorder.MatchEnded(rec)
	}
	for _, s := range r.seats {
		if s.human() && m.byPlayer[s.player.ID] == r {
			delete(m.byPlayer, s.player.ID)
		}
		if s.client != nil {
			s.client.Send(RoomMessage{Type: "room", Reason: "Room ditutup."})
		}
	}
	delete(m.rooms, r.code)
	if r.permanent != nil {
		m.reopen(r)
	}
	for id := range r.watchers {
		delete(m.watching, id)
	}
	r.dropWatchers("Room ditutup.")
	m.opts.Recorder.RoomClosed(r.id, time.Now())
}

func newID() string { return crand.Text() }

const codeChars = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // tanpa huruf yang mirip angka

func newCode() string {
	b := make([]byte, 5)
	for i := range b {
		for {
			var x [1]byte
			crand.Read(x[:])
			if int(x[0]) < 256/len(codeChars)*len(codeChars) {
				b[i] = codeChars[int(x[0])%len(codeChars)]
				break
			}
		}
	}
	return string(b)
}

// Connect mendaftarkan sambungan pemain. Kalau pemain masih punya kursi, ia
// langsung kembali ke sana dan menerima keadaan meja terbaru.
func (m *Manager) Connect(p Player, c Client) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return // sambungannya sebentar lagi ditutup
	}
	r := m.byPlayer[p.ID]
	if r == nil {
		m.mu.Unlock()
		c.Send(RoomMessage{Type: "room"})
		return
	}
	r.mu.Lock()
	m.mu.Unlock()
	defer r.mu.Unlock()
	_, s := r.seatOf(p.ID)
	if s.client != nil && s.client != c {
		s.client.Replaced()
	}
	s.client = c
	if r.status == StatusLobby {
		s.player = p
	}
	r.connectionChanged(s)
}

// Disconnect melepas sambungan. Kursinya tetap disimpan supaya pemain bisa
// kembali.
func (m *Manager) Disconnect(p Player, c Client) {
	m.watcherGone(p.ID, c)
	r := m.roomOf(p.ID)
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, s := r.seatOf(p.ID)
	if r.closed || s == nil || s.client != c {
		return // sudah digantikan sambungan baru
	}
	s.client, s.goneSince = nil, time.Now()
	r.connectionChanged(s)
}

func (r *Room) connectionChanged(s *seat) {
	r.emptySince = time.Time{}
	if r.online() == 0 {
		r.emptySince = time.Now()
	}
	if r.returning && r.allBack() {
		r.resume()
	}
	r.dealSeen(s) // yang baru menyambung langsung melihat kartunya
	if r.status == StatusPlaying && r.seats[r.game.Turn()] == s {
		r.schedule()
	}
	if s.client == nil {
		// Yang terputus tidak menahan pertandingan ulang yang ditunggu lainnya.
		if err := r.tryNextMatch(); err != nil {
			r.opts.Log("pertandingan ulang gagal", "room", r.code, "error", err)
		}
	}
	r.readyChanged()
	r.tally() // yang keluar tidak ditunggu lagi
	r.broadcast()
}

func (m *Manager) roomOf(playerID int64) *Room {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.byPlayer[playerID]
}

// Create membuat room. Room lawan komputer langsung diisi bots pemain bertingkat
// level dan dimulai. Di room lain keduanya diabaikan. pin boleh kosong, dan
// hanya dipakai room yang bisa dimasuki orang lain.
func (m *Manager) Create(p Player, c Client, mode string, cfg rules.Config, bots int, level bot.Level, name, pin string) error {
	if err := checkPIN(pin); err != nil {
		return err
	}
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return &Error{"bad_rules", "Aturan tidak bisa dipakai: " + err.Error()}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byPlayer[p.ID] != nil {
		return ErrInRoom
	}
	r, err := m.newRoom(p, mode, cfg)
	if err != nil {
		return err
	}
	r.addSeat(p, false, c)
	if mode == ModePractice {
		r.level = cmp.Or(level, bot.Medium)
		if !r.level.Valid() {
			return &Error{"bad_level", "Tingkat lawan tidak dikenal."}
		}
		// Dek dan kursi diperiksa sebelum room didaftarkan, supaya kegagalan
		// tidak meninggalkan room setengah jadi.
		if n := bots + 1; n < cfg.MinPlayers || n > cfg.MaxPlayers {
			return &Error{"bad_bots", "Jumlah lawan komputer tidak cocok dengan aturan ini."}
		}
		for range bots {
			if err := r.addBot(); err != nil {
				return err
			}
		}
	} else {
		r.name, r.pin = name, pin
	}
	return m.openFor(r)
}

// newRoom menyiapkan room kosong tanpa mendaftarkannya. Dipanggil dengan
// Manager.mu dipegang.
func (m *Manager) newRoom(host Player, mode string, cfg rules.Config) (*Room, error) {
	if m.stopped {
		return nil, ErrUpdating
	}
	if len(m.rooms)-len(m.opts.Permanent) >= m.opts.MaxRooms {
		return nil, ErrBusy
	}
	code := newCode()
	for m.rooms[code] != nil {
		code = newCode()
	}
	return &Room{
		opts: &m.opts, id: newID(), code: code, mode: mode, createdAt: time.Now(),
		hostID: host.ID, rules: cfg, status: StatusLobby,
	}, nil
}

// openFor membuka room untuk pemain yang mungkin sedang menonton room lain.
func (m *Manager) openFor(r *Room) error {
	stopped := []Client{}
	for _, s := range r.seats {
		if !s.bot && m.watching[s.player.ID] != nil {
			m.unwatch(s.player.ID, nil, s.client)
			stopped = append(stopped, s.client)
		}
	}
	err := m.open(r)
	if err != nil {
		for _, c := range stopped {
			c.Send(RoomMessage{Type: "room"})
		}
	}
	return err
}

// open mendaftarkan room beserta pemain yang sudah duduk. Latihan dan duel
// langsung dimulai.
func (m *Manager) open(r *Room) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m.opts.Recorder.RoomOpened(RoomRecord{ID: r.id, Code: r.code, Mode: r.mode, HostID: r.hostID, At: time.Now()})
	m.rooms[r.code] = r
	for _, s := range r.seats {
		if !s.bot {
			m.byPlayer[s.player.ID] = r
		}
	}
	if len(r.seats) > 1 {
		if err := r.startMatch(); err != nil {
			m.closeRoom(r)
			return err
		}
	}
	r.broadcast()
	return nil
}

// InRoom melaporkan apakah pemain sedang punya kursi di room mana pun.
func (m *Manager) InRoom(playerID int64) bool { return m.roomOf(playerID) != nil }

// Duel membuat room privat untuk a dan b saja, lalu langsung memulai
// pertandingannya. Keduanya harus sedang tidak di room lain.
func (m *Manager) Duel(a Player, ca Client, b Player, cb Client, cfg rules.Config) error {
	return m.duel(a, ca, cfg, func(r *Room) error {
		if m.byPlayer[b.ID] != nil {
			return ErrDuelBusy
		}
		r.addSeat(b, false, cb)
		return nil
	})
}

// duel mendudukkan a, lalu lawannya lewat rival yang dipanggil dengan
// Manager.mu dipegang.
func (m *Manager) duel(a Player, ca Client, cfg rules.Config, rival func(*Room) error) error {
	cfg.MinPlayers, cfg.MaxPlayers = 2, 2
	if err := cfg.Validate(); err != nil {
		return &Error{"bad_rules", "Aturan tidak bisa dipakai: " + err.Error()}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byPlayer[a.ID] != nil {
		return ErrDuelBusy
	}
	r, err := m.newRoom(a, ModePrivate, cfg)
	if err != nil {
		return err
	}
	r.addSeat(a, false, ca)
	if err := rival(r); err != nil {
		return err
	}
	return m.openFor(r)
}

// Join memasukkan pemain ke room lewat kode. ip dipakai untuk membatasi tebakan
// PIN.
func (m *Manager) Join(p Player, c Client, code, pin, ip string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return ErrUpdating
	}
	r := m.rooms[strings.ToUpper(strings.TrimSpace(code))]
	if r == nil || r.mode == ModePractice {
		return ErrRoomNotFound
	}
	if cur := m.byPlayer[p.ID]; cur != nil && cur != r {
		return ErrInRoom
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, s := r.seatOf(p.ID); s != nil {
		// Kembali ke kursi sendiri, termasuk setelah sempat menekan keluar.
		m.unwatch(p.ID, r, c)
		s.left, s.client = false, c
		m.byPlayer[p.ID] = r
		r.connectionChanged(s)
		return nil
	}
	if r.kicked[p.ID] {
		return ErrKicked
	}
	if r.permanent != nil && r.status == StatusFinished {
		return ErrRoomResult
	}
	if r.status != StatusLobby {
		return ErrRoomPlaying
	}
	if len(r.seats) >= r.rules.MaxPlayers {
		return ErrRoomFull
	}
	if err := r.admit(p, pin, ip); err != nil {
		return err
	}
	m.unwatch(p.ID, r, c)
	if r.permanent != nil && r.humans() == 0 {
		// Baru sekarang room permanen dicatat, atas nama orang pertama yang duduk.
		m.opts.Recorder.RoomOpened(RoomRecord{ID: r.id, Code: r.code, Mode: r.mode, HostID: p.ID, At: time.Now()})
	}
	r.addSeat(p, false, c)
	r.emptySince = time.Time{}
	m.byPlayer[p.ID] = r
	r.readyChanged()
	r.broadcast()
	return nil
}

// Keadaan room di daftar publik.
const (
	ListingOpen    = "open"
	ListingFull    = "full"
	ListingPlaying = "playing"
)

// Listing adalah satu baris daftar room publik. Isinya sengaja sedikit, karena
// semua orang bisa membacanya.
type Listing struct {
	Code    string `json:"code"`
	Name    string `json:"name,omitempty"` // kosong berarti memakai nama pembuatnya
	Host    Player `json:"host"`
	Players int    `json:"players"` // termasuk bot
	Max     int    `json:"max"`
	Packs   int    `json:"packs"`
	State   string `json:"state"`
	CanJoin bool   `json:"can_join"`
	// CanWatch berarti room ini boleh ditonton.
	CanWatch bool `json:"can_watch"`
	Locked   bool `json:"locked"` // PIN akan diminta
	// Permanent berarti room ini selalu ada dan tidak punya pemilik.
	Permanent bool `json:"permanent,omitempty"`
	// Computers berarti sebagian pemainnya komputer yang tidak ditandai.
	Computers bool `json:"computers,omitempty"`
}

// PublicRooms mendaftar semua room publik untuk p, yang paling baru dibuat lebih
// dulu. Room permanen selalu ada di bawahnya, juga saat kosong. Room lain yang
// tanpa pemain tersambung dan room yang pernah mengeluarkan p tidak ditampilkan.
func (m *Manager) PublicRooms(p Player) []Listing {
	m.mu.Lock()
	defer m.mu.Unlock()
	fixed := []Listing{}
	type dated struct {
		Listing
		at time.Time
	}
	made := []dated{}
	for _, x := range m.opts.Permanent {
		r := m.rooms[x.Code]
		if r == nil {
			continue // server sedang berhenti
		}
		r.mu.Lock()
		l, _ := r.listing(p)
		r.mu.Unlock()
		fixed = append(fixed, l)
	}
	for _, r := range m.rooms {
		if r.mode != ModePublic || r.permanent != nil { // mode tidak pernah berubah
			continue
		}
		r.mu.Lock()
		if l, ok := r.listing(p); ok {
			made = append(made, dated{l, r.createdAt})
		}
		r.mu.Unlock()
	}
	slices.SortFunc(made, func(a, b dated) int {
		return cmp.Or(b.at.Compare(a.at), cmp.Compare(a.Code, b.Code))
	})
	out := make([]Listing, 0, len(made)+len(fixed))
	for _, x := range made {
		out = append(out, x.Listing)
	}
	return append(out, fixed...)
}

func (r *Room) listing(p Player) (Listing, bool) {
	if r.kicked[p.ID] || r.online() == 0 && r.permanent == nil {
		return Listing{}, false
	}
	l := Listing{Code: r.code, Name: r.name, Max: r.rules.MaxPlayers, Packs: r.rules.Packs, State: ListingOpen, Permanent: r.permanent != nil, Computers: r.permanent != nil && r.permanent.Computers}
	for _, s := range r.seats {
		if !s.left || r.status == StatusPlaying { // kursi yang ditinggal dimainkan bot
			l.Players++
		}
	}
	if _, host := r.seatOf(r.hostID); host != nil {
		l.Host = host.player
	}
	switch {
	case r.status != StatusLobby:
		l.State = ListingPlaying
	case len(r.seats) >= r.rules.MaxPlayers:
		l.State = ListingFull
	}
	_, mine := r.seatOf(p.ID) // yang sempat keluar boleh kembali ke kursinya
	l.CanJoin = l.State == ListingOpen || mine != nil
	l.CanWatch = r.watchable() && mine == nil
	l.Locked = r.pin != "" && mine == nil
	return l, true
}

// Leave mengeluarkan pemain atau penonton. Di tengah pertandingan kursinya diteruskan bot
// supaya yang lain bisa menyelesaikan permainan.
func (m *Manager) Leave(p Player) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byPlayer[p.ID]
	if r == nil && m.watching[p.ID] != nil {
		m.unwatch(p.ID, nil, nil)
		return nil
	}
	if r == nil {
		return m.notInRoom()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i, s := r.seatOf(p.ID)
	c := s.client
	m.detach(r, i)
	if c != nil {
		c.Send(RoomMessage{Type: "room"})
	}
	return nil
}

// detach melepas kursi i dari room, dengan kedua kunci dipegang.
func (m *Manager) detach(r *Room, i int) {
	s := r.seats[i]
	delete(m.byPlayer, s.player.ID)
	s.client = nil
	if r.status == StatusLobby {
		r.removeSeat(i)
	} else {
		s.left, s.placed = true, r.game.Over() || r.game.Places()[i] > 0
		if r.vote != nil && r.vote.by == s {
			r.cancelVote()
		}
	}
	r.passHost()
	if r.humans() == 0 {
		m.closeRoom(r)
		return
	}
	r.connectionChanged(s)
}

// Kick mengosongkan kursi di lobi: bot atau pemain lain.
func (m *Manager) Kick(p Player, seatID int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byPlayer[p.ID]
	if r == nil {
		return m.notInRoom()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.permanent != nil {
		return ErrNoOwner
	}
	if r.hostID != p.ID {
		return ErrNotHost
	}
	if r.status != StatusLobby {
		return ErrNotLobby
	}
	for i, s := range r.seats {
		if s.id != seatID || (!s.bot && s.player.ID == p.ID) {
			continue
		}
		if s.bot {
			r.removeSeat(i)
			r.broadcast()
			return nil
		}
		if r.mode == ModePublic {
			if r.kicked == nil {
				r.kicked = map[int64]bool{}
			}
			r.kicked[s.player.ID] = true
		}
		c := s.client
		m.detach(r, i)
		if c != nil {
			c.Send(RoomMessage{Type: "room", Reason: "Kamu dikeluarkan dari room."})
		}
		return nil
	}
	return ErrBadSeat
}

// asHost menjalankan f untuk pembuat room, lalu mengirim keadaan baru.
func (m *Manager) asHost(p Player, f func(*Room) error) error {
	return m.inRoom(p, func(r *Room, _ int) error {
		if r.permanent != nil {
			return ErrNoOwner
		}
		if r.hostID != p.ID {
			return ErrNotHost
		}
		if err := f(r); err != nil {
			return err
		}
		r.broadcast()
		return nil
	})
}

// notInRoom dipanggil dengan Manager.mu dipegang.
func (m *Manager) notInRoom() error {
	if m.stopped {
		return ErrUpdating
	}
	return ErrNotInRoom
}

func (m *Manager) inRoom(p Player, f func(r *Room, seat int) error) error {
	r := m.roomOf(p.ID)
	if r == nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.notInRoom()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i, s := r.seatOf(p.ID)
	if r.closed || s == nil || s.left {
		return ErrNotInRoom
	}
	return f(r, i)
}

func (m *Manager) AddBot(p Player) error { return m.asHost(p, (*Room).addBot) }

// SetRules mengganti aturan room di lobi.
func (m *Manager) SetRules(p Player, cfg rules.Config) error {
	return m.asHost(p, func(r *Room) error {
		if r.status != StatusLobby {
			return ErrNotLobby
		}
		if err := cfg.Validate(); err != nil {
			return &Error{"bad_rules", "Aturan tidak bisa dipakai: " + err.Error()}
		}
		if len(r.seats) > cfg.MaxPlayers {
			return &Error{"too_many_players", "Pemain di room sudah melebihi batas aturan itu."}
		}
		r.rules = cfg
		if !r.watchable() {
			r.dropWatchers("Pembuat room mematikan fitur menonton.")
		}
		return nil
	})
}

// Start memulai pertandingan dari lobi.
func (m *Manager) Start(p Player) error {
	return m.asHost(p, func(r *Room) error {
		if r.status != StatusLobby {
			return ErrNotLobby
		}
		return r.startMatch()
	})
}

// BackToLobby membawa room yang sudah selesai kembali ke lobi.
func (m *Manager) BackToLobby(p Player) error {
	return m.asHost(p, func(r *Room) error {
		if r.status != StatusFinished {
			return ErrNotFinished
		}
		r.toLobby()
		return nil
	})
}

// Rematch mencatat persetujuan main lagi, dan memulai begitu semua setuju.
func (m *Manager) Rematch(p Player) error {
	if r := m.roomOf(p.ID); r != nil && r.permanent != nil {
		return m.Ready(p, true)
	}
	return m.inRoom(p, func(r *Room, i int) error {
		if r.status != StatusFinished {
			return ErrNotFinished
		}
		r.seats[i].wantsNext = true
		if err := r.tryNextMatch(); err != nil {
			r.seats[i].wantsNext = false
			return err
		}
		r.broadcast()
		return nil
	})
}

// Turn menandai langkah yang dimaksud pemain. Langkah dengan Seq lama ditolak,
// sehingga ketukan ganda atau pesan terlambat tidak pernah dihitung dua kali.
type Turn struct {
	Match int `json:"match"`
	Seq   int `json:"seq"`
}

func (m *Manager) move(p Player, t Turn, f func(g *rules.Game, seat int) error) error {
	return m.inRoom(p, func(r *Room, i int) error {
		if r.status != StatusPlaying {
			return ErrNotPlaying
		}
		if r.dealing {
			return ErrDealing
		}
		if r.vote != nil {
			return ErrVoting
		}
		if t.Match != r.matchNo || t.Seq != r.game.Seq() {
			return ErrStale
		}
		if err := f(r.game, i); err != nil {
			return err
		}
		r.afterMove()
		r.broadcast()
		return nil
	})
}

func (m *Manager) Play(p Player, t Turn, cards []rules.Card) error {
	return m.move(p, t, func(g *rules.Game, seat int) error { return g.Play(seat, cards) })
}

func (m *Manager) Pass(p Player, t Turn) error { return m.move(p, t, (*rules.Game).Pass) }

func (m *Manager) Declare(p Player, t Turn) error { return m.move(p, t, (*rules.Game).Declare) }

// Draw menarik kartu sisa. Yang memilih kartunya server.
func (m *Manager) Draw(p Player, t Turn) error { return m.move(p, t, (*rules.Game).Draw) }

// Dealt menandai animasi pembagian kartu pertandingan match sudah selesai atau
// dilewati di layar p. Permainan mulai begitu semua layar siap.
func (m *Manager) Dealt(p Player, match int) error {
	return m.inRoom(p, func(r *Room, i int) error {
		if r.dealing && match == r.matchNo && r.seats[i].watching {
			r.dealSeen(r.seats[i])
			r.broadcast()
		}
		return nil
	})
}

// Check memeriksa pilihan kartu tanpa memainkannya.
func (m *Manager) Check(p Player, cards []rules.Card) (combo rules.Combo, err error) {
	err = m.inRoom(p, func(r *Room, i int) error {
		if r.status != StatusPlaying {
			return ErrNotPlaying
		}
		combo, err = r.game.Check(i, cards)
		return err
	})
	return combo, err
}

// Hint menyarankan langkah untuk pemain yang sedang mendapat giliran.
func (m *Manager) Hint(p Player) (d bot.Decision, err error) {
	err = m.inRoom(p, func(r *Room, i int) error {
		if r.status != StatusPlaying {
			return ErrNotPlaying
		}
		if r.game.Turn() != i {
			return rules.ErrNotTurn
		}
		d = bot.Choose(bot.ViewOf(r.game))
		return nil
	})
	return d, err
}

// Rename memperbarui nama dan avatar di lobi yang sedang diikuti.
func (m *Manager) Rename(p Player) {
	m.inRoom(p, func(r *Room, i int) error {
		if r.status == StatusLobby {
			r.seats[i].player = p
			r.broadcast()
		}
		return nil
	})
}
