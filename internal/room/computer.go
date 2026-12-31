package room

import (
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/bot"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Berkas ini mengurus komputer yang bernama seperti orang: penghuni room
// permanen yang Computers-nya menyala, dan lawan duel dari daftar pemain aktif.
// Namanya tidak ditandai satu per satu, jadi tempat mereka muncul wajib
// memberi tahu bahwa sebagian pemainnya komputer (View.Computers,
// Listing.Computers, dan active.Computers di paket server).
//
// Di database mereka tercatat sebagai komputer biasa, jadi menang melawan
// mereka tidak masuk papan juara.

// Computer adalah satu komputer yang bernama seperti orang. ID-nya hanya untuk
// daftar pemain aktif, di dalam room selalu 0 seperti komputer lain.
type Computer struct {
	Player
	Level bot.Level
}

// Nomor yang dipakai Computer diambil dari ujung nomor yang punya kode, jauh di
// atas nomor pemain di database.
const computerIDs = 1000

// Avatars adalah avatar yang digambar di frontend.
var Avatars = []string{"tarsius", "yaki", "maleo", "anoa", "babirusa", "penyu"}

var givenNames = strings.Fields(`Michael Aldo Michan Kevin Rendy Steven Jessica Angel Christian Gabriel
	Vania Marcel Ricky Novi Yolanda Feby Glen Rivaldo Sharon Fandy Jeremy Cindy Randy Meylan Hendra Dewi
	Rizky Putri Agus Fitri Bayu Nanda Dimas Intan Yoga Ferdi Lia Tasya Andre Willy Monik Reza Gita Jojo
	Aurel Vicky Dede Icha Tian Ella Billy Nico Chika Raldy Stevi Olive`)

// ComputerNames adalah semua nama yang bisa dipakai Computer: nama orang, dan
// nama asal ketik seperti Gaaa atau TTTT.
func ComputerNames() []string {
	names := slices.Clone(givenNames)
	for _, c := range "BDGHJMNRTZ" {
		for _, v := range "aeiou" {
			names = append(names, string(c)+strings.Repeat(string(v), 3))
		}
	}
	for _, c := range "BDGMRTVZ" {
		names = append(names, strings.Repeat(string(c), 4))
	}
	return names
}

// computers membagikan nama. Nama yang pernah dipakai pemain sungguhan tidak
// dipakai, supaya tidak ada komputer yang menyamar jadi orang itu.
type computers struct {
	mu     sync.Mutex
	names  []string // yang masih boleh dipakai
	recent []string // yang baru saja dibagikan
	n      int64
}

const recentNames = 20 // lebih banyak dari komputer yang tampil bersamaan

func newComputers(taken []string) *computers {
	c := &computers{names: ComputerNames()}
	for _, name := range taken {
		c.reserve(name)
	}
	return c
}

func (c *computers) reserve(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.names = slices.DeleteFunc(c.names, func(x string) bool { return strings.EqualFold(x, name) })
}

func (c *computers) next() Computer {
	c.mu.Lock()
	defer c.mu.Unlock()
	free := slices.DeleteFunc(slices.Clone(c.names), func(x string) bool { return slices.Contains(c.recent, x) })
	name := ""
	if len(free) > 0 {
		// Dua pertiga nama orang, sisanya nama asal ketik.
		people := slices.DeleteFunc(slices.Clone(free), func(x string) bool { return !slices.Contains(givenNames, x) })
		if len(people) > 0 && rand.IntN(3) > 0 {
			free = people
		}
		name = free[rand.IntN(len(free))]
	} else { // semua nama sudah dipakai orang
		for range 6 {
			name += string(rune('A' + rand.IntN(26)))
		}
	}
	c.recent = append(c.recent, name)
	c.recent = c.recent[max(0, len(c.recent)-recentNames):]
	c.n++
	level := bot.Medium
	if rand.IntN(2) == 0 {
		level = bot.Hard
	}
	id := int64(playerCodeSpan - 1 - c.n%computerIDs)
	return Computer{Player{ID: id, Name: name, Avatar: Avatars[rand.IntN(len(Avatars))]}, level}
}

// NewComputer menyiapkan komputer dengan nama dan tingkat acak, sedang atau sulit.
func (m *Manager) NewComputer() Computer { return m.opts.computers.next() }

// ReserveName mencegah nama pemain sungguhan dipakai komputer berikutnya.
func (m *Manager) ReserveName(name string) { m.opts.computers.reserve(name) }

// unmarked melaporkan apakah s komputer yang bernama seperti orang.
func (s *seat) unmarked() bool { return s.bot && s.level != "" }

func (r *Room) addComputer(c Computer) {
	r.addSeat(Player{Name: c.Name, Avatar: c.Avatar}, true, nil)
	r.seats[len(r.seats)-1].level = c.Level
}

// DuelComputer seperti Duel, tapi lawannya komputer.
func (m *Manager) DuelComputer(a Player, ca Client, b Computer, cfg rules.Config) error {
	return m.duel(a, ca, cfg, func(r *Room) error {
		r.addComputer(b)
		return nil
	})
}

// Penghuni room kosong diganti orang lain setelah selama ini.
const (
	residentsStay = 20 * time.Minute
	residentsMore = 40 * time.Minute // ditambah acak sampai sekian
)

// seatResidents mengisi room permanen yang baru dibuat dengan 2 atau 3
// komputer. Kalau room lamanya masih punya penghuni, mereka tetap di sana.
func (r *Room) seatResidents(old []*seat) {
	if !r.permanent.Computers {
		return
	}
	for _, s := range old {
		if s.unmarked() {
			r.addComputer(Computer{s.player, s.level})
		}
	}
	if len(r.seats) == 0 {
		for range 2 + rand.IntN(2) {
			r.addComputer(r.opts.computers.next())
		}
	}
	r.residentsUntil = time.Now().Add(residentsStay + rand.N(residentsMore))
}

// changeResidents mengganti penghuni room yang sedang tidak dipakai siapa pun.
func (r *Room) changeResidents() {
	if r.status == StatusLobby && r.humans() == 0 && len(r.watchers) == 0 && time.Now().After(r.residentsUntil) {
		r.seats = nil
		r.seatResidents(nil)
	}
}

// residentsReady membuat penghuni menekan Siap satu per satu, setelah ada orang
// yang tersambung di room itu.
func (r *Room) residentsReady() {
	if r.permanent == nil || r.online() == 0 {
		return
	}
	for _, s := range r.seats {
		if !s.unmarked() || s.wantsNext || s.thinking {
			continue
		}
		s.thinking = true
		time.AfterFunc(r.opts.ReadyDelay(), func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			s.thinking = false
			if r.closed || r.status == StatusPlaying || r.online() == 0 || !slices.Contains(r.seats, s) {
				return
			}
			s.wantsNext = true
			r.readyChanged()
			r.broadcast()
		})
	}
}

