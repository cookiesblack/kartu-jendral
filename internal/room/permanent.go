package room

import (
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Berkas ini mengurus room permanen: room publik yang selalu ada dan tidak
// punya pemilik. Permainannya mulai sendiri begitu semua yang duduk menekan
// Siap (seat.wantsNext).
//
// Yang permanen hanya kode, nama, dan aturannya. Begitu orang terakhir pergi,
// Room lama ditutup dan diganti Room baru yang kosong, jadi kursi, skor, dan
// catatannya selalu mulai dari awal. Room kosong tidak punya baris di database.
// Yang ada komputernya dianggap kosong selama belum ada orang yang duduk.

// Permanent adalah satu room permanen. Kodenya memuat huruf O, yang tidak
// pernah dipakai newCode, jadi tidak bisa sama dengan room buatan pemain.
type Permanent struct {
	Code, Name string
	Rules      rules.Config
	// Computers berarti selalu ada 2 atau 3 komputer yang duduk di sana.
	Computers bool
}

// DefaultPermanent adalah room permanen game ini, memakai aturan bawaan cfg.
func DefaultPermanent(cfg rules.Config) []Permanent {
	cfg.MaxPlayers, cfg.Watchable = rules.HardMaxPlayers, true
	return []Permanent{
		{Code: "BREBO", Name: "Room Brenebon", Rules: cfg},
		{Code: "GORAK", Name: "Room Goraka", Rules: cfg},
		{Code: "ROPAN", Name: "Room Panada", Rules: cfg, Computers: true},
	}
}

// fullIdle kali ReadyTime adalah waktu diam di lobi yang penuh sebelum kursinya
// dilepas, walaupun belum ada yang siap.
const fullIdle = 5

var (
	ErrNoOwner    = &Error{"no_owner", "Room ini tidak punya pemilik, jadi aturan dan pemainnya tidak bisa diubah."}
	ErrNoReady    = &Error{"no_ready", "Di room ini permainan dimulai oleh pembuat room."}
	ErrRoomResult = &Error{"room_result", "Permainan di room ini baru selesai. Coba lagi beberapa detik lagi."}
)

// emptyPermanent membuat room p tanpa orang. old adalah kursi room yang
// digantikannya, kalau ada.
func (m *Manager) emptyPermanent(p *Permanent, old []*seat) *Room {
	r := &Room{
		opts: &m.opts, id: newID(), code: p.Code, name: p.Name, mode: ModePublic,
		rules: p.Rules, status: StatusLobby, permanent: p,
	}
	r.seatResidents(old)
	return r
}

// permanentOf mencari room permanen dengan kode itu.
func (m *Manager) permanentOf(code string) *Permanent {
	for i := range m.opts.Permanent {
		if m.opts.Permanent[i].Code == code {
			return &m.opts.Permanent[i]
		}
	}
	return nil
}

// reopen mengganti room permanen yang baru ditutup dengan yang kosong.
// Penontonnya tetap menonton. Dipanggil closeRoom dengan kedua kunci dipegang.
func (m *Manager) reopen(old *Room) {
	r := m.emptyPermanent(old.permanent, old.seats)
	r.watchers, old.watchers = old.watchers, nil
	for id := range r.watchers {
		m.watching[id] = r
	}
	m.rooms[r.code] = r
	r.broadcast()
	r.dirty = false
}

// Ready menandai pemain siap main di room permanen, atau membatalkannya.
func (m *Manager) Ready(p Player, ready bool) error {
	return m.inRoom(p, func(r *Room, i int) error {
		switch {
		case r.permanent == nil:
			return ErrNoReady
		case r.status == StatusPlaying:
			return ErrNotLobby
		}
		s := r.seats[i]
		if s.wantsNext != ready {
			s.wantsNext, s.idleSince = ready, time.Now()
			r.readyChanged()
		}
		r.broadcast()
		return nil
	})
}

// toLobby membawa room yang selesai kembali ke lobi. Di room permanen, yang
// sudah menekan Siap tetap siap.
func (r *Room) toLobby() {
	r.dropLeftSeats()
	r.stopDealing()
	r.status, r.game = StatusLobby, nil
	for _, s := range r.seats {
		s.wantsNext = s.wantsNext && r.permanent != nil
		s.idleSince = time.Now()
	}
	if r.permanent != nil {
		r.rules = r.permanent.Rules
	}
}

// readyChanged dipanggil setiap kali pemain room permanen datang, pergi, atau
// mengubah kesiapannya. Hitungan yang sedang berjalan selalu diulang.
func (r *Room) readyChanged() {
	r.stopCountdown()
	if r.permanent == nil || r.status == StatusPlaying || r.closed {
		return
	}
	// people: orang yang siap. here: orang yang belum siap, tapi tersambung.
	ready, waiting, people, here := 0, 0, 0, 0
	for _, s := range r.seats {
		switch {
		case s.left:
		case s.bot && s.wantsNext:
			ready++
		case s.bot:
			waiting++
		case s.client == nil:
			s.wantsNext = false
			waiting++
		case s.wantsNext:
			ready++
			people++
		default:
			waiting++
			here++
		}
	}
	if r.status == StatusFinished {
		if people == 0 || here > 0 || r.returning {
			return
		}
		r.toLobby()
	}
	r.residentsReady()
	// Yang siap sudah bisa main tanpa yang belum, atau tinggal menunggu satu orang.
	late := people > 0 && waiting > 0 && (ready >= r.rules.MinPlayers || waiting == 1)
	for _, s := range r.seats {
		if !late || s.wantsNext || s.bot {
			s.lateSince = time.Time{}
		} else if s.lateSince.IsZero() {
			s.lateSince = time.Now()
		}
	}
	if people == 0 || waiting > 0 || ready < r.rules.MinPlayers {
		return
	}
	r.startAt = time.Now().Add(r.opts.Countdown)
	at := r.startAt
	r.countdown = time.AfterFunc(r.opts.Countdown, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.closed || r.startAt != at {
			return // sudah dibatalkan
		}
		r.stopCountdown()
		if err := r.startMatch(); err != nil {
			r.opts.Log("permainan di room permanen gagal mulai", "room", r.code, "error", err)
			for _, s := range r.seats {
				s.wantsNext = false
			}
		}
		r.broadcast()
	})
}

