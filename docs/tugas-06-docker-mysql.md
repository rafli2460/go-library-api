# Tugas 6: Docker Compose dan Pindah ke MySQL

## Tujuan

- Backend dan MySQL berjalan di dalam container lewat satu perintah: `docker compose up`.
- Database pindah dari SQLite ke MySQL 8.4, **tanpa perlu install MySQL di laptop**.
- Semua endpoint dari tugas 5 tetap bekerja sama persis.

> Urutan tugas berikutnya bergeser: **7** modul user + login, **8** modul loan.

### Apa yang sebenarnya didapat dari Docker?

Docker tidak otomatis membuat aplikasi "lebih aman". Yang kamu dapat:

- **Lingkungan yang sama untuk semua orang.** Versi Go dan MySQL ditulis di file, jadi di laptopmu, laptop rekan kerja, dan server hasilnya sama.
- **MySQL tanpa install.** MySQL hidup di dalam container. Hapus container-nya, laptopmu bersih lagi.
- **Isolasi.** Backend dan MySQL punya jaringan sendiri. Di konfigurasi ini, port keduanya juga hanya dibuka untuk laptopmu sendiri (`127.0.0.1`), tidak untuk jaringan Wi-Fi.

Beberapa pengaturan keamanan memang sengaja ditambahkan (dijelaskan di bawah), tapi itu karena kita menulisnya, bukan karena Docker.

---

## Prasyarat: Kiri

Proyek ini dijalankan dengan **Kiri**, engine Docker yang berjalan di WSL 2. Perintah `docker` dan `docker compose` dipakai seperti biasa.

Nyalakan Kiri, lalu cek di PowerShell:

```powershell
docker version
docker compose version
```

Kalau `docker version` menampilkan bagian `Server: Kiri` dan `docker compose version` menampilkan versi, lanjut.

---

## Konsep yang perlu dipahami dulu

### Image, container, volume

| Istilah | Analogi | Di proyek ini |
|---|---|---|
| **Image** | Cetakan / resep | `mysql:8.4`, dan image backend yang dibuat dari `Dockerfile` |
| **Container** | Kue hasil cetakan, yang sedang berjalan | Container `mysql` dan `backend` |
| **Volume** | Lemari penyimpanan di luar container | `mysql-data`, tempat data MySQL disimpan |

Container boleh dihapus dan dibuat ulang kapan saja. **Data tidak hilang** karena disimpan di volume, bukan di dalam container.

### Gambaran arsitektur

```
laptop kamu
│
│  http://localhost:8080        127.0.0.1:3306 (untuk DB client / go run)
│        │                             │
└────────┼─────────────────────────────┼──────────
         ▼                             ▼
   ┌───────────┐   DB_HOST=mysql  ┌──────────┐
   │  backend  │ ───────────────▶│   mysql   │──▶ volume mysql-data
   └───────────┘   port 3306      └──────────┘
        jaringan internal docker compose
```

Di dalam jaringan compose, container saling memanggil pakai **nama service**. Karena itu backend di container memakai `DB_HOST=mysql`, bukan `localhost`. Di dalam container, `localhost` berarti container itu sendiri.

---

## Apa saja yang berubah

### File baru

| File | Isi |
|---|---|
| `Dockerfile` | Resep membuat image backend |
| `compose.yaml` | Daftar container (mysql + backend) dan cara menyambungkannya |
| `.dockerignore` | File yang **tidak boleh** ikut masuk ke image, terutama `.env` |
| `.env.example` | Contoh isi `.env` tanpa rahasia. File ini yang di-commit |

### File yang diubah karena pindah ke MySQL

| File | Perubahan |
|---|---|
| `internal/config/config.go` | `DBPath` diganti `DBHost`, `DBPort`, `DBUser`, `DBPassword`, `DBName` |
| `internal/database/sqlite.go` | **Dihapus**, diganti `mysql.go` |
| `internal/database/migrate.go` | Catatan versi pindah dari `PRAGMA user_version` ke tabel `schema_migrations` |
| `migrations/001_create_books.sql` | Tipe kolom disesuaikan dengan MySQL |
| `internal/modules/book/repository.go` | Tanpa `RETURNING`, dan kode error MySQL |
| `internal/modules/book/service.go` | Validasi panjang maksimal judul, penulis, dan ISBN |
| `cmd/api/main.go` | `database.Open(cfg.DBPath)` menjadi `database.Open(cfg)` |
| `.env` | Berisi variabel MySQL dan password acak untuk laptopmu |

