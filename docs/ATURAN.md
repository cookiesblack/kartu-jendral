# Aturan Jendral

Dokumen ini memisahkan aturan yang sudah pasti dari yang masih dugaan. Semua yang masih dugaan dibuat sebagai pengaturan, jadi bisa diganti tanpa mengubah kode.

Mesin aturan ada di `internal/rules` dan tidak bergantung pada tampilan, jaringan, maupun database. Nilai bawaannya ada di `DefaultConfig` (`internal/rules/config.go`).

## Yang sudah pasti

Sumbernya rencana game dan jawaban Edwin, 25 Desember 2026. Nomor 2 sampai 5, 9, dan 11 sampai 18 ditegaskan atau diubah pada 30 Desember 2026.

1. Memakai kartu remi, dan permainan pertama dimulai dari 3 keriting (♣3).
2. Kartu yang melawan harus bernilai lebih tinggi dari kartu sebelumnya.
3. **Kartu satuan hanya bisa dilawan kartu sejenis yang lebih tinggi.** 3♠ hanya kalah oleh 4♠, 5♠, dan seterusnya (`single_suit`, bisa dilonggarkan per room).
4. Kalau tidak ada yang bisa melawan, pemain terakhir bebas membuka lagi, dengan satuan atau kombinasi. Kombinasi hanya dilawan menurut aturannya sendiri di bawah ini.
5. Urutannya 3, 4, 5, 6, 7, 8, 9, 10, J, Q, K, A, 2. Kartu 2 adalah yang tertinggi di antara kartu biasa, dan Joker mengalahkannya.
   **Joker hanya mengalahkan kartu satuan sewarna:** Joker hitam untuk ♣ dan ♠, Joker merah untuk ♦ dan ♥ (`joker_color`, bisa dilonggarkan per room).
6. Kartu bernilai sama hanya boleh dikeluarkan sebagai **tiga sama**, atau **tiga sama + pasangan** yang pasangannya lebih rendah. **Khusus 3 3 3** boleh membawa pasangan yang lebih tinggi, misalnya 3 3 3 + K K, karena tidak ada yang lebih rendah dari 3. Kekuatannya tetap dilihat dari tiga kartunya. Pasangan saja tidak boleh, dan Joker tidak bisa jadi pasangan.
7. Tiga sama hanya dikalahkan tiga sama yang lebih tinggi.
8. Tiga sama + pasangan hanya dikalahkan tiga sama + pasangan yang lebih tinggi.
9. Empat kartu sama adalah **KARTU JENDRAL**. Keempatnya **hanya bisa dikeluarkan untuk membunuh Joker** yang baru dikeluarkan lawan, bukan saat membuka putaran atau melawan kartu lain (`four_when`, bisa dilonggarkan per room). Begitu dikeluarkan, permainan selesai: yang mengeluarkannya menang, dan semua yang masih memegang kartu kalah tanpa peringkat.
10. KARTU JENDRAL harus **empat simbol lengkap** ♣ ♦ ♥ ♠, berapa pun jumlah packnya. Kartu kembar tidak dihitung.
11. **Seri** ada di Manado, misalnya 5♠ 6♠ 7♠, dan **harus satu jenis** (`run_one_suit`). Seri hanya dikalahkan **seri sejenis** yang lebih tinggi (`run_same_suit`). Keduanya bisa dilonggarkan per room. Tiga sama dan pasangannya boleh campur jenis. Rincian lain, seperti panjang minimal, masih dugaan di bawah.
12. Permainan **tidak berhenti saat ada pemenang**. Yang pertama habis kartunya menang, lalu yang lain lanjut untuk peringkat 2, 3, dan seterusnya, sampai tersisa satu pemain yang kalah (`end_mode`, bisa diubah per room).
13. **Pemenang mulai duluan di permainan berikutnya** (`next_starter`, bisa diubah per room).
14. **Kartu dibagi habis** (`max_hand` 0, bisa dibatasi per room). Berdua dengan 1 pack berarti 27 kartu per orang. Batas 27 itu tetap berlaku supaya kartunya masih terbaca di HP, jadi dengan beberapa pack dan sedikit pemain ada kartu yang disisihkan.
15. **Kocok ulang di tengah permainan** boleh kalau semua pemain setuju. Permainan itu batal tanpa pemenang, dan kartu dibagi lagi dari awal.
16. **Joker bisa membalas KARTU JENDRAL**, sebagai pilihan room yang **bawaannya mati** (`joker_answers`). Kalau dinyalakan, pemilik Joker yang dibunuh KARTU JENDRAL dan masih punya Joker lain boleh membalas dan mengalahkannya. Rincian di bawah.
17. **Skor selama di room adalah jumlah menang:** hanya peringkat 1 yang mendapat skor, mulai dari 0 saat room dibuat. Menang dengan KARTU JENDRAL dihitung satu, sama seperti menang biasa. Bawaannya ditampilkan, dan bisa disembunyikan per room (`show_score`).
18. **Tarik kartu sisa**, sebagai pilihan room yang **bawaannya mati** (`draw_leftover`). Kalau tidak semua kartu dibagikan, pemain boleh menarik satu kartu sisa saat gilirannya, dan itu memakai kesempatannya menaruh kartu. Rincian di bawah.

