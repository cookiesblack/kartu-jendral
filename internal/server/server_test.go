package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"github.com/cookiesblack/kartu-jendral/internal/bot"
	"github.com/cookiesblack/kartu-jendral/internal/duel"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
	"github.com/cookiesblack/kartu-jendral/internal/store"
	"github.com/cookiesblack/kartu-jendral/internal/terms"
)

// memPlayers menggantikan database untuk tes.
type memPlayers struct {
	mu    sync.Mutex
	list  []room.Player
	terms []string
	ips   []string // "nomor alamat"
	top   []store.Record
	links map[[2]int64]*link // nomor kecil dulu
	subs  map[string]int64   // pemilik akun Google
	spent map[string]bool    // token yang sudah tidak berlaku
	extra int                // sesi tambahan yang pernah dibuka
}

// session membuka sesi tambahan. Dipanggil dengan kunci dipegang.
func (m *memPlayers) session(id int64) string {
	m.extra++
	return fmt.Sprintf("token-%d-%d", id, m.extra)
}

func (m *memPlayers) GoogleLogin(_ context.Context, sub string, guest int64) (room.Player, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := m.subs[sub]
	if id == 0 {
		if guest == 0 || m.list[guest-1].Member {
			return room.Player{}, "", store.ErrNotFound
		}
		id = guest
		m.own(sub, id)
		m.spent[fmt.Sprintf("token-%d", id)] = true
	}
	return m.list[id-1], m.session(id), nil
}

func (m *memPlayers) own(sub string, id int64) {
	if m.subs == nil {
		m.subs, m.spent = map[string]int64{}, map[string]bool{}
	}
	m.subs[sub] = id
	m.list[id-1].Member = true
}

func (m *memPlayers) Logout(_ context.Context, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.spent[token] = true
	return nil
}

type link struct {
	by       int64
	accepted bool
}

func (m *memPlayers) SeenIP(_ context.Context, id int64, ip string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ips = append(m.ips, fmt.Sprint(id, " ", ip))
	return nil
}

func (m *memPlayers) Top(_ context.Context, limit int, members bool) (out []store.Record, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.top {
		if len(out) < limit && (!members || m.list[r.ID-1].Member) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memPlayers) Links(_ context.Context, id int64) (out []store.Link, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, l := range m.links {
		if k[0] == id || k[1] == id {
			out = append(out, store.Link{Player: m.list[k[0]+k[1]-id-1], Accepted: l.accepted, Mine: l.by == id})
		}
	}
	return out, nil
}

func (m *memPlayers) Befriend(_ context.Context, from, to int64) (bool, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := [2]int64{min(from, to), max(from, to)}
	l := m.links[k]
	if l == nil {
		if m.links == nil {
			m.links = map[[2]int64]*link{}
		}
		m.links[k] = &link{by: from}
		return false, true, nil
	}
	changed := !l.accepted && l.by != from
	l.accepted = l.accepted || changed
	return l.accepted, changed, nil
}

func (m *memPlayers) AcceptFriend(_ context.Context, id, from int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.links[[2]int64{min(id, from), max(id, from)}]
	if l == nil || l.accepted || l.by != from {
		return store.ErrNotFound
	}
	l.accepted = true
	return nil
}

func (m *memPlayers) RemoveFriend(_ context.Context, id, other int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := [2]int64{min(id, other), max(id, other)}
	if m.links[k] == nil {
		return store.ErrNotFound
	}
	delete(m.links, k)
	return nil
}

func (m *memPlayers) CreatePlayer(_ context.Context, name, avatar, terms, sub string) (room.Player, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := room.Player{ID: int64(len(m.list) + 1), Name: name, Avatar: avatar}
	m.list = append(m.list, p)
	m.terms = append(m.terms, terms)
	if sub != "" {
		m.own(sub, p.ID)
		p.Member = true
	}
	return p, fmt.Sprintf("token-%d", p.ID), nil
}

func (m *memPlayers) PlayerByToken(ctx context.Context, token string) (room.Player, error) {
	m.mu.Lock()
	spent := m.spent[token]
	m.mu.Unlock()
	if spent {
		return room.Player{}, store.ErrNotFound
	}
	var id int64
	if _, err := fmt.Sscanf(token, "token-%d", &id); err != nil {
		return room.Player{}, store.ErrNotFound
	}
	return m.PlayerByID(ctx, id)
}

func (m *memPlayers) PlayerByID(_ context.Context, id int64) (room.Player, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id < 1 || int(id) > len(m.list) {
		return room.Player{}, store.ErrNotFound
	}
	return m.list[id-1], nil
}

func (m *memPlayers) UpdatePlayer(_ context.Context, p room.Player) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list[p.ID-1] = p
	return nil
}

func (m *memPlayers) AcceptedTerms(_ context.Context, id int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.terms[id-1], nil
}

func (m *memPlayers) AcceptTerms(_ context.Context, id int64, version string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.terms[id-1] = version
	return nil
}

type memRecorder struct {
	mu      sync.Mutex
	opened  []room.RoomRecord
	closed  []string
	started []room.MatchRecord
	ended   []room.MatchRecord
	saved   map[string][]byte
}