---

## Penjelasan file Docker

### `Dockerfile`

```dockerfile
# Tahap 1: compile aplikasi di image yang berisi Go.
FROM golang:1.27 AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api

# Tahap 2: image akhir hanya berisi binary.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
```

- **Dua tahap (*multi-stage build*).** Tahap 1 berisi Go dan semua alatnya, ukurannya ratusan MB. Tahap 2 hanya mengambil satu file hasil compile. Image akhir jadi kecil.
- **Kenapa `go.mod` di-copy duluan?** Docker menyimpan hasil tiap langkah (*cache*). Selama `go.mod` dan `go.sum` tidak berubah, langkah `go mod download` dilewati. Mengubah kode `.go` tidak membuat dependency di-download ulang.
- **`CGO_ENABLED=0`** menghasilkan binary yang berdiri sendiri, tanpa butuh library C. Itu syarat untuk image `static`.
- **`distroless ... :nonroot`** adalah image tanpa shell dan tanpa package manager, dan aplikasi berjalan sebagai user biasa (bukan root). Kalau suatu hari ada celah di aplikasi, penyerang tidak punya banyak alat di dalam container.
- **Migrasi ikut masuk ke binary.** Ingat `//go:embed *.sql` di tugas 4? Karena itu image akhir tidak perlu folder `migrations/`.

### `.dockerignore`

```
.env
*.db
*.exe
.git
docs
```

Perintah `COPY . .` menyalin seluruh folder proyek ke dalam image. Tanpa `.dockerignore`, file `.env` beserta password-nya akan ikut tersimpan di image, dan siapa pun yang punya image itu bisa membacanya. Password diberikan saat container berjalan lewat `compose.yaml`, bukan dimasukkan ke image.

### `compose.yaml`

Bagian-bagian penting:

- **`${DB_USER}` dan sejenisnya** dibaca otomatis oleh compose dari file `.env` di folder yang sama.
- **`${DB_PASSWORD:?isi DB_PASSWORD di file .env}`** artinya: kalau variabel kosong, compose **menolak jalan** dan menampilkan pesan itu. Lebih baik gagal di awal daripada MySQL dibuat tanpa password.
- **`MYSQL_DATABASE`, `MYSQL_USER`, `MYSQL_PASSWORD`** membuat database `library` dan user `library` secara otomatis. Backend memakai user ini, **bukan root**. User ini hanya punya akses ke database `library`.
- **`"127.0.0.1:3306:3306"`** artinya port hanya dibuka untuk laptopmu. Kalau ditulis `"3306:3306"`, MySQL bisa diakses siapa pun di jaringan Wi-Fi yang sama.
- **`healthcheck` + `depends_on: condition: service_healthy`**: backend baru dijalankan setelah MySQL benar-benar siap. Tanpa ini, backend bisa start duluan, gagal konek, lalu berhenti.
- **`-h 127.0.0.1` di healthcheck.** Saat pertama kali dibuat, MySQL menjalankan server sementara tanpa jaringan untuk menyiapkan user dan database. Dengan mengecek lewat TCP, MySQL baru dianggap sehat setelah server yang sebenarnya hidup.

> ⚠️ **Variabel `MYSQL_*` hanya dipakai saat volume masih kosong**, yaitu saat `docker compose up` yang pertama. Kalau setelah itu kamu mengganti `DB_PASSWORD` di `.env`, password di MySQL **tidak ikut berubah**, dan backend akan gagal login. Di laptop sendiri, cara termudah: `docker compose down -v` (menghapus volume **beserta semua datanya**), lalu `docker compose up --build` lagi.

---

## Penjelasan perubahan kode: SQLite vs MySQL