Contoh:

| Di meja | Dilawan dengan | Hasil |
|---|---|---|
| 8♦ | 10♦ | Sah |
| 8♦ | K♠ | Ditolak, jenisnya beda |
| 8♦ | 2♦ | Sah, 2 juga harus sejenis |
| 8♦ | Joker merah | Sah |
| 8♦ | Joker hitam | Ditolak, warnanya beda |
| 2♦ | 2♠ | Ditolak, hanya Joker merah yang bisa |
| Joker hitam | Joker merah | Ditolak, warnanya beda |
| 5♠ 6♠ 7♠ | 8♠ 9♠ 10♠ | Sah |
| 5♠ 6♠ 7♠ | 8♠ 9♠ 10♦ | Ditolak, seri harus satu jenis |
| 5♠ 6♠ 7♠ | 8♥ 9♥ 10♥ | Ditolak, jenisnya beda |
| 6 6 6 | 9 9 9 | Sah |
| 6 6 6 | 9 9 9 4 4 | Ditolak, bentuknya beda |
| 6 6 6 3 3 | 8 8 8 5 5 | Sah |
| 6 6 6 3 3 | 8 8 8 J J | Ditolak, pasangannya lebih tinggi dari 8 |
| 8 8 8 7 7 | 9 9 9 3 3 | Sah, yang dibandingkan tiga samanya |
| Joker | Q♣ Q♦ Q♥ Q♠ | KARTU JENDRAL, permainan selesai |
| Joker | Q♣ Q♣ Q♦ Q♥ | Ditolak, kurang ♠ |
| 2♠, 6 6 6, atau meja kosong | Q♣ Q♦ Q♥ Q♠ | Ditolak, hanya untuk membunuh Joker |

Beberapa hal di atas masih tafsiran dari kalimat Edwin:

- "Lebih tinggi" pada tiga sama + pasangan dibaca sebagai membandingkan tiga samanya.
- KARTU JENDRAL dikeluarkan pada giliran sendiri, setelah giliran pemain di antaranya lewat dan Joker itu masih yang teratas.
- Kalau KARTU JENDRAL keluar setelah ada yang habis kartunya, yang sudah habis tetap di peringkatnya, yang mengeluarkannya mendapat peringkat berikutnya, dan sisanya kalah.
- Kartu 2 juga harus sejenis.
- Kedua Joker tidak saling mengalahkan. Joker yang dibuka hanya kalah oleh KARTU JENDRAL.

## Yang masih dugaan

