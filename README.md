# Jendral

Game kartu Jendral ala Manado untuk web, di HP maupun desktop. Bisa main bersama teman lewat kode room, bertemu orang lain di room publik, atau main lawan komputer.

- **Backend:** Go, satu binary yang juga membawa frontend
- **Frontend:** React, TypeScript, Vite
- **Database:** MySQL 8
- **Real-time:** WebSocket

Aturan permainan, termasuk yang masih menunggu kepastian, ada di [docs/ATURAN.md](docs/ATURAN.md).

## Menjalankan di Mac

### 1. Pasang yang dibutuhkan

```sh
brew install go node mysql
brew services start mysql
```

Butuh Go 1.27 dan Node 22 atau yang lebih baru.

### 2. Buat database

```sh
mysql -u root
```

Kalau root punya sandi, pakai `mysql -u root -p`. Lalu jalankan, dengan sandi pilihanmu:

```sql
CREATE DATABASE jendral CHARACTER SET utf8mb4;
CREATE USER 'jendral'@'localhost' IDENTIFIED BY 'sandi-lokalmu';
GRANT ALL ON jendral.* TO 'jendral'@'localhost';
```

### 3. Isi pengaturan

```sh
cp .env.example .env
```

Buka `.env` dan ganti `DB_PASSWORD` dengan sandi tadi.

### 4. Bangun dan jalankan

```sh
make build
./bin/jendral migrate
./bin/jendral seed
./bin/jendral serve
```

Buka http://localhost:8080.

Untuk mencoba dari HP di Wi-Fi yang sama, buka `http://IP-MAC:8080`. IP-nya bisa dilihat dengan `ipconfig getifaddr en0`.

### Memperbarui

```sh
git pull
make build
./bin/jendral migrate
./bin/jendral serve
```

`migrate` juga membawa aturan bawaan terbaru. Aturan yang sudah kamu ubah sendiri di database tidak ditimpa; untuk kembali ke bawaan, jalankan `./bin/jendral seed --force`.

## Perintah

| Perintah | Guna |
|---|---|
| `jendral serve` | Jalankan server |
| `jendral migrate` | Jalankan migrasi yang belum jalan |
| `jendral migrate status` | Lihat migrasi yang sudah dan belum jalan |
| `jendral migrate down` | Batalkan migrasi terakhir, **datanya ikut terhapus** |
| `jendral seed` | Isi aturan dan lawan komputer awal; yang sudah ada dibiarkan |
| `jendral seed --force` | Sama, tapi aturan bawaan ditimpa kembali |

## Vs Komputer

Ada paling atas di beranda. Pemain memilih tingkat, 1 sampai 3 lawan, dan 1 sampai 4 pack kartu, lalu langsung main dengan aturan bawaan. Hasilnya tidak masuk statistik. Untuk mengubah aturan lain, buat room privat dan isi kursinya dengan **Tambah komputer**.

| Tingkat | Cara main |
|---|---|
| Mudah | Sering mengeluarkan kartu sekenanya, kadang pass padahal bisa melawan, dan bisa lupa punya KARTU JENDRAL |
| Sedang (bawaan) | Menyusun kartu supaya cepat habis, dan menyimpan 2 serta Joker |
| Sulit | Menghitung kartu yang sudah keluar, menebak sisa kartu lawan, lalu mencoba tiap langkah di puluhan tebakan sebelum memilih |

Tidak ada tingkat yang melihat kartu pemain: ketiganya hanya menerima hal yang juga terlihat dari kursinya sendiri (`View` di `internal/bot`), dan tesnya memeriksa itu.

Kemenangan satu pemain melawan tingkat lain, 1 pack, dari 20.000 permainan (sedang lawan mudah) atau 1.000 permainan (lainnya):

| | Berdua (seimbang 50%) | Berempat, lawannya setingkat semua (seimbang 25%) |
|---|---|---|
| Sedang lawan mudah | 85% | 67% |
| Sulit lawan sedang | 68% | 42% |
| Sedang lawan sulit | 32% | 20% |

Tombol Saran, komputer yang ditambahkan di room, dan komputer yang menggantikan pemain keluar selalu bermain sedang. Tingkat sulit memakai sekitar 25 milidetik prosesor per langkah; kalau semua prosesor server sedang terpakai, langkah itu dimainkan sedang.

## Room publik dan privat

| | Privat | Publik |
|---|---|---|
| Cara masuk | Kode atau tautan undangan | Dari daftar di beranda; kode dan tautan juga bisa |
| Batas pemain | Mengikuti aturan, bisa diubah di lobi | Dipilih saat membuat, 2 sampai 6 |
| Pemain terputus di lobi | Kursinya disimpan | Kursinya dibuka lagi setelah 1 menit |
| Pemain yang dikeluarkan | Bisa masuk lagi lewat kode | Tidak bisa masuk lagi |

