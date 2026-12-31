package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/duel"
	"github.com/cookiesblack/kartu-jendral/internal/google"
	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/store"
)

// fakeGoogle menggantikan Google: halamannya langsung menyetujui pemilik akun
// yang tertulis di who, dan menukar kode seperti aslinya.
type fakeGoogle struct {
	who    string // "" berarti pemain menekan batal
	nonces map[string]string
}

func (g *fakeGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/auth":
		q := r.URL.Query()
		back := url.Values{"state": {q.Get("state")}}
		if g.who == "" {
			back.Set("error", "access_denied")
		} else {
			code := g.who + "-" + fmt.Sprint(len(g.nonces))
			g.nonces[code] = q.Get("nonce")
			back.Set("code", code)
		}
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+back.Encode(), http.StatusFound)
	case "/token":
		code := r.PostFormValue("code")
		nonce, ok := g.nonces[code]
		if !ok || r.PostFormValue("client_secret") != "rahasia" {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		delete(g.nonces, code) // kode hanya berlaku sekali
		who, _, _ := strings.Cut(code, "-")
		claims, _ := json.Marshal(map[string]any{
			"iss": "https://accounts.google.com", "aud": "id-game", "sub": who, "nonce": nonce,
			"exp": time.Now().Add(time.Hour).Unix(), "email": who + "@example.com",
		})
		json.NewEncoder(w).Encode(map[string]string{"id_token": "a." + base64.RawURLEncoding.EncodeToString(claims) + ".b"})
	}
}

func newGoogleEnv(t *testing.T) (*env, *fakeGoogle) {
	g := &fakeGoogle{nonces: map[string]string{}}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	e := newEnvWith(t, func(s *Server) {
		s.Google = &google.Client{ID: "id-game", Secret: "rahasia", AuthURL: srv.URL + "/auth", TokenURL: srv.URL + "/token"}
	})
	e.srv.Google.AppURL = e.url
	return e, g
}

// browser menyimpan cookie dan token seperti satu HP.
type browser struct {
	t     *testing.T
	e     *env
	http  *http.Client
	token string
}

func (e *env) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: e.t, e: e, http: &http.Client{Jar: jar}}
}

// visit membuka alamat, mengikuti Google, dan mengembalikan alamat terakhir.
func (b *browser) visit(path string) string {
	b.t.Helper()
	res, err := b.http.Get(b.e.url + path)
	if err != nil {
		b.t.Fatal(err)
	}
	res.Body.Close()
	return strings.TrimPrefix(res.Request.URL.String(), b.e.url)
}

type claimed struct {
	Code      string
	Email     string
	Token     string
	Player    room.Player
	KeptGuest bool `json:"kept_guest"`
}

func (b *browser) claim(body string) (out claimed) {
	b.t.Helper()
	req, _ := http.NewRequest("POST", b.e.url+"/api/google/claim", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+b.token)
	res, err := b.http.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		b.t.Fatal(err)
	}
	if out.Token != "" {
		b.token = out.Token
	}
	return out
}

func (b *browser) login() claimed {
	b.t.Helper()
	if at := b.visit("/api/google/start"); at != "/#google=ok" {
		b.t.Fatalf("kembali ke %q", at)
	}
	return b.claim("")
}

func TestGoogleLogin(t *testing.T) {
	e, g := newGoogleEnv(t)
	mem := e.srv.Players.(*memPlayers)
	g.who = "edwin"

	// Tamu yang login pertama kali membawa pemainnya, dan token lamanya mati.
	phone := e.browser()
	phone.token = e.signup("Edwin")
	guestToken := phone.token
	if c := phone.login(); c.Player.Name != "Edwin" || c.Email != "edwin@example.com" || c.KeptGuest || mem.subs["edwin"] != 1 {
		t.Fatalf("%+v", c)
	}
	if _, err := mem.PlayerByToken(t.Context(), guestToken); err != store.ErrNotFound {
		t.Fatal("token tamu masih berlaku")
	}
	if c := phone.claim(""); c.Code != "login_expired" {
		t.Fatalf("tiket bisa dipakai dua kali: %+v", c)
	}

	// HP kedua dengan tamu lain masuk ke pemain yang sama, tamunya tetap ada.
	tablet := e.browser()
	tablet.token = e.signup("Tamu")
	other := tablet.token
	if c := tablet.login(); c.Player.Name != "Edwin" || !c.KeptGuest || tablet.token == phone.token {
		t.Fatalf("%+v", c)
	}
	if p, err := mem.PlayerByToken(t.Context(), other); err != nil || p.Name != "Tamu" || p.Member {
		t.Fatal(p, err)
	}

	// Keluar hanya berlaku di HP itu.
	req, _ := http.NewRequest("POST", e.url+"/api/logout", nil)
	req.Header.Set("Authorization", "Bearer "+tablet.token)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != http.StatusNoContent {
		t.Fatal(res, err)
	}
	if _, err := mem.PlayerByToken(t.Context(), tablet.token); err != store.ErrNotFound {
		t.Fatal("sesi masih berlaku setelah keluar")
	}
	if _, err := mem.PlayerByToken(t.Context(), phone.token); err != nil {
		t.Fatal(err)
	}

	// Akun baru di browser kosong perlu nama dan persetujuan ketentuan.
	g.who = "meiske"
	fresh := e.browser()
	if c := fresh.login(); c.Token != "" || c.Email != "meiske@example.com" {
		t.Fatalf("%+v", c)
	}
	if c := fresh.claim(`{"name":"Meiske","avatar":"yaki","terms":"lama"}`); c.Code != "terms_required" {
		t.Fatalf("%+v", c)
	}
	if c := fresh.claim(`{"name":"M","avatar":"yaki"}`); c.Code != "bad_profile" {
		t.Fatalf("%+v", c)
	}
	if c := fresh.claim(fmt.Sprintf(`{"name":"Meiske","avatar":"yaki","terms":%q}`, e.srv.Terms.Version)); c.Player.Name != "Meiske" || c.Token == "" || c.KeptGuest {
		t.Fatalf("%+v", c)
	}
}

