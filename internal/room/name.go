package room

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const nameMax = 30

var ErrBadName = &Error{"bad_name", fmt.Sprintf("Nama room paling panjang %d huruf.", nameMax)}

// cleanName merapikan nama room dari pemain: spasi berlebih dirapatkan, dan
// tanda yang tidak terlihat dibuang, termasuk yang membalik arah tulisan atau
// menumpuk di luar barisnya. Nama kosong berarti memakai nama pembuat room.
func cleanName(s string) (string, error) {
	if len(s) > 1000 || !utf8.ValidString(s) {
		return "", ErrBadName
	}
	marks := 0
	s = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if unicode.IsSpace(c) || strings.ContainsRune("\u115f\u1160\u2800\u3164\uffa0", c) { // huruf yang tampil kosong
			return ' '
		}
		if unicode.Is(unicode.M, c) {
			if marks++; marks > 2 {
				return -1
			}
			return c
		}
		marks = 0
		if !unicode.IsPrint(c) {
			return -1
		}
		return c
	}, s)), " ")
	if utf8.RuneCountInString(s) > nameMax {
		return "", ErrBadName
	}
	if !strings.ContainsFunc(s, func(c rune) bool { return !unicode.Is(unicode.M, c) && !unicode.IsSpace(c) }) {
		return "", nil
	}
	return s, nil
}

// SetName mengganti nama room di lobi. Nama kosong kembali ke nama pembuatnya.
func (m *Manager) SetName(p Player, name string) error {
	return m.asHost(p, func(r *Room) error {
		if r.status != StatusLobby {
			return ErrNotLobby
		}
		name, err := cleanName(name)
		if err != nil {
			return err
		}
		r.name = name
		return nil
	})
}
