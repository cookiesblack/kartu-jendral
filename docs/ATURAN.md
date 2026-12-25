# Aturan Jendral

Dokumen ini memisahkan aturan yang sudah pasti dari yang masih dugaan. Semua yang masih dugaan dibuat sebagai pengaturan, jadi bisa diganti tanpa mengubah kode.

Mesin aturan ada di `internal/rules` dan tidak bergantung pada tampilan, jaringan, maupun database. Nilai bawaannya ada di `DefaultConfig` (`internal/rules/config.go`).

## Yang sudah pasti

Sumbernya rencana game dari Edwin.

1. Memakai kartu remi, dan dimulai dari 3 keriting (♣3).
2. Kartu yang melawan harus bernilai lebih tinggi dari kartu sebelumnya.
3. Kartu 2 adalah yang tertinggi di antara kartu biasa.
4. Joker mengalahkan kartu 2.
5. Empat kartu bernilai sama membuat pemiliknya langsung menang.

Urutan yang dipakai: 3, 4, 5, 6, 7, 8, 9, 10, J, Q, K, A, 2, Joker.

## Yang masih dugaan

| Hal | Bawaan sekarang | Pengaturan | Pilihan lain |
|---|---|---|---|
| Jumlah pemain | 2 sampai 4 | `min_players`, `max_players` | sampai 6; di room publik dipilih saat membuat room |
| Pembagian kartu | Dibagi habis, paling banyak 18 per orang | `max_hand` | `0` untuk habis tanpa batas, atau 5 sampai 27 |
| Jumlah Joker | 2 | `jokers` | 0 atau 1 |
| Joker merah dan hitam | Merah lebih tinggi | `joker_order` | `equal`: sama kuat |
| Joker melawan apa | Kartu satuan saja | `joker_beats` | `any`: bentuk apa pun |
| Jenis kartu (♣♦♥♠) | Tidak menentukan | `suits_matter`, `suit_order` | Menentukan kalau nilainya sama |
| Pasangan dan tiga sama | Boleh | `allow_pairs`, `allow_triples` | Tidak boleh |
| Seri | Boleh, minimal 3 kartu, 2 tidak ikut | `allow_runs`, `run_min`, `run_with_two` | Tidak boleh, atau batas lain |
| Seri melawan seri | Harus sama panjang | `run_longer_beats` | Yang lebih panjang menang |
| Seri satu jenis | Sama saja dengan seri biasa | `flush_run_higher` | Di atas seri biasa |
| Pass | Boleh kapan saja, kecuali saat membuka putaran | `pass_rule` | `stuck`: hanya kalau tidak bisa melawan |
| Setelah pass | Menunggu putaran berikutnya | `pass_locks` | Boleh ikut lagi |
| Empat kartu sama | Ditunjukkan pada giliran sendiri, langsung menang | `four_kind`, `four_when` | `instant`: menang saat dibagikan. `bomb`: mengalahkan apa pun. `off`: tidak khusus. Waktunya juga bisa dibatasi |
| Akhir permainan | Selesai begitu ada pemenang | `end_mode` | `rank_all`: lanjut sampai semua dapat peringkat |
| Yang memulai pertandingan ulang | Pemegang ♣3 lagi | `next_starter` | Pemenang, atau yang kalah |
| Waktu per giliran | 30 detik | `turn_seconds` | `0` untuk tanpa batas, atau 5 sampai 300 |

## Celah yang tidak disebut di rencana

Mesin butuh jawaban untuk hal-hal ini, jadi sementara diputuskan begini:

- **♣3 tidak terbagi.** Bisa terjadi kalau ada sisa kartu, misalnya saat bermain berdua. Pemegang kartu terendah yang mulai, dan kartu itu wajib ikut di langkah pertama.
- **Langkah pertama.** ♣3 wajib ikut, boleh sebagai bagian dari pasangan, tiga sama, atau seri (`opening_must_play`).
- **Siapa membuka putaran baru.** Pemain yang terakhir mengeluarkan kartu, setelah semua lawan pass. Kalau kartunya sudah habis, giliran jatuh ke pemain aktif berikutnya.
- **Kartu tidak terbagi rata.** Dengan 4 pemain dan 54 kartu, dua orang memegang 14 dan dua orang memegang 13. Yang mendapat lebih bergeser setiap pertandingan.
- **Menutup permainan dengan 2 atau Joker.** Boleh.
- **Joker sebagai pengganti kartu lain.** Tidak didukung. Joker hanya dimainkan satuan.
- **Beberapa orang punya empat kartu sama saat dibagikan** (hanya pada `instant`). Nilai tertinggi yang menang.
- **Peringkat sesudah ada pemenang.** Diurutkan dari sisa kartu paling sedikit. Jumlah yang sama berbagi peringkat.
- **Waktu habis.** Pemain otomatis pass. Kalau ia yang harus membuka putaran, server memilihkan kartu. Empat kartu sama tidak pernah ditunjukkan otomatis.

## Seberapa sering empat kartu sama muncul

Dihitung dari 40.000 pembagian acak untuk tiap jumlah pemain, dengan aturan bawaan. Angkanya adalah peluang ada pemain yang langsung memegang empat kartu sama, sehingga pertandingan bisa selesai di awal.

| Pemain | 2 | 3 | 4 | 5 | 6 |
|---|---|---|---|---|---|
| Peluang | 23% | 31% | 13% | 6% | 3% |

Kalau terasa terlalu sering, kurangi kartu per pemain (`max_hand`) atau batasi kapan boleh ditunjukkan (`four_when`).

## Catatan dari internet, belum dipastikan

Dicari pada 25 Desember 2026. Tidak ada sumber yang menyebut Manado, jadi ini hanya bahan pembanding untuk Jendral di daerah lain.

- Dimainkan 3 atau 4 orang, dan dek beserta dua Joker dibagi satu per satu sampai habis ([1], [2]).
- Ada seri minimal 3 kartu. Seri yang satu jenis disebut "persil". Ada juga tiga kartu sama ([1], [2]).
- Kartu satuan disebut "ngecer". Empat kartu sama disebut "penggebuk" dan mengalahkan Joker. Joker merah di atas Joker hitam ([1], [2]).
- "Jendral" adalah penggebuk yang dipakai untuk langsung menang saat lawan mulai ngecer. Satu sumber mensyaratkan tambahan satu Joker ([2]).
- Boleh pass walaupun punya kartu yang bisa melawan. Permainan memakai peringkat dan nilai, dan yang kalah menukar kartu dengan yang menang ([1], [2]).
- Aplikasi lain bernama Jend'ral dimainkan 2 sampai 4 orang, dengan empat kartu 2 sebagai kombinasi terkuat ([3]).

Paket "Jendral umum" di game ini meniru sebagian catatan tersebut. Nilai dan tukar kartu belum dibuat.

[1]: https://tipstrikmainpokeronline.blogspot.com/2019/12/tips-cara-bermain-kartu-jendral.html
[2]: http://suarrich-netmark.blogspot.com/2011/02/bermain-jendral-bisa-mengurangi-stress.html
[3]: https://jendralcard.blogspot.com/2026/02/welcome-to-jendral.html

## Mengganti aturan

- **Untuk satu room:** pembuat room membuka "Ubah aturan" sebelum mulai.
- **Untuk semua orang:** ubah kolom `config` di tabel `rule_presets`, lalu jalankan ulang server. Baris dengan `sort_order` terkecil dipakai sebagai bawaan. Isinya boleh sebagian saja, misalnya `{"jokers": 1}`; sisanya mengikuti `DefaultConfig`.
- **Untuk pemasangan baru:** ubah `DefaultConfig`, lalu jalankan `jendral seed --force`. Perintah itu menimpa kedua paket aturan bawaan di database.