func (r *memRecorder) RoomSaved(s room.SavedRoom) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.saved == nil {
		r.saved = map[string][]byte{}
	}
	r.saved[s.ID] = s.State
	return true
}

func (r *memRecorder) RoomOpened(x room.RoomRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.opened = append(r.opened, x)
}
func (r *memRecorder) RoomClosed(id string, _ time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = append(r.closed, id)
	delete(r.saved, id)
}
func (r *memRecorder) MatchStarted(x room.MatchRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.started = append(r.started, x)
}
func (r *memRecorder) MatchEnded(x room.MatchRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ended = append(r.ended, x)
}

type env struct {
	t   *testing.T
	url string
	srv *Server
	rec *memRecorder

	mu    sync.Mutex
	decks [][]rules.Card // urutan dek tiap pertandingan
}

func newEnv(t *testing.T, mut ...func(*room.Options)) *env {
	return newEnvWith(t, func(*Server) {}, mut...)
}

func newEnvRate(t *testing.T, rate float64, mut ...func(*room.Options)) *env {
	return newEnvWith(t, func(s *Server) { s.MessageRate = rate }, mut...)
}

func newEnvWith(t *testing.T, set func(*Server), mut ...func(*room.Options)) *env {
	e := &env{t: t, rec: &memRecorder{}}
	opts := room.Options{
		Recorder:        e.rec,
		BotDelay:        func() time.Duration { return time.Millisecond },
		DisconnectGrace: 50 * time.Millisecond,
		DealLimit:       -1, // diuji di deal_test.go
	}
	for _, m := range mut {
		m(&opts)
	}
	shuffle := opts.Shuffle
	if shuffle == nil {
		shuffle = room.SecureShuffle
	}
	opts.Shuffle = func(d []rules.Card) {
		shuffle(d)
		e.mu.Lock()
		defer e.mu.Unlock()
		e.decks = append(e.decks, slices.Clone(d))
	}
	rooms := room.NewManager(opts)
	s := &Server{
		Players: &memPlayers{}, Rooms: rooms, Presets: store.SeedPresets(),
		MessageRate: 1e6, // pemain tes jauh lebih cepat dari manusia
		Terms:       terms.Current(),
		Static: fstest.MapFS{
			"index.html":     {Data: []byte("<!doctype html><title>Jendral</title>")},
			"assets/app.js":  {Data: []byte("1")},
			"assets/app.css": {Data: []byte(strings.Repeat(".a{}", 100))},
		},
	}
	set(s)
	e.srv = s
	srv := httptest.NewServer(s.Handler())
	e.url = srv.URL
	t.Cleanup(func() { rooms.Shutdown(); srv.CloseClientConnections(); srv.Close() })
	return e
}

func (e *env) signup(name string) string {
	e.t.Helper()
	res, err := http.Post(e.url+"/api/players", "application/json",
		strings.NewReader(fmt.Sprintf(`{"name":%q,"avatar":"yaki","terms":%q}`, name, e.srv.Terms.Version)))
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct{ Token string }
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Token == "" {
		e.t.Fatalf("daftar pemain gagal: %d %v", res.StatusCode, err)
	}
	return out.Token
}

// player adalah pemain tes yang berbicara lewat WebSocket sungguhan.
type player struct {
	t     *testing.T
	token string
	conn  *websocket.Conn
	id    int
	room  *room.View
	duel  duel.Message
	news  []string // semua kabar duel dan teman
	raw   []string // semua pesan mentah yang pernah diterima
}

func (e *env) dial(token string) *player {
	e.t.Helper()
	conn, _, err := websocket.Dial(e.t.Context(), "ws"+strings.TrimPrefix(e.url, "http")+"/ws", nil)
	if err != nil {
		e.t.Fatal(err)
	}
	conn.SetReadLimit(1 << 20)
	p := &player{t: e.t, token: token, conn: conn}
	p.write(map[string]any{"type": "auth", "token": token})
	return p
}

func (e *env) join(name string) *player {
	e.t.Helper()
	p := e.dial(e.signup(name))
	p.read() // room: null
	return p
}

func (p *player) write(msg map[string]any) {
	p.t.Helper()
	b, _ := json.Marshal(msg)
	if err := p.conn.Write(p.t.Context(), websocket.MessageText, b); err != nil {
		p.t.Fatal(err)
	}
}

// read membaca satu pesan. Hasilnya nil kalau pesannya keadaan room.
func (p *player) read() *reply {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), 5*time.Second)
	defer cancel()
	_, b, err := p.conn.Read(ctx)
	if err != nil {
		p.t.Fatalf("baca: %v", err)
	}
	p.raw = append(p.raw, string(b))
	var head struct{ Type string }
	json.Unmarshal(b, &head)
	if head.Type == "room" {
		var m room.RoomMessage
		if err := json.Unmarshal(b, &m); err != nil {
			p.t.Fatal(err)
		}
		p.room = m.Room
		return nil
	}
	switch head.Type {
	case "hello": // selalu disusul keadaan room
		return p.read()
	case "duel":
		p.duel = duel.Message{}
		json.Unmarshal(b, &p.duel)
		p.news = append(p.news, p.duel.Reason)
		return nil
	case "people":
		var m peopleChanged
		json.Unmarshal(b, &m)
		p.news = append(p.news, m.Message)
		return nil
	}
	var r reply
	if err := json.Unmarshal(b, &r); err != nil {
		p.t.Fatal(err)
	}
	return &r
}

