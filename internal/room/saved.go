package room

import (
	"crypto/aes"
	"crypto/cipher"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/bot"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Berkas ini menyimpan room supaya tetap ada sesudah server dinyalakan ulang.
// Isinya memuat kartu semua pemain, jadi tidak boleh masuk log.

// savedVersion naik kalau bentuk savedRoom berubah sampai versi lama tidak bisa
// dibaca lagi. Isian baru cukup diberi nilai bawaan.
const savedVersion = 1

// SavedRoom adalah satu room yang disimpan.
type SavedRoom struct {
	ID    string
	State []byte
}

// Kept menyebut room dan pertandingan yang diteruskan sesudah server menyala.
type Kept struct{ Rooms, Matches []string }

type savedSeat struct {
	ID        int       `json:"id"`
	PlayerID  int64     `json:"player_id,omitempty"`
	Name      string    `json:"name"`
	Avatar    string    `json:"avatar"`
	Member    bool      `json:"member,omitempty"`
	Bot       bool      `json:"bot,omitempty"`
	Left      bool      `json:"left,omitempty"`
	Placed    bool      `json:"placed,omitempty"`
	WantsNext bool      `json:"wants_next,omitempty"`
	ProposeAt time.Time `json:"propose_at,omitzero"`
	Level     bot.Level `json:"level,omitempty"` // komputer bernama orang
}

type savedRoom struct {
	Version    int             `json:"version"`
	Code       string          `json:"code"`
	Mode       string          `json:"mode"`
	Name       string          `json:"name,omitempty"`
	CreatedAt  time.Time       `json:"created_at,omitzero"`
	PIN        []byte          `json:"pin,omitempty"` // disandikan, lihat sealPIN
	HostID     int64           `json:"host_id"`
	Rules      json.RawMessage `json:"rules"`
	Level      bot.Level       `json:"level,omitempty"`
	Status     string          `json:"status"`
	Seats      []savedSeat     `json:"seats"`
	NextSeatID int             `json:"next_seat_id"`
	Kicked     []int64         `json:"kicked,omitempty"`

	GameVersion int             `json:"game_version,omitempty"`
	Game        json.RawMessage `json:"game,omitempty"`
	MatchID     string          `json:"match_id,omitempty"`
	MatchNo     int             `json:"match_no"`
	StartedAt   time.Time       `json:"started_at,omitzero"`
	Dealer      int             `json:"dealer"`
	DealFirst   int             `json:"deal_first"`
	Scores      map[int64]int   `json:"scores,omitempty"`
	PrevRanks   []int           `json:"prev_ranks,omitempty"`
	PrevSeats   []savedSeat     `json:"prev_seats,omitempty"`
}

func (s *seat) saved() savedSeat {
	return savedSeat{s.id, s.player.ID, s.player.Name, s.player.Avatar, s.player.Member, s.bot, s.left, s.placed, s.wantsNext, s.proposeAt, s.level}
}

func (s savedSeat) seat() *seat {
	return &seat{
		id: s.ID, player: Player{ID: s.PlayerID, Name: s.Name, Avatar: s.Avatar, Member: s.Member},
		bot: s.Bot, left: s.Left, placed: s.Placed, wantsNext: s.WantsNext, proposeAt: s.ProposeAt, level: s.Level,
	}
}

func (r *Room) snapshot() ([]byte, error) {
	cfg, err := json.Marshal(r.rules)
	if err != nil {
		return nil, err
	}
	s := savedRoom{
		Version: savedVersion, Code: r.code, Mode: r.mode, Name: r.name, CreatedAt: r.createdAt, PIN: sealPIN(r.opts.Secret, r.id, r.pin),
		HostID: r.hostID, Rules: cfg, Level: r.level, Status: r.status, NextSeatID: r.nextSeatID,
		MatchNo: r.matchNo, Dealer: r.dealer, Scores: r.scores, PrevRanks: r.prevRanks,
	}
	for _, x := range r.seats {
		s.Seats = append(s.Seats, x.saved())
	}
	for _, x := range r.prevSeats {
		s.PrevSeats = append(s.PrevSeats, x.saved())
	}
	for id := range r.kicked {
		s.Kicked = append(s.Kicked, id)
	}
	if r.game != nil {
		s.GameVersion, s.MatchID, s.StartedAt, s.DealFirst = rules.SavedVersion, r.matchID, r.startedAt, r.dealFirst
		if s.Game, err = json.Marshal(r.game.Save()); err != nil {
			return nil, err
		}
	}
	return json.Marshal(s)
}

// save menyerahkan keadaan room ke Recorder. false berarti harus dicoba lagi.
func (r *Room) save() bool {
	if r.permanent != nil && r.humans() == 0 {
		r.dirty = false
		return true // room permanen yang kosong dibuat lagi dari pengaturan
	}
	b, err := r.snapshot()
	if err != nil {
		r.opts.Log("room tidak bisa disimpan", "room", r.code, "error", err)
		r.dirty = false
		return true
	}
	r.dirty = !r.opts.Recorder.RoomSaved(SavedRoom{r.id, b})
	return !r.dirty
}

// saver menyimpan room yang berubah setiap SaveEvery, supaya server yang mati
// mendadak hanya kehilangan beberapa detik terakhir.
func (m *Manager) saver() {
	tick := time.NewTicker(m.opts.SaveEvery)
	defer tick.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-tick.C:
		}
		m.mu.Lock()
		rooms := make([]*Room, 0, len(m.rooms))
		for _, r := range m.rooms {
			rooms = append(rooms, r)
		}
		m.mu.Unlock()
		for _, r := range rooms {
			r.mu.Lock()
			full := !r.closed && r.dirty && !r.save()
			r.mu.Unlock()
			if full {
				break // database sedang tertinggal, sisanya menyusul
			}
		}
	}
}

