package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

func TestPINFormat(t *testing.T) {
	e := newEnv(t)
	a := e.join("Edwin")
	for _, bad := range []string{"1", "12", "12345678901", "12a4", "12 4", "-123", "１２３", "１", "\u0661\u0662\u0663"} {
		if r := a.ask("create", "pin", bad); r.Code != "bad_pin" || a.room != nil {
			t.Fatalf("%q: %+v", bad, r)
		}
	}
	for _, pin := range []string{"000", "0123456789", ""} {
		a.must("create", "pin", pin)
		if a.room.PIN != pin || a.room.Locked != (pin != "") {
			t.Fatalf("%q: %+v", pin, a.room)
		}
		a.must("leave")
	}
}

func TestPINGuardsEveryWayIn(t *testing.T) {
	for _, public := range []bool{false, true} {
		e := newEnv(t)
		a, b, c := e.join("Edwin"), e.join("Meiske"), e.join("Jantje")
		a.must("create", "public", public, "pin", "0071")
		code := a.room.Code
		if public {
			if l := b.list(); !l[0].Locked || !l[0].CanJoin {
				t.Fatalf("%+v", l)
			}
		}
		if r := b.ask("join", "code", code); r.Code != "pin_required" {
			t.Fatalf("%+v", r)
		}
		for _, wrong := range []string{"71", "071", "00710", "0072"} { // nol di depan ikut dihitung
			if r := b.ask("join", "code", code, "pin", wrong); r.Code != "pin_wrong" || b.room != nil {
				t.Fatalf("%q: %+v", wrong, r)
			}
		}
		b.must("join", "code", code, "pin", "0071")
		if !b.room.Locked || b.room.PIN != "" {
			t.Fatalf("PIN hanya untuk pembuat room: %+v", b.room)
		}

		// Yang sudah punya kursi tidak ditanya lagi, walau PIN-nya diganti.
		a.must("pin", "pin", "555")
		b.must("join", "code", code)
		b2 := e.dial(b.token)
		b2.until("kembali ke kursi", func(v *room.View) bool { return v.Code == code })

		if r := b2.ask("pin", "pin", ""); r.Code != "not_host" {
			t.Fatalf("%+v", r)
		}
		if r := c.ask("join", "code", code, "pin", "0071"); r.Code != "pin_wrong" {
			t.Fatalf("PIN lama masih berlaku: %+v", r)
		}
		a.must("pin", "pin", "")
		c.must("join", "code", code)

		for _, p := range []*player{b, b2, c} {
			for _, msg := range p.raw {
				if strings.Contains(msg, "0071") || strings.Contains(msg, `"555"`) {
					t.Fatalf("PIN bocor ke pemain lain: %s", msg)
				}
			}
		}
		// Yang dicatat ke database tidak memuat PIN.
		if got := fmt.Sprintf("%+v", e.rec.opened); strings.Contains(got, "0071") {
			t.Fatal(got)
		}
	}
}

func TestPINStaysWithSeatDuringMatch(t *testing.T) {
	e := newEnv(t)
	a, b := e.join("Edwin"), e.join("Meiske")
	a.must("create", "pin", "123")
	b.must("join", "code", a.room.Code, "pin", "123")
	a.must("start")
	if r := a.ask("pin", "pin", "999"); r.Code != "not_in_lobby" {
		t.Fatalf("%+v", r)
	}
	b.must("leave")
	b.must("join", "code", a.room.Code) // kursinya masih miliknya
}

func TestPINGuessesAreLimited(t *testing.T) {
	const lock = 400 * time.Millisecond
	e := newEnv(t, func(o *room.Options) { o.PINLock = lock })
	a, b := e.join("Edwin"), e.join("Meiske")
	a.must("create", "pin", "123")
	code := a.room.Code
	for range 5 {
		if r := b.ask("join", "code", code, "pin", "999"); r.Code != "pin_wrong" {
			t.Fatalf("%+v", r)
		}
	}
	if r := b.ask("join", "code", code, "pin", "123"); r.Code != "pin_locked" {
		t.Fatalf("tebakan keenam harus terkunci walau benar: %+v", r)
	}
	time.Sleep(lock + 50*time.Millisecond)
	b.must("join", "code", code, "pin", "123")

	// Pemain baru dari alamat yang sama tidak membuka jatah tebakan tanpa batas.
	e = newEnv(t)
	a = e.join("Edwin")
	a.must("create", "pin", "123")
	for i := range 4 {
		p := e.join(fmt.Sprintf("Penebak %d", i))
		for range 5 {
			p.ask("join", "code", a.room.Code, "pin", "999")
		}
	}
	c := e.join("Jantje")
	if r := c.ask("join", "code", a.room.Code, "pin", "123"); r.Code != "pin_locked" {
		t.Fatalf("%+v", r)
	}
	a.must("pin", "pin", "4567") // PIN baru, hitungan baru
	c.must("join", "code", a.room.Code, "pin", "4567")
}