func (p *player) ask(kind string, extra ...any) reply {
	p.t.Helper()
	p.id++
	msg := map[string]any{"id": p.id, "type": kind}
	for i := 0; i < len(extra); i += 2 {
		msg[extra[i].(string)] = extra[i+1]
	}
	p.write(msg)
	for {
		if r := p.read(); r != nil && r.ID == p.id {
			return *r
		}
	}
}

func (p *player) must(kind string, extra ...any) reply {
	p.t.Helper()
	r := p.ask(kind, extra...)
	if !r.OK {
		p.t.Fatalf("%s ditolak: %s %s", kind, r.Code, r.Message)
	}
	return r
}

func (p *player) until(what string, ok func(*room.View) bool) {
	p.t.Helper()
	for !(p.room != nil && ok(p.room)) {
		p.read()
	}
}

func (p *player) turn() room.Turn { return room.Turn{Match: p.room.Match.No, Seq: p.room.Match.Seq} }

func myTurn(v *room.View) bool { return dealt(v) && v.Match.Turn == v.You }
func finished(v *room.View) bool {
	return v.Status == room.StatusFinished
}

// playOne memainkan saran server pada giliran sendiri, dan sesekali menarik
// kartu sisa kalau boleh.
func (p *player) playOne() {
	p.t.Helper()
	if m := p.room.Match; m.Mine.CanDraw && m.Seq%3 == 0 {
		p.must("draw", "turn", p.turn())
		return
	}
	h := p.must("hint")
	switch {
	case h.Declare:
		p.must("declare", "turn", p.turn())
	case len(h.Cards) > 0:
		p.must("play", "turn", p.turn(), "cards", h.Cards)
	default:
		p.must("pass", "turn", p.turn())
	}
}

// finishMatch dijalankan satu goroutine per pemain sampai pertandingan selesai.
func finishMatch(ps ...*player) {
	var wg sync.WaitGroup
	for _, p := range ps {
		wg.Go(func() {
			for {
				p.until("giliran atau selesai", func(v *room.View) bool { return myTurn(v) || finished(v) })
				if finished(p.room) {
					return
				}
				p.playOne()
			}
		})
	}
	wg.Wait()
}

func table(e *env, n int, mut func(*rules.Config)) []*player {
	e.t.Helper()
	ps := []*player{e.join("Pemain 1")}
	cfg := rules.DefaultConfig()
	cfg.TurnSeconds = 0
	if mut != nil {
		mut(&cfg)
	}
	ps[0].must("create", "rules", cfg)
	for i := 2; i <= n; i++ {
		p := e.join(fmt.Sprintf("Pemain %d", i))
		p.must("join", "code", strings.ToLower(ps[0].room.Code))
		ps = append(ps, p)
	}
	ps[0].until("room penuh", func(v *room.View) bool { return len(v.Seats) == n })
	return ps
}

var cardCode = regexp.MustCompile(`"([3-9TJQKA2][CDHS]|J[BR])"`)

// Inti kerahasiaan: setiap pesan mentah yang diterima tiap pemain, sepanjang
// pertandingan dan ulangannya, hanya boleh memuat kartunya sendiri atau kartu
// yang sudah dibuka di meja saat pesan itu dikirim.
func TestNoPayloadLeaksOtherHands(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*rules.Config)
	}{
		{"aturan bawaan", nil},
		{"semua peringkat, bom", func(c *rules.Config) { c.EndMode = rules.EndRankAll; c.FourKind = rules.FourBomb }},
		{"empat sama saat dibagi", func(c *rules.Config) { c.FourKind = rules.FourInstant }},
		{"dua pack", func(c *rules.Config) { c.Packs = 2 }},
		{"tarik kartu sisa", func(c *rules.Config) { c.MaxHand, c.DrawLeftover = 7, true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, dealLimit(20*time.Millisecond)) // pesan selama pembagian ikut diperiksa
			const n, rounds = 3, 3
			ps := table(e, n, tc.mut)
			limit := rules.HardMaxHand
			if rule := ps[0].room.Rules; rule.MaxHand > 0 {
				limit = rule.MaxHand
			}
			ps[0].must("start")
			for round := 1; ; round++ {
				finishMatch(ps...)
				if round == rounds {
					break
				}
				var wg sync.WaitGroup
				for _, p := range ps {
					wg.Go(func() {
						p.must("rematch")
						p.until("pertandingan ulang", func(v *room.View) bool { return v.Match != nil && v.Match.No == round+1 })
					})
				}
				wg.Wait()
			}

			checked := 0
			for me, p := range ps {
				for _, raw := range p.raw {
					var msg map[string]any
					json.Unmarshal([]byte(raw), &msg)
					no, seq := 0, 0
					if r, _ := msg["room"].(map[string]any); r != nil {
						delete(r, "rules") // memuat kode kartu pembuka, bukan kartu siapa pun
						m, _ := r["match"].(map[string]any)
						if m == nil {
							continue
						}
						no, seq = int(m["no"].(float64)), int(m["seq"].(float64))
					} else {
						continue // jawaban hint diperiksa di bawah
					}
					allowed := map[string]bool{}
					deck, first := e.decks[no-1], (no-1)%n
					for i, c := range deck {
						if (first+i)%n == me && i < limit*n { // sisanya tidak dibagikan
							allowed[c.String()] = true
						}
					}
					drawn := limit * n // kartu sisa ditarik urut dari sini
					for _, a := range e.rec.ended[no-1].History[:seq] {
						if a.Kind == rules.ActDraw {
							if a.Seat == me {
								allowed[deck[drawn].String()] = true
							}
							drawn++
						}
						if a.Combo != nil {
							for _, c := range a.Combo.Cards {
								allowed[c.String()] = true
							}
						}
					}
					b, _ := json.Marshal(msg)
					for _, f := range cardCode.FindAllStringSubmatch(string(b), -1) {
						checked++
						if !allowed[f[1]] {
							t.Fatalf("pemain %d melihat %s di pertandingan %d langkah %d:\n%s", me, f[1], no, seq, raw)
						}
					}
				}
			}
			if checked < 100 {
				t.Fatalf("hanya %d kartu diperiksa, tes tidak berarti", checked)
			}
			t.Logf("%d kemunculan kartu diperiksa", checked)
		})
	}
}

