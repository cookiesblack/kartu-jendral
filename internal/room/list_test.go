package room

import (
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

type silent struct{}

func (silent) Send(any)  {}
func (silent) Replaced() {}

// keeper hanya mengingat keadaan room yang disimpan.
type keeper struct {
	mu   sync.Mutex
	rows map[string][]byte
}

func (*keeper) RoomOpened(RoomRecord)        {}
func (*keeper) RoomClosed(string, time.Time) {}
func (*keeper) MatchStarted(MatchRecord)     {}
func (*keeper) MatchEnded(MatchRecord)       {}
func (k *keeper) RoomSaved(s SavedRoom) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.rows[s.ID] = s.State
	return true
}

// Room yang paling baru dibuat selalu paling atas, termasuk sesudah server
// dinyalakan ulang, dan room permanen selalu paling bawah.
func TestPublicRoomsNewestFirst(t *testing.T) {
	cfg := rules.DefaultConfig()
	k := &keeper{rows: map[string][]byte{}}
	start := func() *Manager {
		return NewManager(Options{Recorder: k, Permanent: DefaultPermanent(cfg)})
	}
	looker := Player{ID: 1000, Name: "Lihat"}
	check := func(m *Manager, when string, want ...string) {
		t.Helper()
		var got []string
		for _, l := range m.PublicRooms(looker) {
			got = append(got, l.Name)
		}
		if want = append(want, "Room Brenebon", "Room Goraka", "Room Panada"); !slices.Equal(got, want) {
			t.Fatalf("%s: %v, mau %v", when, got, want)
		}
	}
	var hosts []Player
	create := func(m *Manager, name string, seats int) {
		t.Helper()
		p, c := Player{ID: int64(len(hosts) + 1), Name: name}, cfg
		c.MaxPlayers = seats
		if err := m.Create(p, silent{}, ModePublic, c, 0, "", name, ""); err != nil {
			t.Fatal(err)
		}
		hosts = append(hosts, p)
		time.Sleep(time.Millisecond) // jam sebagian komputer tidak sehalus nanodetik
	}
	// restart menyimpan semuanya, lalu menyambungkan lagi pemainnya.
	restart := func(m *Manager, edit func(map[string]any)) *Manager {
		t.Helper()
		m.Shutdown()
		var rows []SavedRoom
		for id, b := range k.rows {
			var s map[string]any
			if err := json.Unmarshal(b, &s); err != nil {
				t.Fatal(err)
			}
			edit(s)
			b, _ = json.Marshal(s)
			rows = append(rows, SavedRoom{id, b})
		}
		n := start()
		if kept := n.Restore(rows); len(kept.Rooms) != len(hosts) {
			t.Fatalf("%+v", kept)
		}
		for _, p := range hosts {
			n.Connect(p, silent{})
		}
		return n
	}

	m := start()
	check(m, "kosong")
	create(m, "Satu", 6)
	create(m, "Dua", 2)
	create(m, "Tiga", 4)
	create(m, "Empat", 6)
	check(m, "baru dibuat", "Empat", "Tiga", "Dua", "Satu")

	// Penuh atau sedang bermain tidak mengubah urutannya.
	for _, i := range []int{1, 3} {
		if err := m.AddBot(hosts[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Start(hosts[3]); err != nil {
		t.Fatal(err)
	}
	if l := m.PublicRooms(looker); l[0].State != ListingPlaying || l[2].State != ListingFull {
		t.Fatalf("%+v", l)
	}
	check(m, "penuh dan bermain", "Empat", "Tiga", "Dua", "Satu")

	for range 2 { // waktunya ikut disimpan lagi
		m = restart(m, func(map[string]any) {})
		check(m, "sesudah menyala", "Empat", "Tiga", "Dua", "Satu")
	}
	create(m, "Lima", 6)
	check(m, "room baru sesudah menyala", "Lima", "Empat", "Tiga", "Dua", "Satu")

	// Room dari versi lama belum punya waktu, jadi di bawah yang punya.
	m = restart(m, func(s map[string]any) {
		if s["name"] == "Lima" {
			delete(s, "created_at")
		}
	})
	check(m, "versi lama", "Empat", "Tiga", "Dua", "Satu", "Lima")
	create(m, "Enam", 6)
	check(m, "sesudah versi lama", "Enam", "Empat", "Tiga", "Dua", "Satu", "Lima")
	m.Shutdown()
}
