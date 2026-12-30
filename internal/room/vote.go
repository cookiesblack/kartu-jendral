package room

import (
	"fmt"
	"time"
)

var ErrVoting = &Error{"voting", "Permainan berhenti sebentar, masih ada usulan kocok ulang."}

// vote adalah usulan mengocok ulang kartu di tengah permainan. Selama masih
// berjalan, tidak ada yang bisa mengeluarkan kartu dan waktu giliran berhenti.
type vote struct {
	id       int
	by       *seat
	yes      map[*seat]bool
	spent    time.Duration // waktu giliran yang sudah terpakai saat diusulkan
	deadline time.Time
	timer    *time.Timer
}

// agreed melaporkan apakah kursi s tidak perlu ditunggu lagi. Komputer selalu
// setuju, juga yang menggantikan pemain yang sudah keluar.
func (v *vote) agreed(s *seat) bool { return !s.human() || v.yes[s] }

// Reshuffle mengusulkan kocok ulang di pertandingan match. Kartunya langsung
// dikocok kalau tidak ada orang lain yang perlu ditanya.
func (m *Manager) Reshuffle(p Player, match int) error {
	return m.inRoom(p, func(r *Room, i int) error {
		s := r.seats[i]
		switch {
		case r.status != StatusPlaying:
			return ErrNotPlaying
		case match != r.matchNo:
			return ErrStale
		case r.dealing:
			return ErrDealing
		case r.vote != nil: // mengusulkan hal yang sama berarti setuju
			r.vote.yes[s] = true
			r.tally()
			r.broadcast()
			return nil
		}
		if wait := time.Until(s.proposeAt); wait > 0 {
			return &Error{"vote_wait", fmt.Sprintf("Usulanmu baru saja tidak disetujui. Coba lagi %d detik lagi.", int(wait.Seconds())+1)}
		}
		r.voteID++
		v := &vote{
			id: r.voteID, by: s, yes: map[*seat]bool{s: true},
			spent: time.Since(r.turnStarted), deadline: time.Now().Add(r.opts.VoteTime),
		}
		r.vote = v
		r.stopTimer()
		v.timer = time.AfterFunc(r.opts.VoteTime, func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.closed || r.vote != v {
				return
			}
			r.cancelVote()
			r.broadcast()
		})
		r.tally()
		r.broadcast()
		return nil
	})
}

// Vote menjawab usulan id. Satu penolakan membatalkannya, begitu juga kalau
// pengusulnya berubah pikiran.
func (m *Manager) Vote(p Player, id int, yes bool) error {
	return m.inRoom(p, func(r *Room, i int) error {
		if r.vote == nil || r.vote.id != id {
			return &Error{"vote_over", "Usulan kocok ulang itu sudah selesai."}
		}
		if yes {
			r.vote.yes[r.seats[i]] = true
			r.tally()
		} else {
			r.cancelVote()
		}
		r.broadcast()
		return nil
	})
}

// tally mengocok ulang kalau semua orang yang masih duduk sudah setuju.
func (r *Room) tally() {
	if r.vote == nil {
		return
	}
	for _, s := range r.seats {
		if !r.vote.agreed(s) {
			return
		}
	}
	r.stopVote()
	aborted := r.record() // tanpa peringkat, jadi tidak dihitung menang atau kalah
	aborted.EndedAt = time.Now()
	r.dealer-- // kartu pertama ke kursi yang sama
	r.opts.Recorder.MatchEnded(aborted)
	if err := r.startMatch(); err != nil { // aturannya sudah dipakai barusan
		r.opts.Log("kocok ulang gagal", "room", r.code, "error", err)
	}
}

// cancelVote melanjutkan permainan dengan sisa waktu giliran sebelum usulan.
func (r *Room) cancelVote() {
	v := r.vote
	r.stopVote()
	v.by.proposeAt = time.Now().Add(r.opts.VoteCooldown)
	r.turnStarted = time.Now().Add(-v.spent)
	r.schedule()
}

func (r *Room) stopVote() {
	if r.vote != nil {
		r.vote.timer.Stop()
		r.vote = nil
	}
}

// VoteView adalah usulan kocok ulang yang sedang berjalan.
type VoteView struct {
	ID         int    `json:"id"`
	By         int    `json:"by"`
	Agreed     []bool `json:"agreed"` // false berarti masih ditunggu
	TimeLeftMS int64  `json:"time_left_ms"`
}

func (r *Room) voteView() *VoteView {
	if r.vote == nil {
		return nil
	}
	v := &VoteView{ID: r.vote.id, TimeLeftMS: max(1, time.Until(r.vote.deadline).Milliseconds())}
	for i, s := range r.seats {
		if s == r.vote.by {
			v.By = i
		}
		v.Agreed = append(v.Agreed, r.vote.agreed(s))
	}
	return v
}
