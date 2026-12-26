# Tugas 1: Setup Proyek dan Server Pertama

> **Catatan:** `main.go` di dokumen ini adalah versi paling awal. Di tugas 2 port dipindah ke file `.env`, di tugas 3 `/health` ikut mengecek database, dan di tugas 9 pendaftaran route dipindah ke fungsi `newApp`. Struktur folder dari tugas ini tetap dipakai sampai akhir.

## Tujuan

- Proyek Go baru bernama `go-library-api`, lengkap dengan struktur folder untuk seluruh aplikasi.
- Server HTTP yang menjawab `GET /health` dengan `{"status":"ok"}`.

| Method | URL | Fungsi | Sukses |
|---|---|---|---|
| `GET` | `/health` | Mengecek apakah server hidup | `200` |

### Aplikasi yang akan kita bangun

REST API untuk perpustakaan kecil:

- **Buku**: admin menambah, mengubah, dan menghapus buku. Siapa saja bisa mencari buku.
- **User**: anggota mendaftar dan login.
- **Peminjaman**: anggota meminjam dan mengembalikan buku. Keterlambatan didenda otomatis.

### Peta tugas

| Tugas | Isi |
|---|---|
| **1** | Setup proyek dan server pertama (dokumen ini) |
| 2 | Konfigurasi dari file `.env` |
| 3 | Koneksi database SQLite |
| 4 | Migrasi database dan tabel `books` |
| 5 | Modul book (CRUD pertama) |
| 6 | Docker Compose dan pindah ke MySQL |
| 7 | Modul user, login JWT, dan hak akses admin |
| 8 | Modul loan (peminjaman dan pengembalian) |
| 9 | Test integrasi dengan MySQL sungguhan |

Tugas 3 sampai 5 memakai SQLite. Mulai tugas 6, proyek pindah ke MySQL, dan dokumen tugas 3 sampai 5 diberi catatan di bagian atasnya. Kerjakan berurutan, karena setiap tugas melanjutkan kode dari tugas sebelumnya.

---

## Prasyarat

### Go 1.27

