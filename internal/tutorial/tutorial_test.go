package tutorial

import (
	"slices"
	"strings"
	"testing"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

func ids(c rules.Config) string {
	var out []string
	for _, l := range Lessons(c) {
		out = append(out, l.ID)
	}
	return strings.Join(out, " ")
}

func TestDefaultRulesTeachEverything(t *testing.T) {
	c := rules.DefaultConfig()
	if got := ids(c); got != "buka lawan joker tiga tiga-dua seri pass jendral" {
		t.Fatalf("pelajaran: %s", got)
	}
	for _, l := range Lessons(c) {
		v, ok := Try(c, l.ID, l.Solution)
		if !ok || !v.OK || !v.Done {
			t.Errorf("%s: jawabannya sendiri ditolak: %+v", l.ID, v)
		}
		for _, card := range l.Solution.Cards {
			if !slices.Contains(l.Playable, card) {
				t.Errorf("%s: %s seharusnya terang", l.ID, card)
			}
		}
		if l.Text == "" || l.Done == "" || l.Title == "" {
			t.Errorf("%s: teks kosong", l.ID)
		}
	}
	if v, _ := Try(c, "jendral", Move{Declare: true}); !v.Done {
		t.Error("tombol KARTU JENDRAL harus diterima")
	}
}

func TestWrongMovesAreExplained(t *testing.T) {
	c := rules.DefaultConfig()
	for _, tc := range []struct {
		lesson, cards, message string
		legal                  bool
	}{
		{"buka", "5D", "Langkah pertama harus memakai 3♣", false},
		{"lawan", "5D", "Harus ♦ yang lebih tinggi dari 8♦", false},
		{"lawan", "KS", "Harus ♦ yang lebih tinggi dari 8♦", false}, // lebih tinggi, tapi beda simbol
		{"joker", "AC", "Hanya Joker merah yang bisa melawan 2♥", false},
		{"joker", "JB", "Joker hitam hanya melawan ♣ dan ♠", false},
		{"tiga", "9C 9H", "Pasangan harus menyertai", false},
		{"tiga", "9C 9H 9S 4C 4D", "Bentuknya harus sama", false},
		{"tiga-dua", "8C 8D 8S JH JS", "harus lebih rendah", false},
		{"seri", "8H 9H", "bukan kombinasi", false},
		{"seri", "9H TH JC", "Seri harus satu simbol", false},
		{"pass", "JH", "lebih tinggi", false},
		{"lawan", "", "Itu sah, tapi", true}, // pass
	} {
		v, ok := Try(c, tc.lesson, Move{Cards: parse(tc.cards)})
		if !ok || v.OK != tc.legal || v.Done || !strings.Contains(v.Message, tc.message) {
			t.Errorf("%s %q: %+v", tc.lesson, tc.cards, v)
		}
	}
	if _, ok := Try(c, "tidak ada", Move{}); ok {
		t.Error("pelajaran asal diterima")
	}
}

// Kalau aturannya diubah, pelajaran yang tidak lagi benar harus hilang, dan
// keterangannya ikut berubah.
func TestLessonsFollowTheRules(t *testing.T) {
	c := rules.DefaultConfig()
	c.AllowRuns, c.Jokers, c.AllowFull, c.FourKind = false, 0, false, rules.FourOff
	if got := ids(c); got != "buka lawan tiga pass" {
		t.Errorf("pelajaran: %s", got)
	}
	c = rules.DefaultConfig()
	c.RunMin = 4
	if strings.Contains(ids(c), "seri") {
		t.Error("contoh seri tiga kartu tidak sah kalau minimal empat")
	}
	c = rules.DefaultConfig()
	c.SingleSuit, c.JokerColor, c.RunOneSuit = false, false, false
	if got := ids(c); got != ids(rules.DefaultConfig()) {
		t.Errorf("pelajaran kalau jenis bebas: %s", got)
	}
	for _, l := range Lessons(c) {
		if text := l.Text + l.Note + l.Done; l.ID == "lawan" && strings.Contains(text, "simbol yang sama") || l.ID == "buka" && strings.Contains(l.Done, "♣") || l.ID == "seri" && strings.Contains(text, "satu simbol") {
			t.Errorf("%s masih menyebut aturan sejenis: %s", l.ID, text)
		}
	}
	c = rules.DefaultConfig()
	c.PassLocks = false
	for _, l := range Lessons(c) {
		if l.ID == "pass" && strings.Contains(l.Note, "menunggu") {
			t.Errorf("keterangan pass tidak mengikuti aturan: %s", l.Note)
		}
	}
}