// Restore menghidupkan lagi room yang disimpan. Panggil sekali, sebelum pemain
// bisa tersambung. Room yang tidak terbaca dilewati, dan permainan yang tidak
// bisa diteruskan kembali ke lobi dengan pemain yang sama.
func (m *Manager) Restore(rows []SavedRoom) (kept Kept) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range rows {
		r, err := m.restore(row)
		if err != nil {
			m.opts.Log("room lama dilewati", "id", row.ID, "error", err)
			continue
		}
		m.rooms[r.code] = r
		for _, s := range r.seats {
			if s.human() {
				m.byPlayer[s.player.ID] = r
			}
		}
		kept.Rooms = append(kept.Rooms, r.id)
		if r.status == StatusPlaying {
			kept.Matches = append(kept.Matches, r.matchID)
		}
	}
	return kept
}

func (m *Manager) restore(row SavedRoom) (r *Room, err error) {
	defer func() {
		if recover() != nil { // isinya bisa memuat kartu, jadi tidak dicatat
			r, err = nil, errors.New("isinya rusak")
		}
	}()
	var s savedRoom
	if json.Unmarshal(row.State, &s) != nil {
		return nil, errors.New("isinya rusak")
	}
	if s.Version != savedVersion {
		return nil, fmt.Errorf("versi %d tidak dikenal", s.Version)
	}
	old, permanent := m.rooms[s.Code], m.permanentOf(s.Code)
	if permanent != nil && old != nil && old.humans() == 0 && s.Mode == ModePublic {
		old = nil // yang kosong digantikan
	}
	if len(s.Code) != 5 || old != nil || !slices.Contains([]string{ModePrivate, ModePublic, ModePractice}, s.Mode) ||
		!slices.Contains([]string{StatusLobby, StatusPlaying, StatusFinished}, s.Status) || len(s.Seats) > rules.HardMaxPlayers {
		return nil, errors.New("isinya tidak cocok")
	}
	now := time.Now()
	r = &Room{
		opts: &m.opts, id: row.ID, code: s.Code, mode: s.Mode, name: s.Name, createdAt: s.CreatedAt, hostID: s.HostID, level: s.Level,
		status: s.Status, nextSeatID: s.NextSeatID, matchNo: s.MatchNo, dealer: s.Dealer, scores: s.Scores, turnStarted: now, finishedAt: now, emptySince: now, dirty: true, permanent: permanent,
	}
	for _, x := range s.Seats {
		x := x.seat()
		x.idleSince, x.lateSince = now, time.Time{}
		if permanent != nil {
			x.wantsNext = false // semua menekan Siap lagi sesudah tersambung
		}
		x.goneSince = now.Add(m.opts.ReturnGrace) // waktu tunggu biasa baru dihitung sesudahnya
		if x.human() && (x.player.ID == 0 || m.byPlayer[x.player.ID] != nil) {
			return nil, errors.New("pemainnya sudah di room lain")
		}
		r.seats = append(r.seats, x)
	}
	if r.humans() == 0 {
		return nil, errors.New("tidak ada pemainnya")
	}
	for _, id := range s.Kicked {
		if r.kicked == nil {
			r.kicked = map[int64]bool{}
		}
		r.kicked[id] = true
	}

	// Pengaturan yang belum ada waktu room disimpan memakai bawaannya.
	r.rules = rules.DefaultConfig()
	badRules := json.Unmarshal(s.Rules, &r.rules)
	if badRules == nil {
		badRules = r.rules.Validate()
	}
	if badRules != nil {
		r.rules = rules.DefaultConfig()
		r.rules.MaxPlayers = max(r.rules.MaxPlayers, len(r.seats))
	}
	if permanent != nil {
		r.name = permanent.Name
		if r.status == StatusLobby {
			r.rules = permanent.Rules
		}
	}
	if len(s.PrevRanks) == len(s.PrevSeats) {
		r.prevRanks = s.PrevRanks
		for _, x := range s.PrevSeats {
			i := slices.IndexFunc(r.seats, func(y *seat) bool { return y.id == x.ID })
			if i >= 0 {
				r.prevSeats = append(r.prevSeats, r.seats[i])
			} else {
				r.prevSeats = append(r.prevSeats, x.seat())
			}
		}
	}

	if r.status != StatusLobby {
		if err := r.restoreGame(s, badRules); err != nil {
			m.opts.Log("permainan tidak bisa diteruskan, room kembali ke lobi", "room", r.code, "error", err)
			r.status, r.game = StatusLobby, nil
			r.dropLeftSeats()
			for _, x := range r.seats {
				x.wantsNext = false
			}
		}
	}
	r.passHost()
	if s.PIN != nil {
		if r.pin, err = openPIN(m.opts.Secret, r.id, s.PIN); err != nil {
			// Room tidak boleh terbuka hanya karena PIN-nya tidak terbaca.
			r.pin = randomPIN()
			m.opts.Log("PIN lama tidak terbaca, diganti PIN baru yang terlihat di lobi", "room", r.code)
		}
	}

	r.returning = true
	r.returnTimer = time.AfterFunc(m.opts.ReturnGrace, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.closed && r.returning {
			r.resume()
			r.broadcast()
		}
	})
	return r, nil
}

