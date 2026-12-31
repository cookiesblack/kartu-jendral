package duel

import (
	"slices"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

func (a *fakeArena) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.starts)
}

func filled(answer time.Duration) (h *Hub, ar *fakeArena, ta, tb *tab) {
	h, ar, ta, tb, _ = setup(time.Minute, time.Minute)
	n := int64(1000)
	h.Fill(func() room.Computer {
		n++
		return room.Computer{Player: room.Player{ID: n, Name: "Aldo", Avatar: "yaki"}}
	}, func() time.Duration { return answer })
	return
}

func computersOf(t *testing.T, h *Hub) (ids []int64) {
	t.Helper()
	list, _ := h.Ready(a.ID, 1, 100)
	for _, p := range list {
		if id, _ := room.PlayerID(p.Code); id >= 1000 {
			ids = append(ids, id)
		}
	}
	if len(ids) < fewest || len(ids) > most {
		t.Fatalf("%d komputer", len(ids))
	}
	return ids
}

func TestComputersAcceptAndAreReplaced(t *testing.T) {
	h, ar, ta, tb := filled(20 * time.Millisecond)
	for range 30 { // setiap duel mengurangi satu, dan daftarnya tidak pernah kurang dari tiga
		id := computersOf(t, h)[0]
		ok(t, h.Challenge(a, ta, id))
		ok(t, h.Challenge(b, tb, id)) // yang kalah cepat diberi tahu
		time.Sleep(40 * time.Millisecond)
		if ar.count() != 1 || h.Status(id) != Offline {
			t.Fatal("komputer tidak menerima")
		}
		ar.mu.Lock()
		ar.starts, ar.in = nil, map[int64]bool{}
		ar.mu.Unlock()
	}
	ta.mu.Lock()
	defer ta.mu.Unlock()
	if ta.last.Outgoing != nil {
		t.Fatal("tantangan tertinggal")
	}
}

func TestComputerDoesNotStartCancelledDuel(t *testing.T) {
	h, ar, ta, _ := filled(30 * time.Millisecond)
	ok(t, h.Challenge(a, ta, computersOf(t, h)[0]))
	h.Cancel(a)
	ok(t, h.Challenge(a, ta, computersOf(t, h)[1]))
	h.Leave(a, ta)
	time.Sleep(60 * time.Millisecond)
	if ar.count() != 0 {
		t.Fatal("tantangan yang batal tetap dimulai")
	}
}

func TestComputersComeAndGo(t *testing.T) {
	h, _, ta, _ := filled(time.Minute)
	old := computersOf(t, h)
	ok(t, h.Challenge(a, ta, old[0]))
	for _, id := range old {
		h.online[id].until = time.Now().Add(-time.Second)
	}
	computersOf(t, h)
	if h.Status(old[0]) != Online || h.Status(old[1]) != Offline {
		t.Fatal("hanya yang tidak sedang ditantang yang boleh pergi")
	}
}

func TestPeopleListedBeforeComputers(t *testing.T) {
	h, _, _, _ := filled(time.Minute)
	for id := int64(4); id <= 8; id++ {
		h.Join(room.Player{ID: id, Name: "P"}, &tab{})
	}
	const people = 7 // selain a
	isPerson := func(p Person) bool { id, _ := room.PlayerID(p.Code); return id < 1000 }
	top := map[string]bool{}
	for seed := range uint32(200) {
		all, more := h.Ready(a.ID, seed, 100)
		if more || len(all) < people+fewest {
			t.Fatal(len(all), more)
		}
		for i, p := range all {
			if isPerson(p) != (i < people) {
				t.Fatalf("seed %d: urutan ke-%d salah", seed, i+1)
			}
		}
		for _, limit := range []int{5, 10} { // disegarkan, lalu Muat lagi
			part, more := h.Ready(a.ID, seed, limit)
			if !more && limit < len(all) || !slices.Equal(part, all[:min(limit, len(all))]) {
				t.Fatalf("seed %d: urutan berubah di %d", seed, limit)
			}
		}
		top[all[0].Code] = true
	}
	if len(top) != people {
		t.Fatalf("hanya %d orang yang pernah paling atas", len(top))
	}
}