| Hal | Bawaan sekarang | Pengaturan | Pilihan lain |
|---|---|---|---|
| Jumlah pemain | 2 sampai 4 | `min_players`, `max_players` | sampai 6; di room publik dipilih saat membuat room |
| Jumlah pack kartu | 1 | `packs` | 2 sampai 4, dipilih saat membuat room atau di lobi. Lihat bagian di bawah |
| Jumlah Joker | 2 di tiap pack | `jokers` | 0, sehingga KARTU JENDRAL tidak bisa keluar, atau 1 yaitu yang merah, sehingga 2♣ dan 2♠ tidak terkalahkan |
| Joker merah dan hitam | Tidak saling mengalahkan, karena beda warna | `joker_order`, hanya kalau `joker_color` dimatikan | `red_high`: merah lebih tinggi. `equal`: sama kuat |
| Joker melawan apa | Kartu satuan saja | `joker_beats` | `any`: bentuk apa pun |
| Jenis kartu (♣♦♥♠) kalau nilainya sama | Tidak menentukan. Untuk satuan tidak berpengaruh, karena sudah harus sejenis | `suits_matter`, `suit_order` | Jenis yang lebih kuat menang |
| Panjang seri | Minimal 3 kartu | `run_min` | Minimal 4 atau 5 |
| Kartu 2 di dalam seri | Tidak ikut, jadi A yang tertinggi | `run_with_two` | Boleh ikut |
| Seri melawan seri | Harus sama panjang | `run_longer_beats` | Yang lebih panjang menang |
| Seri satu jenis melawan seri campuran | Sama saja, dan hanya berlaku kalau `run_one_suit` dimatikan | `flush_run_higher` | Di atas seri campuran |
| Pass | Boleh kapan saja, kecuali saat membuka putaran | `pass_rule` | `stuck`: hanya kalau tidak bisa melawan |
| Setelah pass | Menunggu putaran berikutnya | `pass_locks` | Boleh ikut lagi |
| Waktu per giliran | 30 detik | `turn_seconds` | `0` untuk tanpa batas, atau 5 sampai 300 |

## Kalau memakai lebih dari satu pack

Edwin sudah memastikan KARTU JENDRAL harus empat simbol lengkap (`four_suits`, bisa dilonggarkan per room). Sisanya di bawah ini masih dugaan. Dengan satu pack, tidak ada yang berubah.

| Hal | Bawaan sekarang | Pengaturan | Pilihan lain |
|---|---|---|---|
| ♣3 dipegang beberapa orang | Yang ♣3-nya lebih dulu dibagikan mulai. Pemegang lain tidak wajib mengeluarkan ♣3 | `opening_tie` | `most`: yang memegang paling banyak |
| Joker dari pack tambahan | Ikut dipakai, jadi 2 pack berisi 4 Joker | `jokers_each` | `false`: hanya Joker dari satu pack |

Yang berlaku tetap:

- **Dua kartu yang sama persis** tidak bisa saling mengalahkan, begitu juga dua Joker sewarna. Keduanya boleh bersama dalam tiga sama.
- **Lima kartu sama atau lebih** tidak dimainkan sekaligus. KARTU JENDRAL cukup empat, dan sisanya kartu biasa.
- **Empat kartu sama yang simbolnya belum lengkap** dimainkan sebagai tiga sama dan satuan. Game menyebutkan simbol mana yang kurang.
- **Kartu per pemain** tidak pernah lebih dari 27, supaya masih terbaca di HP. Kartu yang tidak terbagi disisihkan tertutup.
- **Jumlah pemain** tetap 2 sampai 6, berapa pun jumlah packnya.

## Celah yang tidak disebut di rencana

Mesin butuh jawaban untuk hal-hal ini, jadi sementara diputuskan begini:

