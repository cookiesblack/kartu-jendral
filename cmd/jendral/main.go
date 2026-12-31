// Perintah jendral menjalankan server game serta migrasi dan seed database.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/config"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/server"
	"github.com/cookiesblack/kartu-jendral/internal/store"
	"github.com/cookiesblack/kartu-jendral/internal/terms"
	"github.com/cookiesblack/kartu-jendral/web"
)

const usage = `Pemakaian: jendral <perintah>

  serve            jalankan server game
  migrate          jalankan migrasi yang belum jalan
  migrate status   lihat migrasi yang sudah dan belum jalan
  migrate down     batalkan migrasi terakhir (datanya ikut terhapus)
  seed             isi aturan dan lawan komputer awal; yang sudah ada dibiarkan
  seed --force     sama, tapi kembalikan aturan ke isi awal
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Gagal:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	var action func(context.Context, config.Config, *store.Store) error
	switch arg(0) + " " + arg(1) {
	case "serve ":
		action = serve
	case "migrate ", "migrate up":
		action = migrateUp
	case "migrate down":
		action = migrateDown
	case "migrate status":
		action = migrateStatus
	case "seed ", "seed --force":
		action = func(ctx context.Context, _ config.Config, db *store.Store) error {
			if err := db.Seed(ctx, arg(1) == "--force"); err != nil {
				return err
			}
			fmt.Println("Seed selesai.")
			return nil
		}
	default:
		fmt.Print(usage)
		if len(args) > 0 && arg(0) != "help" {
			return fmt.Errorf("perintah tidak dikenal")
		}
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	return action(ctx, cfg, db)
}

func migrateUp(ctx context.Context, _ config.Config, db *store.Store) error {
	done, err := db.MigrateUp(ctx)
	for _, name := range done {
		fmt.Println("Jalan:", name)
	}
	if err == nil && len(done) == 0 {
		fmt.Println("Tidak ada migrasi baru.")
	}
	return err
}

func migrateDown(ctx context.Context, _ config.Config, db *store.Store) error {
	name, err := db.MigrateDown(ctx)
	if err != nil {
		return err
	}
	if name == "" {
		fmt.Println("Tidak ada migrasi untuk dibatalkan.")
	} else {
		fmt.Println("Dibatalkan:", name)
	}
	return nil
}

func migrateStatus(ctx context.Context, _ config.Config, db *store.Store) error {
	all, err := db.MigrationStatus(ctx)
	for _, m := range all {
		state := "belum jalan"
		if m.AppliedAt != nil {
			state = "jalan " + m.AppliedAt.Local().Format("2006-01-02 15:04:05")
		}
		fmt.Printf("%-30s %s\n", m.Name, state)
	}
	return err
}

func serve(ctx context.Context, cfg config.Config, db *store.Store) error {
	login, err := cfg.Google()
	if err != nil {
		return err
	}
	all, err := db.MigrationStatus(ctx)
	if err != nil {
		return err
	}
	for _, m := range all {
		if m.AppliedAt == nil {
			return fmt.Errorf("migrasi %s belum jalan, jalankan dulu: jendral migrate", m.Name)
		}
	}
	presets, err := db.Presets(ctx)
	if err != nil {
		return err
	}
	bots, err := db.Bots(ctx)
	if err != nil {
		return err
	}
	if len(presets) == 0 || len(bots) == 0 {
		return errors.New("aturan atau lawan komputer masih kosong, jalankan dulu: jendral seed")
	}
	taken, err := db.UsedNames(ctx, room.ComputerNames())
	if err != nil {
		return err
	}
	// Alamatnya dipakai dulu, supaya server kedua yang tidak sengaja dijalankan
	// berhenti di sini dan tidak mengambil room dari server yang sedang jalan.
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	saved, err := db.SavedRooms(ctx)
	if err != nil {
		return err
	}

	recorder := store.NewRecorder(db)
	rooms := room.NewManager(room.Options{Recorder: recorder, Bots: bots, Secret: []byte(cfg.DBPassword), TakenNames: taken, Permanent: room.DefaultPermanent(presets[0].Config)})
	kept := rooms.Restore(saved)
	if err := db.CloseOthers(ctx, kept); err != nil {
		return err
	}
	slog.Info("room diteruskan", "room", len(kept.Rooms), "sedang main", len(kept.Matches), "dilewati", len(saved)-len(kept.Rooms))
	app := &server.Server{Players: db, Rooms: rooms, Presets: presets, Terms: terms.Current(), Static: web.Dist(), TrustProxy: cfg.TrustProxy, Google: login, Computers: true}
	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second}

	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	slog.Info("server jalan", "alamat", cfg.Addr)
	if login != nil {
		slog.Info("login Google menyala", "buka game di", login.AppURL)
	} else {
		slog.Info("login Google mati, GOOGLE_CLIENT_ID belum diisi")
	}

	select {
	case err = <-failed:
	case <-ctx.Done():
		slog.Info("server berhenti")
	}
	rooms.Shutdown() // disimpan dulu, baru pemain diberi tahu
	app.Stop(2 * time.Second)
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(stopCtx) // WebSocket tidak ikut ditunggu
	recorder.Close()
	return err
}
