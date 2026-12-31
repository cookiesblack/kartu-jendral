// Package server adalah pintu HTTP dan WebSocket, serta penyaji frontend.
package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/cookiesblack/kartu-jendral/internal/duel"
	"github.com/cookiesblack/kartu-jendral/internal/google"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/store"
	"github.com/cookiesblack/kartu-jendral/internal/terms"
	"github.com/cookiesblack/kartu-jendral/internal/tutorial"
)

// Players adalah bagian database yang dibutuhkan server.
type Players interface {
	CreatePlayer(ctx context.Context, name, avatar, terms, googleSub string) (room.Player, string, error)
	GoogleLogin(ctx context.Context, sub string, guest int64) (room.Player, string, error)
	Logout(ctx context.Context, token string) error
	PlayerByToken(ctx context.Context, token string) (room.Player, error)
	PlayerByID(ctx context.Context, id int64) (room.Player, error)
	UpdatePlayer(ctx context.Context, p room.Player) error
	AcceptedTerms(ctx context.Context, id int64) (string, error)
	AcceptTerms(ctx context.Context, id int64, version string) error
	SeenIP(ctx context.Context, id int64, ip string) error
	Top(ctx context.Context, limit int, members bool) ([]store.Record, error)
	Links(ctx context.Context, id int64) ([]store.Link, error)
	Befriend(ctx context.Context, from, to int64) (accepted, changed bool, err error)
	AcceptFriend(ctx context.Context, id, from int64) error
	RemoveFriend(ctx context.Context, id, other int64) error
}

type Server struct {
	Players    Players
	Rooms      *room.Manager
	Presets    []store.Preset
	Terms      terms.Document
	Static     fs.FS // hasil build frontend
	TrustProxy bool
	Google     *google.Client // nil berarti semua pemain adalah tamu
	// Computers mengisi daftar pemain aktif dengan komputer.
	Computers bool
	// AnswerDelay adalah lama komputer itu menjawab tantangan, bawaannya 2
	// sampai 7 detik.
	AnswerDelay func() time.Duration
	// MessageRate adalah batas pesan per detik per sambungan, bawaannya 15.
	MessageRate float64

	duels   *duel.Hub
	top     topCache
	asks    limiter // permintaan pertemanan per pemain
	signups limiter
	logins  limiter
	tickets tickets
	build   string // penanda versi frontend
	stop    stopper
	zipped  map[string][]byte // berkas teks di Static yang sudah dimampatkan
}

// Handler merangkai semua rute.
func (s *Server) Handler() http.Handler {
	index, _ := fs.ReadFile(s.Static, "index.html") // memuat nama berkas yang ikut berubah setiap build
	s.build = fmt.Sprintf("%x", sha256.Sum256(index))[:12]
	s.signups = limiter{max: 20, window: time.Minute}
	s.logins = limiter{max: 30, window: time.Minute}
	if s.MessageRate == 0 {
		s.MessageRate = 15
	}
	s.asks = limiter{max: 20, window: time.Minute}
	s.duels = duel.New(arena{s}, duelTimeout, duelCooldown)
	if s.Computers {
		if s.AnswerDelay == nil {
			s.AnswerDelay = func() time.Duration { return 2*time.Second + rand.N(5*time.Second) }
		}
		s.duels.Fill(s.Rooms.NewComputer, s.AnswerDelay)
	}
	s.zipped = zipFiles(s.Static)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("GET /api/presets", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.Presets) })
	mux.HandleFunc("GET /api/terms", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.Terms) })
	mux.HandleFunc("POST /api/terms", s.acceptTerms)
	mux.HandleFunc("GET /api/tutorial", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, tutorial.Lessons(s.Presets[0].Config))
	})
	mux.HandleFunc("POST /api/tutorial", s.tryTutorial)
	mux.HandleFunc("POST /api/players", s.createPlayer)
	mux.HandleFunc("GET /api/me", s.me)
	mux.HandleFunc("PUT /api/me", s.updateMe)
	mux.HandleFunc("POST /api/logout", s.logout)
	s.googleRoutes(mux)
	mux.HandleFunc("GET /ws", s.socket)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Alamat tidak ditemukan.")
	})
	mux.HandleFunc("/", s.static)
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy",
			"default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'none'")
		next.ServeHTTP(w, r)
	})
}

type profile struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Terms  string `json:"terms"` // versi yang disetujui, hanya untuk pemain baru
}

func (p *profile) clean() error {
	p.Name = strings.Join(strings.Fields(p.Name), " ")
	if n := utf8.RuneCountInString(p.Name); n < 2 || n > 16 {
		return errors.New("Nama harus 2 sampai 16 huruf.")
	}
	for _, c := range p.Name {
		if !unicode.IsPrint(c) {
			return errors.New("Nama memuat karakter yang tidak didukung.")
		}
	}
	if !slices.Contains(room.Avatars, p.Avatar) {
		return errors.New("Avatar tidak dikenal.")
	}
	return nil
}

func readProfile(w http.ResponseWriter, r *http.Request) (profile, bool) {
	var p profile
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Isian tidak terbaca.")
		return p, false
	}
	if err := p.clean(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "bad_profile", err.Error())
		return p, false
	}
	return p, true
}

// tryTutorial menilai langkah latihan. Tidak ada yang disimpan, jadi boleh
// dipakai sebelum punya nama.
func (s *Server) tryTutorial(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Lesson string `json:"lesson"`
		tutorial.Move
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Langkah tidak terbaca.")
		return
	}
	v, ok := tutorial.Try(s.Presets[0].Config, in.Lesson, in.Move)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "Pelajaran tidak ditemukan.")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) createPlayer(w http.ResponseWriter, r *http.Request) {
	if !s.signups.allow(s.clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "slow_down", "Terlalu banyak percobaan. Tunggu sebentar.")
		return
	}
	in, ok := readProfile(w, r)
	if !ok {
		return
	}
	if in.Terms != s.Terms.Version {
		termsRequired(w)
		return
	}
	p, token, err := s.Players.CreatePlayer(r.Context(), in.Name, in.Avatar, in.Terms, "")
	if err != nil {
		serverError(w, err)
		return
	}
	s.seen(r, p.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "player": p})
}