func TestPrivateRoomFullMatchAndRematch(t *testing.T) {
	e := newEnv(t)
	ps := table(e, 4, nil)

	if r := ps[1].ask("start"); r.Code != "not_host" {
		t.Fatalf("bukan pembuat room bisa memulai: %+v", r)
	}
	late := e.join("Kelima")
	if r := late.ask("join", "code", ps[0].room.Code); r.Code != "room_full" {
		t.Fatalf("mau room_full, dapat %+v", r)
	}
	if r := late.ask("join", "code", "ZZZZZ"); r.Code != "room_not_found" {
		t.Fatalf("mau room_not_found, dapat %+v", r)
	}

	ps[0].must("start")
	finishMatch(ps...)
	for i, p := range ps {
		if !slices.Equal(p.room.Match.Result.Ranks, ps[0].room.Match.Result.Ranks) || p.room.You != i {
			t.Fatal("hasil berbeda antar pemain")
		}
	}
	first := ps[0].room
	if r := late.ask("join", "code", first.Code); r.OK {
		t.Fatal("room yang sedang dipakai tidak boleh dimasuki")
	}

	for _, p := range ps {
		p.must("rematch")
	}
	for _, p := range ps {
		p.until("ulang", func(v *room.View) bool { return v.Match != nil && v.Match.No == 2 })
		if p.room.Code != first.Code {
			t.Fatal("pertandingan ulang harus di room yang sama")
		}
	}
	finishMatch(ps...)

	e.rec.mu.Lock()
	defer e.rec.mu.Unlock()
	if len(e.rec.opened) != 1 || len(e.rec.started) != 2 || len(e.rec.ended) != 2 {
		t.Fatalf("catatan: %d room, %d mulai, %d selesai", len(e.rec.opened), len(e.rec.started), len(e.rec.ended))
	}
	for i, m := range e.rec.ended {
		if slices.Index(m.Ranks, 1) < 0 || m.RoomID != e.rec.opened[0].ID || m.No != i+1 {
			t.Fatalf("catatan pertandingan %d salah: %+v", i+1, m)
		}
	}
}

// Dek yang tidak diacak: kursi 0 memegang 3♣, 3♥, 4♣, 4♥, dan seterusnya.
func unshuffled(o *room.Options) { o.Shuffle = func([]rules.Card) {} }

func cards(codes ...string) []rules.Card {
	var out []rules.Card
	for _, s := range codes {
		c, err := rules.ParseCard(s)
		if err != nil {
			panic(err)
		}
		out = append(out, c)
	}
	return out
}

