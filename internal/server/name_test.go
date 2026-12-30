package server

import (
	"strings"
	"testing"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

func TestRoomName(t *testing.T) {
	e := newEnv(t)
	a, b := e.join("Edwin"), e.join("Meiske")
	if r := a.ask("create", "name", strings.Repeat("x", 31)); r.Code != "bad_name" || a.room != nil {
		t.Fatalf("%+v", r)
	}
	a.must("create", "public", true, "name", " Malam  Minggu ", "pin", "123")
	if a.room.Name != "Malam Minggu" {
		t.Fatalf("%q", a.room.Name)
	}
	if l := b.must("list").Rooms; len(l) != 1 || l[0].Name != "Malam Minggu" || !l[0].Locked {
		t.Fatalf("%+v", l)
	}
	b.must("join", "code", a.room.Code, "pin", "123")
	if r := b.ask("name", "name", "Punya Meiske"); r.Code != "not_host" {
		t.Fatalf("%+v", r)
	}
	a.must("name", "name", "Mabar Manado")
	named := func(want string) func(*room.View) bool {
		return func(v *room.View) bool { return v.Name == want }
	}
	b.until("nama baru", named("Mabar Manado"))

	a.must("start")
	if r := a.ask("name", "name", "Telat"); r.Code != "not_in_lobby" {
		t.Fatalf("%+v", r)
	}
	finishMatch(a, b)
	a.must("rematch")
	b.must("rematch")
	a.until("main lagi", func(v *room.View) bool { return v.Match != nil && v.Match.No == 2 })
	if a.room.Name != "Mabar Manado" {
		t.Fatalf("nama hilang sesudah main lagi: %q", a.room.Name)
	}
	finishMatch(a, b)
	a.must("lobby")
	a.must("name", "name", "")
	b.until("nama dihapus", named(""))
}
