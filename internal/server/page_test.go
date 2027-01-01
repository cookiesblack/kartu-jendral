package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestPageOf(t *testing.T) {
	all := make([]int, 45)
	for i := range all {
		all[i] = i
	}
	for _, c := range []struct{ n, ask, first, rows, at, pages int }{
		{0, 1, 0, 0, 1, 1},
		{0, 3, 0, 0, 1, 1},
		{20, 1, 0, 20, 1, 1},
		{20, 2, 0, 20, 1, 1},
		{21, 2, 20, 1, 2, 2},
		{45, 2, 20, 20, 2, 3},
		{45, 3, 40, 5, 3, 3},
		{45, 99, 40, 5, 3, 3},
	} {
		rows, at, pages := pageOf(all[:c.n], c.ask)
		if len(rows) != c.rows || at != c.at || pages != c.pages || len(rows) > 0 && rows[0] != c.first {
			t.Errorf("%+v: %v %d %d", c, rows, at, pages)
		}
	}
}

func TestPublicRoomPages(t *testing.T) {
	e := newEnv(t, permanent(quick))
	e.srv.signups.max = 100
	var hosts []*player
	for i := range 52 {
		p := e.join(fmt.Sprintf("Pemain %d", i))
		p.must("create", "public", true)
		hosts = append(hosts, p)
	}
	a := e.join("Edwin")
	newest := hosts[len(hosts)-1].room.Code
	if r := a.must("list"); r.Rooms[0].Code != newest || len(r.Rooms) != maxListings || r.Page != 0 || r.Pages != 0 {
		t.Fatalf("beranda: %d room, halaman %d dari %d", len(r.Rooms), r.Page, r.Pages)
	}
	fixed := 0 // room permanen, semuanya di akhir halaman terakhir
	var codes []string
	for n := 1; n <= 3; n++ {
		r := a.must("list", "page", n)
		if r.Page != n || r.Pages != 3 || n < 3 && len(r.Rooms) != pageSize {
			t.Fatalf("halaman %d: %d room, %d dari %d", n, len(r.Rooms), r.Page, r.Pages)
		}
		for i, l := range r.Rooms {
			codes = append(codes, l.Code)
			if l.Permanent {
				fixed++
			} else if fixed > 0 {
				t.Fatalf("room permanen di atas halaman %d baris %d", n, i)
			}
		}
	}
	if codes[0] != newest || codes[51] != hosts[0].room.Code {
		t.Fatalf("urutannya bukan dari yang terbaru: %v", codes)
	}
	slices.Sort(codes)
	if want := 52 + fixed; fixed == 0 || len(slices.Compact(codes)) != want {
		t.Fatalf("%d room berbeda, mau %d", len(codes), want)
	}
	// Setelah banyak room tutup, halaman yang kosong menjadi halaman terakhir.
	for _, p := range hosts[:40] {
		p.must("leave")
	}
	if r := a.must("list", "page", 3); r.Page != 1 || r.Pages != 1 || len(r.Rooms) != 12+fixed {
		t.Fatalf("%d room, %d dari %d", len(r.Rooms), r.Page, r.Pages)
	}
}

func TestActivePlayerPages(t *testing.T) {
	e := newEnvWith(t, func(s *Server) { s.Computers = true })
	e.srv.signups.max = 100
	a := e.join("Edwin")
	for i := range 25 {
		p := e.join(fmt.Sprintf("Pemain %d", i))
		p.must("ping") // dijawab sesudah ia tercatat online
	}
	first, second := a.must("active", "seed", 3, "page", 1), a.must("active", "seed", 3, "page", 2)
	if first.Pages != 2 || second.Page != 2 || len(first.Active.Players) != pageSize {
		t.Fatalf("%+v %+v", first, second)
	}
	all := append(first.Active.Players, second.Active.Players...)
	seen := map[string]bool{}
	for i, p := range all {
		if seen[p.Code] || p.Name == "Edwin" || strings.HasPrefix(p.Name, "Pemain ") != (i < 25) {
			t.Fatalf("baris %d: %+v", i, p)
		}
		seen[p.Code] = true
	}
	// Urutannya sama dengan daftar di beranda.
	home := a.must("active", "seed", 3).Active.Players
	if !slices.Equal(home, all[:len(home)]) {
		t.Fatalf("%v\n%v", home, all)
	}
	if r := a.must("active", "seed", 3, "page", 50); r.Page != 2 || len(r.Active.Players) != len(all)-pageSize {
		t.Fatalf("%+v", r)
	}
}