| Hal | SQLite (tugas 3–5) | MySQL (sekarang) |
|---|---|---|
| Driver | `modernc.org/sqlite` | `github.com/go-sql-driver/mysql` |
| Lokasi database | File `library.db` | Server di `DB_HOST:DB_PORT` + user/password |
| Catatan versi migrasi | `PRAGMA user_version` | Tabel `schema_migrations` |
| `CREATE TABLE` dalam transaksi | Bisa dibatalkan | **Tidak bisa**, langsung permanen |
| Ambil data setelah `INSERT`/`UPDATE` | `RETURNING *` | **Tidak ada**, harus `SELECT` lagi |
| Kolom teks + `UNIQUE` | `TEXT` | `VARCHAR(n)`, wajib ada panjang maksimal |
| Error nilai dobel | Kode `2067` | Kode `1062` |

### `internal/database/mysql.go`

```go
dsn := mysql.NewConfig()
dsn.User = cfg.DBUser
dsn.Passwd = cfg.DBPassword
dsn.Net = "tcp"
dsn.Addr = net.JoinHostPort(cfg.DBHost, cfg.DBPort)
dsn.DBName = cfg.DBName
dsn.ParseTime = true

db, err := sqlex.Connect("mysql", dsn.FormatDSN())
```

- **Kenapa tidak menyusun DSN sendiri dengan `+`?** Format DSN MySQL adalah `user:password@tcp(host:port)/db`. Kalau password berisi `@` atau `/`, string buatan sendiri akan rusak. `mysql.Config` dan `FormatDSN()` menangani hal itu.
- **`ParseTime = true` wajib.** Tanpa ini, kolom `DATETIME` dikirim sebagai teks, dan scan ke `time.Time` akan gagal.
- **`SetConnMaxLifetime(3 * time.Minute)`** disarankan oleh dokumentasi driver. MySQL memutus koneksi yang terlalu lama diam. Dengan pengaturan ini, Go menutup koneksi lama duluan sebelum MySQL memutusnya.
- **`DBPassword` sengaja tanpa nilai default** di `config.go`. Password tidak boleh tertulis di kode.

### `internal/database/migrate.go`

Dua perubahan:

**1. Versi dicatat di tabel `schema_migrations`.** `PRAGMA user_version` hanya ada di SQLite. Saat start, runner membuat tabel ini kalau belum ada, lalu mengambil versi terbesar:

```go
err = db.Get(&current, "SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1")
if err != nil && !errors.Is(err, sql.ErrNoRows) { // belum ada baris = versi 0
	return err
}
```

**2. Transaksi dihapus, dan aturannya menjadi: satu file migrasi = satu perintah SQL.** Di MySQL, `CREATE`, `ALTER`, dan `DROP TABLE` langsung tersimpan permanen walaupun dijalankan di dalam transaksi. Jadi jaminan "semua sukses atau semua batal" dari tugas 4 **tidak berlaku lagi**. Kabar baiknya, satu perintah `CREATE TABLE` di MySQL 8 tetap utuh: sukses semua atau gagal semua. Dengan satu perintah per file, setiap file migrasi tetap aman.

Driver MySQL juga menolak beberapa perintah sekaligus dalam satu `Exec`. Kalau nanti butuh index, tulis di dalam `CREATE TABLE`:

```sql
CREATE TABLE contoh (
    id    BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title VARCHAR(255) NOT NULL,
    INDEX idx_contoh_title (title)
);
```

Atau buat file migrasi baru khusus untuk `CREATE INDEX`.

> **Aturan emas tetap berlaku:** jangan edit file migrasi yang sudah jalan. File `001` boleh diubah di tugas ini karena database MySQL-nya baru dan masih kosong.

### `migrations/001_create_books.sql`

