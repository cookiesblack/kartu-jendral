# Aturan Jendral

Dokumen ini memisahkan aturan yang sudah pasti dari yang masih dugaan. Semua yang masih dugaan dibuat sebagai pengaturan, jadi bisa diganti tanpa mengubah kode.

Mesin aturan ada di `internal/rules` dan tidak bergantung pada tampilan, jaringan, maupun database. Nilai bawaannya ada di `DefaultConfig` (`internal/rules/config.go`).

## Yang sudah pasti

Sumbernya rencana game dan jawaban Edwin, 25 Desember 2026.

1. Memakai kartu remi, dan dimulai dari 3 keriting (♣3).
2. Kartu yang melawan harus bernilai lebih tinggi dari kartu sebelumnya.
3. Kartu 2 adalah yang tertinggi di antara kartu biasa.
4. Joker mengalahkan kartu 2.
5. Kartu bernilai sama hanya boleh dikeluarkan sebagai **tiga sama**, atau **tiga sama + pasangan** yang pasangannya lebih rendah. Pasangan saja tidak boleh.
6. Tiga sama hanya dikalahkan tiga sama yang lebih tinggi.
7. Tiga sama + pasangan hanya dikalahkan tiga sama + pasangan yang lebih tinggi.
8. Empat kartu sama adalah **KARTU JENDRAL**. Begitu dikeluarkan, permainan selesai: yang mengeluarkannya menang, dan semua yang lain kalah tanpa peringkat.

Urutan yang dipakai: 3, 4, 5, 6, 7, 8, 9, 10, J, Q, K, A, 2, Joker.

Contoh:

| Di meja | Dilawan dengan | Hasil |
|---|---|---|
| 6 6 6 | 9 9 9 | Sah |
| 6 6 6 | 9 9 9 4 4 | Ditolak, bentuknya beda |
| 6 6 6 3 3 | 8 8 8 5 5 | Sah |
| 6 6 6 3 3 | 8 8 8 J J | Ditolak, pasangannya lebih tinggi dari 8 |
| 8 8 8 7 7 | 9 9 9 3 3 | Sah, yang dibandingkan tiga samanya |
| apa pun | Q Q Q Q | KARTU JENDRAL, permainan selesai |

Dua hal di atas masih tafsiran dari kalimat Edwin: "lebih tinggi" pada tiga sama + pasangan dibaca sebagai membandingkan tiga samanya, dan KARTU JENDRAL dikeluarkan pada giliran sendiri.

## Yang masih dugaan

| Hal | Bawaan sekarang | Pengaturan | Pilihan lain |
|---|---|---|---|
| Jumlah pemain | 2 sampai 4 | `min_players`, `max_players` | sampai 6; di room publik dipilih saat membuat room |
| Pembagian kartu | Dibagi habis, paling banyak 18 per orang | `max_hand` | 5 sampai 27, atau `0` untuk dibagi habis dengan batas 27 |
| Jumlah pack kartu | 1 | `packs` | 2 sampai 4, dipilih saat membuat room atau di lobi. Lihat bagian di bawah |
| Jumlah Joker | 2 di tiap pack | `jokers` | 0 atau 1 |
| Joker merah dan hitam | Merah lebih tinggi | `joker_order` | `equal`: sama kuat |
| Joker melawan apa | Kartu satuan saja | `joker_beats` | `any`: bentuk apa pun |
| Jenis kartu (♣♦♥♠) | Tidak menentukan | `suits_matter`, `suit_order` | Menentukan kalau nilainya sama |
| Seri | Boleh, minimal 3 kartu, 2 tidak ikut | `allow_runs`, `run_min`, `run_with_two` | Tidak boleh, atau batas lain |
| Seri melawan seri | Harus sama panjang | `run_longer_beats` | Yang lebih panjang menang |
| Seri satu jenis | Sama saja dengan seri biasa | `flush_run_higher` | Di atas seri biasa |
| Pass | Boleh kapan saja, kecuali saat membuka putaran | `pass_rule` | `stuck`: hanya kalau tidak bisa melawan |
| Setelah pass | Menunggu putaran berikutnya | `pass_locks` | Boleh ikut lagi |
| Kapan KARTU JENDRAL boleh keluar | Setiap giliran sendiri, melawan apa pun | `four_when` | `lead`: hanya saat membuka putaran. `vs_single`: hanya saat melawan satuan |
| Kalau menang tanpa KARTU JENDRAL | Selesai begitu ada pemenang | `end_mode` | `rank_all`: lanjut sampai semua dapat peringkat |
| Yang memulai pertandingan ulang | Pemegang ♣3 lagi | `next_starter` | Pemenang, atau yang kalah |
| Waktu per giliran | 30 detik | `turn_seconds` | `0` untuk tanpa batas, atau 5 sampai 300 |

