package room

// Skor hanya berlaku di satu room, dari 0 sejak room dibuka. Papan juara
// dihitung terpisah dari pertandingan yang tercatat di database.

// points adalah nilai untuk peringkat rank dari sekian pemain. Semua cara
// menghitung skor ada di sini.
func points(rank, players int) int {
	if rank == 1 {
		return 1
	}
	return 0
}

// scoreKey membedakan pemilik skor: orang memakai nomor pemainnya, jadi skornya
// tetap ada kalau ia keluar lalu masuk lagi, dan bot memakai nomor kursinya.
func (s *seat) scoreKey() int64 {
	if s.bot {
		return -int64(s.id)
	}
	return s.player.ID
}

// addScores menambahkan hasil pertandingan yang baru selesai. Kursi yang
// ditinggal dimainkan komputer, jadi hasilnya bukan milik siapa pun, kecuali
// kalau pemainnya baru keluar sesudah kartunya habis.
func (r *Room) addScores(ranks []int) {
	for i, s := range r.seats {
		p := points(ranks[i], len(ranks))
		if p == 0 || s.left && !s.placed {
			continue
		}
		if r.scores == nil {
			r.scores = map[int64]int{}
		}
		r.scores[s.scoreKey()] += p
	}
}

// score adalah skor yang ditampilkan di kursi s, atau nil kalau aturan
// room menyembunyikannya atau yang bermain di sana komputer pengganti.
func (r *Room) score(s *seat) *int {
	if !r.rules.ShowScore || s.left && !s.placed {
		return nil
	}
	n := r.scores[s.scoreKey()]
	return &n
}