Berlaku untuk keduanya:

- Jumlah pack kartu, 1 sampai 4, dipilih saat membuat room dan bisa diubah di lobi.
- Kalau pembuat room terputus lebih dari 30 detik saat tidak sedang bermain, haknya pindah ke pemain lain yang tersambung.
- Room tanpa pemain tersambung ditutup setelah 10 menit. Room publik lebih cepat, 1 menit, dan langsung hilang dari daftar.

Daftar publik memuat paling banyak 50 room, yang bisa dimasuki lebih dulu. Isinya hanya nama dan avatar pembuat, kode, jumlah pemain, dan keadaan room. Room yang penuh atau sedang bermain tetap terlihat, tapi tidak bisa dimasuki.

## Pengenalan dan tutorial

Setelah menyetujui ketentuan, pemain melihat pengenalan singkat sekali. Tamu dari tautan undangan langsung dibawa ke room, dan melihatnya saat membuka beranda lain kali. Pengenalan dan tutorial bisa dilewati, dan dibuka lagi lewat tanda tanya selama tidak sedang bermain.

Tutorial memakai kartu yang sudah diatur di `internal/tutorial`. Setiap langkah diperiksa mesin aturan game dengan aturan bawaan yang sedang berlaku, dan pelajaran yang tidak cocok dengan aturan itu otomatis hilang. Tidak ada yang disimpan di database.

## Ketentuan penggunaan

Teksnya ada di `internal/terms/ketentuan.md` dan ditampilkan apa adanya sebelum game bisa dipakai. Versinya dihitung dari isinya, jadi mengubah berkas itu, membangun ulang, dan menjalankan server otomatis meminta persetujuan ulang dari semua pemain.

Persetujuan dicatat di tabel `players` (`terms_version`, `terms_accepted_at`). Server menolak pemain baru dan sambungan permainan yang belum menyetujui versi terbaru, jadi layarnya tidak bisa dilewati dari browser.

## Gambar kartu

Kartu J, Q, K dan bentuk jenis kartu memakai set karya Adrian Kennard yang berlisensi CC0, jadi bebas dipakai komersial. Joker digambar khusus untuk game ini. Sumber dan lisensinya dicatat di [web/src/kartu/SUMBER.md](web/src/kartu/SUMBER.md). Semua gambar ikut di dalam binary.

## Pengembangan

Jalankan server dan Vite di dua terminal:

```sh
go run ./cmd/jendral serve
cd web && npm install && npm run dev
```

Buka http://localhost:5173. Perubahan frontend langsung terlihat, dan permintaan ke `/api` serta `/ws` diteruskan ke server Go.

Tes:

```sh
make test
```

Tes MySQL perlu database sendiri, karena **isinya dihapus setiap kali jalan**:

```sql
CREATE DATABASE jendral_test CHARACTER SET utf8mb4;
GRANT ALL ON jendral_test.* TO 'jendral'@'localhost';
```

```sh
export $(grep -v '^#' .env | xargs)
make test-db
```

## Susunan kode

| Folder | Isi |
|---|---|
| `cmd/jendral` | Perintah `serve`, `migrate`, `seed` |
| `internal/rules` | Mesin aturan: kartu, kombinasi, giliran, menang |
| `internal/bot` | Pemilih langkah untuk komputer dan tombol Saran |
| `internal/room` | Room publik dan privat, batas waktu, sambung ulang, main lagi |
| `internal/server` | HTTP dan WebSocket |
| `internal/store` | MySQL, migrasi, seed |
| `internal/terms` | Teks ketentuan penggunaan dan versinya |
| `internal/tutorial` | Pelajaran tutorial, diperiksa mesin aturan |
| `web` | Frontend, ditanam ke binary dari `web/dist` |

Server yang menentukan semuanya: mengacak dan membagi kartu, memeriksa langkah, dan mencatat hasil. Browser hanya menerima kartu miliknya sendiri dan kartu yang sudah dibuka di meja (`internal/room/view.go`). Tes `TestNoPayloadLeaksOtherHands` memeriksa setiap pesan sepanjang beberapa pertandingan.

## Yang perlu diketahui

- Meja yang sedang berjalan disimpan di memori. Kalau server dimatikan, pertandingan itu tercatat batal.
- Karena itu jalankan satu proses server saja untuk satu database.
- Pemain adalah tamu, tanpa sandi. Identitasnya tersimpan di browser, jadi menghapus data situs berarti mulai sebagai pemain baru.
- Untuk dipasang di internet, taruh di belakang reverse proxy dengan HTTPS yang meneruskan WebSocket serta header `Host` dan `X-Forwarded-For`, lalu isi `TRUST_PROXY=true`.
