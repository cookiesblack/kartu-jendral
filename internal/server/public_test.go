package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

func (p *player) list() []room.Listing {
	p.t.Helper()
	return p.must("list").Rooms
}

func (p *player) listUntil(what string, ok func([]room.Listing) bool) {
	p.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		got := p.list()
		if ok(got) {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("%s: %+v", what, got)
		}
	}
}

func empty(l []room.Listing) bool { return len(l) == 0 }

func TestPublicRoomListedAndJoined(t *testing.T) {
	// Pengganti pemain yang keluar tidak sempat melangkah sebelum ia kembali.
	e := newEnv(t, func(o *room.Options) { o.BotDelay = func() time.Duration { return time.Minute } })
	a, b, c, d := e.join("Edwin"), e.join("Meiske"), e.join("Jantje"), e.join("Rama")
	a.must("create", "public", true, "max_players", 3)
	if a.room.Mode != room.ModePublic || a.room.Rules.MaxPlayers != 3 {
		t.Fatalf("%+v", a.room)
	}
	code := a.room.Code

	want := room.Listing{Code: code, Host: room.Player{Name: "Edwin", Avatar: "yaki"}, Players: 1, Max: 3, Packs: 1, State: room.ListingOpen, CanJoin: true, CanWatch: true}
	if l := b.list(); len(l) != 1 || l[0] != want {
		t.Fatalf("daftar %+v, mau %+v", l, want)
	}
	b.must("join", "code", code)
	c.must("join", "code", code)
	if l := d.list(); l[0].State != room.ListingFull || l[0].CanJoin || l[0].Players != 3 {
		t.Fatalf("room penuh: %+v", l)
	}
	if r := d.ask("join", "code", code); r.Code != "room_full" {
		t.Fatalf("%+v", r)
	}

	a.must("start")
	if l := d.list(); l[0].State != room.ListingPlaying || l[0].CanJoin {
		t.Fatalf("room bermain: %+v", l)
	}
	if r := d.ask("join", "code", code); r.Code != "room_playing" {
		t.Fatalf("%+v", r)
	}
	// Yang keluar di tengah pertandingan melihat room itu masih bisa dimasuki.
	c.must("leave")
	if l := c.list(); !l[0].CanJoin || l[0].Players != 3 {
		t.Fatalf("pemain yang keluar harus bisa kembali: %+v", l)
	}
	c.must("join", "code", code)
	finishMatch(a, b, c)

	// Kembali ke lobi setelah satu orang keluar: kursinya terbuka lagi.
	b.must("leave")
	a.must("lobby")
	if l := d.list(); l[0].State != room.ListingOpen || l[0].Players != 2 {
		t.Fatalf("kembali ke lobi: %+v", l)
	}
	d.must("join", "code", code)
}

func TestOnlyPublicRoomsAreListed(t *testing.T) {
	e := newEnv(t)
	private, practice, looker := e.join("Privat"), e.join("Latihan"), e.join("Lihat")
	private.must("create")
	practice.must("practice", "bots", 3)
	if l := looker.list(); !empty(l) {
		t.Fatalf("room privat atau latihan bocor ke daftar: %+v", l)
	}
	looker.must("join", "code", private.room.Code) // privat tetap lewat kode
}

// Daftar dibaca semua orang, jadi isinya dikunci di sini.
func TestPublicListShowsOnlyIntendedFields(t *testing.T) {
	e := newEnv(t)
	a, b := e.join("Edwin"), e.join("Meiske")
	a.must("create", "public", true, "max_players", 2)
	a.must("add_bot")
	a.must("start")
	b.list()
	var msg struct {
		Rooms []map[string]any
	}
	if err := json.Unmarshal([]byte(b.raw[len(b.raw)-1]), &msg); err != nil || len(msg.Rooms) != 1 {
		t.Fatal(err, b.raw)
	}
	var keys []string
	for k := range msg.Rooms[0] {
		keys = append(keys, k)
	}
	for k := range msg.Rooms[0]["host"].(map[string]any) {
		keys = append(keys, "host."+k)
	}
	slices.Sort(keys)
	if got := strings.Join(keys, " "); got != "can_join can_watch code host host.avatar host.name locked max packs players state" {
		t.Fatalf("isi daftar berubah: %s", got)
	}
}