```sql
CREATE TABLE books (
    id         BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title      VARCHAR(255) NOT NULL,
    author     VARCHAR(255) NOT NULL,
    isbn       VARCHAR(20)  NOT NULL UNIQUE,
    stock      INT          NOT NULL DEFAULT 0 CHECK (stock >= 0),
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

- **`AUTO_INCREMENT`** adalah versi MySQL dari id otomatis.
- **`VARCHAR(255)` dan `VARCHAR(20)`.** MySQL tidak bisa memasang `UNIQUE` pada kolom `TEXT` tanpa batas panjang. ISBN-13 lengkap dengan tanda `-` panjangnya 17 karakter, jadi 20 sudah cukup.
- **`CHECK (stock >= 0)`** tetap menjadi jaring pengaman. MySQL baru benar-benar menjalankan `CHECK` sejak versi 8.0.16, dan kita memakai 8.4.

### `internal/modules/book/repository.go`

MySQL tidak punya `RETURNING`, jadi `create` dan `update` sekarang dua langkah:

```go
// create: INSERT, lalu ambil lagi pakai id yang baru dibuat
res, err := r.db.ExecContext(ctx, "INSERT INTO books (...) VALUES (?, ?, ?, ?)", ...)
id, err := res.LastInsertId()
return r.getByID(ctx, id)

// update: UPDATE, lalu ambil lagi. Kalau id tidak ada, getByID mengembalikan ErrNotFound.
_, err := r.db.ExecContext(ctx, "UPDATE books SET ... WHERE id = ?", ...)
return r.getByID(ctx, id)
```

Kenapa `update` tidak memakai `RowsAffected` untuk mendeteksi id yang tidak ada? Di MySQL, `RowsAffected` bernilai `0` juga ketika barisnya ada tapi datanya **sama persis** dengan sebelumnya. Kalau memakai `RowsAffected`, `PUT` dengan data yang tidak berubah akan salah dijawab `404`. Mengecek lewat `getByID` tidak punya masalah ini.

Penerjemahan error ISBN dobel sekarang memakai kode error MySQL:

```go
var mysqlErr *mysql.MySQLError
if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 { // 1062 = ER_DUP_ENTRY
	return ErrDuplicateISBN
}
```

Perhatikan: service dan handler **tidak berubah sama sekali** karena pindah database. Hanya repository yang tahu soal SQLite atau MySQL. Ini manfaat nyata dari `translateError` di tugas 5.

### `internal/modules/book/service.go`

Validasi baru:

```go
case utf8.RuneCountInString(in.Title) > 255, utf8.RuneCountInString(in.Author) > 255:
	return in, fmt.Errorf("%w: judul dan penulis maksimal 255 karakter", ErrInvalidInput)
case utf8.RuneCountInString(in.ISBN) > 20:
	return in, fmt.Errorf("%w: ISBN maksimal 20 karakter", ErrInvalidInput)
```

Di SQLite, `TEXT` tidak punya batas panjang. Di MySQL, teks yang lebih panjang dari `VARCHAR(255)` ditolak database dan berakhir sebagai `500`. Dengan validasi ini, client mendapat `400` dengan pesan yang jelas.

`utf8.RuneCountInString` menghitung **karakter**, bukan byte. `VARCHAR(255)` juga menghitung karakter, sehingga judul berhuruf Jepang (3 byte per huruf) tetap boleh sampai 255 huruf. `len()` menghitung byte, jadi hasilnya akan salah.

---

## Cara menjalankan

Ada dua cara. Pilih salah satu, jangan dua-duanya sekaligus, karena keduanya memakai port `8080`.

### Cara A: semua di Docker

```powershell
docker compose up --build
```

- Start pertama butuh beberapa menit: download image, compile backend, dan inisialisasi MySQL.
- Tunggu sampai muncul log `migrasi 001_create_books.sql selesai` lalu banner Fiber.
- Hentikan dengan **Ctrl+C**.
- Setelah mengubah kode Go, jalankan lagi dengan `--build` supaya image backend dibuat ulang.

### Cara B: MySQL di Docker, backend dengan `go run`

Cara ini lebih cepat saat sedang menulis kode, karena tidak perlu build image tiap ada perubahan.

```powershell
docker compose up -d mysql   # -d: jalan di background
go run ./cmd/api             # memakai DB_HOST=127.0.0.1 dari .env
```

Tunggu sekitar 30 detik setelah `docker compose up -d mysql` pada start pertama. Cek status MySQL dengan `docker compose ps`, dan pastikan kolom STATUS berisi `(healthy)`.

### Perintah yang sering dipakai

| Perintah | Fungsi |
|---|---|
| `docker compose ps` | Lihat container yang berjalan dan status health-nya |
| `docker compose logs -f backend` | Lihat log backend secara langsung (Ctrl+C untuk keluar) |
| `docker compose down` | Hentikan dan hapus container. **Data aman** di volume |
| `docker compose down -v` | Hapus container **dan volume**. ⚠️ **Semua data buku hilang** |
| `docker compose exec mysql mysql -u library -p library` | Masuk ke console MySQL (masukkan `DB_PASSWORD` dari `.env`) |

---

## Cara mengecek

1. `curl.exe http://localhost:8080/health` mengembalikan `{"status":"ok"}`.
2. Jalankan ke-16 skenario uji di `docs/tugas-05-modul-book.md`. Hasilnya harus sama, ditambah dua skenario baru:

