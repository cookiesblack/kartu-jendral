package room

import (
	"slices"
	"time"
	"unicode"
)

// Emotikon hanya lewat: dikirim ke semua yang sedang melihat meja, lalu
// dilupakan. Tidak ada yang disimpan atau dicatat.

const (
	emoteBurst = 8 // ketukan beruntun yang masih diteruskan
	emoteRate  = 4 // sesudah itu, sebanyak ini per detik
)

var (
	ErrBadEmote  = &Error{"bad_emote", "Pilih satu emoji saja."}
	ErrEmoteFast = &Error{"emote_fast", "Pelan-pelan, emotikonnya terlalu banyak."}
)

// EmoteMessage dikirim ke semua pemain dan penonton. Seat adalah id kursi
// pengirimnya, lihat SeatView.
type EmoteMessage struct {
	Type  string `json:"type"`
	Seat  int    `json:"seat"`
	Emoji string `json:"emoji"`
}

// Emote mengirim satu emoji ke meja selama permainan.
func (m *Manager) Emote(p Player, emoji string) error {
	if !isEmoji(emoji) {
		return ErrBadEmote
	}
	return m.inRoom(p, func(r *Room, i int) error {
		if r.status == StatusLobby {
			return ErrNotPlaying
		}
		s, now := r.seats[i], time.Now()
		s.emotes = min(emoteBurst, s.emotes+now.Sub(s.emotedAt).Seconds()*emoteRate)
		s.emotedAt = now
		if s.emotes < 1 {
			return ErrEmoteFast
		}
		s.emotes--
		r.sendEmote(s, emoji)
		r.maybeEmote(emoteBack)
		return nil
	})
}

func (r *Room) sendEmote(s *seat, emoji string) {
	msg := EmoteMessage{Type: "emote", Seat: s.id, Emoji: emoji}
	for _, x := range r.seats {
		if x.client != nil {
			x.client.Send(msg)
		}
	}
	for _, c := range r.watchers {
		c.Send(msg)
	}
}

const (
	joiner  = '\u200d'
	emojiVS = '\ufe0f' // meminta bentuk berwarna
	keycap  = '\u20e3'
)

// isEmoji melaporkan apakah s tepat satu emoji: gambar tunggal, dengan warna
// kulit, gabungan seperti keluarga, bendera negara, atau angka berbingkai.
func isEmoji(s string) bool {
	if len(s) > 48 {
		return false
	}
	r := []rune(s)
	flag := func(c rune) bool { return c >= 0x1F1E6 && c <= 0x1F1FF }
	if len(r) == 2 && flag(r[0]) && flag(r[1]) {
		return true
	}
	if n := len(r); n >= 2 && n <= 3 && r[n-1] == keycap && (n == 2 || r[1] == emojiVS) {
		return r[0] >= '0' && r[0] <= '9' || r[0] == '#' || r[0] == '*'
	}
	for parts := 1; parts <= 4; parts++ {
		if len(r) == 0 || !pictograph(r[0]) {
			return false
		}
		r = r[1:]
		if len(r) > 0 && r[0] == emojiVS {
			r = r[1:]
		}
		if len(r) > 0 && r[0] >= 0x1F3FB && r[0] <= 0x1F3FF {
			r = r[1:]
		}
		if len(r) == 0 {
			return true
		}
		if r[0] != joiner {
			return false
		}
		r = r[1:]
	}
	return false
}

// pictograph melaporkan apakah c gambar emoji. Yang di bawah U+1F000 bercampur
// dengan simbol biasa, jadi disebut satu per satu.
func pictograph(c rune) bool {
	if c >= 0x1F000 {
		return unicode.IsSymbol(c) && (c == 0x1F004 || c == 0x1F0CF || c >= 0x1F300 && c <= 0x1F64F || c >= 0x1F680 && c <= 0x1F6FF ||
			c >= 0x1F7E0 && c <= 0x1F7F0 || c >= 0x1F90C && c <= 0x1F9FF || c >= 0x1FA70 && c <= 0x1FAFF)
	}
	return slices.Contains(oldPictographs, c)
}

var oldPictographs = []rune("‼⁉↔↕↩↪⌚⌛⌨⏏⏩⏪⏫⏬⏭⏮⏯⏰⏱⏲⏳⏸⏹⏺▶◀☀☁☂☃☄☎☑☔☕☘☝☠☢☣☮☯☸☹☺♀♂" +
	"♈♉♊♋♌♍♎♏♐♑♒♓♟♠♣♥♦♨♻♾♿⚒⚓⚔⚕⚖⚗⚙⚛⚜⚠⚡⚧⚪⚫⚰⚱⚽⚾⛄⛅⛈⛎⛏⛑⛓⛔⛩⛪⛰⛱⛲⛳⛴⛵⛷⛸⛹⛺⛽" +
	"✂✅✈✉✊✋✌✍✏✒✔✖✝✡✨✳✴❄❇❌❎❓❔❕❗❣❤➕➖➗➡➰➿⤴⤵⬅⬆⬇⬛⬜⭐⭕〰〽")
