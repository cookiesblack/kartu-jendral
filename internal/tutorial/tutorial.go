// Package tutorial berisi pelajaran bermain dengan kartu yang sudah diatur.
// Setiap langkah pemain diperiksa mesin aturan yang sama dengan permainan
// sungguhan, dan pelajaran yang tidak cocok dengan aturan yang berlaku tidak
// ditampilkan. Jadi isinya tidak bisa berbeda dari cara gamenya bekerja.
package tutorial

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Lesson adalah satu pelajaran seperti yang dikirim ke pemain.
type Lesson struct {
	ID         string       `json:"id"`
	Title      string       `json:"title"`
	Text       string       `json:"text"`
	Note       string       `json:"note,omitempty"` // rincian yang bisa diubah tiap room
	Done       string       `json:"done"`           // penjelasan setelah berhasil
	Table      *rules.Combo `json:"table,omitempty"`
	Hand       []rules.Card `json:"hand"`
	Playable   []rules.Card `json:"playable"`
	Opening    *rules.Card  `json:"opening,omitempty"`
	CanPass    bool         `json:"can_pass"`
	CanDeclare bool         `json:"can_declare"`
	Solution   Move         `json:"solution"`
}

// Move adalah langkah pemain. Cards kosong tanpa Declare berarti pass.
type Move struct {
	Cards   []rules.Card `json:"cards,omitempty"`
	Declare bool         `json:"declare,omitempty"`
}

// Verdict menilai satu langkah.
type Verdict struct {
	OK      bool       `json:"ok"`   // sah menurut aturan
	Done    bool       `json:"done"` // juga yang diminta pelajaran
	Kind    rules.Kind `json:"kind,omitempty"`
	Message string     `json:"message,omitempty"`
}

type script struct {
	id, title, table, hand, solve string
	pass, opens                   bool
	needs                         func(rules.Config) bool
	text, note, done              func(rules.Config) string
	retry                         string // jawaban untuk langkah sah yang bukan maksud pelajaran
}

func say(s string) func(rules.Config) string { return func(rules.Config) string { return s } }

