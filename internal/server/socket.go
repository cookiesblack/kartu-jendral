package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/cookiesblack/kartu-jendral/internal/bot"
	"github.com/cookiesblack/kartu-jendral/internal/duel"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
	"github.com/cookiesblack/kartu-jendral/internal/store"
)

const (
	authTimeout  = 10 * time.Second
	writeTimeout = 10 * time.Second
	pingEvery    = 15 * time.Second
	pingTimeout  = 10 * time.Second

	// Alasan tutup yang dikenali frontend.
	closeUnauthorized websocket.StatusCode = 4001
	closeReplaced     websocket.StatusCode = 4002
	closeTerms        websocket.StatusCode = 4003
)

// request adalah semua bentuk pesan dari pemain. ID dikembalikan di jawaban.
type request struct {
	ID    int             `json:"id"`
	Type  string          `json:"type"`
	Token string          `json:"token"`
	Code  string          `json:"code"`
	Rules json.RawMessage `json:"rules"`
	Bots  int             `json:"bots"`
	Level bot.Level       `json:"level"` // practice, kosong berarti sedang
	// Public dan MaxPlayers dipakai create. MaxPlayers 0 mengikuti aturan.
	Public     bool         `json:"public"`
	MaxPlayers int          `json:"max_players"`
	PIN        string       `json:"pin"`  // create, join, dan pin
	Name       string       `json:"name"` // nama room, untuk create dan name
	Seat       int          `json:"seat"`
	Turn       room.Turn    `json:"turn"`
	Cards      []rules.Card `json:"cards"`
	Player     string       `json:"player"` // kode pemain, untuk duel dan teman
	Challenge  int          `json:"challenge"`
	Accept     bool         `json:"accept"`
	Vote       int          `json:"vote"`
	Emoji      string       `json:"emoji"`
	Seed       uint32       `json:"seed"`  // active: urutan acak milik halaman itu
	Limit      int          `json:"limit"` // active: berapa pemain yang ditampilkan
	Page       int          `json:"page"`  // list dan active: nomor halaman, 0 untuk daftar di beranda
}

// reply menjawab satu permintaan. OK false selalu disertai Code dan Message.
type reply struct {
	Type    string         `json:"type"`
	ID      int            `json:"id"`
	OK      bool           `json:"ok"`
	Code    string         `json:"code,omitempty"`
	Message string         `json:"message,omitempty"`
	Kind    rules.Kind     `json:"kind,omitempty"`    // jawaban check
	Cards   []rules.Card   `json:"cards,omitempty"`   // jawaban hint
	Declare bool           `json:"declare,omitempty"` // jawaban hint
	Rooms   []room.Listing `json:"rooms,omitempty"`   // jawaban list
	People  *people        `json:"people,omitempty"`  // jawaban people
	Active  *active        `json:"active,omitempty"`  // jawaban active
	Page    int            `json:"page,omitempty"`    // halaman yang dikirim, kalau diminta per halaman
	Pages   int            `json:"pages,omitempty"`   // jumlah seluruh halamannya
}

// hello adalah pesan pertama. Browser memuat ulang halamannya kalau build
// berubah sejak halaman itu dibuka.
type hello struct {
	Type  string `json:"type"`
	Build string `json:"build"`
}

// stopper mencatat sambungan yang masih terbuka, supaya semuanya bisa ditutup
// dengan alasan yang benar saat server berhenti.
type stopper struct {
	mu       sync.Mutex
	stopping bool
	open     map[*client]bool
	wg       sync.WaitGroup
}

func (s *stopper) add(c *client) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return false
	}
	if s.open == nil {
		s.open = map[*client]bool{}
	}
	s.open[c] = true
	s.wg.Add(1)
	return true
}

func (s *stopper) done(c *client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.open, c)
	s.wg.Done()
}

