// Package duel mencatat siapa yang sedang online dan mengurus tantangan duel
// di antara mereka. Semuanya di memori: tantangan hilang kalau salah satu
// pihak terputus.
package duel

import (
	"cmp"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

// Arena adalah bagian room.Manager yang dibutuhkan duel.
type Arena interface {
	InRoom(playerID int64) bool
	// Start memulai pertandingan a lawan b, masing-masing di sambungannya.
	Start(a room.Player, ca room.Client, b room.Player, cb room.Client) error
	// StartComputer memulai pertandingan a lawan komputer b.
	StartComputer(a room.Player, ca room.Client, b room.Computer) error
}

// Keadaan seorang pemain di mata pemain lain.
const (
	Offline = "offline"
	Online  = "online" // bisa ditantang
	Busy    = "busy"   // sedang di dalam room
)

// Person adalah pemain seperti yang dilihat pemain lain.
type Person struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Status string `json:"status,omitempty"`
}

// Message adalah semua tantangan yang sedang menunggu bagi satu pemain,
// dikirim setiap kali berubah.
type Message struct {
	Type     string  `json:"type"` // selalu "duel"
	Incoming []Offer `json:"incoming"`
	Outgoing *Offer  `json:"outgoing"`
	Reason   string  `json:"reason,omitempty"` // kenapa sebuah tantangan berakhir
}

// Offer adalah satu tantangan. With adalah pihak lainnya.
type Offer struct {
	ID     int    `json:"id"`
	With   Person `json:"with"`
	LeftMS int64  `json:"left_ms"`
}

var (
	errSelf    = &room.Error{Code: "duel_self", Message: "Kamu tidak bisa menantang diri sendiri."}
	errInRoom  = &room.Error{Code: "already_in_room", Message: "Kamu masih di dalam room. Keluar dulu dari sana."}
	errWaiting = &room.Error{Code: "duel_waiting", Message: "Tantanganmu yang lain masih menunggu jawaban."}
	errGone    = &room.Error{Code: "duel_gone", Message: "Tantangan itu sudah tidak berlaku."}
	// ErrOffline dipakai juga untuk pemain yang tidak ada.
	ErrOffline = &room.Error{Code: "duel_offline", Message: "Pemain itu sedang offline."}
)

type presence struct {
	player  room.Player
	clients map[room.Client]bool // satu per tab atau perangkat
	// computer diisi kalau ini komputer, yang tetap di daftar sampai until.
	computer *room.Computer
	until    time.Time
}

type challenge struct {
	id       int
	from, to room.Player
	client   room.Client // sambungan penantang, tempat duelnya nanti dibuka
	deadline time.Time
	timer    *time.Timer
}

// Hub memegang pemain yang online dan tantangannya.
//
// Urutan kunci: Hub.mu dulu, baru kunci Arena. Arena tidak pernah memanggil Hub.
type Hub struct {
	arena    Arena
	timeout  time.Duration // berapa lama tantangan menunggu jawaban
	cooldown time.Duration // jeda sebelum menantang orang yang sama lagi

	mu         sync.Mutex
	online     map[int64]*presence
	challenges []*challenge // urut waktu
	nextID     int
	retryAt    map[[2]int64]time.Time // penantang dan yang ditantang
	arrive     func() room.Computer   // nil kalau tanpa komputer, lihat Fill
	thinking   func() time.Duration   // lama komputer menjawab tantangan
}

func New(arena Arena, timeout, cooldown time.Duration) *Hub {
	return &Hub{arena: arena, timeout: timeout, cooldown: cooldown,
		online: map[int64]*presence{}, retryAt: map[[2]int64]time.Time{}}
}

// Join mencatat sambungan baru seorang pemain dan mengirim tantangan yang
// sedang menunggunya.
func (h *Hub) Join(p room.Player, c room.Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	o := h.online[p.ID]
	if o == nil {
		o = &presence{clients: map[room.Client]bool{}}
		h.online[p.ID] = o
	}
	o.player = p
	o.clients[c] = true
	c.Send(h.message(p.ID, ""))
}