func TestServerRejectsIllegalAndDoubleActions(t *testing.T) {
	e := newEnv(t, unshuffled)
	ps := table(e, 2, nil)
	a, b := ps[0], ps[1]
	a.must("start")
	b.until("mulai", func(v *room.View) bool { return v.Match != nil })
	start := a.turn()

	for _, tc := range []struct {
		p    *player
		kind string
		turn room.Turn
		in   []rules.Card
		code string
	}{
		{b, "play", start, cards("3D"), "not_your_turn"},
		{a, "play", start, cards("3D"), "card_not_in_hand"}, // kartu lawan
		{a, "play", start, cards("3C", "3C"), "card_not_in_hand"},
		{a, "play", start, cards("4C"), "opening_card_required"},
		{a, "play", start, cards("3C", "4C"), "invalid_combo"},
		{a, "play", start, cards("3C", "3H"), "invalid_combo"}, // pasangan saja
		{a, "play", start, nil, "invalid_combo"},
		{a, "pass", start, nil, "cannot_pass_lead"},
		{a, "declare", start, nil, "no_four"},
		{a, "play", room.Turn{Match: 1, Seq: 9}, cards("3C"), "stale_action"},
		{a, "play", room.Turn{Match: 2, Seq: 0}, cards("3C"), "stale_action"},
		{a, "add_bot", start, nil, "not_in_lobby"},
		{a, "rematch", start, nil, "not_finished"},
		{a, "sesuatu", start, nil, "bad_request"},
	} {
		if r := tc.p.ask(tc.kind, "turn", tc.turn, "cards", tc.in); r.OK || r.Code != tc.code {
			t.Errorf("%s %v: mau %s, dapat %+v", tc.kind, tc.in, tc.code, r)
		}
	}
	if a.room.Match.Seq != 0 {
		t.Fatal("langkah yang ditolak mengubah meja")
	}

	if r := a.must("check", "cards", cards("3C", "4C", "5C")); r.Kind != rules.Run {
		t.Fatalf("check: %+v", r)
	}
	a.must("play", "turn", start, "cards", cards("3C"))
	// Ketukan kedua untuk langkah yang sama.
	if r := a.ask("play", "turn", start, "cards", cards("3C")); r.Code != "stale_action" {
		t.Fatalf("aksi ganda: %+v", r)
	}
	if n := a.room.Match.Counts[0]; n != 26 {
		t.Fatalf("sisa kartu %d, mau 26", n)
	}
}

func TestReconnectRestoresHandAndTurn(t *testing.T) {
	e := newEnv(t, unshuffled, func(o *room.Options) { o.DisconnectGrace = time.Minute })
	ps := table(e, 2, nil)
	a, b := ps[0], ps[1]
	a.must("start")
	hand := a.room.Match.Mine.Hand

	a.conn.CloseNow()
	b.until("lawan terputus", func(v *room.View) bool { return !v.Seats[0].Connected })
	back := e.dial(a.token)
	back.until("kembali", func(v *room.View) bool { return v.Match != nil })
	if !slices.Equal(back.room.Match.Mine.Hand, hand) || !myTurn(back.room) {
		t.Fatal("tangan atau giliran berubah setelah tersambung lagi")
	}
	b.until("lawan kembali", func(v *room.View) bool { return v.Seats[0].Connected })
	finishMatch(back, b)
}

func TestSecondConnectionReplacesFirst(t *testing.T) {
	e := newEnv(t)
	a := table(e, 1, nil)[0]
	again := e.dial(a.token)
	again.until("room", func(v *room.View) bool { return v.Seats[0].Connected })
	for {
		_, _, err := a.conn.Read(t.Context())
		if err == nil {
			continue
		}
		if websocket.CloseStatus(err) != closeReplaced {
			t.Fatalf("sambungan lama harus ditutup dengan kode %d: %v", closeReplaced, err)
		}
		break
	}
	again.must("add_bot")
	if !again.room.Seats[0].Connected {
		t.Fatal("penutupan sambungan lama tidak boleh memutus yang baru")
	}
}

func TestDisconnectedPlayerDoesNotBlockMatch(t *testing.T) {
	e := newEnv(t)
	ps := table(e, 3, nil)
	ps[0].must("start")
	ps[2].conn.CloseNow()
	finishMatch(ps[0], ps[1])
}

func TestLeaverIsPlayedByBotAndCanReturn(t *testing.T) {
	e := newEnv(t, unshuffled)
	ps := table(e, 3, nil)
	a, b, c := ps[0], ps[1], ps[2]
	a.must("start")
	a.must("leave")
	if a.room != nil {
		t.Fatal("yang keluar masih menerima keadaan room")
	}
	b.until("bot meneruskan dan pembuat room berpindah", func(v *room.View) bool {
		return v.Seats[0].Left && v.Host == 1 && v.Match.Seq > 0
	})
	a.must("join", "code", b.room.Code)
	if a.room.Seats[0].Left || a.room.You != 0 {
		t.Fatal("pemain harus kembali ke kursinya")
	}
	finishMatch(a, b, c)

	// Setelah selesai, yang keluar tidak ikut pertandingan ulang.
	c.must("leave")
	a.must("rematch")
	b.must("rematch")
	a.until("ulang berdua", func(v *room.View) bool { return v.Match.No == 2 })
	if len(a.room.Seats) != 2 {
		t.Fatalf("mau 2 kursi, dapat %d", len(a.room.Seats))
	}
}

