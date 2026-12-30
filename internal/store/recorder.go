package store

import (
	"context"
	"log/slog"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

// Recorder menulis kejadian room ke database lewat satu antrean, supaya meja
// permainan tidak pernah menunggu database. Urutannya terjaga.
type Recorder struct {
	store *Store
	queue chan job
	done  chan struct{}
}

type job struct {
	name string
	run  func(context.Context) error
}

func NewRecorder(s *Store) *Recorder {
	r := &Recorder{store: s, queue: make(chan job, 4096), done: make(chan struct{})}
	go r.loop()
	return r
}

func (r *Recorder) loop() {
	defer close(r.done)
	for j := range r.queue {
		var err error
		for attempt := range 3 {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err = j.run(ctx)
			cancel()
			if err == nil {
				break
			}
			time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
		}
		if err != nil {
			slog.Error("gagal menyimpan", "kejadian", j.name, "error", err)
		}
	}
}

func (r *Recorder) put(name string, run func(context.Context) error) {
	select {
	case r.queue <- job{name, run}:
	default:
		slog.Error("antrean simpan penuh, data dilewati", "kejadian", name)
	}
}

// Close menunggu semua yang sudah masuk antrean selesai ditulis. Panggil
// setelah semua room ditutup.
func (r *Recorder) Close() {
	close(r.queue)
	<-r.done
}

func (r *Recorder) RoomOpened(rec room.RoomRecord) {
	r.put("room dibuka", func(ctx context.Context) error { return r.store.roomOpened(ctx, rec) })
}

func (r *Recorder) RoomClosed(id string, at time.Time) {
	r.put("room ditutup", func(ctx context.Context) error { return r.store.roomClosed(ctx, id, at) })
}

// RoomSaved menolak kalau antreannya hampir penuh, karena keadaan berikutnya
// tetap akan memuat semuanya, sedangkan kejadian lain tidak bisa diulang.
func (r *Recorder) RoomSaved(s room.SavedRoom) bool {
	if len(r.queue) > cap(r.queue)*3/4 {
		return false
	}
	r.put("room disimpan", func(ctx context.Context) error { return r.store.roomSaved(ctx, s) })
	return true
}

func (r *Recorder) MatchStarted(rec room.MatchRecord) {
	r.put("pertandingan mulai", func(ctx context.Context) error { return r.store.matchStarted(ctx, rec) })
}

func (r *Recorder) MatchEnded(rec room.MatchRecord) {
	r.put("pertandingan selesai", func(ctx context.Context) error { return r.store.matchEnded(ctx, rec) })
}
