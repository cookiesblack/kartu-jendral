package duel

import (
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

// Komputer di daftar pemain aktif: 3 sampai 5, selalu bisa ditantang dan selalu
// menerima. Yang sudah mulai duel hilang dari daftar, dan yang sudah lama di
// sana diganti orang lain.
const (
	fewest   = 3
	most     = 5
	stay     = 20 * time.Minute
	stayMore = 40 * time.Minute // ditambah acak sampai sekian
)

// Fill mengisi daftar dengan komputer dari arrive, yang menjawab tantangan
// setelah thinking. Panggil sekali, sebelum Hub dipakai.
func (h *Hub) Fill(arrive func() room.Computer, thinking func() time.Duration) {
	h.arrive, h.thinking = arrive, thinking
}

// Filled melaporkan apakah daftar pemain aktif berisi komputer.
func (h *Hub) Filled() bool { return h.arrive != nil }

// refill dipanggil setiap kali daftar dibaca, dengan Hub.mu dipegang, jadi tidak
// ada yang berjalan selama tidak ada yang melihat.
func (h *Hub) refill() {
	if h.arrive == nil {
		return
	}
	now, n := time.Now(), 0
	maps.DeleteFunc(h.online, func(id int64, o *presence) bool {
		if o.computer == nil {
			return false
		}
		asked := slices.ContainsFunc(h.challenges, func(x *challenge) bool { return x.to.ID == id })
		if now.After(o.until) && !asked {
			return true
		}
		n++
		return false
	})
	if n >= fewest {
		return
	}
	for want := fewest + rand.IntN(most-fewest+1); n < want; n++ {
		c := h.arrive()
		h.online[c.ID] = &presence{player: c.Player, computer: &c, until: now.Add(stay + rand.N(stayMore))}
	}
}