func TestTurnTimeout(t *testing.T) {
	e := newEnv(t, unshuffled)
	// Batas 5 detik adalah yang terkecil; pemain 1 diam saat membuka putaran.
	ps := table(e, 2, func(c *rules.Config) { c.TurnSeconds = 5 })
	ps[0].must("start")
	if left := ps[0].room.Match.TimeLeftMS; left < 4000 || left > 5000 {
		t.Fatalf("sisa waktu %d ms", left)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
	defer cancel()
	for ps[0].room.Match.Seq == 0 {
		_, b, err := ps[0].conn.Read(ctx)
		if err != nil {
			t.Fatal("waktu habis tidak menggerakkan permainan")
		}
		var m room.RoomMessage
		if json.Unmarshal(b, &m) == nil && m.Room != nil {
			ps[0].room = m.Room
		}
	}
	if !slices.Contains(ps[0].room.Match.Table[0].Combo.Cards, rules.DefaultConfig().OpeningCard) {
		t.Fatal("langkah otomatis tetap harus memakai kartu pembuka")
	}
}

func TestPracticeAgainstBots(t *testing.T) {
	for _, bots := range []int{1, 2, 3} {
		t.Run(fmt.Sprint(bots, " bot"), func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			p := e.join("Sendiri")
			p.must("practice", "bots", bots)
			if len(p.room.Seats) != bots+1 || p.room.Status == room.StatusLobby {
				t.Fatalf("latihan harus langsung mulai: %+v", p.room)
			}
			if p.room.Level != bot.Medium {
				t.Errorf("tingkat bawaan %q, mau sedang", p.room.Level)
			}
			finishMatch(p)
			p.must("rematch")
			finishMatch(p)
			p.must("leave")
			cfg := rules.DefaultConfig()
			cfg.Packs = bots + 1
			level := []bot.Level{bot.Easy, bot.Medium, bot.Hard}[bots-1]
			p.must("practice", "bots", bots, "rules", cfg, "level", level)
			if p.room.Rules.Packs != cfg.Packs || p.room.Mode != room.ModePractice || p.room.Level != level {
				t.Errorf("pilihan tidak dipakai: %+v", p.room)
			}
			finishMatch(p)
		})
	}
	e := newEnv(t)
	p := e.join("Sendiri")
	for _, bad := range []int{0, 4, -1} {
		if r := p.ask("practice", "bots", bad); r.OK {
			t.Errorf("%d bot seharusnya ditolak", bad)
		}
	}
	if r := p.ask("practice", "bots", 1, "level", "dewa"); r.Code != "bad_level" {
		t.Errorf("tingkat asal seharusnya ditolak: %+v", r)
	}
	p.must("practice", "bots", 3) // penolakan tidak meninggalkan room
	if r := e.join("Orang lain").ask("join", "code", p.room.Code); r.Code != "room_not_found" {
		t.Errorf("room latihan tidak boleh dimasuki orang lain: %+v", r)
	}
}

func TestLobbyControls(t *testing.T) {
	e := newEnv(t)
	ps := table(e, 2, nil)
	a, b := ps[0], ps[1]
	if r := b.ask("add_bot"); r.Code != "not_host" {
		t.Fatalf("%+v", r)
	}
	a.must("add_bot")
	a.must("add_bot")
	if r := a.ask("add_bot"); r.Code != "room_full" {
		t.Fatalf("%+v", r)
	}
	cfg := a.room.Rules
	cfg.MaxPlayers = 3
	if r := a.ask("rules", "rules", cfg); r.Code != "too_many_players" {
		t.Fatalf("%+v", r)
	}
	cfg.MaxPlayers, cfg.Jokers = 4, 9
	if r := a.ask("rules", "rules", cfg); r.Code != "bad_rules" {
		t.Fatalf("%+v", r)
	}
	cfg.Jokers = 1
	a.must("rules", "rules", cfg)
	b.until("aturan baru", func(v *room.View) bool { return v.Rules.Jokers == 1 })

	if r := a.ask("kick", "seat", a.room.Seats[0].ID); r.Code != "bad_seat" {
		t.Fatalf("mengeluarkan diri sendiri: %+v", r)
	}
	a.must("kick", "seat", a.room.Seats[3].ID)
	a.must("kick", "seat", a.room.Seats[1].ID)
	for b.room != nil {
		b.read()
	}
	b.must("create")

	a.must("kick", "seat", a.room.Seats[1].ID)
	if r := a.ask("start"); r.Code != "not_enough_players" {
		t.Fatalf("%+v", r)
	}
}

func TestIdleRoomCloses(t *testing.T) {
	e := newEnv(t, func(o *room.Options) { o.IdleTTL = 50 * time.Millisecond })
	a := table(e, 1, nil)[0]
	a.conn.CloseNow()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		e.rec.mu.Lock()
		n := len(e.rec.closed)
		e.rec.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("room kosong tidak ditutup")
		}
	}
	back := e.dial(a.token)
	back.read()
	if back.room != nil {
		t.Fatal("room yang sudah ditutup masih muncul")
	}
}

func TestSocketRejectsBadSessions(t *testing.T) {
	e := newEnv(t)
	for _, first := range []string{`{"type":"auth","token":"palsu"}`, `{"type":"play"}`, `bukan json`} {
		conn, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(e.url, "http")+"/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		conn.Write(t.Context(), websocket.MessageText, []byte(first))
		if _, b, err := conn.Read(t.Context()); err == nil {
			t.Errorf("%s: mendapat %s", first, b)
		}
	}
	_, res, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(e.url, "http")+"/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://situs-lain.example"}}})
	if err == nil || res.StatusCode != http.StatusForbidden {
		t.Error("sambungan dari situs lain harus ditolak")
	}
}

