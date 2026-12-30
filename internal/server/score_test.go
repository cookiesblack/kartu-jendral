package server

import (
	"slices"
	"testing"

	"github.com/cookiesblack/kartu-jendral/internal/room"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// scores membaca skor tiap kursi, -1 kalau tidak ditampilkan.
func scores(v *room.View) (out []int) {
	for _, s := range v.Seats {
		if s.Score == nil {
			out = append(out, -1)
		} else {
			out = append(out, *s.Score)
		}
	}
	return out
}

func wantScores(t *testing.T, want []int, ps ...*player) {
	t.Helper()
	for _, p := range ps {
		p.must("ping") // ambil kiriman terakhir
		if got := scores(p.room); !slices.Equal(got, want) {
			t.Fatalf("%s melihat skor %v, mau %v", p.room.Seats[p.room.You].Name, got, want)
		}
	}
}

func TestScoreCountsWinsInRoom(t *testing.T) {
	e := newEnv(t)
	ps := playing(e, 3, nil)
	wantScores(t, []int{0, 0, 0}, ps...)

	// Permainan yang dikocok ulang tidak dihitung untuk siapa pun.
	ps[0].propose()
	for _, p := range ps[1:] {
		p.until("usulan", voting)
		p.must("vote", "vote", voteID(p), "accept", true)
	}
	for _, p := range ps {
		p.until("dibagi lagi", func(v *room.View) bool { return second(v) && dealt(v) })
	}
	wantScores(t, []int{0, 0, 0}, ps...)

	want := []int{0, 0, 0}
	for range 3 {
		finishMatch(ps...)
		want[slices.Index(ps[0].room.Match.Result.Ranks, 1)]++
		wantScores(t, want, ps...)
		no := ps[0].room.Match.No
		for _, p := range ps {
			p.must("rematch")
		}
		for _, p := range ps {
			p.until("main lagi", func(v *room.View) bool { return v.Match.No == no+1 && dealt(v) })
		}
	}
	wantScores(t, want, ps...)

	// Server dinyalakan ulang di tengah permainan, lalu kembali ke lobi.
	e, _ = e.restart()
	ps = e.back(ps...)
	wantScores(t, want, ps...)
	finishMatch(ps...)
	want[slices.Index(ps[0].room.Match.Result.Ranks, 1)]++
	ps[0].must("lobby")
	wantScores(t, want, ps...)

	// Disembunyikan: tidak dikirim ke siapa pun, tapi tetap dihitung.
	rule := ps[0].room.Rules
	if !rule.ShowScore {
		t.Fatal("bawaannya harus tampil")
	}
	rule.ShowScore = false
	ps[0].must("rules", "rules", rule)
	wantScores(t, []int{-1, -1, -1}, ps...)
	ps[0].must("start")
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	finishMatch(ps...)
	wantScores(t, []int{-1, -1, -1}, ps...)
	want[slices.Index(ps[0].room.Match.Result.Ranks, 1)]++
	ps[0].must("lobby")
	rule.ShowScore = true
	ps[0].must("rules", "rules", rule)
	wantScores(t, want, ps...)

	// Yang keluar lalu masuk lagi tetap memegang skornya, orang baru mulai dari 0.
	code := ps[0].room.Code
	ps[1].must("leave")
	d := e.join("Baru")
	d.must("join", "code", code)
	ps[1].must("join", "code", code)
	wantScores(t, []int{want[0], want[2], 0, want[1]}, ps[0], ps[1], ps[2], d)
}

// Kemenangan komputer pengganti bukan milik siapa pun, tapi pemain yang keluar
// sesudah kartunya habis tetap mendapatkannya.
func TestScoreWhenWinnerLeft(t *testing.T) {
	for _, early := range []bool{true, false} {
		// Kursi pertama habis dalam satu langkah.
		e := newEnv(t, stacked([]string{"3H", "4H", "5H", "6H", "7H"}, []string{"4C", "7D", "8H", "9S", "KD"}, []string{"5C", "9D", "JH", "QS", "KC"}))
		ps := playing(e, 3, func(c *rules.Config) { c.MaxHand, c.OpeningMustPlay = 5, false })
		code := ps[0].room.Code
		if m := ps[0].room.Match; m.Turn != 0 {
			t.Fatalf("kursi %d yang mulai", m.Turn)
		}
		if early {
			ps[0].must("leave")
		} else {
			ps[0].must("play", "turn", ps[0].turn(), "cards", cards("3H", "4H", "5H", "6H", "7H"))
			ps[0].must("leave")
		}
		finishMatch(ps[1:]...)
		if r := ps[1].room.Match.Result.Ranks; r[0] != 1 {
			t.Fatalf("%v", r)
		}
		want := map[bool]int{true: -1, false: 1}[early]
		wantScores(t, []int{want, 0, 0}, ps[1], ps[2])
		ps[0].must("join", "code", code)
		wantScores(t, []int{max(want, 0), 0, 0}, ps...)
	}
}