| # | Perintah | Status | Isi respons |
|---|---|---|---|
| 17 | `POST` dengan judul lebih dari 255 karakter | `400` | `judul dan penulis maksimal 255 karakter` |
| 18 | `POST` dengan `"isbn":"123456789012345678901"` (21 karakter) | `400` | `ISBN maksimal 20 karakter` |

3. **Data harus tetap ada setelah restart.** Tambah satu buku, `docker compose down`, `docker compose up`, lalu `GET /books`. Bukunya masih ada, dan log migrasi **tidak** muncul lagi.

---

## Error yang sering muncul

| Gejala / pesan error | Penyebab | Solusi |
|---|---|---|
| `docker : The term 'docker' is not recognized` | Kiri belum terpasang, atau PowerShell dibuka sebelum Kiri terpasang | Pasang Kiri, lalu buka jendela PowerShell baru |
| `failed to connect to the docker API at npipe:////./pipe/kiri` | Engine Kiri belum menyala | Buka Kiri atau jalankan `kiri start` |
| Pesan compose berisi `isi DB_PASSWORD di file .env` | `.env` tidak ada atau variabelnya kosong | Salin `.env.example` menjadi `.env`, isi password |
| `Error 1045 (28000): Access denied for user 'library'` | Password di `.env` diganti setelah volume MySQL dibuat | Kembalikan password lama, atau `docker compose down -v` (data hilang) |
| `dial tcp 127.0.0.1:3306: connectex: No connection could be made...` saat `go run` | Container MySQL belum jalan atau belum selesai inisialisasi | `docker compose up -d mysql`, tunggu sampai `(healthy)` |
| `ports are not available` / `address already in use` | Port 8080 atau 3306 sudah dipakai program lain (misalnya `go run` yang masih jalan) | Hentikan program itu, atau ganti `PORT`/`DB_PORT` di `.env` |
| `migrasi 00X_....sql gagal: Error 1064 (42000)` | Ada lebih dari satu perintah SQL dalam satu file migrasi | Pecah menjadi beberapa file, satu perintah per file |
| `migrasi ... sudah jalan tapi gagal dicatat` lalu `table ... already exists` di start berikutnya | Perintahnya sukses, tapi pencatatan ke `schema_migrations` gagal | Di laptop sendiri: `docker compose down -v`, lalu start ulang |
| Perubahan kode Go tidak terlihat saat memakai Cara A | Image backend belum dibuat ulang | `docker compose up --build` |

---

## Checklist selesai

- [ ] Kiri menyala, `docker compose version` menampilkan versi
- [ ] `go build ./...` dan `go vet ./...` tidak ada error
- [ ] `docker compose up --build` berhasil, dan `/health` mengembalikan `ok`
- [ ] Ke-18 skenario uji memberi status yang sesuai
- [ ] Data buku masih ada setelah `docker compose down` lalu `up` lagi
- [ ] Sudah mencoba Cara B (`docker compose up -d mysql` + `go run ./cmd/api`)
- [ ] File `library.db` lama dihapus (sudah tidak dipakai)
- [ ] `.env` **tidak** ikut ter-commit, `.env.example` ikut ter-commit
- [ ] Commit: `git commit -m "feat: docker compose dan pindah ke mysql"`

Berikutnya, **tugas 7**: modul user, yaitu register, login dengan JWT, dan pembatasan supaya hanya admin yang bisa mengubah data buku.