func TestFloodingConnectionIsClosed(t *testing.T) {
	e := newEnvRate(t, 5)
	p := e.join("Cepat")
	for range 60 {
		if p.conn.Write(t.Context(), websocket.MessageText, []byte(`{"type":"leave"}`)) != nil {
			break
		}
	}
	for {
		if _, _, err := p.conn.Read(t.Context()); err != nil {
			break // tanpa batas pesan, tes ini menggantung sampai waktunya habis
		}
	}
}

func TestHTTP(t *testing.T) {
	e := newEnv(t)
	token := e.signup("  Edu   Manado ")
	do := func(method, path, auth, body string) (int, string) {
		req, _ := http.NewRequest(method, e.url+path, strings.NewReader(body))
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	for _, tc := range []struct {
		method, path, auth, body string
		status                   int
		contains                 string
	}{
		{"GET", "/healthz", "", "", 200, "ok"},
		{"GET", "/api/presets", "", "", 200, `"slug":"manado"`},
		{"GET", "/api/me", token, "", 200, `"name":"Edu Manado"`},
		{"GET", "/api/me", "palsu", "", 401, "unauthorized"},
		{"PUT", "/api/me", token, `{"name":"Edu","avatar":"maleo"}`, 200, `"maleo"`},
		{"PUT", "/api/me", token, `{"name":"E","avatar":"maleo"}`, 422, "bad_profile"},
		{"PUT", "/api/me", token, `{"name":"Edu","avatar":"naga"}`, 422, "bad_profile"},
		{"POST", "/api/players", "", `{`, 400, "bad_request"},
		{"GET", "/api/tidak-ada", "", "", 404, "not_found"},
		{"GET", "/api/tutorial", "", "", 200, `"id":"jendral"`},
		{"POST", "/api/tutorial", "", `{"lesson":"joker","cards":["JR"]}`, 200, `"done":true`},
		{"POST", "/api/tutorial", "", `{"lesson":"joker","cards":["AC"]}`, 200, `"ok":false`},
		{"POST", "/api/tutorial", "", `{"lesson":"jendral","declare":true}`, 200, `"done":true`},
		{"POST", "/api/tutorial", "", `{"lesson":"x"}`, 404, "not_found"},
		{"POST", "/api/tutorial", "", `{"cards":["zz"]}`, 400, "bad_request"},
		{"GET", "/r/ABCDE", "", "", 200, "<title>Jendral"},
		{"GET", "/assets/app.js", "", "", 200, "1"},
		{"GET", "/assets/hilang.js", "", "", 404, ""},
	} {
		status, body := do(tc.method, tc.path, tc.auth, tc.body)
		if status != tc.status || !strings.Contains(body, tc.contains) {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, status, body)
		}
	}

	// Transport bawaan meminta gzip dan membukanya sendiri.
	res, err := http.Get(e.url + "/assets/app.css")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); !res.Uncompressed || !strings.HasPrefix(string(b), ".a{}") || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/css") {
		t.Errorf("berkas teks tidak dikirim mampat: %v %.20q", res.Header, b)
	}
	req, _ := http.NewRequest("GET", e.url+"/assets/app.css", nil)
	req.Header.Set("Accept-Encoding", "identity")
	if plain, err := http.DefaultClient.Do(req); err != nil || plain.Header.Get("Content-Encoding") != "" || plain.ContentLength != 400 {
		t.Errorf("tanpa gzip: %v %v", plain, err)
	}

	codes := map[int]int{}
	for range 30 {
		s, _ := do("POST", "/api/players", "", `{"name":"Banyak","avatar":"yaki"}`)
		codes[s]++
	}
	if codes[429] == 0 {
		t.Errorf("pendaftaran beruntun tidak dibatasi: %v", slices.Collect(maps.Keys(codes)))
	}
}

// Tab yang dibuka sebelum server diperbarui mengirim aturan tanpa kunci yang
// baru. Kunci itu harus mengikuti bawaan, bukan diam-diam mati.
func TestOldTabKeepsNewDefaults(t *testing.T) {
	e := newEnv(t)
	a := e.join("Edwin")
	a.must("create", "rules", map[string]any{"packs": 2, "allow_runs": false})
	if r := a.room.Rules; !r.SingleSuit || r.Packs != 2 || r.AllowRuns {
		t.Fatalf("%+v", r)
	}
	a.must("rules", "rules", map[string]any{"single_suit": false})
	if a.room.Rules.SingleSuit {
		t.Fatal("pembuat room harus bisa melonggarkan aturan sejenis")
	}
	for _, bad := range []any{"apa", nil} {
		if r := a.ask("rules", "rules", bad); r.Code != "bad_request" {
			t.Errorf("%v: %+v", bad, r)
		}
	}
	if r := a.ask("rules"); r.Code != "bad_request" {
		t.Errorf("%+v", r)
	}
}