// thinkDelay adalah lama berpikir bawaan: biasanya 1 sampai 4 detik, kadang
// lebih lama, tapi selalu jauh di bawah batas waktu giliran.
func thinkDelay() time.Duration {
	d := time.Second + rand.N(3*time.Second)
	if rand.IntN(8) == 0 {
		d += 2*time.Second + rand.N(3*time.Second)
	}
	return d
}

// Komputer bernama orang sesekali mengirim emotikon: sesudah langkah siapa pun,
// atau membalas emotikon pemain.
var computerEmotes = []string{"😂", "👍", "😮", "😭", "😂", "😎", "🤣", "🔥"}

const (
	emoteAfterMove = 0.04
	emoteBack      = 0.25
)

func (r *Room) maybeEmote(chance float64) {
	if rand.Float64() >= chance*r.opts.EmoteChance {
		return
	}
	var who []*seat
	for _, s := range r.seats {
		if s.unmarked() {
			who = append(who, s)
		}
	}
	if len(who) == 0 {
		return
	}
	s, match := who[rand.IntN(len(who))], r.matchNo
	time.AfterFunc(time.Second+rand.N(2*time.Second), func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.closed && r.status != StatusLobby && r.matchNo == match {
			r.sendEmote(s, computerEmotes[rand.IntN(len(computerEmotes))])
		}
	})
}
