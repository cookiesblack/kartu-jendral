package duel

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

type fakeArena struct {
	mu     sync.Mutex
	in     map[int64]bool
	starts [][2]room.Client
	err    error
}

func (a *fakeArena) InRoom(id int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.in[id]
}

func (a *fakeArena) Start(p room.Player, pc room.Client, q room.Player, qc room.Client) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil {
		return a.err
	}
	a.in[p.ID], a.in[q.ID] = true, true
	a.starts = append(a.starts, [2]room.Client{pc, qc})
	return nil
}

func (a *fakeArena) StartComputer(p room.Player, pc room.Client, q room.Computer) error {
	return a.Start(p, pc, q.Player, nil)
}

type tab struct {
	mu   sync.Mutex
	last Message
	why  []string
}

func (c *tab) Send(m any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last = m.(Message)
	if c.last.Reason != "" {
		c.why = append(c.why, c.last.Reason)
	}
}
func (*tab) Replaced() {}

func (c *tab) see(t *testing.T, incoming int, outgoing bool, why ...string) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.last.Incoming) != incoming || (c.last.Outgoing != nil) != outgoing || !slices.Equal(c.why, why) {
		t.Fatalf("%+v, alasan %q", c.last, c.why)
	}
	c.why = nil
}

var (
	a = room.Player{ID: 1, Name: "Ani", Avatar: "yaki"}
	b = room.Player{ID: 2, Name: "Budi", Avatar: "anoa"}
	c = room.Player{ID: 3, Name: "Cici", Avatar: "penyu"}
)

