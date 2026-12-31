package room

import (
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/bot"
	"github.com/cookiesblack/kartu-jendral/internal/rules"
)

// Berkas ini memuat semua yang dikirim ke pemain tentang meja. View disusun
// khusus untuk satu kursi atau untuk penonton, dan satu-satunya kartu tertutup di dalamnya adalah
// kartu milik kursi itu sendiri. Untuk penonton tidak ada satu pun.

// RoomMessage dikirim setiap kali keadaan room berubah. Room kosong berarti
// pemain sedang tidak di room mana pun.
type RoomMessage struct {
	Type string `json:"type"`
	Room *View  `json:"room"`
	// Reason menjelaskan kenapa pemain dikeluarkan, kalau ada.
	Reason string `json:"reason,omitempty"`
}

type View struct {
	Code   string       `json:"code"`
	Name   string       `json:"name,omitempty"` // kosong berarti memakai nama pembuatnya
	Mode   string       `json:"mode"`
	Level  bot.Level    `json:"level,omitempty"` // tingkat lawan komputer
	Status string       `json:"status"`
	Rules  rules.Config `json:"rules"`
	You    int          `json:"you"` // -1 untuk penonton
	Host   int          `json:"host"`
	Seats  []SeatView   `json:"seats"`
	// Watching berarti pesan ini untuk penonton. Watchers adalah jumlah mereka.
	Watching bool       `json:"watching,omitempty"`
	Watchers int        `json:"watchers,omitempty"`
	Match    *MatchView `json:"match,omitempty"`
	Locked   bool       `json:"locked"`        // memakai PIN
	PIN      string     `json:"pin,omitempty"` // hanya untuk pembuat room
	// Permanent berarti room ini tidak punya pemilik dan mulai setelah semua siap.
	Permanent bool `json:"permanent,omitempty"`
	// Computers berarti sebagian pemainnya komputer yang tidak ditandai.
	Computers bool `json:"computers,omitempty"`
	// StartInMS adalah sisa hitungan mundur sebelum permainan mulai.
	StartInMS int64 `json:"start_in_ms,omitempty"`
}

type SeatView struct {
	ID        int    `json:"id"`
	Code      string `json:"code,omitempty"` // kode pemain, kosong untuk bot dan tamu
	Name      string `json:"name"`
	Avatar    string `json:"avatar"`
	Bot       bool   `json:"bot"`
	Connected bool   `json:"connected"`
	Left      bool   `json:"left"`
	WantsNext bool   `json:"wants_next"`
	LateInMS  int64  `json:"late_in_ms,omitempty"` // sisa waktu menekan Siap, kalau yang lain sudah menunggu
	Score     *int   `json:"score,omitempty"`      // skor di room ini, tidak ada kalau disembunyikan, lihat score
}

type MatchView struct {
	No         int       `json:"no"`
	Seq        int       `json:"seq"`
	Turn       int       `json:"turn"`
	TimeLeftMS int64     `json:"time_left_ms"` // 0 berarti tanpa batas
	Counts     []int     `json:"counts"`
	Passed     []bool    `json:"passed"`
	Places     []int     `json:"places"` // peringkat yang sudah habis kartunya, 0 kalau masih bermain
	Table      []Event   `json:"table"`  // kartu di putaran ini, terakhir paling atas
	Recent     []Event   `json:"recent"` // kejadian terakhir untuk animasi dan suara
	Mine       MineView  `json:"mine"`
	Pile       int       `json:"pile,omitempty"`       // banyaknya kartu sisa yang masih bisa ditarik
	Answering  bool      `json:"answering,omitempty"`  // pemilik giliran bisa membalas KARTU JENDRAL dengan Joker
	Paused     bool      `json:"paused,omitempty"`     // server baru menyala, menunggu pemain kembali
	StartedBy  string    `json:"started_by,omitempty"` // alasan pemain pertama mulai, sampai langkah pertama
	Deal       *Deal     `json:"deal,omitempty"`       // ada selama kartu dibagikan
	Vote       *VoteView `json:"vote,omitempty"`       // usulan kocok ulang
	Result     *Result   `json:"result,omitempty"`
}

// Deal menahan giliran pertama selama animasi pembagian kartu. Isinya hanya
// urutan kursi, bukan urutan kartu.
type Deal struct {
	First int  `json:"first"` // kursi penerima kartu pertama
	Watch bool `json:"watch"` // false kalau tinggal menunggu layar pemain lain
}

