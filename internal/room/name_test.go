package room

import (
	"strings"
	"testing"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"":                                "",
		"  Malam   Minggu\t\n":            "Malam Minggu",
		"Mabar 🃏 Tondano":                 "Mabar 🃏 Tondano",
		"a\u202eb\u200bc\u0007d":          "abcd", // arah tulisan, lebar nol, kendali
		"\u200b\u3164 ":                   "",
		"e\u0301\u0301\u0301\u0301\u0301": "e\u0301\u0301",
		"\u0301":                          "",
		"<b>x</b> http://a.b":             "<b>x</b> http://a.b", // tampil apa adanya
		strings.Repeat("é", 30):           strings.Repeat("é", 30),
	} {
		if got, err := cleanName(in); err != nil || got != want {
			t.Errorf("%q: %q %v, mau %q", in, got, err, want)
		}
	}
	for _, in := range []string{strings.Repeat("a", 31), strings.Repeat(" ", 1001), "\xff"} {
		if _, err := cleanName(in); err != ErrBadName {
			t.Errorf("%q harus ditolak", in)
		}
	}
}