- **♣3 tidak terbagi.** Bisa terjadi kalau ada sisa kartu, misalnya berdua dengan 2 pack. Pemegang kartu terendah yang mulai, dan kartu itu wajib ikut di langkah pertama.
- **Yang mulai sesudah kocok ulang.** Ditentukan seperti permainan yang batal: juara 1 permainan sebelumnya, atau pemegang ♣3 kalau itu permainan pertama.
- **Langkah pertama pemenang.** Bebas dengan kartu apa saja, tidak harus ♣3.
- **Pemenang sudah keluar dari room.** Permainan berikutnya dimulai pemegang ♣3 lagi. Kalau hanya pemain lain yang keluar atau masuk, pemenang tetap mulai.
- **Pemenang sesudah KARTU JENDRAL.** Yang mulai adalah peringkat 1. Kalau sudah ada yang habis kartunya sebelum KARTU JENDRAL keluar, dialah peringkat 1.
- **Langkah pertama.** ♣3 wajib ikut, boleh sebagai bagian dari tiga sama, tiga sama + pasangan, atau seri (`opening_must_play`).
- **Siapa membuka putaran baru.** Pemain yang terakhir mengeluarkan kartu, setelah semua lawan pass. Kalau kartunya sudah habis, giliran jatuh ke pemain aktif berikutnya.
- **Kartu tidak terbagi rata.** Dengan 4 pemain dan 54 kartu, dua orang memegang 14 dan dua orang memegang 13. Yang mendapat lebih bergeser setiap pertandingan.
- **Menutup permainan dengan 2 atau Joker.** Boleh.
- **Joker sebagai pengganti kartu lain.** Tidak didukung. Joker hanya dimainkan satuan.
- **Balasan Joker** (`joker_answers`). Tafsiran yang sudah dijelaskan ke Edwin: hanya pemilik Joker yang dibunuh yang ditanya, dan ia membalas dengan satu Joker warna apa saja atau menyerah. Kalau dibalas, keempat kartu itu sudah terpakai, permainan lanjut, dan Joker balasan jadi kartu di meja yang masih bisa dibunuh KARTU JENDRAL lain. Menyerah atau kehabisan waktu berarti KARTU JENDRAL menang.
- **KARTU JENDRAL yang dibalas adalah kartu terakhir pemiliknya.** Ia tetap selesai dan mendapat peringkat berikutnya, lalu yang membalas kalau Joker itu juga kartu terakhirnya. Kalau tinggal mereka berdua, balasan tidak mengubah hasil, jadi tidak ditanyakan.
- **Menarik kartu sisa** (`draw_leftover`). Tafsiran yang sudah dijelaskan ke Edwin: satu kartu per giliran, giliran langsung pindah, dan kartunya baru bisa dipakai di giliran berikutnya. Berbeda dari pass, yang menarik masih ikut di putaran itu. Setelah kartu sisa habis, tidak ada lagi yang bisa ditarik.
- **Menarik saat tinggal sendiri melawan.** Kalau tidak ada lagi pemain lain yang bisa melawan kartu di meja, putarannya selesai dan pemilik kartu itu membuka lagi, sama seperti sesudah pass. Jadi berdua, menarik berarti melepas putaran itu. Tanpa ini, orang yang sama bisa menarik terus sampai mendapat kartu yang cocok.
- **Menarik saat membuka putaran.** Pembukaannya pindah ke pemain berikutnya. ♣3 yang wajib di langkah pertama tetap wajib.
- **Batas 27 kartu di tangan** juga berlaku untuk kartu yang ditarik. KARTU JENDRAL yang lengkap karena menarik kartu tetap sah menurut syarat biasanya.
- **Komputer dan waktu habis.** Komputer tingkat mudah kadang menarik; sedang, sulit, dan tombol Saran tidak, karena di percobaan menarik tidak menambah kemenangan. Yang kehabisan waktu tidak pernah menarik otomatis.
- **Beberapa orang memegang KARTU JENDRAL.** Yang lebih dulu mengeluarkannya yang menang.
- **Kalau permainan berhenti saat ada pemenang** (`end_mode`: `first_out`). Yang lain diurutkan dari sisa kartu paling sedikit. Jumlah yang sama berbagi peringkat.
- **Semua orang meninggalkan meja sebelum selesai.** Kalau sudah ada yang habis kartunya, hasilnya tetap dicatat dengan cara yang sama. Kalau belum, pertandingannya batal.
- **Tinggal komputer yang bermain.** Langkahnya empat kali lebih cepat.
- **Waktu habis.** Pemain otomatis pass. Kalau ia yang harus membuka putaran, server memilihkan kartu. KARTU JENDRAL tidak pernah dikeluarkan otomatis.

## Seberapa sering KARTU JENDRAL muncul

Dihitung dari 40.000 pembagian acak untuk tiap gabungan, sisanya memakai aturan bawaan. Angkanya adalah peluang ada pemain yang langsung memegang KARTU JENDRAL (empat simbol lengkap). Sejak KARTU JENDRAL hanya bisa membunuh Joker, memegangnya tidak lagi berarti permainan langsung selesai: pemiliknya harus menunggu lawan mengeluarkan Joker.

Dibagi habis, paling banyak 27 kartu per pemain (bawaan):