var scripts = []script{
	{
		id: "buka", title: "Mulai dengan 3 keriting", opens: true,
		hand: "3C 5D 8H JC KD AS", solve: "3C",
		needs: func(c rules.Config) bool { return c.OpeningMustPlay && c.OpeningCard.String() == "3C" },
		text: func(c rules.Config) string {
			s := "Pemegang 3♣ selalu mulai duluan"
			if c.NextStarter != rules.StartOpeningCard {
				s = "Di permainan pertama, pemegang 3♣ mulai duluan"
			}
			return s + ", dan kartu itu harus ikut keluar. Ketuk 3♣, lalu tekan Keluarkan."
		},
		note: func(c rules.Config) string {
			switch c.NextStarter {
			case rules.StartWinner:
				return "Di permainan berikutnya, pemenang yang mulai, bebas dengan kartu apa saja."
			case rules.StartLoser:
				return "Di permainan berikutnya, yang kalah yang mulai, bebas dengan kartu apa saja."
			}
			return ""
		},
		done: func(c rules.Config) string {
			s := "Permainan dimulai. Sekarang lawan harus mengeluarkan kartu"
			if c.SingleSuit {
				s += " ♣"
			}
			s += " yang lebih tinggi"
			if joker := c.JokerAgainst(rules.Clubs); joker != "" {
				s += ", atau " + joker
			}
			return s + "."
		},
	},
	{
		id: "lawan", title: "Lawan dengan yang lebih tinggi",
		table: "8D", hand: "5D TD QD KS", solve: "TD",
		text: func(c rules.Config) string {
			s := "Utu mengeluarkan 8♦. Keluarkan satu kartu yang lebih tinggi."
			if c.SingleSuit {
				s = "Utu mengeluarkan 8♦. Satu kartu hanya bisa dikalahkan simbol yang sama dan lebih tinggi. Keluarkan 10♦."
			}
			return s + " Kartu yang gelap tidak bisa dipakai sekarang."
		},
		note: func(c rules.Config) string {
			switch {
			case c.SingleSuit:
				return "K♠ memang lebih tinggi, tapi simbolnya beda."
			case c.SuitsMatter:
				return "Di game ini, kalau nilainya sama, simbolnya yang menentukan."
			}
			return "Di game ini nilai yang sama tidak bisa saling mengalahkan, apa pun simbolnya."
		},
		done: say("Q♦ juga boleh, tapi 10♦ lebih hemat. Simpan kartu tinggi untuk nanti."),
	},
	{
		id: "joker", title: "Angka 2 dan Joker",
		table: "2H", hand: "9D KS AC JB JR", solve: "JR",
		needs: func(c rules.Config) bool { return c.Jokers > 0 },
		text: func(c rules.Config) string {
			s := "Urutannya 3 sampai 10, lalu J, Q, K, A, dan yang tertinggi 2. Hanya Joker yang mengalahkan 2."
			if c.JokerColor {
				return s + " Joker hanya melawan kartu sewarna. 2♥ merah, jadi keluarkan Joker merah."
			}
			return s + " Keluarkan Joker merah."
		},
		note: func(c rules.Config) string {
			if c.JokerBeats == rules.JokerBeatsAny {
				return "Di game ini satu Joker boleh melawan bentuk apa pun."
			}
			if c.JokerColor {
				return "Joker hitam melawan ♣ dan ♠, Joker merah melawan ♦ dan ♥. Keduanya tidak saling mengalahkan."
			}
			return "Di game ini Joker hanya melawan kartu satuan, apa pun simbolnya."
		},
		done: say("Joker merah mengalahkan 2♥. Simpan 2 dan Joker untuk saat yang penting."),
	},
	{
		id: "tiga", title: "Tiga kartu sama",
		table: "6C 6D 6H", hand: "4C 4D 9C 9H 9S KD", solve: "9C 9H 9S",
		text:  say("Tiga kartu sama hanya bisa dikalahkan tiga kartu sama yang lebih tinggi. Pilih ketiga angka 9."),
		done:  say("999 mengalahkan 666. Di sini simbolnya tidak dihitung."),
		retry: "Itu sah, tapi coba dengan tiga kartu sama.",
	},
	{
		id: "tiga-dua", title: "Tiga sama + pasangan",
		table: "6C 6D 6H 3D 3H", hand: "5C 5D 8C 8D 8S JH JS", solve: "8C 8D 8S 5C 5D",
		text: func(c rules.Config) string {
			s := "Tiga kartu sama boleh membawa pasangan, asal pasangannya lebih rendah."
			if !c.AllowPairs {
				s += " Pasangan saja tidak boleh keluar."
			}
			return s + " Pilih 888 dan 55."
		},
		done:  say("888+55 mengalahkan 666+33. Dengan JJ tidak boleh, karena J lebih tinggi dari 8. Hanya 333 yang boleh membawa pasangan lebih tinggi."),
		retry: "Itu sah, tapi coba dengan tiga kartu sama dan pasangannya.",
	},
	{
		id: "seri", title: "Seri",
		table: "5H 6H 7H", hand: "3S 8H 9H TH JC KS", solve: "8H 9H TH",
		text: func(c rules.Config) string {
			s := "Kartu yang berurutan"
			if c.RunOneSuit {
				s += " dan satu simbol"
			}
			s += " disebut seri, dan dikalahkan seri yang lebih tinggi"
			if c.RunOneSuit && c.RunSameSuit {
				s += " dengan simbol yang sama"
			}
			return s + ". Pilih 8♥, 9♥, dan 10♥."
		},
		note: func(c rules.Config) string {
			s := fmt.Sprintf("Di game ini seri minimal %d kartu", c.RunMin)
			if !c.RunLongerBeats {
				s += ", jumlahnya harus sama dengan yang dilawan"
			}
			if !c.RunWithTwo {
				s += ", dan 2 tidak ikut"
			}
			return s + "."
		},
		done: func(c rules.Config) string {
			if c.RunOneSuit {
				return "8-9-10 mengalahkan 5-6-7. J♣ tidak bisa ikut karena simbolnya beda."
			}
			return "8-9-10 mengalahkan 5-6-7. Simbolnya boleh campur."
		},
		retry: "Itu sah, tapi coba dengan seri.",
	},
	{
		id: "pass", title: "Pass", pass: true,
		table: "AH", hand: "4C 7D 9S JH",
		text: say("Tidak ada kartumu yang mengalahkan A♥. Tekan Pass untuk melewatkan giliran."),
		note: func(c rules.Config) string {
			s := "Di game ini boleh pass kapan saja, kecuali saat kamu membuka putaran."
			if c.PassRule == rules.PassStuck {
				s = "Di game ini pass hanya boleh kalau tidak bisa melawan."
			}
			if c.PassLocks {
				s += " Yang pass menunggu sampai putaran berikutnya."
			}
			return s
		},
		done: say("Kalau semua lawan pass, meja dibersihkan. Pemain terakhir yang mengeluarkan kartu membuka putaran baru, bebas dengan satu kartu, tiga kartu sama, atau bentuk lain."),
	},
	{
		id: "jendral", title: "KARTU JENDRAL",
		table: "JB", hand: "4H 7C QC QD QH QS", solve: "QC QD QH QS",
		needs: func(c rules.Config) bool { return c.FourKind == rules.FourDeclare && c.Jokers > 0 },
		text: func(c rules.Config) string {
			s := "Empat kartu sama"
			if c.FourSuits {
				s += " dengan simbol lengkap ♣ ♦ ♥ ♠"
			}
			s += " adalah KARTU JENDRAL"
			if c.FourWhen == rules.FourVsJoker {
				s += ", dan hanya bisa keluar untuk membunuh Joker di meja"
			}
			return s + ". Begitu keluar, kamu menang dan semua yang masih memegang kartu kalah. Utu baru mengeluarkan Joker, jadi keluarkan sekarang!"
		},
		done: say("Itulah senjata terkuat di Jendral."),
	},
}

