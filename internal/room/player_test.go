package room

import "testing"

func TestPlayerCodes(t *testing.T) {
	seen := map[string]bool{}
	for id := int64(1); id <= 200_000; id++ {
		code := Player{ID: id}.Code()
		if back, ok := PlayerID(code); !ok || back != id || seen[code] {
			t.Fatalf("%d -> %s -> %d %v", id, code, back, ok)
		}
		seen[code] = true
	}
	if back, ok := PlayerID(" " + "k7qx2m "); !ok || (Player{ID: back}).Code() != "K7QX2M" {
		t.Fatal("huruf kecil dan spasi harus diterima")
	}
	for _, bad := range []string{"", "ABC", "ABCDE0", "ABCDEFG", (Player{}).Code(), "é2345"} {
		if _, ok := PlayerID(bad); ok {
			t.Fatalf("%q diterima", bad)
		}
	}
}