// Stop menutup semua sambungan pemain, dan menunggu paling lama limit sampai
// browsernya tahu server sedang diperbarui.
func (s *Server) Stop(limit time.Duration) {
	s.stop.mu.Lock()
	s.stop.stopping = true
	for c := range s.stop.open {
		c.cancel(errStopping)
	}
	s.stop.mu.Unlock()
	closed := make(chan struct{})
	go func() { s.stop.wg.Wait(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(limit):
	}
}

// client menghubungkan satu WebSocket dengan paket room.
type client struct {
	ip     string
	out    chan []byte
	cancel context.CancelCauseFunc
}

var (
	errReplaced = errors.New("dibuka di tempat lain")
	errStopping = errors.New("server sedang diperbarui")
	errTooSlow  = errors.New("sambungan terlalu lambat")
	errTerms    = errors.New("ketentuan belum disetujui")
)

// Send mengubah pesan menjadi JSON saat itu juga, karena isinya dijaga kunci
// room. Sambungan yang antreannya penuh diputus; pemain akan tersambung ulang
// dan menerima keadaan terbaru.
func (c *client) Send(msg any) {
	b, err := json.Marshal(msg)
	if err != nil {
		slog.Error("pesan tidak bisa disusun", "error", err)
		return
	}
	select {
	case c.out <- b:
	default:
		c.cancel(errTooSlow)
	}
}

func (c *client) Replaced() { c.cancel(errReplaced) }

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil) // Origin harus sama dengan Host
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4096)

	player, err := s.authenticate(r.Context(), conn)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			conn.Close(closeUnauthorized, "sesi tidak dikenal")
		case errors.Is(err, errTerms):
			conn.Close(closeTerms, "ketentuan belum disetujui")
		default:
			conn.Close(websocket.StatusPolicyViolation, "gagal masuk")
		}
		return
	}

	ctx, cancel := context.WithCancelCause(r.Context())
	defer cancel(nil)
	c := &client{ip: s.clientIP(r), out: make(chan []byte, 64), cancel: cancel}
	if !s.stop.add(c) {
		conn.Close(websocket.StatusServiceRestart, "server sedang diperbarui")
		return
	}
	go func() {
		defer s.stop.done(c)
		c.write(ctx, conn)
	}()
	c.Send(hello{Type: "hello", Build: s.build})

	s.seen(r, player.ID)
	s.Rooms.ReserveName(player.Name)
	s.Rooms.Connect(player, c)
	defer s.Rooms.Disconnect(player, c)
	if player.Member { // tamu tidak bisa ditantang, jadi tidak perlu terlihat online
		s.duels.Join(player, c)
		defer s.duels.Leave(player, c)
	}
	s.read(ctx, conn, player, c)
}

func (s *Server) authenticate(ctx context.Context, conn *websocket.Conn) (room.Player, error) {
	ctx, cancel := context.WithTimeout(ctx, authTimeout)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		return room.Player{}, err
	}
	var req request
	if json.Unmarshal(data, &req) != nil || req.Type != "auth" {
		return room.Player{}, errors.New("pesan pertama harus auth")
	}
	p, err := s.Players.PlayerByToken(ctx, req.Token)
	if err != nil {
		return p, err
	}
	accepted, err := s.Players.AcceptedTerms(ctx, p.ID)
	if err == nil && accepted != s.Terms.Version {
		err = errTerms // tanpa ini permainan tidak bisa dimasuki lewat jalan lain
	}
	return s.known(p), err
}

func (c *client) write(ctx context.Context, conn *websocket.Conn) {
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			switch cause := context.Cause(ctx); {
			case errors.Is(cause, errReplaced):
				conn.Close(closeReplaced, "dibuka di tempat lain")
			case errors.Is(cause, errStopping):
				conn.Close(websocket.StatusServiceRestart, "server sedang diperbarui")
			default:
				conn.CloseNow()
			}
			return
		case b := <-c.out:
			// Tidak ikut batal bersama ctx, karena tulisan yang terpotong memutus
			// sambungan sebelum alasan tutupnya terkirim.
			wctx, done := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
			err := conn.Write(wctx, websocket.MessageText, b)
			done()
			if err != nil {
				c.cancel(err)
			}
		case <-ping.C:
			pctx, done := context.WithTimeout(context.WithoutCancel(ctx), pingTimeout)
			err := conn.Ping(pctx)
			done()
			if err != nil {
				c.cancel(err)
			}
		}
	}
}