func (r *Room) stopCountdown() {
	if r.countdown != nil {
		r.countdown.Stop()
	}
	r.startAt = time.Time{}
}

// sweepPermanent menjaga room permanen tidak macet: hasil permainan ditutup
// sendiri, dan yang tidak menekan Siap berpindah jadi penonton. Dipanggil dengan
// kedua kunci dipegang.
func (m *Manager) sweepPermanent(r *Room) {
	if r.permanent.Computers {
		r.changeResidents()
	}
	if r.status == StatusFinished {
		if r.returning || time.Since(r.finishedAt) < m.opts.ResultTime {
			return
		}
		r.toLobby()
		r.readyChanged()
		r.broadcast()
	}
	for i := len(r.seats) - 1; i >= 0; i-- {
		s := r.seats[i]
		late := !s.lateSince.IsZero() && time.Since(s.lateSince) >= m.opts.ReadyTime
		full := len(r.seats) >= r.rules.MaxPlayers && !s.wantsNext && time.Since(s.idleSince) >= fullIdle*m.opts.ReadyTime
		if s.client == nil || !late && !full {
			continue // yang terputus diurus sweepRoom
		}
		m.unseat(r, i)
		if r.closed {
			return
		}
	}
}

// unseat memindahkan pemain dari kursi i ke deretan penonton.
func (m *Manager) unseat(r *Room, i int) {
	s := r.seats[i]
	c := s.client
	if r.watchers == nil {
		r.watchers = map[int64]Client{}
	}
	// Didaftarkan dulu, supaya tetap menonton kalau room-nya jadi kosong.
	r.watchers[s.player.ID], m.watching[s.player.ID] = c, r
	m.detach(r, i)
	now := m.watching[s.player.ID]
	c.Send(RoomMessage{Type: "room", Room: now.view(watcherSeat), Reason: "Kamu belum menekan Siap, jadi sekarang menonton. Kamu bisa duduk lagi kapan saja."})
}

// left menghitung sisa waktu, paling sedikit 1 selama masih ditunggu.
func left(until time.Time) int64 {
	if until.IsZero() {
		return 0
	}
	return max(1, time.Until(until).Milliseconds())
}