// MineView hanya berisi hal milik penerima pesan.
type MineView struct {
	Hand       []rules.Card `json:"hand"`
	Playable   []rules.Card `json:"playable"`
	Opening    *rules.Card  `json:"opening,omitempty"`
	CanPass    bool         `json:"can_pass"`
	CanDeclare bool         `json:"can_declare"`
	CanDraw    bool         `json:"can_draw,omitempty"`
}

type Event struct {
	Seq int `json:"seq"`
	rules.Action
}

type Result struct {
	Reason rules.WinReason `json:"reason"`
	Ranks  []int           `json:"ranks"`
}

const recentEvents = 8

func (r *Room) view(me int) *View {
	v := &View{Code: r.code, Name: r.name, Mode: r.mode, Level: r.level, Status: r.status, Rules: r.rules, You: me, Host: -1, Locked: r.pin != "", Watching: me == watcherSeat, Watchers: len(r.watchers), Permanent: r.permanent != nil, Computers: r.permanent != nil && r.permanent.Computers, StartInMS: left(r.startAt), Seats: []SeatView{}}
	for i, s := range r.seats {
		seat := SeatView{
			ID: s.id, Name: s.player.Name, Avatar: s.player.Avatar,
			Bot: s.bot && !s.unmarked(), Connected: s.bot || s.client != nil, Left: s.left,
			WantsNext: s.wantsNext, Score: r.score(s),
		}
		if !s.lateSince.IsZero() {
			seat.LateInMS = left(s.lateSince.Add(r.opts.ReadyTime))
		}
		if s.player.Member && me != watcherSeat {
			seat.Code = s.player.Code()
		}
		v.Seats = append(v.Seats, seat)
		if !s.bot && s.player.ID == r.hostID {
			v.Host = i
			if i == me {
				v.PIN = r.pin
			}
		}
	}
	if r.game != nil && r.status != StatusLobby {
		v.Match = r.matchView(me)
	}
	return v
}

func (r *Room) matchView(me int) *MatchView {
	g := r.game
	m := &MatchView{
		No: r.matchNo, Seq: g.Seq(), Turn: g.Turn(),
		Counts: g.Counts(), Passed: g.Passed(), Places: g.Places(),
		Table: []Event{}, Recent: []Event{}, Vote: r.voteView(), Paused: r.returning, Answering: g.Answering(), Pile: g.Pile(),
		Mine: MineView{Hand: []rules.Card{}, Playable: []rules.Card{}},
	}
	if me != watcherSeat {
		m.Mine.Hand = g.Hand(me)
	}
	if g.Seq() == 0 {
		m.StartedBy = g.StartedBy()
	}
	if r.dealing {
		m.Deal = &Deal{First: r.dealFirst, Watch: me != watcherSeat && r.seats[me].watching}
	}
	if !r.deadline.IsZero() {
		m.TimeLeftMS = max(1, time.Until(r.deadline).Milliseconds())
	}

	history := g.History()
	for i, a := range history {
		switch {
		case a.Kind == rules.ActClear:
			m.Table = m.Table[:0]
		case a.Combo != nil:
			m.Table = append(m.Table, Event{Seq: i + 1, Action: a})
		}
	}
	for i := max(0, len(history)-recentEvents); i < len(history); i++ {
		m.Recent = append(m.Recent, Event{Seq: i + 1, Action: history[i]})
	}

	if g.Over() {
		m.Turn = -1
		m.Result = &Result{Reason: g.Reason(), Ranks: g.Ranks()}
	} else if g.Turn() == me {
		seen := map[rules.Card]bool{}
		m.Mine.CanPass = g.CheckPass(me) == nil
		m.Mine.CanDeclare = g.CheckDeclare(me) == nil
		m.Mine.CanDraw = g.CheckDraw(me) == nil
		m.Mine.Opening = g.Opening()
		playable := g.LegalMoves(me)
		if m.Mine.CanDeclare {
			playable = append(playable, g.Fours(me)...)
		}
		for _, combo := range playable {
			for _, c := range combo.Cards {
				if !seen[c] {
					seen[c] = true
					m.Mine.Playable = append(m.Mine.Playable, c)
				}
			}
		}
	}
	return m
}
