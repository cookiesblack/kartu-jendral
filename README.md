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

Untuk mencoba dari HP di Wi-Fi yang sama, buka `http://IP-MAC:8080`. IP-nya bisa dilihat dengan `ipconfig getifaddr en0`. Lewat alamat itu pemain hanya bisa jadi tamu; untuk login Google dari HP, lihat [Login Google](#login-google).

### Memperbarui

```sh
git pull
make build
./bin/jendral migrate
./bin/jendral serve
```

Room tetap ada selama pembaruan: kode, tautan, nama, PIN, aturan, pemain, dan permainan yang sedang berjalan disimpan di tabel `room_states`, lalu diteruskan begitu server menyala lagi. Di layar pemain muncul "Server sedang diperbarui", kemudian tersambung sendiri, dan halamannya dimuat ulang kalau tampilannya berubah.

- Waktu giliran dan komputer menunggu sampai semua pemain kembali, paling lama 1 menit. Sesudah itu berlaku aturan biasa untuk pemain yang terputus.
- Kalau permainan lama tidak cocok lagi dengan versi baru, room kembali ke lobi dengan pemain yang sama. Naikkan `rules.SavedVersion` kalau perubahan mesin aturan membuat permainan lama tidak bisa diteruskan.
- Usulan kocok ulang dan tantangan duel yang belum dijawab tidak ikut disimpan.
- PIN disandikan dengan kunci dari `DB_PASSWORD`. Kalau sandi itu diganti, room yang ber-PIN mendapat PIN baru yang terlihat pembuatnya di lobi.
- Tabel `room_states` memuat kartu semua pemain di room yang masih terbuka, jadi jangan dibagikan. Isinya dihapus begitu room ditutup.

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

## Lawan Komputer

Satu tombol ramping di beranda, di atas **Main bersama teman**. Pilihannya baru muncul setelah tombolnya ditekan, supaya daftar room langsung terlihat. Pemain memilih tingkat, 1 sampai 3 lawan, dan 1 sampai 4 pack kartu, lalu langsung main dengan aturan bawaan. Hasilnya tidak masuk statistik. Untuk mengubah aturan lain, buat room privat dan isi kursinya dengan **Tambah komputer**.

| Tingkat | Cara main |
|---|---|
| Mudah | Sering mengeluarkan kartu sekenanya, kadang pass padahal bisa melawan, dan bisa lupa punya KARTU JENDRAL |
| Sedang (bawaan) | Menyusun kartu supaya cepat habis, dan menyimpan Joker |
| Sulit | Menghitung kartu yang sudah keluar, menebak sisa kartu lawan, lalu mencoba tiap langkah di puluhan tebakan sebelum memilih |

Tidak ada tingkat yang melihat kartu pemain: ketiganya hanya menerima hal yang juga terlihat dari kursinya sendiri (`View` di `internal/bot`), dan tesnya memeriksa itu.

Kemenangan satu pemain melawan tingkat lain, 1 pack, dari 20.000 permainan (sedang lawan mudah) atau 1.000 permainan (lainnya):

| | Berdua (seimbang 50%) | Berempat, lawannya setingkat semua (seimbang 25%) |
|---|---|---|
| Sedang lawan mudah | 82% | 57% |
| Sulit lawan sedang | 62% | 34% |
| Sedang lawan sulit | 45% | 20% |

Tombol Saran, komputer yang ditambahkan di room, dan komputer yang menggantikan pemain keluar selalu bermain sedang. Tingkat sulit memakai sekitar 70 milidetik prosesor per langkah; kalau semua prosesor server sedang terpakai, langkah itu dimainkan sedang.

## Room publik dan privat

| | Privat | Publik |
|---|---|---|
| Cara masuk | Tautan atau kode | Dari daftar di beranda; kode dan tautan juga bisa |
| PIN | Boleh dipasang | Boleh dipasang, dan daftar menampilkan gembok |
| Batas pemain | Mengikuti aturan, bisa diubah di lobi | Dipilih saat membuat, 2 sampai 6 |
| Pemain terputus di lobi | Kursinya disimpan | Kursinya dibuka lagi setelah 1 menit |
| Pemain yang dikeluarkan | Bisa masuk lagi lewat kode | Tidak bisa masuk lagi |

Berlaku untuk keduanya:

- Lobi menampilkan tautan room, dengan tombol untuk menyalin, mengirim ke WhatsApp, dan membagikan ke aplikasi lain. Yang membukanya langsung dibawa ke room setelah menyetujui ketentuan dan mengisi nama. Alamat di tautan mengikuti alamat yang sedang dibuka, jadi buat room dari domainnya, bukan dari `localhost`.
- Room bisa diberi nama, paling panjang 30 huruf, saat dibuat atau nanti di lobi oleh pembuatnya. Namanya tampil di lobi, daftar publik, dan pesan undangan, tapi tidak masuk ke tautan. Kalau dikosongkan, namanya "Room" ditambah nama pembuatnya.
- Di tengah permainan, siapa pun bisa mengusulkan **Kocok ulang**. Semua orang di meja harus setuju dalam 20 detik (`VoteTime`), termasuk yang kartunya sudah habis; yang terputus dan tidak menjawab berarti menolak, sedangkan komputer dan kursi yang ditinggal selalu setuju. Selama menunggu, giliran berhenti. Kalau disetujui, permainannya dicatat batal, jadi tidak ada yang menang, lalu kartu dibagi lagi. Kalau tidak, pengusulnya baru bisa mengusulkan lagi setelah 2 menit (`VoteCooldown`).
- **Skor** di sebelah nama pemain adalah jumlah kemenangannya (peringkat 1) di room itu sejak room dibuka. Skor tampil di meja, layar hasil, dan lobi, dan yang tertinggi diberi warna. Permainan yang dikocok ulang atau batal tidak dihitung. Pemain yang keluar lalu masuk lagi tetap memegang skornya, komputer yang menggantikannya tidak, dan kemenangan komputer pengganti itu tidak dihitung untuk siapa pun. Skor ikut tersimpan bersama room, dan terpisah dari papan juara. Pembuat room bisa menyembunyikannya di aturan (`show_score`); skornya tetap dihitung, jadi langsung benar saat ditampilkan lagi. Cara menghitungnya ada di `points` di `internal/room/score.go`.
- Kalau aturan room membolehkan (`draw_leftover`, bawaannya mati) dan ada kartu yang tidak dibagikan, pemain bisa **menarik satu kartu sisa** sebagai ganti mengeluarkan kartu. Server yang memilih kartunya; pemain lain hanya melihat jumlah kartu di tangan dan jumlah sisanya.
- **Menu** (Teras Pantai): Beranda, Room, Pemain, Juara, dan Cara main, di bawah layar HP dan di baris atas layar lebar (`web/src/Nav.tsx`). Setiap menu punya alamat sendiri, daftarnya di `PAGES` di `web/src/App.tsx`. Sekali tombol kembali selalu ke beranda.
- **Tema**: Teras Pantai (bawaan) dan Kain Merah. Pemain menggantinya di profil, dan di Teras Pantai juga di bagian **Tampilan** di beranda. Pilihannya tersimpan di perangkatnya. Kain Merah adalah tampilan lama, termasuk susunan berandanya (`web/src/Classic.tsx`) dan kepala mejanya; papan juara, teman, dan cara main terbuka sebagai lembar. Teras Pantai memakai menu utama. Di `web/src/styles.css`, bagian atas milik Kain Merah dan jangan diubah untuk Teras Pantai, yang punya bagian sendiri di bawahnya. Di beranda Teras Pantai, room tampil sebagai kartu bergambar meja dengan kursinya dan pemain aktif sebagai avatar berjajar; di mejanya, Kocok ulang, Suara, dan Cara main ada di tombol titik tiga. Gambar terasnya `web/src/suasana.webp`, dari banner, dengan langit yang disambung ke warna pasir.
- **Ikon dan pemasangan**: berkasnya di `web/public/ikon`, logo beranda di `web/src/tarsius.svg`. Di Android, kalau Chrome menawarkan pemasangan, beranda menampilkan **Pasang Jendral di layar utama** dengan tombol **Pasang** (`web/src/Install.tsx`). Setelah ditutup, pemberitahuannya diam 30 hari, tapi tombolnya tetap ada di menu **Cara main**. Service worker di `web/public/sw.js` tidak menyimpan apa pun, jadi update server langsung terpakai.
- **Room permanen** adalah Room Brenebon (kode `BREBO`), Room Goraka (kode `GORAK`), dan Room Panada (kode `ROPAN`). Ketiganya selalu ada di daftar room publik, di bawah room buatan pemain, juga saat kosong, memuat sampai 6 pemain dengan aturan bawaan, tanpa PIN, dan boleh ditonton. Room ini tidak punya pemilik, jadi aturannya tidak bisa diubah, komputer tidak bisa ditambah, dan tidak ada yang bisa dikeluarkan. Tiap pemain menekan **Siap**. Kalau minimal 2 orang duduk dan semuanya siap, permainan mulai setelah 5 detik. Yang belum menekan Siap selama 60 detik, sementara yang lain sudah menunggu, berpindah jadi penonton. Setelah permainan selesai, room kembali ke lobi paling lama 25 detik kemudian, supaya orang baru bisa duduk. Begitu orang terakhir pergi, skornya mulai dari awal. Room yang kosong tidak punya baris di database. Daftarnya di `internal/room/permanent.go`.
- **Room Panada** seperti room permanen lain, tapi selalu ada 2 atau 3 komputer yang duduk di sana, jadi satu orang sudah bisa main. Jumlah, nama, dan tingkatnya (sedang atau sulit) acak. Mereka menekan Siap sendiri, berpikir beberapa detik per langkah, dan sesekali mengirim emotikon. Namanya tidak ditandai satu per satu, karena itu ikon robot (`BotMark`, ditekan muncul "Ada bot di room ini.") harus selalu tampil di sebelah nama room di daftar, lobi, dan layar penonton (`computers` di kiriman server). Permainan tidak pernah mulai tanpa orang yang siap. Kalau room kosong dari orang dan penonton, penghuninya berganti setiap 20 sampai 60 menit. Kodenya di `internal/room/computer.go`.
- **Menonton** hanya untuk room publik, dan bawaannya boleh. Pembuatnya bisa mematikannya saat membuat room atau di aturan (`watchable`). Room privat dan Lawan Komputer tidak pernah bisa ditonton. Tombol **Tonton** muncul di daftar, juga saat room penuh atau sedang bermain, dan PIN tetap diminta. Penonton melihat kartu di meja, jumlah kartu, giliran, dan skor. Kartu yang dikeluarkan terbang seperti di meja pemain. Server tidak pernah mengirim isi tangan, kartu sisa, atau saran kepadanya, dan menolak semua perintah permainannya. Satu room memuat paling banyak 20 penonton, dan pemain melihat jumlahnya. Penonton tidak menahan room yang kosong, dan keluar sendiri kalau pilihannya dimatikan. Kodenya di `internal/room/watch.go`.
- **Meletakkan kartu** punya animasi di semua meja, baik Lawan Komputer, multipemain, maupun saat menonton. Kartu lawan terbang dari kursinya ke tengah meja dan namanya menyala sebentar, kartu sendiri terbang dari tempatnya di tangan. Kartu yang sudah ada di meja saat halaman dibuka atau tersambung lagi tidak diputar ulang. Kodenya `useLaid` di `web/src/Table.tsx`.
- **Emotikon** dibuka lewat tombol 😂 di atas meja: 5 yang populer dan 1 pilihan pemain sendiri, yang diingat browsernya. Emoji melayang di sisi kanan meja dengan nama pengirimnya, terlihat oleh semua pemain dan penonton; penonton tidak bisa mengirim. Server hanya menerima satu emoji, tanpa teks, dan meneruskan paling banyak 8 beruntun lalu 4 per detik untuk tiap pemain. Tidak ada yang disimpan. Kodenya di `internal/room/emote.go`.
- PIN berisi 3 sampai 10 angka, dipasang saat membuat room atau di lobi, dan bisa diganti atau dihapus di lobi. PIN diminta saat masuk lewat tautan, kode, maupun daftar. Yang masih punya kursi tidak ditanya lagi.
- PIN diperiksa server dan hanya terlihat oleh pembuat room. Tautan tidak memuatnya, PIN tidak dicatat ke log, dan di database hanya tersimpan dalam bentuk disandikan. Setelah 5 kali salah, pemain itu harus menunggu 5 menit; satu alamat IP dibatasi 20 kali salah untuk satu room.
- Jumlah pack kartu, 1 sampai 4, dipilih saat membuat room dan bisa diubah di lobi.
- Kalau pembuat room terputus lebih dari 30 detik saat tidak sedang bermain, haknya pindah ke pemain lain yang tersambung.
- Room tanpa pemain tersambung ditutup setelah 10 menit. Room publik lebih cepat, 1 menit, dan langsung hilang dari daftar.

Daftar publik di beranda memuat paling banyak 50 room, yang paling baru dibuat lebih dulu, lalu room permanen. **Lihat semua** di samping judulnya membuka halaman `/room-publik` yang memuat semuanya, 20 per halaman. Isinya hanya nama room, nama dan avatar pembuat, kode, jumlah pemain, jumlah pack, keadaan room, dan apakah memakai PIN. Room yang penuh atau sedang bermain tetap terlihat, tapi tidak bisa dimasuki.

## Papan juara, duel, dan teman

Papan juara ada di menu **Juara** (`/papan-juara`), teman di menu **Pemain** (`/teman`). Kalau login Google menyala, hanya pemain yang sudah masuk yang bisa ada di papan juara, berteman, dan berduel; tamu tetap bisa melihat papannya. Kalau login Google mati, semuanya terbuka untuk semua pemain.

**Papan juara** memuat 10 pemain dengan kemenangan terbanyak. Kalau jumlahnya sama, yang mainnya lebih sedikit di atas. Yang dihitung hanya pertandingan selesai dengan minimal dua orang, di room privat, room publik, maupun duel. Menang berarti peringkat 1, dan tetap dihitung walaupun semua orang keluar sebelum permainannya selesai. Menang lawan komputer saja tidak dihitung, termasuk di room privat. Migrasi `0005` menyusun ulang angka lama dengan cara yang sama.

**Pemain aktif** di beranda memuat pemain lain yang sedang online dan tidak sedang di room, urutannya acak dan berbeda setiap kali beranda dibuka, tapi orang selalu di atas komputer. Yang tampil 5, ditambah 5 setiap menekan **Muat lagi**, paling banyak 100. **Lihat semua** membuka halaman `/pemain-aktif` yang memuat semuanya dengan urutan yang sama, 20 per halaman. Kalau login Google menyala, yang muncul hanya pemain yang sudah masuk; tamu bisa melihat daftarnya dan diminta masuk saat mengajak duel.

Di daftar itu selalu ada 3 sampai 5 komputer dengan nama dan tingkat acak (sedang atau sulit), dan di atasnya tertulis "Sebagian pemain di daftar ini komputer." Mereka selalu menerima tantangan setelah 2 sampai 7 detik. Yang sudah mulai duel, atau sudah 20 sampai 60 menit di daftar, diganti nama lain. Di database mereka tercatat sebagai komputer, jadi hasilnya tidak masuk papan juara. Namanya dari `ComputerNames`, dan nama yang sudah dipakai pemain sungguhan dilewati. Kodenya di `internal/duel/computer.go`.

**Duel** bisa dikirim ke pemain aktif di beranda, pemain di papan juara, atau teman yang sedang online, yaitu yang gamenya terbuka dan tersambung.

- Yang ditantang punya 30 detik untuk menerima atau menolak. Kalau diterima, pertandingan berdua dengan aturan bawaan langsung mulai.
- Pemain yang sedang di dalam room tidak bisa ditantang.
- Seorang pemain hanya bisa mengirim satu tantangan sekaligus, tapi bisa menerima beberapa. Begitu ia mulai main, sisanya gugur.
- Kalau dua pemain saling menantang, duelnya langsung mulai.
- Tantangan batal kalau salah satu terputus. Setelah ditolak, batal, atau tidak dijawab, orang yang sama baru bisa ditantang lagi 30 detik kemudian.

**Teman** ditambah dari papan juara, lobi room, atau dengan kode enam huruf milik setiap pemain. Pertemanan baru jadi setelah dikonfirmasi pihak lain, dan kalau dua orang saling meminta, keduanya langsung berteman. Kode yang sama dipakai untuk membedakan pemain yang namanya sama.

Kemenangan dan pertemanan menempel ke baris di tabel `players`.

## Login Google

Lawan komputer dan semua room bisa dimainkan tanpa login. Login membuat nama, avatar, kemenangan, dan teman kembali di HP mana pun.

| Keadaan saat login | Yang terjadi |
|---|---|
| Akun baru, HP sudah punya tamu | Tamu itu menjadi pemain milik akun, lengkap dengan kemenangan dan temannya |
| Akun baru, HP masih kosong | Pemain memilih nama dulu |
| Akun sudah punya pemain, HP masih kosong | Langsung masuk ke pemain itu |
| Akun sudah punya pemain, HP punya tamu lain | Masuk ke pemain milik akun. Tamunya tidak digabung, dan muncul lagi setelah keluar |

Keluar dari akun hanya berlaku di HP itu. Kemenangan tamu tetap dihitung, tapi baru tampil di papan juara setelah ia login.

Yang disimpan server hanya nomor akun Google (`players.google_sub`). Email dipakai untuk menunjukkan akun mana yang sedang dipakai dan hanya tersimpan di browser pemain itu sendiri.

### Menyalakan

1. Buka https://console.cloud.google.com, buat project baru, lalu buka menu **Google Auth platform** dan tekan **Get started**.
2. Isi nama aplikasi dan email dukungan, pilih **External** di bagian Audience, isi email kontak, setujui kebijakannya, lalu tekan **Create**.
3. Buka **Clients**, tekan **Create client**, dan pilih **Web application**.
4. Di **Authorized redirect URIs**, tambahkan `http://localhost:8080/api/google/callback`. Kalau game sudah punya domain, tambahkan juga `https://DOMAIN/api/google/callback`. Bagian **Authorized JavaScript origins** boleh kosong.
5. Salin **Client ID** dan **Client secret** ke `.env`. Secret hanya ditampilkan sekali, saat client dibuat.

```sh
APP_URL=http://localhost:8080
GOOGLE_CLIENT_ID=...
GOOGLE_CLIENT_SECRET=...
```

6. Nyalakan ulang server. Barisnya di terminal: `login Google menyala`.
7. Pasang logo G resmi di tombolnya, langkahnya di [web/src/google/BACA.md](web/src/google/BACA.md).

Game hanya meminta alamat email, jadi akun Google mana pun bisa masuk walaupun status aplikasinya masih **Testing**. Sebelum dibuka untuk umum, pakai project terpisah untuk domainnya dan tekan **Publish app**. Google mewajibkan aplikasi yang sudah dibuka untuk umum punya halaman depan dan kebijakan privasi di domain milik sendiri.

### Di mana bisa dipakai

Google hanya menerima alamat HTTPS dengan nama domain. Pengecualiannya `localhost`.

| Dibuka dari | Login Google |
|---|---|
| `http://localhost:8080` di Mac | Bisa |
| `http://IP-MAC:8080` di HP | Tidak bisa, hanya sebagai tamu |
| HP Android lewat kabel USB | Bisa, setelah `adb reverse tcp:8080 tcp:8080` lalu buka `http://localhost:8080` di HP itu |
| Domain dengan HTTPS | Bisa di semua HP, dengan `APP_URL` berisi domain itu |
| Browser di dalam aplikasi lain, seperti Instagram | Ditolak Google. Pemain perlu membukanya di Chrome atau Safari |

Login hanya bisa dimulai dari `APP_URL`. Di alamat lain, tombolnya berganti menjadi tautan ke alamat yang benar.

## Pengenalan dan tutorial

Setelah menyetujui ketentuan, pemain melihat pengenalan singkat sekali. Tamu dari tautan undangan langsung dibawa ke room, dan melihatnya saat membuka beranda lain kali. Pengenalan dan tutorial bisa dilewati, dan dibuka lagi lewat **Cara main** selama tidak sedang bermain.

Tutorial memakai kartu yang sudah diatur di `internal/tutorial`. Setiap langkah diperiksa mesin aturan game dengan aturan bawaan yang sedang berlaku, dan pelajaran yang tidak cocok dengan aturan itu otomatis hilang. Tidak ada yang disimpan di database.

## Ketentuan penggunaan

Teksnya ada di `internal/terms/ketentuan.md` dan ditampilkan apa adanya sebelum game bisa dipakai. Versinya dihitung dari isinya, jadi mengubah berkas itu, membangun ulang, dan menjalankan server otomatis meminta persetujuan ulang dari semua pemain.

Persetujuan dicatat di tabel `players` (`terms_version`, `terms_accepted_at`). Server menolak pemain baru dan sambungan permainan yang belum menyetujui versi terbaru, jadi layarnya tidak bisa dilewati dari browser.

## Catatan IP

Ketentuan menyebut semua IP dicatat. IP pemain disimpan di tabel `player_ips` saat ia mendaftar dan setiap kali tersambung ke game, setelah menyetujui ketentuan. Satu baris berisi satu pemain dan satu alamat, dengan waktu pertama, waktu terakhir, dan berapa kali. IP tidak pernah dikirim ke browser pemain mana pun.

```sql
SELECT p.id, p.display_name, i.ip, i.first_seen, i.last_seen, i.times
FROM player_ips i JOIN players p ON p.id = i.player_id
ORDER BY i.last_seen DESC;
```

- Waktunya UTC.
- Tidak ada yang menghapus catatan ini secara otomatis.
- Di belakang reverse proxy, `TRUST_PROXY=true` wajib diisi. Tanpa itu yang tercatat hanya IP proxy-nya. Yang dibaca adalah alamat paling kanan di `X-Forwarded-For`, jadi kalau ada Cloudflare di depannya, proxy harus dibuat meneruskan IP asli pengunjung.

## Gambar kartu

Kartu J, Q, K dan bentuk jenis kartu memakai set karya Adrian Kennard yang berlisensi CC0, jadi bebas dipakai komersial. Joker digambar khusus untuk game ini. Sumber dan lisensinya dicatat di [web/src/kartu/SUMBER.md](web/src/kartu/SUMBER.md). Semua gambar ikut di dalam binary.

## Pengembangan

Jalankan server dan Vite di dua terminal:

```sh
go run ./cmd/jendral serve
cd web && npm install && npm run dev
```

Buka http://localhost:5173. Untuk mencoba login Google dari sana, isi `APP_URL=http://localhost:5173` dan daftarkan `http://localhost:5173/api/google/callback`. Perubahan frontend langsung terlihat, dan permintaan ke `/api` serta `/ws` diteruskan ke server Go.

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
| `internal/duel` | Siapa yang sedang online dan tantangan duel |
| `internal/google` | Login Google (OpenID Connect) |
| `internal/room` | Room publik dan privat, batas waktu, sambung ulang, main lagi |
| `internal/server` | HTTP dan WebSocket |
| `internal/store` | MySQL, migrasi, seed |
| `internal/terms` | Teks ketentuan penggunaan dan versinya |
| `internal/tutorial` | Pelajaran tutorial, diperiksa mesin aturan |
| `web` | Frontend, ditanam ke binary dari `web/dist` |

Server yang menentukan semuanya: mengacak dan membagi kartu, memeriksa langkah, dan mencatat hasil. Browser hanya menerima kartu miliknya sendiri dan kartu yang sudah dibuka di meja (`internal/room/view.go`). Tes `TestNoPayloadLeaksOtherHands` memeriksa setiap pesan sepanjang beberapa pertandingan.

Dek dikocok ulang di setiap pertandingan, dengan benih 256 bit dari sumber acak sistem operasi (`SecureShuffle` di `internal/room/manager.go`). Tes `TestSecureShuffleIsFair` mengocok 200.000 kali dan memastikan setiap kartu sama seringnya jatuh di setiap posisi.

Saat giliran tiba, layar menampilkan "Giliranmu!" sekali, lengkap dengan bunyi dan getar (getar tidak ada di iPhone), dan tombol Pass, kalau boleh dipakai, mulai berkedip setelah 5 detik tanpa memilih kartu. Kalau tab-nya sedang tidak dibuka, judul tab yang memanggil. Ini bukan notifikasi HP: tidak ada izin yang diminta, dan tidak muncul kalau browsernya ditutup.

Animasi kocok dan bagi di awal pertandingan (`web/src/Deal.tsx`) hanya pertunjukan: kartunya sudah terbagi di server dan terbang tertutup. Giliran pertama dan komputer menunggu sampai semua layar selesai atau dilewati, paling lama 7 detik (`DealLimit`).

## Yang perlu diketahui

- Kehilangan listrik atau server yang mati mendadak bisa memundurkan permainan paling banyak beberapa detik.
- Karena itu jalankan satu proses server saja untuk satu database.
- Pemain yang belum login adalah tamu. Identitasnya hanya tersimpan di browser, jadi menghapus data situs berarti mulai sebagai pemain baru.
- Untuk dipasang di internet, taruh di belakang reverse proxy dengan HTTPS yang meneruskan WebSocket serta header `Host` dan `X-Forwarded-For`, lalu isi `TRUST_PROXY=true` dan `APP_URL=https://DOMAIN`.