func setup(timeout, cooldown time.Duration) (h *Hub, ar *fakeArena, ta, tb, tc *tab) {
	ar = &fakeArena{in: map[int64]bool{}}
	h = New(ar, timeout, cooldown)
	ta, tb, tc = &tab{}, &tab{}, &tab{}
	h.Join(a, ta)
	h.Join(b, tb)
	h.Join(c, tc)
	return
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func code(err error) string {
	var e *room.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func want(t *testing.T, err error, wanted string) {
	t.Helper()
	if code(err) != wanted {
		t.Fatalf("%v, mau %s", err, wanted)
	}
}

func TestAcceptStartsDuelAndDropsOthers(t *testing.T) {
	h, ar, ta, tb, tc := setup(time.Hour, time.Hour)
	ok(t, h.Challenge(a, ta, b.ID))
	ok(t, h.Challenge(c, tc, b.ID))
	ta.see(t, 0, true)
	tb.see(t, 2, false)
	if got := tb.last.Incoming[0]; got.With != (Person{Code: a.Code(), Name: "Ani", Avatar: "yaki"}) || got.LeftMS < 3590_000 {
		t.Fatalf("%+v", got)
	}
	ok(t, h.Answer(b, tb, tb.last.Incoming[0].ID, true))
	if !slices.Equal(ar.starts, [][2]room.Client{{ta, tb}}) {
		t.Fatalf("%v", ar.starts)
	}
	ta.see(t, 0, false)
	tb.see(t, 0, false)
	tc.see(t, 0, false, "Budi sudah mulai main dengan orang lain.")
	want(t, h.Challenge(c, tc, b.ID), "duel_busy")
	if h.Status(b.ID) != Busy || h.Status(c.ID) != Online || h.Status(99) != Offline {
		t.Fatal("status salah")
	}
	// Sesudah duel selesai boleh langsung menantang lagi.
	ar.in = map[int64]bool{}
	ok(t, h.Challenge(a, ta, b.ID))
}

func TestDeclineCancelAndCooldown(t *testing.T) {
	h, ar, ta, tb, _ := setup(time.Hour, time.Hour)
	ok(t, h.Challenge(a, ta, b.ID))
	id := tb.last.Incoming[0].ID
	want(t, h.Answer(a, ta, id, true), "duel_gone") // penantang tidak bisa menjawab sendiri
	ok(t, h.Answer(b, tb, id, false))
	ta.see(t, 0, false, "Budi menolak tantanganmu.")
	tb.see(t, 0, false)
	want(t, h.Answer(b, tb, id, true), "duel_gone")
	want(t, h.Challenge(a, ta, b.ID), "duel_wait")

	ok(t, h.Challenge(b, tb, a.ID)) // arah sebaliknya tidak ikut ditahan
	h.Cancel(b)
	ta.see(t, 0, false, "Budi membatalkan tantangannya.")
	h.Cancel(b) // tidak apa-apa kalau sudah tidak ada
	if len(ar.starts) != 0 {
		t.Fatal("duel dimulai tanpa diterima")
	}
}

func TestCrossingChallengesStartAtOnce(t *testing.T) {
	h, ar, ta, tb, _ := setup(time.Hour, time.Hour)
	ok(t, h.Challenge(a, ta, b.ID))
	ok(t, h.Challenge(b, tb, a.ID))
	if len(ar.starts) != 1 {
		t.Fatalf("%v", ar.starts)
	}
	ta.see(t, 0, false)
	tb.see(t, 0, false)
}

func TestRefusals(t *testing.T) {
	h, ar, ta, tb, tc := setup(time.Hour, time.Hour)
	want(t, h.Challenge(a, ta, a.ID), "duel_self")
	want(t, h.Challenge(a, ta, 99), "duel_offline")
	ok(t, h.Challenge(a, ta, b.ID))
	want(t, h.Challenge(a, ta, c.ID), "duel_waiting")
	want(t, h.Challenge(a, ta, b.ID), "duel_waiting")
	ar.in[c.ID] = true
	want(t, h.Challenge(c, tc, a.ID), "already_in_room")
	want(t, h.Challenge(b, tb, c.ID), "duel_busy")

	ar.err = room.ErrBusy
	want(t, h.Answer(b, tb, tb.last.Incoming[0].ID, true), "server_full")
	ta.see(t, 0, false, "Duel tidak jadi dimulai.")
}

func TestTimeoutAndEntering(t *testing.T) {
	h, _, ta, tb, tc := setup(20*time.Millisecond, time.Nanosecond)
	ok(t, h.Challenge(a, ta, b.ID))
	time.Sleep(200 * time.Millisecond)
	ta.see(t, 0, false, "Budi tidak menjawab.")
	tb.see(t, 0, false)

	h.timeout = time.Hour
	ok(t, h.Challenge(a, ta, b.ID))
	ok(t, h.Challenge(b, tb, c.ID))
	h.Entered(b)
	ta.see(t, 0, false, "Budi sudah mulai main dengan orang lain.")
	tc.see(t, 0, false, "Budi sudah mulai main.")
}

func TestDisconnect(t *testing.T) {
	h, _, ta, tb, _ := setup(time.Hour, time.Nanosecond)
	second := &tab{}
	h.Join(b, second)
	ok(t, h.Challenge(a, ta, b.ID))
	h.Leave(b, tb) // masih ada tab lain
	second.see(t, 1, false)
	ta.see(t, 0, true)
	h.Leave(b, second)
	ta.see(t, 0, false, "Budi terputus.")
	want(t, h.Challenge(a, ta, b.ID), "duel_offline")

	// Tantangan ikut hilang bersama sambungan yang mengirimnya.
	h.Join(b, tb)
	ok(t, h.Challenge(a, ta, b.ID))
	h.Join(a, second)
	h.Leave(a, ta)
	h.Leave(a, ta)
	tb.see(t, 0, false, "Tantangan dari Ani batal karena ia terputus.")
	if h.Status(a.ID) != Online {
		t.Fatal("tab kedua masih tersambung")
	}
}

// Banyak pemain saling menantang bersamaan: tidak ada yang masuk dua duel.
func TestConcurrentChallenges(t *testing.T) {
	ar := &fakeArena{in: map[int64]bool{}}
	h := New(ar, time.Hour, time.Nanosecond)
	var wg sync.WaitGroup
	for id := int64(1); id <= 20; id++ {
		p, c := room.Player{ID: id, Name: "P"}, &tab{}
		h.Join(p, c)
		wg.Go(func() {
			for other := int64(1); other <= 20; other++ {
				h.Challenge(p, c, other)
				c.mu.Lock()
				in := c.last.Incoming
				c.mu.Unlock()
				if len(in) > 0 {
					h.Answer(p, c, in[0].ID, other%2 == 0)
				}
				h.Cancel(p)
			}
			h.Leave(p, c)
		})
	}
	wg.Wait()
	seen := map[room.Client]bool{}
	for _, s := range ar.starts {
		if s[0] == s[1] || seen[s[0]] || seen[s[1]] {
			t.Fatal("pemain masuk dua duel")
		}
		seen[s[0]], seen[s[1]] = true, true
	}
	if len(h.challenges) != 0 || len(h.online) != 0 {
		t.Fatalf("%d tantangan dan %d pemain tertinggal", len(h.challenges), len(h.online))
	}
}

func TestReadyIsRandomButStable(t *testing.T) {
	h, ar, _, tb, _ := setup(time.Minute, time.Minute)
	for id := int64(4); id <= 13; id++ {
		h.Join(room.Player{ID: id, Name: "P"}, &tab{})
	}
	ar.in[c.ID] = true // sedang di room
	codes := func(l []Person) (out []string) {
		for _, p := range l {
			if p.Status != Online {
				t.Fatalf("%+v", p)
			}
			out = append(out, p.Code)
		}
		return
	}
	first, more := h.Ready(a.ID, 7, 5)
	if len(first) != 5 || !more {
		t.Fatal(first, more)
	}
	// 13 online, dikurangi diri sendiri dan yang di room.
	all, more := h.Ready(a.ID, 7, 11)
	if len(all) != 11 || more {
		t.Fatal(len(all), more)
	}
	if !slices.Equal(codes(all)[:5], codes(first)) {
		t.Fatal("memuat lagi mengacak ulang")
	}
	seen := codes(all)
	slices.Sort(seen)
	if len(slices.Compact(seen)) != 11 || slices.Contains(seen, a.Code()) || slices.Contains(seen, c.Code()) {
		t.Fatal(seen)
	}
	// Setiap pemain kebagian tampil di lima besar pada halaman yang berbeda.
	times := map[string]int{}
	for seed := range uint32(2200) {
		l, _ := h.Ready(a.ID, seed, 5)
		for _, code := range codes(l) {
			times[code]++
		}
	}
	for _, code := range codes(all) {
		if n := times[code]; n < 850 || n > 1150 { // rata-rata 1000
			t.Fatal(code, n)
		}
	}
	h.Leave(b, tb)
	if l, _ := h.Ready(a.ID, 7, 100); len(l) != 10 || slices.Contains(codes(l), b.Code()) {
		t.Fatal(l)
	}
}