| Pack | 2 pemain | 3 | 4 | 5 | 6 |
|---|---|---|---|---|---|
| 1 | 77% | 32% | 13% | 6% | 3% |
| 2 | 60% | 74% | 83% | 61% | 42% |
| 3 | 55% | 69% | 79% | 86% | 90% |
| 4 | 52% | 67% | 77% | 84% | 89% |

Paling banyak 18 kartu per pemain (`max_hand`):

| Pack | 2 pemain | 3 | 4 | 5 | 6 |
|---|---|---|---|---|---|
| 1 | 23% | 31% | 13% | 6% | 3% |
| 2 | 17% | 24% | 30% | 36% | 42% |
| 3 | 15% | 22% | 28% | 34% | 39% |
| 4 | 15% | 21% | 27% | 33% | 38% |

Paling banyak 13 kartu per pemain (`max_hand`):

| Pack | 2 pemain | 3 | 4 | 5 | 6 |
|---|---|---|---|---|---|
| 1 | 6% | 9% | 11% | 6% | 3% |
| 2 | 5% | 7% | 9% | 11% | 13% |
| 3 | 4% | 7% | 9% | 10% | 12% |
| 4 | 4% | 7% | 8% | 10% | 12% |

Kalau kartu kembar dibolehkan (`four_suits` false), hampir semua permainan dengan 2 pack atau lebih punya pemegang KARTU JENDRAL.

Kalau KARTU JENDRAL dibolehkan setiap giliran (`four_when`: `anytime`), pengaturan room menampilkan peringatan saat peluangnya 70% ke atas. Dengan aturan bawaan, peringatan itu tidak muncul untuk jumlah pack mana pun.

## Catatan dari internet, belum dipastikan

Dicari pada 25 Desember 2026. Tidak ada sumber yang menyebut Manado, jadi ini hanya bahan pembanding untuk Jendral di daerah lain.

- Dimainkan 3 atau 4 orang, dan dek beserta dua Joker dibagi satu per satu sampai habis ([1], [2]).
- Ada seri minimal 3 kartu. Seri yang satu jenis disebut "persil". Ada juga tiga kartu sama ([1], [2]).
- Kartu satuan disebut "ngecer". Empat kartu sama disebut "penggebuk" dan mengalahkan Joker. Joker merah di atas Joker hitam ([1], [2]).
- "Jendral" adalah penggebuk yang dipakai untuk langsung menang saat lawan mulai ngecer. Satu sumber mensyaratkan tambahan satu Joker ([2]).
- Boleh pass walaupun punya kartu yang bisa melawan. Permainan memakai peringkat dan nilai, dan yang kalah menukar kartu dengan yang menang ([1], [2]).
- Aplikasi lain bernama Jend'ral dimainkan 2 sampai 4 orang, dengan empat kartu 2 sebagai kombinasi terkuat ([3]).

Aturan yang sudah dipastikan juga tetap tersedia sebagai pengaturan (`single_suit`, `joker_color`, `run_one_suit`, `run_same_suit`, `allow_pairs`, `allow_triples`, `allow_full`, `allow_runs`, `four_kind`), supaya bisa dicoba versi lain. Paket "Jendral umum" di game ini meniru sebagian catatan tersebut. Nilai dan tukar kartu belum dibuat.

[1]: https://tipstrikmainpokeronline.blogspot.com/2019/12/tips-cara-bermain-kartu-jendral.html
[2]: http://suarrich-netmark.blogspot.com/2011/02/bermain-jendral-bisa-mengurangi-stress.html
[3]: https://jendralcard.blogspot.com/2026/02/welcome-to-jendral.html

## Mengganti aturan

- **Untuk satu room:** pembuat room membuka "Ubah aturan" sebelum mulai.
- **Untuk semua orang:** ubah kolom `config` di tabel `rule_presets`, lalu jalankan ulang server. Baris dengan `sort_order` terkecil dipakai sebagai bawaan. Isinya cukup perbedaannya saja, misalnya `{"jokers": 1}`; sisanya mengikuti `DefaultConfig`. Isi kosong `{}` berarti seluruhnya bawaan.
- **Bawaan di kode:** ubah `DefaultConfig`. Database yang aturannya belum diubah sendiri ikut berubah setelah server dijalankan ulang. Untuk membuang perubahan sendiri dan kembali ke bawaan, jalankan `jendral seed --force`.