func TestPublicMaxPlayers(t *testing.T) {
	e := newEnv(t)
	a := e.join("Edwin")
	for _, bad := range []int{-1, 1, 7} {
		if r := a.ask("create", "public", true, "max_players", bad); r.Code != "bad_rules" {
			t.Errorf("maks %d: %+v", bad, r)
		}
	}
	for _, n := range []int{2, 6} {
		a.must("create", "public", true, "max_players", n)
		for range n - 1 {
			a.must("add_bot")
		}
		if r := a.ask("add_bot"); r.Code != "room_full" {
			t.Errorf("maks %d: %+v", n, r)
		}
		a.must("start")
		finishMatch(a)
		a.must("leave")
	}
}

// Banyak pemain menekan Masuk bersamaan untuk satu kursi terakhir.
func TestLastSeatRace(t *testing.T) {
	e := newEnv(t)
	host := e.join("Edwin")
	host.must("create", "public", true, "max_players", 2)
	rivals := make([]*player, 8)
	for i := range rivals {
		rivals[i] = e.join(fmt.Sprintf("Saingan %d", i))
	}
	results := make([]reply, len(rivals))
	var wg sync.WaitGroup
	for i, p := range rivals {
		wg.Go(func() { results[i] = p.ask("join", "code", host.room.Code) })
	}
	wg.Wait()

	in := 0
	for i, r := range results {
		switch {
		case r.OK:
			in++
			if rivals[i].room == nil {
				t.Error("yang masuk tidak menerima keadaan room")
			}
		case r.Code != "room_full":
			t.Errorf("yang kalah cepat harus mendapat room_full: %+v", r)
		default:
			// Yang gagal tidak boleh dianggap masih di room itu.
			if c := rivals[i].ask("create"); !c.OK {
				t.Errorf("yang gagal masuk tidak bisa membuat room: %+v", c)
			}
		}
	}
	host.until("satu tamu", func(v *room.View) bool { return len(v.Seats) == 2 })
	if in != 1 {
		t.Fatalf("%d orang mendapat kursi terakhir", in)
	}
}

func TestAbandonedPublicRoomDisappears(t *testing.T) {
	e := newEnv(t, func(o *room.Options) { o.SeatGrace = 80 * time.Millisecond })
	a, b := e.join("Edwin"), e.join("Meiske")
	a.must("create", "public", true, "max_players", 4)
	a.conn.CloseNow()
	b.listUntil("room tanpa pemain tersambung harus hilang dari daftar", empty)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		e.rec.mu.Lock()
		n := len(e.rec.closed)
		e.rec.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("room publik yang ditinggal tidak ditutup")
		}
	}
}

func TestGoneHostHandsOverAndSeatIsFreed(t *testing.T) {
	e := newEnv(t, func(o *room.Options) {
		o.HostGrace, o.SeatGrace = 50*time.Millisecond, 300*time.Millisecond
	})
	a, b := e.join("Edwin"), e.join("Meiske")
	a.must("create", "public", true, "max_players", 2)
	b.must("join", "code", a.room.Code)
	a.conn.CloseNow()
	b.until("hak pembuat room pindah", func(v *room.View) bool { return v.Host == v.You })
	b.until("kursi kosong lagi", func(v *room.View) bool { return len(v.Seats) == 1 })
	looker := e.join("Lihat")
	if l := looker.list(); len(l) != 1 || l[0].Host.Name != "Meiske" || !l[0].CanJoin {
		t.Fatalf("%+v", l)
	}
}

func TestPrivateSeatSurvivesDisconnect(t *testing.T) {
	e := newEnv(t, func(o *room.Options) {
		o.HostGrace, o.SeatGrace = 30*time.Millisecond, 30*time.Millisecond
	})
	ps := table(e, 2, nil)
	ps[1].conn.CloseNow()
	time.Sleep(150 * time.Millisecond)
	back := e.dial(ps[1].token)
	back.read()
	if back.room == nil || back.room.You != 1 {
		t.Fatal("kursi di room privat harus tetap disimpan")
	}
}

func TestKickedPlayerCannotReturnToPublicRoom(t *testing.T) {
	e := newEnv(t)
	a, b := e.join("Edwin"), e.join("Meiske")
	a.must("create", "public", true, "max_players", 3)
	code := a.room.Code
	b.must("join", "code", code)
	a.until("tamu masuk", func(v *room.View) bool { return len(v.Seats) == 2 })
	a.must("kick", "seat", a.room.Seats[1].ID)
	for b.room != nil {
		b.read()
	}
	if l := b.list(); !empty(l) {
		t.Fatalf("room yang mengeluarkannya masih terlihat: %+v", l)
	}
	if r := b.ask("join", "code", code); r.Code != "kicked" {
		t.Fatalf("%+v", r)
	}
}