func parse(s string) []rules.Card {
	var out []rules.Card
	for _, f := range strings.Fields(s) {
		c, err := rules.ParseCard(f)
		if err != nil {
			panic(err)
		}
		out = append(out, c)
	}
	return out
}

// game menyusun meja pelajaran: pemain di kursi 0 melawan Utu di kursi 1.
func (s script) game(c rules.Config) (*rules.Game, error) {
	p := rules.Position{Hands: [][]rules.Card{parse(s.hand), parse("3S 4S 5S 6S 7S")}, Passed: make([]bool, 2)}
	if s.table != "" {
		combo, ok := c.Identify(parse(s.table))
		if !ok {
			return nil, errors.New("kartu di meja tidak sah menurut aturan ini")
		}
		p.Trick = &rules.Trick{Combo: combo, By: 1}
	}
	if s.opens {
		p.Opening = &c.OpeningCard
	}
	return rules.Resume(c, p), nil
}

func (s script) solution() Move { return Move{Cards: parse(s.solve)} }

// try memainkan m di meja pelajaran yang baru.
func (s script) try(c rules.Config, m Move) Verdict {
	g, err := s.game(c)
	if err != nil {
		return Verdict{Message: err.Error()}
	}
	switch {
	case m.Declare:
		err = g.Declare(0)
	case len(m.Cards) > 0:
		err = g.Play(0, m.Cards)
	default:
		err = g.Pass(0)
	}
	if err != nil {
		return Verdict{Message: err.Error()}
	}
	played := g.History()[0]
	v := Verdict{OK: true}
	if played.Combo != nil {
		v.Kind = played.Combo.Kind
	}
	if s.pass {
		v.Done = played.Kind == rules.ActPass
	} else if aim, _ := s.game(c); aim.Play(0, parse(s.solve)) == nil {
		v.Done = v.Kind == aim.History()[0].Combo.Kind
	}
	if !v.Done {
		v.Message = s.retry
		if v.Message == "" {
			v.Message = "Itu sah, tapi bukan yang dilatih di sini. Coba lagi."
		}
	}
	return v
}

func (s script) fits(c rules.Config) bool {
	return (s.needs == nil || s.needs(c)) && s.try(c, s.solution()).Done
}

// Lessons mendaftar pelajaran yang berlaku untuk aturan c.
func Lessons(c rules.Config) []Lesson {
	out := []Lesson{}
	for _, s := range scripts {
		if !s.fits(c) {
			continue
		}
		g, _ := s.game(c)
		l := Lesson{
			ID: s.id, Title: s.title, Text: s.text(c), Done: s.done(c),
			Hand: g.Hand(0), Playable: []rules.Card{}, Opening: g.Opening(),
			CanPass: g.CheckPass(0) == nil, CanDeclare: g.CheckDeclare(0) == nil,
			Solution: s.solution(),
		}
		if s.note != nil {
			l.Note = s.note(c)
		}
		if g.Trick() != nil {
			l.Table = &g.Trick().Combo
		}
		moves := g.LegalMoves(0)
		if l.CanDeclare {
			moves = append(moves, g.Fours(0)...)
		}
		for _, m := range moves {
			for _, card := range m.Cards {
				if !slices.Contains(l.Playable, card) {
					l.Playable = append(l.Playable, card)
				}
			}
		}
		out = append(out, l)
	}
	return out
}

// Try menilai langkah di pelajaran id. Hasil keduanya false kalau pelajarannya
// tidak ada.
func Try(c rules.Config, id string, m Move) (Verdict, bool) {
	for _, s := range scripts {
		if s.id == id && s.fits(c) {
			return s.try(c, m), true
		}
	}
	return Verdict{}, false
}
