package room

import "testing"

func TestIsEmoji(t *testing.T) {
	for _, s := range []string{"😂", "❤️", "❤", "👍", "👍🏽", "😮", "😭", "🇮🇩", "👨‍👩‍👧", "❤️‍🔥", "🏳️‍🌈", "👩🏽‍❤️‍👨🏻", "7️⃣", "☕", "🫠", "♠️"} {
		if !isEmoji(s) {
			t.Errorf("%q harus diterima", s)
		}
	}
	for _, s := range []string{"", " ", "a", "7", "aku", "😂😂", "😂a", "<b>", "🇮", "🇮🇩🇮🇩", "\u200d", "\ufe0f", "😂\u200d", "👍‍👍‍👍‍👍‍👍", "\U0001F3F4\U000E0067\U000E007F", "é", "漢", "\u202e", "😂\n", "\xf0\x9f"} {
		if isEmoji(s) {
			t.Errorf("%q harus ditolak", s)
		}
	}
}
