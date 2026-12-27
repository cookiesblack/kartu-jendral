// Package google mengurus login dengan akun Google lewat OpenID Connect.
//
// Alurnya berpindah halaman penuh: browser pergi ke Google lalu kembali membawa
// kode sekali pakai, dan server yang menukar kode itu. Jadi tidak ada skrip
// Google di halaman game, dan tidak perlu popup.
package google

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Path adalah alamat kembali dari Google. Alamat lengkapnya harus terdaftar
// di Google Cloud sebagai Authorized redirect URI.
const Path = "/api/google/callback"

// Client adalah satu OAuth client di Google Cloud.
type Client struct {
	ID     string
	Secret string
	// AppURL adalah alamat game yang dibuka pemain, misalnya
	// https://jendral.example. Google hanya menerima HTTPS, kecuali localhost.
	AppURL string

	// Alamat Google. Kosong berarti yang asli; tes menggantinya.
	AuthURL  string
	TokenURL string
}

// Account adalah akun Google yang sudah dipastikan pemiliknya.
type Account struct {
	Subject string // nomor akun yang tidak pernah berubah, kunci di database
	Email   string // hanya untuk ditampilkan ke pemiliknya, tidak disimpan
}

// Attempt adalah satu percobaan login. Isinya dititipkan di cookie browser yang
// memulainya, jadi jawaban Google hanya diterima dari browser yang sama.
type Attempt struct {
	State    string
	Nonce    string
	Verifier string
}

func NewAttempt() Attempt {
	return Attempt{State: rand.Text(), Nonce: rand.Text(), Verifier: rand.Text() + rand.Text()}
}

// String dan ParseAttempt mengubah Attempt dari dan ke isi cookie.
func (a Attempt) String() string { return a.State + "." + a.Nonce + "." + a.Verifier }

func ParseAttempt(s string) (Attempt, bool) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 || slices.Contains(parts, "") {
		return Attempt{}, false
	}
	return Attempt{parts[0], parts[1], parts[2]}, true
}

// CheckAppURL menolak alamat yang pasti ditolak Google, supaya salah isi
// ketahuan saat server dinyalakan dan bukan saat pemain login.
func CheckAppURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Opaque != "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("APP_URL %q harus berupa alamat situs saja, misalnya https://jendral.example", s)
	}
	local := slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return fmt.Errorf("APP_URL %q harus HTTPS, karena Google hanya mengizinkan HTTP untuk localhost", s)
	}
	return nil
}

// StartURL adalah halaman Google tempat pemain memilih akunnya.
func (c *Client) StartURL(a Attempt) string {
	challenge := sha256.Sum256([]byte(a.Verifier))
	return or(c.AuthURL, "https://accounts.google.com/o/oauth2/v2/auth") + "?" + url.Values{
		"client_id":             {c.ID},
		"redirect_uri":          {c.AppURL + Path},
		"response_type":         {"code"},
		"scope":                 {"openid email"},
		"state":                 {a.State},
		"nonce":                 {a.Nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		// Tanpa ini, HP yang dipakai bergantian langsung masuk ke akun terakhir.
		"prompt": {"select_account"},
	}.Encode()
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

// Finish menukar kode dari Google dengan akun pemiliknya.
func (c *Client) Finish(ctx context.Context, a Attempt, code string) (Account, error) {
	form := url.Values{
		"client_id":     {c.ID},
		"client_secret": {c.Secret},
		"redirect_uri":  {c.AppURL + Path},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"code_verifier": {a.Verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		or(c.TokenURL, "https://oauth2.googleapis.com/token"), strings.NewReader(form.Encode()))
	if err != nil {
		return Account{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := httpClient.Do(req)
	if err != nil {
		return Account{}, err
	}
	defer res.Body.Close()
	var out struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
		Detail  string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out); err != nil {
		return Account{}, fmt.Errorf("jawaban Google tidak terbaca (HTTP %d): %w", res.StatusCode, err)
	}
	if res.StatusCode != http.StatusOK {
		return Account{}, fmt.Errorf("Google menolak: %s (%s)", out.Error, out.Detail)
	}
	return c.read(out.IDToken, a.Nonce, time.Now())
}

// read memeriksa isi ID token. Tanda tangannya tidak perlu diperiksa karena
// token ini diterima langsung dari Google lewat HTTPS, bukan dari browser.
func (c *Client) read(token, nonce string, now time.Time) (Account, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Account{}, errors.New("ID token tidak lengkap")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Account{}, fmt.Errorf("ID token tidak terbaca: %w", err)
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Audience string `json:"aud"`
		Subject  string `json:"sub"`
		Nonce    string `json:"nonce"`
		Expires  int64  `json:"exp"`
		Email    string `json:"email"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return Account{}, fmt.Errorf("ID token tidak terbaca: %w", err)
	}
	const leeway = time.Minute // jam server boleh sedikit meleset
	switch {
	case claims.Issuer != "https://accounts.google.com" && claims.Issuer != "accounts.google.com":
		return Account{}, fmt.Errorf("ID token bukan dari Google: %q", claims.Issuer)
	case claims.Audience != c.ID:
		return Account{}, errors.New("ID token untuk aplikasi lain")
	case claims.Nonce != nonce:
		return Account{}, errors.New("ID token dari percobaan login lain")
	case now.After(time.Unix(claims.Expires, 0).Add(leeway)):
		return Account{}, errors.New("ID token sudah kedaluwarsa, periksa jam server")
	case claims.Subject == "" || len(claims.Subject) > 255:
		return Account{}, errors.New("ID token tanpa nomor akun")
	}
	return Account{Subject: claims.Subject, Email: claims.Email}, nil
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