Install dari [go.dev/dl](https://go.dev/dl/) (pilih file `.msi` untuk Windows). Setelah selesai, **buka jendela PowerShell baru**, lalu cek:

```powershell
go version
```

Hasilnya harus diawali `go version go1.27`, misalnya `go version go1.27.4 windows/amd64`.

### Git

```powershell
git --version
```

Kalau belum terpasang, install dari [git-scm.com](https://git-scm.com/download/win).

### Catatan: CGO mati di laptop ini

```powershell
go env CGO_ENABLED
```

Di laptop ini hasilnya `0`. Artinya Go tidak menemukan compiler C (`gcc`), jadi library yang butuh kode C tidak bisa dipakai. Ini **tidak masalah**: semua library di proyek ini ditulis murni dalam Go. Hal ini dibahas lagi di tugas 3 (saat memilih driver database) dan tugas 6 (`CGO_ENABLED=0` di `Dockerfile`).

---

## Konsep yang perlu dipahami dulu

### Module Go dan `go.mod`

Setiap proyek Go adalah sebuah **module**. File `go.mod` di root proyek berisi tiga hal:

```
module github.com/rafli024/go-library-api   ← nama module
go 1.27.4                                   ← versi Go
require github.com/gofiber/fiber/v3 v3.7.0  ← library yang dipakai
```

Nama module menjadi **awalan semua import** di dalam proyek. Contohnya, package di folder `internal/config` di-import dengan:

```go
import "github.com/rafli024/go-library-api/internal/config"
```

Nama module biasanya ditulis sama dengan alamat repository di GitHub. Repository-nya tidak harus sudah ada saat `go mod init`. Yang penting, nama ini tidak diganti-ganti, karena setiap import di proyek bergantung padanya.

File kedua, `go.sum`, berisi *checksum* setiap library. Go memakainya untuk memastikan library yang di-download tidak berubah. **`go.mod` dan `go.sum` sama-sama di-commit.**

### Struktur folder

```
go-library-api/
├── cmd/
│   └── api/
│       └── main.go          ← titik masuk aplikasi
├── internal/
│   ├── modules/
│   │   ├── book/            ← tugas 5
│   │   ├── user/            ← tugas 7
│   │   └── loan/            ← tugas 8
│   ├── shared/              ← tugas 7 (auth)
│   └── server/              ← cadangan, belum dipakai
├── migrations/              ← tugas 4
├── docs/                    ← dokumen tugas seperti ini
├── go.mod
└── go.sum
```

| Folder | Isi |
|---|---|
| `cmd/api` | `package main` dan fungsi `main`. Isinya hanya merakit bagian-bagian aplikasi lalu menyalakan server. Kalau nanti ada program kedua (misalnya alat bantu admin), ia mendapat folder sendiri di `cmd/` |
| `internal/` | Semua kode aplikasi. Go **melarang** module lain meng-import package di bawah folder bernama `internal`. Jadi kode kita bebas diubah tanpa takut merusak proyek orang lain |
| `internal/modules/` | Satu folder untuk setiap bagian bisnis: `book`, `user`, `loan` |
| `internal/shared/` | Kode yang dipakai lebih dari satu modul, misalnya pengecekan login di tugas 7 |
| `internal/server/` | Disiapkan untuk pengaturan server HTTP kalau `main.go` nanti terlalu panjang. Sampai tugas 9 folder ini belum dipakai |
| `migrations/` | File SQL pembuat tabel, dijalankan otomatis saat aplikasi start (tugas 4) |

Folder `internal/config` dan `internal/database` **belum** dibuat sekarang. Keduanya dibuat di tugas 2 dan 3, bersama file pertamanya.

### Modular monolith

Aplikasi ini adalah **modular monolith**:

- **Monolith**: satu aplikasi, satu proses, satu database. Mudah dijalankan dan mudah di-deploy.
- **Modular**: kodenya dibagi per modul (`book`, `user`, `loan`) dengan batas yang jelas. Setiap modul mengurus tabelnya sendiri, dan modul lain hanya boleh memakainya lewat "pintu resmi".

Aturan ini baru terasa di tugas 5 (modul pertama) dan tugas 8 (modul loan memakai modul book). Untuk sekarang, cukup tahu bahwa itulah alasan ada folder `internal/modules/`.

### `.gitkeep`: menyimpan folder kosong di Git

Git hanya mencatat **file**, bukan folder. Folder kosong tidak ikut ter-commit, jadi hilang saat repository di-clone. Karena itu kita taruh file kosong bernama `.gitkeep` di setiap folder yang masih kosong.

`.gitkeep` bukan fitur Git, hanya kebiasaan yang umum dipakai. Saat folder sudah berisi file sungguhan, `.gitkeep`-nya dihapus. Kamu akan melakukannya di tugas 4, 5, 7, dan 8.

### Fiber v3

[Fiber](https://gofiber.io/) adalah *web framework* untuk Go: ia menerima request HTTP, mencocokkannya dengan route, lalu memanggil fungsi kita (*handler*).

Di Fiber **v3**, handler berbentuk:

```go
func(c fiber.Ctx) error
```

> ⚠️ Banyak tutorial di internet masih memakai **Fiber v2**, yang menulis `c *fiber.Ctx` (dengan bintang) dan import `github.com/gofiber/fiber/v2`. Kode v2 tidak bisa dicampur dengan v3. Kalau mencontoh dari internet, pastikan import-nya berakhiran `/v3`.

### Endpoint `/health`

`/health` adalah endpoint kecil yang menjawab "aku masih hidup". Bukan untuk pengguna, tapi untuk alat lain: monitoring, Docker, atau *load balancer* di server. Kalau `/health` tidak menjawab, alat itu tahu aplikasinya bermasalah.

Di tugas 3, `/health` akan ikut mengecek database, dan menjawab `503` kalau database mati.

---

## Langkah

### 1. Buat folder proyek dan module

```powershell
mkdir go-library-api
cd go-library-api
git init
go mod init github.com/rafli024/go-library-api
```

Ganti `rafli024` dengan username GitHub-mu kalau berbeda. Kalau kamu menggantinya, ganti juga di **semua** import pada dokumen tugas berikutnya.

Mulai sekarang, **semua perintah dijalankan dari folder `go-library-api`** (root proyek).

### 2. Buat struktur folder

```powershell
New-Item -ItemType Directory -Force cmd/api, docs | Out-Null

$kosong = "internal/modules/book", "internal/modules/user", "internal/modules/loan", "internal/shared", "internal/server", "migrations"
foreach ($f in $kosong) {
    New-Item -ItemType Directory -Force $f | Out-Null
    New-Item -ItemType File "$f/.gitkeep" | Out-Null
}
```

- **`-Force`** di baris pertama membuat folder induk (`cmd`) sekalian, dan tidak error kalau foldernya sudah ada.
- **`| Out-Null`** hanya menyembunyikan daftar folder yang baru dibuat supaya terminal tidak penuh.
- Folder `cmd/api` dan `docs` tidak diberi `.gitkeep` karena sebentar lagi langsung diisi file.

### 3. Install Fiber

```powershell
go get github.com/gofiber/fiber/v3@v3.7.0
```

`@v3.7.0` mengunci versi yang sama dengan yang dipakai di seluruh dokumen. Kalau memakai versi terbaru, bisa saja ada perbedaan kecil dengan contoh di dokumen.

### 4. Buat `cmd/api/main.go`

```go
package main

import (
	"log"

	"github.com/gofiber/fiber/v3"
)

func main() {
	app := fiber.New()

	app.Get("/health", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	log.Fatal(app.Listen(":3000"))
}
```

Penjelasan:

- **`package main` + `func main()`**: Go memulai program dari fungsi `main` di package `main`. Hanya boleh ada satu di setiap program.
- **`fiber.New()`** membuat aplikasi Fiber kosong. Route ditambahkan setelahnya.
- **`app.Get("/health", ...)`** mendaftarkan handler untuk request `GET /health`.
- **`fiber.Map`** adalah singkatan dari `map[string]any`. **`c.JSON(...)`** mengubahnya menjadi JSON, lalu mengirimnya dengan header `Content-Type: application/json`. Kalau tidak diatur, status-nya `200`.
- **Handler mengembalikan `error`.** Kalau ada error, Fiber mengirim respons error ke client. Di tugas 5 kita akan mengatur sendiri isi respons error.
- **`app.Listen(":3000")`** menyalakan server di port 3000 dan **menunggu terus** di baris ini selama server hidup. Ia hanya selesai kalau gagal, misalnya port sudah dipakai program lain.
- **`log.Fatal(...)`** menulis error itu ke terminal lalu menghentikan program dengan kode keluar 1. Tanpa `log.Fatal`, error dari `Listen` akan diabaikan dan program berhenti tanpa penjelasan.

### 5. Rapikan `go.mod`

```powershell
go mod tidy
```

Setelah `go get`, Fiber masih bertanda `// indirect` karena belum ada kode yang memakainya. `go mod tidy` membaca semua import di proyek, lalu menjadikan Fiber dependency langsung:

```
require github.com/gofiber/fiber/v3 v3.7.0
```

Library lain yang dibutuhkan Fiber tetap bertanda `// indirect` di blok `require` kedua. Itu normal.

### 6. Rapikan dan cek kode

```powershell
gofmt -w .
go vet ./...
```

- **`gofmt -w .`** merapikan format semua file Go (indentasi pakai tab, spasi, urutan import). Format Go hanya satu versi, jadi semua kode Go di dunia terlihat sama.
- **`go vet ./...`** meng-compile semua package dan mencari kesalahan umum. Kalau tidak ada output, berarti bersih. `./...` artinya "folder ini dan semua subfoldernya".

> ⚠️ **Jangan pakai `go build ./...` di tugas ini.** Karena proyek baru berisi satu package `main`, perintah itu membuat file `api.exe` di root proyek, dan file itu bisa ikut ter-commit. Mulai tugas 2, saat package-nya lebih dari satu, `go build ./...` hanya mengecek tanpa membuat file.

---

## Cara mengecek

### Server menyala

```powershell
go run ./cmd/api
```

Terminal menampilkan logo Fiber, lalu:

```
INFO Server started on: 	http://127.0.0.1:3000 (bound on host 0.0.0.0 and port 3000)
INFO Total handlers: 		2
```

Biarkan terminal ini terbuka. Server berjalan selama terminal ini tidak dihentikan.

> Kalau muncul jendela **Windows Firewall**, pilih **Cancel**. Kita hanya mengakses server dari laptop ini sendiri (`localhost`), dan itu tetap bisa tanpa izin firewall.

### `/health` menjawab

Buka **terminal kedua**, lalu:

```powershell
curl.exe -i http://localhost:3000/health
```

Hasil yang diharapkan:

```
HTTP/1.1 200 OK
Date: ...
Content-Type: application/json; charset=utf-8
Content-Length: 15

{"status":"ok"}
```

Bisa juga dibuka di browser: `http://localhost:3000/health`.

> Tulis **`curl.exe`**, bukan `curl`. Di Windows PowerShell, `curl` adalah nama lain dari `Invoke-WebRequest`, yang cara pakai dan tampilannya berbeda. Semua dokumen tugas memakai `curl.exe`.

### Route yang tidak ada

```powershell
curl.exe -i http://localhost:3000/tidak-ada
```

Hasilnya `HTTP/1.1 404 Not Found` dengan isi `Not Found`. Fiber otomatis menjawab `404` untuk URL yang tidak didaftarkan.

### Menghentikan server

Kembali ke terminal pertama, tekan **Ctrl+C**.

---

## Error yang sering muncul

| Gejala / pesan error | Penyebab | Solusi |
|---|---|---|
| `go : The term 'go' is not recognized` | Go belum terpasang, atau PowerShell dibuka sebelum Go terpasang | Install Go, lalu buka jendela PowerShell baru |
| `go: go.mod file not found in current directory or any parent directory` | Perintah dijalankan di luar folder proyek | `cd` ke folder `go-library-api` |
| `no required module provides package github.com/gofiber/fiber/v3` | Langkah 3 belum dijalankan | `go get github.com/gofiber/fiber/v3@v3.7.0` |
| `c.JSON undefined (type *fiber.Ctx is pointer to interface, not interface)` | Mencontoh kode Fiber v2 | Tulis `c fiber.Ctx`, tanpa `*` |
| `bind: Only one usage of each socket address (protocol/network address/port) is normally permitted` | Port 3000 sudah dipakai, biasanya oleh `go run` lain yang masih jalan | Tekan Ctrl+C di terminal yang lama |
| `curl: (7) Failed to connect to localhost:3000 ... Could not connect to server` | Server belum jalan, atau sudah dihentikan | Jalankan `go run ./cmd/api` di terminal lain |
| `curl` menampilkan tabel `StatusCode`, `Content`, dan seterusnya | Yang terpanggil adalah `Invoke-WebRequest` | Pakai `curl.exe` |
| File `api.exe` muncul di root proyek | Menjalankan `go build ./...` saat proyek baru punya satu package | Hapus `api.exe`, lalu pakai `go vet ./...` untuk mengecek |

---

## Pertanyaan yang mungkin muncul

**"Kenapa memakai Fiber, padahal Go sudah punya `net/http`?"**

`net/http` bawaan Go sudah cukup untuk membuat server, dan sejak Go 1.22 router-nya juga bisa mencocokkan method dan parameter seperti `/books/{id}`. Fiber menambahkan hal-hal yang akan sering kita pakai: membaca body JSON ke struct, membaca query (`?page=2`), middleware per grup route, dan helper respons JSON. Kodenya jadi lebih pendek, dan kamu tetap belajar konsep yang sama: route, handler, middleware, dan status code.

**"Kenapa `Total handlers: 2`, padahal route-nya cuma satu?"**

Untuk setiap route `GET`, Fiber otomatis mendaftarkan route `HEAD` dengan path yang sama. `HEAD` sama seperti `GET` tapi tanpa isi respons, dan dipakai alat seperti monitoring untuk mengecek apakah URL hidup.

**"Kenapa folder-folder kosong dibuat sekarang?"**

Supaya kamu langsung melihat bentuk akhir aplikasinya, dan setiap dokumen tugas berikutnya bisa langsung menyebut "buat file di `internal/modules/book/`" tanpa harus menjelaskan lagi letak foldernya.

**"Kenapa port 3000?"**

Tidak ada alasan khusus, hanya port yang umum dipakai untuk development. Di tugas 2, port dipindah ke file `.env`, jadi bisa diganti tanpa mengubah kode.

---

## Checklist selesai

- [ ] `go version` menampilkan Go 1.27
- [ ] `go.mod` berisi `module github.com/rafli024/go-library-api` dan `require github.com/gofiber/fiber/v3 v3.7.0` tanpa `// indirect`
- [ ] Folder `cmd/api`, `internal/modules/{book,user,loan}`, `internal/shared`, `internal/server`, `migrations`, dan `docs` sudah ada, dan folder yang kosong berisi `.gitkeep`
- [ ] `gofmt -w .` dan `go vet ./...` bersih
- [ ] `curl.exe -i http://localhost:3000/health` menjawab `200` dan `{"status":"ok"}`
- [ ] URL yang tidak ada menjawab `404`
- [ ] Tidak ada `api.exe` di root proyek
- [ ] Commit: `git add .` lalu `git commit -m "feat: setup proyek dan endpoint health"`

Berikutnya, **tugas 2**: port dan pengaturan lain dibaca dari file `.env`, tidak lagi ditulis langsung di kode.