## Kalau memakai lebih dari satu pack

Edwin meminta jumlah pack bisa dipilih, tapi belum menyebut aturan turunannya. Semua di bawah ini masih dugaan. Dengan satu pack, tidak ada yang berubah.

| Hal | Bawaan sekarang | Pengaturan | Pilihan lain |
|---|---|---|---|
| ♣3 dipegang beberapa orang | Yang ♣3-nya lebih dulu dibagikan mulai. Pemegang lain tidak wajib mengeluarkan ♣3 | `opening_tie` | `most`: yang memegang paling banyak |
| Joker dari pack tambahan | Ikut dipakai, jadi 2 pack berisi 4 Joker | `jokers_each` | `false`: hanya Joker dari satu pack |
| Kartu kembar untuk KARTU JENDRAL | Boleh, misalnya 7♣ 7♣ 7♦ 7♥ | `four_suits` | `true`: harus ♣ ♦ ♥ ♠ |

Yang berlaku tetap:

- **Dua kartu yang sama persis** tidak bisa saling mengalahkan, begitu juga dua Joker sewarna. Keduanya boleh bersama dalam tiga sama.
- **Lima kartu sama atau lebih** tidak dimainkan sekaligus. KARTU JENDRAL cukup empat, dan sisanya kartu biasa.
- **Kartu per pemain** tidak pernah lebih dari 27, supaya masih terbaca di HP. Kartu yang tidak terbagi disisihkan tertutup.
- **Jumlah pemain** tetap 2 sampai 6, berapa pun jumlah packnya.

## Celah yang tidak disebut di rencana

Mesin butuh jawaban untuk hal-hal ini, jadi sementara diputuskan begini:

- **♣3 tidak terbagi.** Bisa terjadi kalau ada sisa kartu, misalnya saat bermain berdua. Pemegang kartu terendah yang mulai, dan kartu itu wajib ikut di langkah pertama.
- **Langkah pertama.** ♣3 wajib ikut, boleh sebagai bagian dari tiga sama, tiga sama + pasangan, atau seri (`opening_must_play`).
- **Siapa membuka putaran baru.** Pemain yang terakhir mengeluarkan kartu, setelah semua lawan pass. Kalau kartunya sudah habis, giliran jatuh ke pemain aktif berikutnya.
- **Kartu tidak terbagi rata.** Dengan 4 pemain dan 54 kartu, dua orang memegang 14 dan dua orang memegang 13. Yang mendapat lebih bergeser setiap pertandingan.
- **Menutup permainan dengan 2 atau Joker.** Boleh.
- **Joker sebagai pengganti kartu lain.** Tidak didukung. Joker hanya dimainkan satuan.
- **Beberapa orang memegang KARTU JENDRAL.** Yang lebih dulu mengeluarkannya yang menang.
- **Peringkat sesudah ada pemenang biasa.** Diurutkan dari sisa kartu paling sedikit. Jumlah yang sama berbagi peringkat.
- **Waktu habis.** Pemain otomatis pass. Kalau ia yang harus membuka putaran, server memilihkan kartu. KARTU JENDRAL tidak pernah dikeluarkan otomatis.

## Seberapa sering empat kartu sama muncul

