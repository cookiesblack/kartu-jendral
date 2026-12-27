package google

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func idToken(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	return "kepala." + base64.RawURLEncoding.EncodeToString(b) + ".tanda-tangan"
}

func TestStartAndFinish(t *testing.T) {
	a := NewAttempt()
	if back, ok := ParseAttempt(a.String()); !ok || back != a {
		t.Fatalf("%+v %v", back, ok)
	}
	c := &Client{ID: "id-1", Secret: "rahasia", AppURL: "https://jendral.example"}

	u, err := url.Parse(c.StartURL(a))
	if err != nil || u.Host != "accounts.google.com" {
		t.Fatal(u, err)
	}
	sum := sha256.Sum256([]byte(a.Verifier))
	for k, want := range map[string]string{
		"client_id": "id-1", "response_type": "code", "scope": "openid email", "state": a.State, "nonce": a.Nonce,
		"redirect_uri":   "https://jendral.example/api/google/callback",
		"code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256",
	} {
		if got := u.Query().Get(k); got != want {
			t.Errorf("%s = %q, mau %q", k, got, want)
		}
	}
	if strings.Contains(u.String(), c.Secret) || strings.Contains(u.String(), a.Verifier) {
		t.Fatal("rahasia ikut di alamat")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, want := range map[string]string{
			"client_id": "id-1", "client_secret": "rahasia", "code": "kode", "code_verifier": a.Verifier,
			"grant_type": "authorization_code", "redirect_uri": "https://jendral.example/api/google/callback",
		} {
			if got := r.PostFormValue(k); got != want {
				w.WriteHeader(400)
				fmt.Fprintf(w, `{"error":"invalid_grant","error_description":"%s"}`, k)
				return
			}
		}
		json.NewEncoder(w).Encode(map[string]string{"id_token": idToken(map[string]any{
			"iss": "https://accounts.google.com", "aud": "id-1", "sub": "10987", "nonce": a.Nonce,
			"exp": time.Now().Add(time.Hour).Unix(), "email": "edwin@example.com",
		})})
	}))
	defer srv.Close()
	c.TokenURL = srv.URL
	if got, err := c.Finish(t.Context(), a, "kode"); err != nil || got != (Account{"10987", "edwin@example.com"}) {
		t.Fatal(got, err)
	}
	if _, err := c.Finish(t.Context(), a, "kode lain"); err == nil || !strings.Contains(err.Error(), "invalid_grant") {
		t.Fatal(err)
	}
	other := a
	other.Nonce = "lain"
	if _, err := c.Finish(t.Context(), other, "kode"); err == nil {
		t.Fatal("token dari percobaan lain diterima")
	}
}

func TestReadRejects(t *testing.T) {
	c := &Client{ID: "id-1"}
	now := time.Now()
	for name, change := range map[string]map[string]any{
		"penerbit lain": {"iss": "https://google.example"},
		"aplikasi lain": {"aud": "id-2"},
		"nonce lain":    {"nonce": "x"},
		"tanpa nonce":   {"nonce": nil},
		"kedaluwarsa":   {"exp": now.Add(-2 * time.Minute).Unix()},
		"tanpa nomor":   {"sub": ""},
	} {
		claims := map[string]any{"iss": "accounts.google.com", "aud": "id-1", "sub": "1", "nonce": "n", "exp": now.Unix()}
		if _, err := c.read(idToken(claims), "n", now); err != nil {
			t.Fatal(err)
		}
		for k, v := range change {
			claims[k] = v
		}
		if _, err := c.read(idToken(claims), "n", now); err == nil {
			t.Errorf("%s diterima", name)
		}
	}
	for _, bad := range []string{"", "a.b", "a.!!.c", "a.e30.c"} {
		if _, err := c.read(bad, "", now); err == nil {
			t.Errorf("%q diterima", bad)
		}
	}
}

func TestCheckAppURL(t *testing.T) {
	for _, ok := range []string{"https://jendral.example", "https://jendral.example:8443", "http://localhost:8080", "http://127.0.0.1:8080", "http://[::1]:8080"} {
		if err := CheckAppURL(ok); err != nil {
			t.Error(err)
		}
	}
	for _, bad := range []string{"", "jendral.example", "localhost:8080", "http://jendral.example", "http://192.168.1.5:8080", "https://a.example/main", "https://a.example?x=1", "https://a@b.example", "ftp://localhost"} {
		if CheckAppURL(bad) == nil {
			t.Errorf("%q diterima", bad)
		}
	}
}