// Leave melepas satu sambungan. Tantangan yang dikirim dari sambungan itu
// batal; tantangan yang masuk baru batal kalau pemainnya tidak punya
// sambungan lain.
func (h *Hub) Leave(p room.Player, c room.Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	o := h.online[p.ID]
	if o == nil || !o.clients[c] {
		return
	}
	delete(o.clients, c)
	gone := len(o.clients) == 0
	if gone {
		delete(h.online, p.ID)
	}
	for _, x := range slices.Clone(h.challenges) {
		switch {
		case x.client == c:
			h.end(x, "", fmt.Sprintf("Tantangan dari %s batal karena ia terputus.", x.from.Name))
		case gone && x.to.ID == p.ID:
			h.end(x, x.to.Name+" terputus.", "")
		}
	}
}

// Rename memperbarui nama dan avatar pemain yang sedang online.
func (h *Hub) Rename(p room.Player) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if o := h.online[p.ID]; o != nil {
		o.player = p
	}
}

// Status melaporkan apakah pemain bisa ditantang.
func (h *Hub) Status(id int64) string {
	h.mu.Lock()
	_, on := h.online[id]
	h.mu.Unlock()
	switch {
	case !on:
		return Offline
	case h.arena.InRoom(id):
		return Busy
	}
	return Online
}

// Ready mengembalikan paling banyak limit pemain selain id yang bisa ditantang,
// dan apakah masih ada yang lain. Orang selalu di atas komputer, dan di
// dalam tiap kelompok urutannya acak menurut seed: seed yang sama
// selalu memberi urutan yang sama, jadi daftar yang disegarkan atau ditambah
// panjangnya tidak teracak ulang.
func (h *Hub) Ready(id int64, seed uint32, limit int) (list []Person, more bool) {
	type entry struct {
		computer int // 0 untuk orang
		key      uint64
		p        room.Player
	}
	h.mu.Lock()
	h.refill()
	all := make([]entry, 0, len(h.online))
	for other, o := range h.online {
		if other != id {
			e := entry{key: rand.NewPCG(uint64(seed), uint64(other)).Uint64(), p: o.player}
			if o.computer != nil {
				e.computer = 1
			}
			all = append(all, e)
		}
	}
	h.mu.Unlock()
	slices.SortFunc(all, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.computer, b.computer), cmp.Compare(a.key, b.key), cmp.Compare(a.p.ID, b.p.ID))
	})
	list = []Person{}
	for _, e := range all {
		if h.arena.InRoom(e.p.ID) {
			continue
		}
		if len(list) == limit {
			return list, true
		}
		who := PersonOf(e.p)
		who.Status = Online
		list = append(list, who)
	}
	return list, false
}

// Send mengirim pesan ke semua sambungan pemain, kalau ia online.
func (h *Hub) Send(id int64, msg any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.send(id, msg)
}

func (h *Hub) send(id int64, msg any) {
	if o := h.online[id]; o != nil {
		for c := range o.clients {
			c.Send(msg)
		}
	}
}

// Challenge menantang pemain to. Kalau to ternyata sudah lebih dulu menantang,
// duelnya langsung dimulai.
func (h *Hub) Challenge(p room.Player, c room.Client, to int64) error {
	if p.ID == to {
		return errSelf
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	rival := h.online[to]
	switch {
	case h.arena.InRoom(p.ID):
		return errInRoom
	case rival == nil:
		return ErrOffline
	case h.arena.InRoom(to):
		return &room.Error{Code: "duel_busy", Message: rival.player.Name + " sedang di dalam room."}
	}
	for _, x := range h.challenges {
		if x.from.ID == to && x.to.ID == p.ID {
			return h.start(x, p, c)
		}
	}
	for _, x := range h.challenges {
		if x.from.ID == p.ID {
			return errWaiting
		}
	}
	now := time.Now()
	maps.DeleteFunc(h.retryAt, func(_ [2]int64, at time.Time) bool { return at.Before(now) })
	if at, wait := h.retryAt[[2]int64{p.ID, to}]; wait {
		return &room.Error{Code: "duel_wait", Message: fmt.Sprintf("Tunggu %d detik sebelum menantang %s lagi.",
			int(at.Sub(now).Seconds())+1, rival.player.Name)}
	}
	h.nextID++
	x := &challenge{id: h.nextID, from: p, to: rival.player, client: c, deadline: now.Add(h.timeout)}
	x.timer = time.AfterFunc(h.timeout, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.end(x, x.to.Name+" tidak menjawab.", "")
	})
	h.challenges = append(h.challenges, x)
	if rival.computer != nil {
		time.AfterFunc(h.thinking(), func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if slices.Contains(h.challenges, x) {
				h.start(x, rival.player, nil) // yang gagal sudah dikabarkan ke penantangnya
			}
		})
	}
	h.push(p.ID, "")
	h.push(to, "")
	return nil
}

