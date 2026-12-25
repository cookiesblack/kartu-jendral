// Package terms memuat ketentuan penggunaan yang harus disetujui pemain.
package terms

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
)

//go:embed ketentuan.md
var text string

// Document adalah satu versi ketentuan. Versinya dihitung dari isinya, jadi
// mengubah ketentuan.md otomatis meminta persetujuan ulang dari semua pemain.
type Document struct {
	Version string `json:"version"`
	Text    string `json:"text"`
}

func New(text string) Document {
	sum := sha256.Sum256([]byte(text))
	return Document{Version: hex.EncodeToString(sum[:6]), Text: text}
}

// Current adalah ketentuan yang berlaku sekarang.
func Current() Document { return New(text) }
