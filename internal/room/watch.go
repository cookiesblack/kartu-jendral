package room

import "strings"

// Berkas ini mengurus penonton room publik. Penonton tidak punya kursi: ia hanya
// menerima view(watcherSeat), yang tidak memuat kartu siapa pun, dan semua
// perintah permainan menolaknya karena ia tidak tercatat di byPlayer.

const (
	watcherSeat = -1
	maxWatchers = 20 // per room
)

var (
	ErrNotWatchable = &Error{"not_watchable", "Room ini tidak bisa ditonton."}
	ErrWatchFull    = &Error{"watch_full", "Penontonnya sudah penuh. Coba lagi nanti."}
)

// watchable melaporkan apakah room ini boleh ditonton sekarang.
func (r *Room) watchable() bool { return r.mode == ModePublic && r.rules.Watchable }

// Watch menonton room publik lewat kode, dan mulai menerima keadaan mejanya.
// Pemain yang masih punya kursi di sana dikembalikan ke kursinya.
func (m *Manager) Watch(p Player, c Client, code, pin, ip string) error {
	m.mu.Lock()
	r := m.rooms[strings.ToUpper(strings.TrimSpace(code))]
	if r != nil {
		r.mu.Lock()
		_, s := r.seatOf(p.ID)
		r.mu.Unlock()
		if s != nil {
			m.mu.Unlock()
			return m.Join(p, c, code, pin, ip)
		}
	}
	defer m.mu.Unlock()
	switch {
	case m.stopped:
		return ErrUpdating
	case r == nil || r.mode == ModePractice:
		return ErrRoomNotFound
	case m.byPlayer[p.ID] != nil:
		return ErrInRoom
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.watchable() {
		return ErrNotWatchable
	}
	if r.kicked[p.ID] {
		return ErrKicked
	}
	old := r.watchers[p.ID]
	if old == nil {
		if err := r.admit(p, pin, ip); err != nil {
			return err
		}
		if len(r.watchers) >= maxWatchers {
			return ErrWatchFull
		}
	}
	if old != nil && old != c {
		old.Replaced()
		delete(r.watchers, p.ID)
	}
	m.unwatch(p.ID, r, c)
	if r.watchers == nil {
		r.watchers = map[int64]Client{}
	}
	r.watchers[p.ID], m.watching[p.ID] = c, r
	r.broadcast()
	return nil
}

// unwatch menghentikan p menonton, di room mana pun. Dipanggil dengan Manager.mu
// dipegang. held adalah room yang kuncinya sudah dipegang pemanggil, kalau ada;
// pemanggil itu sendiri yang mengirim keadaan barunya. Tab yang menonton diberi
// tahu, kecuali kalau tab itu c, yang sebentar lagi menerima keadaan lain.
func (m *Manager) unwatch(id int64, held *Room, c Client) {
	r := m.watching[id]
	if r == nil {
		return
	}
	delete(m.watching, id)
	if r != held {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	old := r.watchers[id]
	if old == nil {
		return // sudah dikeluarkan dropWatchers
	}
	delete(r.watchers, id)
	if old != c {
		old.Send(RoomMessage{Type: "room"})
	}
	if r != held {
		r.broadcast()
	}
}

// watcherGone melepas penonton yang sambungannya terputus.
func (m *Manager) watcherGone(id int64, c Client) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.watching[id]
	if r == nil {
		return
	}
	r.mu.Lock()
	same := r.watchers[id] == c
	r.mu.Unlock()
	if same {
		m.unwatch(id, nil, c)
	}
}

// dropWatchers mengeluarkan semua penonton. Catatan di Manager.watching boleh
// tertinggal, karena yang menentukan adalah watchers.
func (r *Room) dropWatchers(reason string) {
	for _, c := range r.watchers {
		c.Send(RoomMessage{Type: "room", Reason: reason})
	}
	r.watchers = nil
}