// Answer menerima atau menolak tantangan yang masuk.
func (h *Hub) Answer(p room.Player, c room.Client, id int, accept bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, x := range h.challenges {
		if x.id != id || x.to.ID != p.ID {
			continue
		}
		if accept {
			return h.start(x, p, c)
		}
		h.end(x, x.to.Name+" menolak tantanganmu.", "")
		return nil
	}
	return errGone
}

// Cancel menarik tantangan yang dikirim p.
func (h *Hub) Cancel(p room.Player) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, x := range h.challenges {
		if x.from.ID == p.ID {
			h.end(x, "", x.from.Name+" membatalkan tantangannya.")
			return
		}
	}
}

// Entered dipanggil sesudah p masuk ke room lain. Semua tantangannya gugur.
func (h *Hub) Entered(p room.Player) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clear(p.ID)
}

// clear menggugurkan semua tantangan dari dan untuk pemain.
func (h *Hub) clear(id int64) {
	for _, x := range slices.Clone(h.challenges) {
		switch {
		case x.from.ID == id:
			h.end(x, "", x.from.Name+" sudah mulai main.")
		case x.to.ID == id:
			h.end(x, x.to.Name+" sudah mulai main dengan orang lain.", "")
		}
	}
}

// start memulai duel dari tantangan x yang diterima by di sambungan c.
func (h *Hub) start(x *challenge, by room.Player, c room.Client) error {
	var err error
	rival := h.online[by.ID]
	if rival != nil && rival.computer != nil {
		err = h.arena.StartComputer(x.from, x.client, *rival.computer)
	} else {
		err = h.arena.Start(x.from, x.client, by, c)
	}
	if err != nil {
		h.end(x, "Duel tidak jadi dimulai.", "")
		return err
	}
	h.end(x, "", "")
	delete(h.retryAt, [2]int64{x.from.ID, x.to.ID}) // selesai duel boleh langsung menantang lagi
	h.clear(x.from.ID)
	h.clear(by.ID)
	if rival != nil && rival.computer != nil {
		delete(h.online, by.ID) // penggantinya datang lewat refill
	}
	return nil
}

// end menghapus tantangan dan memberi tahu kedua pihak. Tidak apa-apa kalau
// tantangannya sudah berakhir.
func (h *Hub) end(x *challenge, toChallenger, toRival string) {
	i := slices.Index(h.challenges, x)
	if i < 0 {
		return
	}
	h.challenges = slices.Delete(h.challenges, i, i+1)
	x.timer.Stop()
	h.retryAt[[2]int64{x.from.ID, x.to.ID}] = time.Now().Add(h.cooldown)
	h.push(x.from.ID, toChallenger)
	h.push(x.to.ID, toRival)
}

func (h *Hub) push(id int64, reason string) { h.send(id, h.message(id, reason)) }

func (h *Hub) message(id int64, reason string) Message {
	m := Message{Type: "duel", Incoming: []Offer{}, Reason: reason}
	for _, x := range h.challenges {
		left := max(1, time.Until(x.deadline).Milliseconds())
		if x.to.ID == id {
			m.Incoming = append(m.Incoming, Offer{ID: x.id, With: PersonOf(x.from), LeftMS: left})
		}
		if x.from.ID == id {
			m.Outgoing = &Offer{ID: x.id, With: PersonOf(x.to), LeftMS: left}
		}
	}
	return m
}

// PersonOf menyusun data pemain untuk pemain lain, tanpa keadaan online.
func PersonOf(p room.Player) Person {
	return Person{Code: p.Code(), Name: p.Name, Avatar: p.Avatar}
}