func termsRequired(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "terms_required", "Setujui dulu ketentuan penggunaan yang berlaku.")
}

// acceptTerms mencatat persetujuan pemain lama atas versi yang berlaku. Versi
// lain ditolak, supaya yang tercatat pasti teks yang ia lihat.
func (s *Server) acceptTerms(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authorize(w, r)
	if !ok {
		return
	}
	var in struct{ Version string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256)).Decode(&in); err != nil || in.Version != s.Terms.Version {
		termsRequired(w)
		return
	}
	if err := s.Players.AcceptTerms(r.Context(), p.ID, in.Version); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"version": in.Version})
}

func bearer(r *http.Request) string {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) (room.Player, bool) {
	p, err := s.Players.PlayerByToken(r.Context(), bearer(r))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sesi tidak dikenal.")
		return p, false
	}
	if err != nil {
		serverError(w, err)
		return p, false
	}
	return s.known(p), true
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.authorize(w, r); ok {
		writeJSON(w, 200, p)
	}
}

func (s *Server) updateMe(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authorize(w, r)
	if !ok {
		return
	}
	in, ok := readProfile(w, r)
	if !ok {
		return
	}
	p.Name, p.Avatar = in.Name, in.Avatar
	if err := s.Players.UpdatePlayer(r.Context(), p); err != nil {
		serverError(w, err)
		return
	}
	s.Rooms.Rename(p)
	s.duels.Rename(p)
	writeJSON(w, 200, p)
}

// static menyajikan berkas frontend. Alamat yang bukan berkas, seperti
// /r/ABCDE, dilayani index.html.
func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "metode tidak didukung", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name != "" {
		if info, err := fs.Stat(s.Static, name); err == nil && !info.IsDir() {
			switch name {
			case "sw.js", "manifest.webmanifest": // proxy tidak boleh menyimpan versi lama
				w.Header().Set("Cache-Control", "no-cache")
			}
			if path.Ext(name) == ".webmanifest" {
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			if strings.HasPrefix(name, "assets/") { // namanya memuat hash isi
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			if body, ok := s.zipped[name]; ok {
				w.Header().Set("Vary", "Accept-Encoding")
				if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
					w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
					w.Header().Set("Content-Encoding", "gzip")
					w.Write(body)
					return
				}
			}
			http.ServeFileFS(w, r, s.Static, name)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
	}
	index, err := fs.ReadFile(s.Static, "index.html")
	if err != nil {
		http.Error(w, "Frontend belum dibangun. Jalankan: make build", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(s.absoluteImage(r, index))
}

const previewImage = `property="og:image" content="`

var hostName = regexp.MustCompile(`^[A-Za-z0-9.-]+(:\d+)?$`)

// absoluteImage melengkapi alamat gambar pratinjau tautan, karena WhatsApp dan
// sejenisnya hanya menerima alamat lengkap.
func (s *Server) absoluteImage(r *http.Request, index []byte) []byte {
	if !hostName.MatchString(r.Host) {
		return index
	}
	scheme := "http://"
	if r.TLS != nil || s.TrustProxy { // di belakang proxy selalu HTTPS, lihat README
		scheme = "https://"
	}
	return bytes.Replace(index, []byte(previewImage), []byte(previewImage+scheme+r.Host), 1)
}

// zipFiles memampatkan berkas teks sekali saat server mulai. Gambar kartu
// J, Q, K berupa teks SVG, jadi ukurannya tinggal sepertiga.
func zipFiles(files fs.FS) map[string][]byte {
	out := map[string][]byte{}
	fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains([]string{".js", ".css", ".svg"}, path.Ext(name)) {
			return nil
		}
		body, err := fs.ReadFile(files, name)
		if err != nil {
			return nil
		}
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(body)
		zw.Close()
		if buf.Len() < len(body) {
			out[name] = buf.Bytes()
		}
		return nil
	})
	return out
}

// clientIP adalah alamat pemain dalam bentuk baku, supaya alamat yang sama
// selalu tertulis sama.
func (s *Server) clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if s.TrustProxy {
		// Alamat paling kanan ditambahkan proxy kita sendiri, jadi tidak bisa
		// dipalsukan pengirim.
		parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if ip, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err == nil {
			host = ip.String()
		}
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	return ip.Unmap().WithZone("").String()
}

// seen mencatat IP pemain yang sudah menyetujui ketentuan. IP hanya disimpan di
// database dan tidak pernah dikirim ke browser mana pun. Kegagalan mencatat
// tidak menghalangi pemain masuk.
func (s *Server) seen(r *http.Request, playerID int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	if err := s.Players.SeenIP(ctx, playerID, s.clientIP(r)); err != nil {
		slog.Error("IP pemain gagal dicatat", "pemain", playerID, "error", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func serverError(w http.ResponseWriter, err error) {
	slog.Error("permintaan gagal", "error", err)
	writeError(w, http.StatusInternalServerError, "server_error", "Server sedang bermasalah. Coba lagi.")
}

// limiter membatasi jumlah kejadian per kunci dalam satu jendela waktu.
type limiter struct {
	max    int
	window time.Duration

	mu    sync.Mutex
	start time.Time
	count map[string]int
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); now.Sub(l.start) > l.window {
		l.start, l.count = now, map[string]int{}
	}
	l.count[key]++
	return l.count[key] <= l.max
}
