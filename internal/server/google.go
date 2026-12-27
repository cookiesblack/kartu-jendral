package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/google"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/store"
)

// Login Google berjalan dalam tiga langkah:
//
//  1. start mengirim browser ke Google, dan menitipkan percobaannya di cookie.
//  2. finish menerima browser kembali dan memastikan akunnya, lalu menitipkan
//     tiket sekali pakai di cookie. Token pemain tidak pernah lewat alamat.
//  3. claim menukar tiket itu dengan sesi pemain. Browser yang memanggilnya,
//     karena hanya ia yang tahu sedang dipakai tamu mana.
const (
	attemptCookie = "jendral_coba"
	ticketCookie  = "jendral_tiket"
	loginTimeout  = 10 * time.Minute
)

// known melengkapi pemain yang dibaca dari database. Selama login Google belum
// dipasang, semua pemain boleh memakai semua fitur.
func (s *Server) known(p room.Player) room.Player {
	p.Member = p.Member || s.Google == nil
	return p
}

func (s *Server) googleRoutes(mux *http.ServeMux) {
	url := ""
	if s.Google != nil {
		url = s.Google.AppURL
		mux.HandleFunc("GET /api/google/start", s.googleStart)
		mux.HandleFunc("GET "+google.Path, s.googleFinish)
		mux.HandleFunc("POST /api/google/claim", s.googleClaim)
	}
	// Alamat ikut dikirim karena login hanya bisa dimulai dari sana: Google
	// mengembalikan pemain ke alamat itu, dan data tamu tersimpan per alamat.
	mux.HandleFunc("GET /api/google", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"url": url})
	})
}

func (s *Server) googleCookie(w http.ResponseWriter, name, value string) {
	c := &http.Cookie{
		Name: name, Value: value, Path: "/api/google", MaxAge: int(loginTimeout.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(s.Google.AppURL, "https:"),
	}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (s *Server) googleStart(w http.ResponseWriter, r *http.Request) {
	a := google.NewAttempt()
	s.googleCookie(w, attemptCookie, a.String())
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, s.Google.StartURL(a), http.StatusFound)
}

func (s *Server) googleFinish(w http.ResponseWriter, r *http.Request) {
	s.googleCookie(w, attemptCookie, "")
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/#google="+s.googleResult(w, r), http.StatusFound)
}

// googleResult memeriksa jawaban Google: "ok", "batal", atau "gagal".
func (s *Server) googleResult(w http.ResponseWriter, r *http.Request) string {
	q := r.URL.Query()
	var a google.Attempt
	c, err := r.Cookie(attemptCookie)
	ok := err == nil
	if ok {
		a, ok = google.ParseAttempt(c.Value)
	}
	if !ok || q.Get("state") != a.State {
		return "gagal" // dimulai dari browser lain, atau terlalu lama ditinggal
	}
	if q.Get("error") == "access_denied" {
		return "batal"
	}
	if !s.logins.allow(s.clientIP(r)) {
		return "gagal"
	}
	account, err := s.Google.Finish(r.Context(), a, q.Get("code"))
	if err != nil {
		slog.Error("login Google gagal", "error", err, "jawaban", q.Get("error"))
		return "gagal"
	}
	s.googleCookie(w, ticketCookie, s.tickets.add(account))
	return "ok"
}

func (s *Server) googleClaim(w http.ResponseWriter, r *http.Request) {
	var in profile
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "bad_request", "Isian tidak terbaca.")
		return
	}
	c, err := r.Cookie(ticketCookie)
	if err != nil {
		loginExpired(w)
		return
	}
	account, ok := s.tickets.get(c.Value)
	if !ok {
		loginExpired(w)
		return
	}
	var guest room.Player
	if token := bearer(r); token != "" {
		if guest, err = s.Players.PlayerByToken(r.Context(), token); err != nil && !errors.Is(err, store.ErrNotFound) {
			serverError(w, err)
			return
		}
	}

	p, token, err := s.Players.GoogleLogin(r.Context(), account.Subject, guest.ID)
	if errors.Is(err, store.ErrNotFound) {
		if in.Name == "" { // akun baru di browser yang belum punya pemain
			writeJSON(w, 200, map[string]any{"email": account.Email})
			return
		}
		if err := in.clean(); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "bad_profile", err.Error())
			return
		}
		if in.Terms != s.Terms.Version {
			termsRequired(w)
			return
		}
		if p, token, err = s.Players.CreatePlayer(r.Context(), in.Name, in.Avatar, in.Terms, account.Subject); err == nil {
			s.seen(r, p.ID)
		}
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.tickets.remove(c.Value)
	s.googleCookie(w, ticketCookie, "")
	writeJSON(w, 200, map[string]any{
		"token": token, "player": p, "email": account.Email,
		"kept_guest": guest.ID != 0 && !guest.Member && guest.ID != p.ID,
	})
}

func loginExpired(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "login_expired", "Login Google terlalu lama ditinggal. Coba masuk lagi.")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.Players.Logout(r.Context(), bearer(r)); err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// tickets adalah akun Google yang sudah dipastikan tapi belum diambil browser.
type tickets struct {
	mu   sync.Mutex
	list map[string]ticket
}

type ticket struct {
	account google.Account
	expires time.Time
}

func (t *tickets) add(a google.Account) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.list == nil {
		t.list = map[string]ticket{}
	}
	now := time.Now()
	for k, x := range t.list {
		if now.After(x.expires) {
			delete(t.list, k)
		}
	}
	key := rand.Text()
	t.list[key] = ticket{a, now.Add(loginTimeout)}
	return key
}

func (t *tickets) get(key string) (google.Account, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x, ok := t.list[key]
	return x.account, ok && time.Now().Before(x.expires)
}

func (t *tickets) remove(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.list, key)
}