func TestGoogleRefusals(t *testing.T) {
	e, g := newGoogleEnv(t)
	b := e.browser()
	if at := b.visit("/api/google/start"); at != "/#google=batal" {
		t.Fatalf("batal kembali ke %q", at)
	}
	if c := b.claim(""); c.Code != "login_expired" {
		t.Fatalf("%+v", c)
	}

	// Jawaban Google yang dimulai di browser lain ditolak, begitu juga state
	// yang tidak cocok dan kode yang tidak dikenal.
	g.who = "edwin"
	stop := &http.Client{Jar: b.http.Jar, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if r.URL.Path == google.Path {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	res, err := stop.Get(e.url + "/api/google/start")
	if err != nil {
		t.Fatal(err)
	}
	back := strings.TrimPrefix(res.Header.Get("Location"), e.url)
	if at := e.browser().visit(back); at != "/#google=gagal" {
		t.Fatalf("browser lain: %q", at)
	}
	if at := b.visit(strings.Replace(back, "state=", "state=X", 1)); at != "/#google=gagal" {
		t.Fatalf("state salah: %q", at)
	}
	b.visit("/api/google/start")
	if at := b.visit(back); at != "/#google=gagal" {
		t.Fatalf("percobaan lama: %q", at)
	}

	c := &http.Cookie{}
	res, err = (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Get(e.url + "/api/google/start")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range res.Cookies() {
		c = x
	}
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/api/google" || c.Secure {
		t.Fatalf("%+v", c)
	}
}

func TestGuestsWatchOnly(t *testing.T) {
	e, g := newGoogleEnv(t)
	mem := e.srv.Players.(*memPlayers)
	g.who = "edwin"
	b := e.browser()
	b.token = e.signup("Edwin")
	b.login()
	member, guest := e.dial(b.token), e.join("Tamu")
	mem.mu.Lock()
	mem.top = []store.Record{{Player: mem.list[1], Wins: 9, Matches: 9}, {Player: mem.list[0], Wins: 2, Matches: 4}}
	mem.mu.Unlock()

	// Tamu melihat papan juara, tapi tidak ada di dalamnya dan tidak bisa
	// berteman atau berduel.
	seen := guest.people()
	if seen.Member || len(seen.Top) != 1 || seen.Top[0].Name != "Edwin" || seen.Top[0].Status != duel.Online {
		t.Fatalf("%+v", seen)
	}
	code := seen.Top[0].Code
	for _, kind := range []string{"challenge", "befriend", "accept_friend", "unfriend"} {
		guest.refused("login_required", kind, "player", code)
	}
	// Di daftar pemain aktif tamu melihat yang sudah masuk, tidak sebaliknya.
	if l := guest.must("active").Active.Players; len(l) != 1 || l[0].Code != code {
		t.Fatalf("%+v", l)
	}
	if l := member.must("active").Active.Players; len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	if !member.people().Member {
		t.Fatal("yang sudah masuk masih dianggap tamu")
	}
	member.refused("guest", "befriend", "player", mem.list[1].Code())
	member.refused("duel_offline", "challenge", "player", mem.list[1].Code())

	// Room tetap terbuka untuk tamu, tanpa kode pemain yang bisa ditambah.
	member.must("create")
	guest.must("join", "code", member.room.Code)
	member.until("berdua", func(v *room.View) bool { return len(v.Seats) == 2 })
	if s := member.room.Seats; s[0].Code != code || s[1].Code != "" {
		t.Fatalf("%+v", s)
	}
}

func TestWithoutGoogle(t *testing.T) {
	e := newEnv(t)
	for path, want := range map[string]int{"/api/google": 200, "/api/google/start": 404, google.Path: 404} {
		res, err := http.Get(e.url + path)
		if err != nil || res.StatusCode != want {
			t.Fatal(path, res, err)
		}
		body, _ := io.ReadAll(res.Body)
		if want == 200 && string(body) != "{\"url\":\"\"}\n" {
			t.Fatalf("%s", body)
		}
	}
	if !e.join("Edwin").people().Member {
		t.Fatal("tanpa login Google semua pemain harus bisa berteman")
	}
}
