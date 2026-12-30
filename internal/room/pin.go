package room

import (
	"crypto/subtle"
	"fmt"
	"strings"
	"time"
)

// PIN room tidak dicatat ke log, dan hanya dikirim kembali ke pembuat room. Di
// database hanya ada bentuk yang disandikan, lihat sealPIN.

const (
	pinMin, pinMax = 3, 10
	// Salah sebanyak ini mengunci percobaan berikutnya sampai PINLock lewat.
	// Batas per alamat lebih longgar karena satu Wi-Fi bisa dipakai banyak orang,
	// tapi tetap ada supaya pemain baru tidak bisa dibuat terus untuk menebak.
	pinTriesPlayer = 5
	pinTriesIP     = 20
)

var (
	ErrBadPIN      = &Error{"bad_pin", fmt.Sprintf("PIN harus %d sampai %d angka.", pinMin, pinMax)}
	ErrPINRequired = &Error{"pin_required", "Room ini memakai PIN. Minta PIN-nya ke pembuat room."}
	ErrPINWrong    = &Error{"pin_wrong", "PIN salah."}
	ErrPINLocked   = &Error{"pin_locked", "Terlalu banyak PIN yang salah. Coba lagi beberapa menit lagi."}
)

// checkPIN menerima PIN kosong, yang berarti room tanpa PIN.
func checkPIN(pin string) error {
	if pin != "" && (len(pin) < pinMin || len(pin) > pinMax || strings.Trim(pin, "0123456789") != "") {
		return ErrBadPIN
	}
	return nil
}

// SetPIN memasang, mengganti, atau menghapus PIN di lobi. Pemain yang sudah
// duduk tidak terpengaruh.
func (m *Manager) SetPIN(p Player, pin string) error {
	return m.asHost(p, func(r *Room) error {
		if r.status != StatusLobby {
			return ErrNotLobby
		}
		if err := checkPIN(pin); err != nil {
			return err
		}
		r.pin, r.guesses = pin, nil
		return nil
	})
}

type guess struct {
	wrong int
	since time.Time // tebakan salah pertama
}

// admit memeriksa PIN orang yang belum punya kursi. ip boleh kosong.
func (r *Room) admit(p Player, pin, ip string) error {
	if r.pin == "" {
		return nil
	}
	if pin == "" {
		return ErrPINRequired
	}
	limits := map[string]int{fmt.Sprint("pemain ", p.ID): pinTriesPlayer}
	if ip != "" {
		limits["ip "+ip] = pinTriesIP
	}
	for key, limit := range limits {
		g := r.guesses[key]
		if g != nil && time.Since(g.since) > r.opts.PINLock {
			delete(r.guesses, key)
		} else if g != nil && g.wrong >= limit {
			return ErrPINLocked // walau PIN-nya benar, supaya menebak terus tidak berguna
		}
	}
	if subtle.ConstantTimeCompare([]byte(pin), []byte(r.pin)) == 1 {
		return nil
	}
	if r.guesses == nil {
		r.guesses = map[string]*guess{}
	}
	for key := range limits {
		if r.guesses[key] == nil {
			r.guesses[key] = &guess{since: time.Now()}
		}
		r.guesses[key].wrong++
	}
	return ErrPINWrong
}