func (s *Server) read(ctx context.Context, conn *websocket.Conn, p room.Player, c *client) {
	burst := 3 * s.MessageRate
	tokens, last := burst, time.Now()
	for {
		// Pembacaan sengaja tidak memakai ctx: ctx yang batal akan memutus
		// sambungan sebelum alasan tutup sempat terkirim.
		_, data, err := conn.Read(context.WithoutCancel(ctx))
		if err != nil || ctx.Err() != nil {
			return
		}
		now := time.Now()
		tokens = min(burst, tokens+now.Sub(last).Seconds()*s.MessageRate) - 1
		last = now
		if tokens < 0 {
			conn.Close(websocket.StatusPolicyViolation, "terlalu banyak pesan")
			return
		}
		var req request
		if err := json.Unmarshal(data, &req); err != nil {
			c.Send(reply{Type: "reply", ID: req.ID, Code: "bad_request", Message: "Pesan tidak terbaca."})
			continue
		}
		res := reply{Type: "reply", ID: req.ID, OK: true}
		if err := s.handle(p, c, req, &res); err != nil {
			res.OK = false
			var re *rules.Error
			var me *room.Error
			switch {
			case errors.As(err, &re):
				res.Code, res.Message = re.Code, re.Message
			case errors.As(err, &me):
				res.Code, res.Message = me.Code, me.Message
			default:
				slog.Error("pesan gagal diproses", "type", req.Type, "error", err)
				res.Code, res.Message = "server_error", "Server sedang bermasalah. Coba lagi."
			}
		}
		c.Send(res)
	}
}

