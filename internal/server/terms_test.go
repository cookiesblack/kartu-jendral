package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/terms"
)

func (e *env) post(path, token string, body map[string]string) (int, map[string]string) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", e.url+path, bytes.NewReader(b))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]string{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (p *player) closeCode() websocket.StatusCode {
	p.t.Helper()
	for {
		if _, _, err := p.conn.Read(p.t.Context()); err != nil {
			return websocket.CloseStatus(err)
		}
	}
}

func TestFirstVisitNeedsTerms(t *testing.T) {
	e := newEnv(t)
	for _, version := range []string{"", "salah"} {
		status, out := e.post("/api/players", "", map[string]string{"name": "Edwin", "avatar": "yaki", "terms": version})
		if status != http.StatusForbidden || out["code"] != "terms_required" {
			t.Fatalf("versi %q: %d %v", version, status, out)
		}
	}
	if n := len(e.srv.Players.(*memPlayers).list); n != 0 {
		t.Fatalf("%d pemain dibuat tanpa persetujuan", n)
	}
}

func TestReturnVisitDoesNotAskAgain(t *testing.T) {
	e := newEnv(t)
	token := e.signup("Edwin")
	for range 2 {
		p := e.dial(token)
		p.read()
		p.must("list")
		p.conn.CloseNow()
	}
}

func TestChangedTermsMustBeAcceptedAgain(t *testing.T) {
	e := newEnv(t)
	host := e.join("Tuan Rumah")
	host.must("create")
	token := e.signup("Edwin")
	old := e.srv.Terms.Version
	e.srv.Terms = terms.New(e.srv.Terms.Text + "\nTambahan.")
	if e.srv.Terms.Version == old {
		t.Fatal("teks berubah tapi versinya tidak")
	}

	if code := e.dial(token).closeCode(); code != closeTerms {
		t.Fatalf("kode tutup %d, mau %d", code, closeTerms)
	}
	// Menyetujui versi lama tidak membuka jalan.
	if status, _ := e.post("/api/terms", token, map[string]string{"version": old}); status != http.StatusForbidden {
		t.Fatalf("versi lama diterima: %d", status)
	}
	if code := e.dial(token).closeCode(); code != closeTerms {
		t.Fatalf("kode tutup %d, mau %d", code, closeTerms)
	}

	// Selama belum setuju, IP-nya tidak dicatat lagi. Yang ada dari pendaftaran.
	if n := len(e.srv.Players.(*memPlayers).ips); n != 3 {
		t.Fatalf("%d IP tercatat, mau 3", n)
	}
	if status, _ := e.post("/api/terms", token, map[string]string{"version": e.srv.Terms.Version}); status != 200 {
		t.Fatalf("persetujuan ditolak: %d", status)
	}
	// Seperti lewat tautan undangan: sesudah setuju langsung bisa masuk room.
	p := e.dial(token)
	p.read()
	p.must("join", "code", host.room.Code)
	if p.room.Status != room.StatusLobby || len(p.room.Seats) != 2 {
		t.Fatalf("%+v", p.room)
	}
	if status, _ := e.post("/api/terms", "palsu", map[string]string{"version": e.srv.Terms.Version}); status != http.StatusUnauthorized {
		t.Fatalf("token palsu: %d", status)
	}
}

func TestTermsServed(t *testing.T) {
	e := newEnv(t)
	res, err := http.Get(e.url + "/api/terms")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var doc terms.Document
	json.NewDecoder(res.Body).Decode(&doc)
	if doc != terms.Current() || !strings.HasPrefix(doc.Text, "# KETENTUAN PENGGUNAAN JENDRAL\n") ||
		strings.Count(doc.Text, "\n### ") != 6 || !strings.HasSuffix(doc.Text, "*Berlaku berdasarkan hukum Republik Indonesia.*\n") {
		t.Fatalf("%+v", doc)
	}
}