// Sesudah ada yang habis kartunya, permainan lanjut sampai tersisa satu. Kalau
// semua orang keluar di tengahnya, kemenangan yang sudah ada tetap dicatat.
func TestPlayGoesOnAfterFirstWinner(t *testing.T) {
	seen := 0 // sekali ditinggal, sekali dimainkan sampai habis
	for try := 0; try < 40 && seen < 2; try++ {
		e := newEnv(t)
		ps := table(e, 3, nil)
		ps[0].must("start")
		for _, p := range ps {
			p.until("kartu dibagi", dealt)
		}
		places := func(v *room.View) int { return slices.Max(v.Match.Places) }
		for places(ps[0].room) == 0 && !finished(ps[0].room) {
			turn := ps[0].room.Match.Turn
			p := ps[turn]
			p.until("giliran", myTurn)
			before := p.room.Match.Seq
			p.playOne()
			for _, q := range ps {
				q.until("langkah", func(v *room.View) bool { return v.Match.Seq > before })
			}
		}
		if finished(ps[0].room) {
			continue // KARTU JENDRAL keluar sebelum ada yang habis
		}
		seen++
		v := ps[0].room
		first := slices.Index(v.Match.Places, 1)
		if v.Status != room.StatusPlaying || v.Match.Counts[first] != 0 || v.Match.Turn == first || v.Match.Result != nil {
			t.Fatalf("%+v", v.Match)
		}
		if r := ps[first].ask("play", "turn", ps[first].turn(), "cards", cards("3C")); r.Code != "not_your_turn" {
			t.Fatalf("yang sudah habis hanya menonton: %+v", r)
		}
		if seen == 1 {
			for _, p := range ps {
				p.must("leave")
			}
		} else {
			finishMatch(ps...)
		}
		e.rec.mu.Lock()
		m := e.rec.ended[len(e.rec.ended)-1]
		e.rec.mu.Unlock()
		if len(m.Ranks) != 3 || m.Ranks[first] != 1 {
			t.Fatalf("hasil tercatat %+v", m.Ranks)
		}
	}
	if seen < 2 {
		t.Fatal("tidak pernah ada pemenang")
	}
}

// Pemenang mulai duluan di permainan berikutnya, juga kalau pemain lain
// berganti. Kalau pemenangnya yang keluar, kembali ke pemegang ♣3.
func TestWinnerStartsNextMatch(t *testing.T) {
	e := newEnv(t)
	ps := table(e, 3, nil)
	starter := func(p *player) (int, string) {
		p.until("mulai", func(v *room.View) bool { return dealt(v) && v.Match.Seq == 0 && !finished(v) })
		return p.room.Match.Turn, p.room.Match.StartedBy
	}
	// finish menyelesaikan pertandingan dan mengembalikan kursi juara 1.
	finish := func(ps ...*player) *player {
		t.Helper()
		finishMatch(ps...)
		first := slices.Index(ps[0].room.Match.Result.Ranks, 1)
		for _, p := range ps {
			if p.room.You == first {
				return p
			}
		}
		t.Fatal("juara tidak ditemukan")
		return nil
	}
	ps[0].must("start")
	if _, why := starter(ps[0]); why != rules.StartOpeningCard {
		t.Fatalf("permainan pertama dimulai karena %s", why)
	}
	win := finish(ps...)

	for _, p := range ps {
		p.must("rematch")
	}
	for _, p := range ps {
		if turn, why := starter(p); turn != win.room.You || why != rules.StartWinner {
			t.Fatalf("main lagi: kursi %d mulai karena %s", turn, why)
		}
	}
	mine := win.room.Match.Mine
	if mine.Opening != nil || len(mine.Playable) != len(slices.Compact(slices.Clone(mine.Hand))) {
		t.Fatalf("pemenang harus bebas memilih kartu: %+v", mine)
	}
	win = finish(ps...)

	// Yang bukan juara keluar, orang baru masuk. Kursi juara boleh bergeser.
	var out *player
	stay := []*player{}
	for _, p := range ps {
		if out == nil && p != win {
			out = p
		} else {
			stay = append(stay, p)
		}
	}
	out.must("leave")
	host := func() *player {
		for _, p := range stay {
			p.until("kembali ke room", func(v *room.View) bool { return len(v.Seats) > 0 })
			if p.room.You == p.room.Host {
				return p
			}
		}
		t.Fatal("tidak ada pembuat room")
		return nil
	}
	for _, p := range stay { // ambil kiriman terakhir, siapa pembuat room bisa berganti
		p.must("ping")
	}
	host().must("lobby")
	fresh := e.join("Orang baru")
	fresh.must("join", "code", stay[0].room.Code)
	stay = append(stay, fresh)
	h := stay[0]
	for _, p := range stay {
		p.until("bertiga di lobi", func(v *room.View) bool { return v.Status == room.StatusLobby && len(v.Seats) == 3 })
		if p.room.You == p.room.Host {
			h = p
		}
	}
	h.must("start")
	if turn, why := starter(win); turn != win.room.You || why != rules.StartWinner {
		t.Fatalf("sesudah pemain lain berganti: kursi %d mulai karena %s, juara di kursi %d", turn, why, win.room.You)
	}
	win = finish(stay...)

	win.must("leave")
	for _, p := range stay {
		if p != win {
			p.must("rematch")
		}
	}
	for _, p := range stay {
		if p == win {
			continue
		}
		if _, why := starter(p); why == rules.StartWinner {
			t.Fatalf("juara sudah keluar, tapi mulai karena %s", why)
		}
	}
}