func (s *Server) handle(p room.Player, c *client, req request, res *reply) error {
	switch req.Type {
	case "challenge", "answer", "befriend", "accept_friend", "unfriend":
		if !p.Member {
			return errLoginFirst
		}
	}
	switch req.Type {
	case "ping": // frontend memastikan sambungan masih hidup setelah layar menyala
		return nil
	case "create", "practice":
		p = s.refresh(p)
		cfg, err := s.readRules(req.Rules)
		if err != nil {
			return err
		}
		mode := room.ModePrivate
		switch {
		case req.Type == "practice":
			mode = room.ModePractice
		case req.Public:
			mode = room.ModePublic
		}
		if req.MaxPlayers != 0 {
			cfg.MaxPlayers = req.MaxPlayers
		}
		return s.entered(p, s.Rooms.Create(p, c, mode, cfg, req.Bots, req.Level, req.Name, req.PIN))
	case "list":
		all := s.Rooms.PublicRooms(p)
		if req.Page > 0 {
			res.Rooms, res.Page, res.Pages = pageOf(all, req.Page)
		} else {
			res.Rooms = all[:min(len(all), maxListings)]
		}
		return nil
	case "join":
		p = s.refresh(p)
		return s.entered(p, s.Rooms.Join(p, c, req.Code, req.PIN, c.ip))
	case "watch": // menonton room publik
		return s.Rooms.Watch(p, c, req.Code, req.PIN, c.ip)
	case "pin": // kosong berarti dihapus
		return s.Rooms.SetPIN(p, req.PIN)
	case "name": // kosong kembali ke nama pembuat room
		return s.Rooms.SetName(p, req.Name)
	case "leave":
		return s.Rooms.Leave(p)
	case "add_bot":
		return s.Rooms.AddBot(p)
	case "kick":
		return s.Rooms.Kick(p, req.Seat)
	case "rules":
		if len(req.Rules) == 0 || string(req.Rules) == "null" {
			return &room.Error{Code: "bad_request", Message: "Aturan kosong."}
		}
		cfg, err := s.readRules(req.Rules)
		if err != nil {
			return err
		}
		return s.Rooms.SetRules(p, cfg)
	case "start":
		return s.Rooms.Start(p)
	case "dealt": // animasi pembagian kartu selesai atau dilewati
		return s.Rooms.Dealt(p, req.Turn.Match)
	case "play":
		return s.Rooms.Play(p, req.Turn, req.Cards)
	case "pass":
		return s.Rooms.Pass(p, req.Turn)
	case "declare":
		return s.Rooms.Declare(p, req.Turn)
	case "draw": // tarik kartu sisa
		return s.Rooms.Draw(p, req.Turn)
	case "emote":
		return s.Rooms.Emote(p, req.Emoji)
	case "reshuffle": // usul kocok ulang
		return s.Rooms.Reshuffle(p, req.Turn.Match)
	case "vote":
		return s.Rooms.Vote(p, req.Vote, req.Accept)
	case "ready": // siap main di room permanen, atau batal
		return s.Rooms.Ready(p, req.Accept)
	case "rematch":
		return s.Rooms.Rematch(p)
	case "lobby":
		return s.Rooms.BackToLobby(p)
	case "check":
		combo, err := s.Rooms.Check(p, req.Cards)
		res.Kind = combo.Kind
		return err
	case "hint":
		d, err := s.Rooms.Hint(p)
		res.Cards, res.Declare = d.Cards, d.Declare
		return err
	case "people":
		out, err := s.people(p)
		res.People = out
		return err
	case "active":
		if req.Page > 0 {
			all, _ := s.duels.Ready(p.ID, req.Seed, math.MaxInt)
			res.Active = &active{Computers: s.duels.Filled()}
			res.Active.Players, res.Page, res.Pages = pageOf(all, req.Page)
		} else {
			res.Active = s.active(p, req.Seed, req.Limit)
		}
		return nil
	case "challenge":
		id, ok := room.PlayerID(req.Player)
		if !ok {
			return duel.ErrOffline
		}
		return s.duels.Challenge(s.refresh(p), c, id)
	case "answer":
		return s.duels.Answer(s.refresh(p), c, req.Challenge, req.Accept)
	case "cancel":
		s.duels.Cancel(p)
		return nil
	case "befriend", "accept_friend", "unfriend":
		return s.friend(s.refresh(p), req.Type, req.Player)
	}
	return &room.Error{Code: "bad_request", Message: "Perintah tidak dikenal."}
}

const (
	maxListings = 50 // room di beranda
	pageSize    = 20 // baris per halaman di halaman Room publik dan Pemain aktif
)

// pageOf memotong all menjadi halaman at. Nomor yang melewati ujung daftar
// mendapat halaman terakhir, karena daftarnya bisa memendek sewaktu-waktu.
func pageOf[T any](all []T, page int) (rows []T, at, pages int) {
	pages = max(1, (len(all)+pageSize-1)/pageSize)
	at = min(max(page, 1), pages)
	return all[(at-1)*pageSize : min(at*pageSize, len(all))], at, pages
}

// readRules membaca aturan dari browser. Yang tidak disebut mengikuti aturan
// bawaan, supaya tab yang dibuka sebelum server diperbarui tidak diam-diam
// mematikan aturan yang belum dikenalnya.
func (s *Server) readRules(raw json.RawMessage) (rules.Config, error) {
	cfg := s.Presets[0].Config
	if len(raw) > 0 && json.Unmarshal(raw, &cfg) != nil {
		return cfg, &room.Error{Code: "bad_request", Message: "Aturan tidak terbaca."}
	}
	return cfg, nil
}

// entered menggugurkan tantangan duel pemain yang baru saja masuk ke room.
func (s *Server) entered(p room.Player, err error) error {
	if err == nil {
		s.duels.Entered(p)
	}
	return err
}

// refresh membaca ulang nama dan avatar, karena bisa diganti lewat /api/me
// sesudah sambungan ini dibuka.
func (s *Server) refresh(p room.Player) room.Player {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if fresh, err := s.Players.PlayerByID(ctx, p.ID); err == nil {
		return s.known(fresh)
	}
	return p
}