Dihitung dari 20.000 pembagian acak untuk tiap gabungan, sisanya memakai aturan bawaan. Angkanya adalah peluang ada pemain yang langsung memegang KARTU JENDRAL, sehingga permainan bisa selesai di putaran pertama.

Paling banyak 18 kartu per pemain (bawaan):

| Pack | 2 pemain | 3 | 4 | 5 | 6 |
|---|---|---|---|---|---|
| 1 | 22% | 32% | 13% | 6% | 3% |
| 2 | 52% | 66% | 76% | 82% | 87% |
| 3 | 59% | 74% | 83% | 89% | 93% |
| 4 | 62% | 78% | 86% | 91% | 95% |

Dua cara menurunkannya, masing-masing diubah sendiri dari bawaan:

| Pack | Pemain | Bawaan | Harus ♣ ♦ ♥ ♠ (`four_suits`) | Maks. 13 kartu (`max_hand`) | Keduanya |
|---|---|---|---|---|---|
| 2 | 4 | 76% | 30% | 31% | 9% |
| 2 | 6 | 87% | 42% | 43% | 13% |
| 3 | 4 | 83% | 28% | 38% | 8% |
| 3 | 6 | 93% | 39% | 50% | 12% |

Pengaturan room menampilkan peringatan kalau peluangnya 70% ke atas. Cara lain adalah membatasi kapan KARTU JENDRAL boleh keluar (`four_when`).

## Catatan dari internet, belum dipastikan

Dicari pada 25 Desember 2026. Tidak ada sumber yang menyebut Manado, jadi ini hanya bahan pembanding untuk Jendral di daerah lain.

- Dimainkan 3 atau 4 orang, dan dek beserta dua Joker dibagi satu per satu sampai habis ([1], [2]).
- Ada seri minimal 3 kartu. Seri yang satu jenis disebut "persil". Ada juga tiga kartu sama ([1], [2]).
- Kartu satuan disebut "ngecer". Empat kartu sama disebut "penggebuk" dan mengalahkan Joker. Joker merah di atas Joker hitam ([1], [2]).
- "Jendral" adalah penggebuk yang dipakai untuk langsung menang saat lawan mulai ngecer. Satu sumber mensyaratkan tambahan satu Joker ([2]).
- Boleh pass walaupun punya kartu yang bisa melawan. Permainan memakai peringkat dan nilai, dan yang kalah menukar kartu dengan yang menang ([1], [2]).
- Aplikasi lain bernama Jend'ral dimainkan 2 sampai 4 orang, dengan empat kartu 2 sebagai kombinasi terkuat ([3]).

Aturan yang sudah dipastikan juga tetap tersedia sebagai pengaturan (`allow_pairs`, `allow_triples`, `allow_full`, `four_kind`), supaya bisa dicoba versi lain. Paket "Jendral umum" di game ini meniru sebagian catatan tersebut. Nilai dan tukar kartu belum dibuat.

[1]: https://tipstrikmainpokeronline.blogspot.com/2019/12/tips-cara-bermain-kartu-jendral.html
[2]: http://suarrich-netmark.blogspot.com/2011/02/bermain-jendral-bisa-mengurangi-stress.html
[3]: https://jendralcard.blogspot.com/2026/02/welcome-to-jendral.html

## Mengganti aturan

- **Untuk satu room:** pembuat room membuka "Ubah aturan" sebelum mulai.
- **Untuk semua orang:** ubah kolom `config` di tabel `rule_presets`, lalu jalankan ulang server. Baris dengan `sort_order` terkecil dipakai sebagai bawaan. Isinya cukup perbedaannya saja, misalnya `{"jokers": 1}`; sisanya mengikuti `DefaultConfig`. Isi kosong `{}` berarti seluruhnya bawaan.
- **Bawaan di kode:** ubah `DefaultConfig`. Database yang aturannya belum diubah sendiri ikut berubah setelah server dijalankan ulang. Untuk membuang perubahan sendiri dan kembali ke bawaan, jalankan `jendral seed --force`.