func (r *Room) restoreGame(s savedRoom, badRules error) error {
	if badRules != nil {
		return badRules
	}
	if s.GameVersion != rules.SavedVersion {
		return fmt.Errorf("versi permainan %d tidak dikenal", s.GameVersion)
	}
	var g rules.Saved
	if json.Unmarshal(s.Game, &g) != nil {
		return errors.New("isinya rusak")
	}
	if len(g.Hands) != len(r.seats) || g.Over != (r.status == StatusFinished) || s.MatchID == "" {
		return errors.New("tidak cocok dengan kursinya")
	}
	game, err := rules.Restore(r.rules, g)
	if err != nil {
		return err
	}
	r.game, r.matchID, r.startedAt, r.dealFirst = game, s.MatchID, s.StartedAt, s.DealFirst
	return nil
}

// allBack melaporkan apakah semua orang sudah tersambung lagi.
func (r *Room) allBack() bool {
	return !slices.ContainsFunc(r.seats, func(s *seat) bool { return s.human() && s.client == nil })
}

// resume menjalankan lagi waktu giliran dan komputer sesudah server menyala,
// begitu semua pemain kembali atau ReturnGrace habis.
func (r *Room) resume() {
	r.stopReturning()
	if r.status == StatusPlaying {
		r.turnStarted = time.Now()
		r.schedule()
	}
	if err := r.tryNextMatch(); err != nil {
		r.opts.Log("pertandingan ulang gagal", "room", r.code, "error", err)
	}
}

func (r *Room) stopReturning() {
	if r.returnTimer != nil {
		r.returnTimer.Stop()
	}
	r.returning = false
}

// PIN disandikan dengan kunci dari pengaturan server, supaya tidak terbaca dari
// isi database saja tapi masih bisa ditunjukkan ke pembuat room.

func pinCipher(secret []byte) cipher.AEAD {
	key := sha256.Sum256(append([]byte("jendral pin room\x00"), secret...))
	block, _ := aes.NewCipher(key[:])
	aead, _ := cipher.NewGCMWithRandomNonce(block)
	return aead
}

func sealPIN(secret []byte, id, pin string) []byte {
	if pin == "" {
		return nil
	}
	return pinCipher(secret).Seal(nil, nil, []byte(pin), []byte(id))
}

func openPIN(secret []byte, id string, sealed []byte) (string, error) {
	b, err := pinCipher(secret).Open(nil, nil, sealed, []byte(id))
	if err != nil {
		return "", err
	}
	return string(b), checkPIN(string(b))
}

func randomPIN() string {
	var b [6]byte
	crand.Read(b[:])
	for i := range b {
		b[i] = '0' + b[i]%10
	}
	return string(b[:])
}
