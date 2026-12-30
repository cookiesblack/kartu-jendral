package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/cookiesblack/kartu-jendral/internal/room"
)

// emotes membaca semua emotikon yang sudah diterima.
func (p *player) emotes() (out []room.EmoteMessage) {
	p.t.Helper()
	p.must("ping")
	for _, raw := range p.raw {
		var m room.EmoteMessage
		if json.Unmarshal([]byte(raw), &m) == nil && m.Type == "emote" {
			out = append(out, m)
		}
	}
	return out
}

func TestEmotes(t *testing.T) {
	e := newEnv(t)
	ps := publicTable(e, 2, watchable)
	w := e.join("Penonton")
	w.must("watch", "code", ps[0].room.Code)
	if r := ps[0].ask("emote", "emoji", "😂"); r.Code != "not_playing" {
		t.Fatalf("di lobi: %+v", r)
	}
	ps[0].must("start")
	for _, p := range ps {
		p.until("mulai", dealt)
	}
	if r := w.ask("emote", "emoji", "😂"); r.Code != "not_in_room" {
		t.Fatalf("penonton: %+v", r)
	}
	for _, bad := range []string{"", "halo", "<b>😂</b>", "😂😂", strings.Repeat("😂", 100)} {
		if r := ps[0].ask("emote", "emoji", bad); r.Code != "bad_emote" {
			t.Fatalf("%q: %+v", bad, r)
		}
	}
	seq := ps[0].room.Match.Seq
	ps[0].must("emote", "emoji", "🫶🏽")
	for _, p := range []*player{ps[0], ps[1], w} {
		if got := p.emotes(); len(got) != 1 || got[0].Emoji != "🫶🏽" || got[0].Seat != p.room.Seats[0].ID {
			t.Fatalf("%+v", got)
		}
	}
	if ps[1].room.Match.Seq != seq {
		t.Fatal("emotikon tidak boleh mengubah permainan")
	}

	// Ketukan beruntun diteruskan, lalu dibatasi, dan jatahnya terisi lagi.
	sent := 0
	for range 40 {
		if r := ps[0].ask("emote", "emoji", "👍"); r.OK {
			sent++
		} else if r.Code != "emote_fast" {
			t.Fatalf("%+v", r)
		}
	}
	if sent < 6 || sent > 12 {
		t.Fatalf("%d emotikon diteruskan", sent)
	}
	ps[1].must("emote", "emoji", "😭") // jatah tiap pemain terpisah
	time.Sleep(300 * time.Millisecond)
	ps[0].must("emote", "emoji", "👍")
	for _, r := range e.rows() {
		if strings.Contains(string(r.State), "👍") {
			t.Fatal("emotikon tidak boleh disimpan")
		}
	}
}
