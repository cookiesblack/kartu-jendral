// Package config membaca pengaturan server dari environment dan berkas .env.
package config

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/cookiesblack/kartu-jendral/internal/google"
)

// Config adalah pengaturan server.
type Config struct {
	Addr       string
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	// TrustProxy membuat alamat pemain dibaca dari X-Forwarded-For. Nyalakan
	// hanya kalau server memang di belakang reverse proxy milik sendiri.
	TrustProxy bool
	// AppURL adalah alamat game yang dibuka pemain, tanpa garis miring di akhir.
	AppURL string
	// GoogleID dan GoogleSecret kosong berarti login Google mati.
	GoogleID, GoogleSecret string
}

// Google menyiapkan login Google, atau nil kalau belum diisi.
func (c Config) Google() (*google.Client, error) {
	if c.GoogleID == "" && c.GoogleSecret == "" {
		return nil, nil
	}
	if c.GoogleID == "" || c.GoogleSecret == "" {
		return nil, errors.New("GOOGLE_CLIENT_ID dan GOOGLE_CLIENT_SECRET harus diisi keduanya, atau dikosongkan keduanya")
	}
	if err := google.CheckAppURL(c.AppURL); err != nil {
		return nil, err
	}
	return &google.Client{ID: c.GoogleID, Secret: c.GoogleSecret, AppURL: c.AppURL}, nil
}

// Load membaca .env di direktori kerja kalau ada, lalu environment. Nilai yang
// sudah ada di environment tidak ditimpa .env.
func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}
	return Config{
		Addr:       env("APP_ADDR", ":8080"),
		DBHost:     env("DB_HOST", "127.0.0.1"),
		DBPort:     env("DB_PORT", "3306"),
		DBUser:     env("DB_USER", "jendral"),
		DBPassword: env("DB_PASSWORD", ""),
		DBName:     env("DB_NAME", "jendral"),
		TrustProxy: env("TRUST_PROXY", "false") == "true",

		AppURL:       strings.TrimRight(env("APP_URL", "http://localhost:8080"), "/"),
		GoogleID:     env("GOOGLE_CLIENT_ID", ""),
		GoogleSecret: env("GOOGLE_CLIENT_SECRET", ""),
	}, nil
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, value)
		}
	}
	return sc.Err()
}
