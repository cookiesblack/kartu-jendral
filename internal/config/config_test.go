package config

import "testing"

func TestGoogle(t *testing.T) {
	c := Config{AppURL: "http://localhost:8080"}
	if g, err := c.Google(); g != nil || err != nil {
		t.Fatal("tanpa Client ID game harus tetap jalan:", g, err)
	}
	c.GoogleID = "id"
	if _, err := c.Google(); err == nil {
		t.Fatal("secret kosong diterima")
	}
	c.GoogleSecret = "rahasia"
	if g, err := c.Google(); err != nil || g.ID != "id" || g.Secret != "rahasia" || g.AppURL != c.AppURL {
		t.Fatal(g, err)
	}
	c.AppURL = "http://192.168.1.5:8080"
	if _, err := c.Google(); err == nil {
		t.Fatal("alamat Wi-Fi tanpa HTTPS diterima")
	}
}
