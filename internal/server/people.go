package server

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/duel"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/store"
)

// people adalah papan juara dan pertemanan, disusun untuk satu pemain.
type people struct {
	Member   bool          `json:"member"` // tamu hanya bisa melihat papan juara
	Code     string        `json:"code"`   // kode pemain itu sendiri
	Top      []champion    `json:"top"`
	Friends  []duel.Person `json:"friends"`
	Requests []duel.Person `json:"requests"` // menunggu dikonfirmasi pemain ini
	Sent     []duel.Person `json:"sent"`     // menunggu dikonfirmasi pihak lain
}

type champion struct {
	duel.Person
	Wins    int `json:"wins"`
	Matches int `json:"matches"`
}

// peopleChanged meminta browser memuat ulang people. Message boleh kosong.
type peopleChanged struct {
	Type    string `json:"type"` // selalu "people"
	Message string `json:"message,omitempty"`
}

// arena menyambungkan duel dengan room, memakai aturan bawaan.
type arena struct{ s *Server }

func (a arena) InRoom(id int64) bool { return a.s.Rooms.InRoom(id) }

func (a arena) Start(p room.Player, pc room.Client, q room.Player, qc room.Client) error {
	return a.s.Rooms.Duel(p, pc, q, qc, a.s.Presets[0].Config)
}

func (a arena) StartComputer(p room.Player, pc room.Client, q room.Computer) error {
	return a.s.Rooms.DuelComputer(p, pc, q, a.s.Presets[0].Config)
}

const (
	topSize = 10
	// Pemain siap duel yang tampil per muatan, dan paling banyak seluruhnya.
	activeStep = 5
	activeMax  = 100
	// Lama tantangan menunggu jawaban, dan jeda sebelum orang yang sama boleh
	// ditantang lagi kalau tantangannya tidak jadi.
	duelTimeout  = 30 * time.Second
	duelCooldown = 30 * time.Second
)

// topCache menahan papan juara sebentar, karena semua orang membaca yang sama.
type topCache struct {
	mu   sync.Mutex
	at   time.Time
	list []store.Record
}

func (s *Server) champions(ctx context.Context) ([]store.Record, error) {
	s.top.mu.Lock()
	defer s.top.mu.Unlock()
	if time.Since(s.top.at) < 2*time.Second {
		return s.top.list, nil
	}
	list, err := s.Players.Top(ctx, topSize, s.Google != nil)
	if err == nil {
		s.top.list, s.top.at = list, time.Now()
	}
	return list, err
}

func (s *Server) people(p room.Player) (*people, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	top, err := s.champions(ctx)
	if err != nil {
		return nil, err
	}
	out := &people{Member: p.Member, Code: p.Code(), Top: []champion{}, Friends: []duel.Person{}, Requests: []duel.Person{}, Sent: []duel.Person{}}
	for _, r := range top {
		out.Top = append(out.Top, champion{s.person(r.Player), r.Wins, r.Matches})
	}
	if !p.Member {
		return out, nil
	}
	links, err := s.Players.Links(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		switch who := duel.PersonOf(l.Player); {
		case l.Accepted:
			out.Friends = append(out.Friends, s.person(l.Player))
		case l.Mine:
			out.Sent = append(out.Sent, who)
		default:
			out.Requests = append(out.Requests, who)
		}
	}
	return out, nil
}

// active adalah pemain yang sedang bisa diajak duel, untuk beranda.
type active struct {
	Players []duel.Person `json:"players"`
	More    bool          `json:"more"` // masih ada yang lain
	// Computers berarti sebagian isinya komputer yang tidak ditandai.
	Computers bool `json:"computers,omitempty"`
}

func (s *Server) active(p room.Player, seed uint32, limit int) *active {
	if limit <= 0 {
		limit = activeStep
	}
	limit = min(limit, activeMax)
	list, more := s.duels.Ready(p.ID, seed, limit)
	return &active{Players: list, More: more && limit < activeMax, Computers: s.duels.Filled()}
}

func (s *Server) person(p room.Player) duel.Person {
	who := duel.PersonOf(p)
	who.Status = s.duels.Status(p.ID)
	return who
}

var (
	errNoSuchPlayer = &room.Error{Code: "no_such_player", Message: "Pemain dengan kode itu tidak ditemukan."}
	errLoginFirst   = &room.Error{Code: "login_required", Message: "Masuk dengan Google dulu."}
	errGuest        = &room.Error{Code: "guest", Message: "Pemain itu belum masuk dengan Google."}
	errRequestGone  = &room.Error{Code: "request_gone", Message: "Permintaan itu sudah tidak ada."}
)

// friend mengubah pertemanan antara p dan pemilik kode, lalu memberi tahu
// keduanya supaya daftarnya dimuat ulang.
func (s *Server) friend(p room.Player, action, code string) error {
	other, ok := room.PlayerID(code)
	if !ok {
		return errNoSuchPlayer
	}
	if other == p.ID {
		return &room.Error{Code: "friend_self", Message: "Itu kodemu sendiri."}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	news := "" // untuk pihak lain
	var err error
	switch action {
	case "befriend":
		news, err = s.befriend(ctx, p, other)
	case "accept_friend":
		news, err = p.Name+" sekarang temanmu.", s.Players.AcceptFriend(ctx, p.ID, other)
	case "unfriend": // tanpa kabar: penolakan cukup terlihat dari daftarnya
		err = s.Players.RemoveFriend(ctx, p.ID, other)
	}
	if errors.Is(err, store.ErrNotFound) {
		err = errRequestGone
	}
	if err != nil {
		return err
	}
	s.duels.Send(p.ID, peopleChanged{Type: "people"})
	s.duels.Send(other, peopleChanged{Type: "people", Message: news})
	return nil
}

func (s *Server) befriend(ctx context.Context, p room.Player, other int64) (news string, err error) {
	if !s.asks.allow(p.Code()) {
		return "", &room.Error{Code: "slow_down", Message: "Terlalu banyak permintaan. Tunggu sebentar."}
	}
	switch q, err := s.Players.PlayerByID(ctx, other); {
	case errors.Is(err, store.ErrNotFound):
		return "", errNoSuchPlayer
	case err != nil:
		return "", err
	case !s.known(q).Member:
		return "", errGuest
	}
	accepted, changed, err := s.Players.Befriend(ctx, p.ID, other)
	switch {
	case errors.Is(err, store.ErrTooManyLinks):
		return "", &room.Error{Code: "too_many_friends", Message: "Daftar temanmu sudah penuh."}
	case err != nil:
		return "", err
	case accepted && !changed:
		return "", &room.Error{Code: "already_friends", Message: "Kalian sudah berteman."}
	case !changed:
		return "", &room.Error{Code: "already_asked", Message: "Permintaanmu masih menunggu dikonfirmasi."}
	case accepted:
		return p.Name + " sekarang temanmu.", nil
	}
	return p.Name + " ingin berteman denganmu.", nil
}
