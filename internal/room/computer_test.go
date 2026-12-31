package room

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/cookiesblack/kartu-jendral/internal/bot"
)

func TestComputerNames(t *testing.T) {
	all := ComputerNames()
	seen := map[string]bool{}
	for _, n := range all {
		if l := utf8.RuneCountInString(n); l < 2 || l > 16 || seen[strings.ToLower(n)] {
			t.Errorf("nama %q", n)
		}
		seen[strings.ToLower(n)] = true
	}
	for _, b := range DefaultBots() {
		if seen[strings.ToLower(b.Name)] {
			t.Errorf("%s sudah dipakai lawan komputer biasa", b.Name)
		}
	}

	c := newComputers([]string{"michael", "TTTT"})
	c.reserve("Aldo")
	levels, last, ids := map[bot.Level]int{}, []string{}, map[string]bool{}
	for range 2000 {
		x := c.next()
		if slices.Contains([]string{"Michael", "TTTT", "Aldo"}, x.Name) || slices.Contains(last, x.Name) || !slices.Contains(all, x.Name) {
			t.Fatalf("nama %q", x.Name)
		}
		last = append(last, x.Name)
		last = last[max(0, len(last)-recentNames):]
		levels[x.Level]++
		if id, ok := PlayerID(x.Code()); !ok || id != x.ID || id < playerCodeSpan-1-computerIDs {
			t.Fatalf("nomor %d", x.ID)
		}
		ids[x.Code()] = true
	}
	if len(ids) != computerIDs || levels[bot.Medium] < 800 || levels[bot.Hard] < 800 {
		t.Fatalf("%d kode, %v", len(ids), levels)
	}
	if x := newComputers(all).next(); x.Name == "" { // semua nama sudah dipakai orang
		t.Fatal("tanpa nama")
	}
}

func TestResidentsChangeOnlyWhenAlone(t *testing.T) {
	m := NewManager(Options{Permanent: []Permanent{{Code: "ROPAN", Computers: true}}})
	defer m.Shutdown()
	r := m.rooms["ROPAN"]
	r.mu.Lock()
	defer r.mu.Unlock()
	first := r.seats[0]
	r.residentsUntil = time.Now().Add(-time.Second)
	r.watchers = map[int64]Client{1: nil}
	r.changeResidents()
	if r.seats[0] != first {
		t.Fatal("berganti di depan penonton")
	}
	r.watchers = nil
	r.changeResidents()
	if r.seats[0] == first || len(r.seats) < 2 || len(r.seats) > 3 {
		t.Fatalf("%d kursi", len(r.seats))
	}
}

func TestThinkDelayWithinTurn(t *testing.T) {
	for range 10000 {
		if d := thinkDelay(); d < time.Second || d > 9*time.Second {
			t.Fatal(d)
		}
	}
}
