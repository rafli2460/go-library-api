# Tugas 3: Koneksi Database SQLite

> **Catatan:** sejak tugas 6, proyek ini memakai **MySQL**, bukan SQLite. `sqlite.go` sudah diganti `mysql.go`. Konsep di dokumen ini (driver, DSN, connection pool) tetap berlaku. Lihat `docs/tugas-06-docker-mysql.md` untuk versi MySQL-nya.

## Tujuan

Aplikasi bisa terhubung ke database SQLite saat start, dan endpoint `/health` ikut mengecek apakah database masih bisa diakses.

Di tugas ini **belum ada tabel**. Kita hanya memastikan "kabel" ke database sudah tersambung. Tabel pertama dibuat di tugas 4 (modul book).

---

## Konsep yang perlu dipahami dulu

### SQLite

SQLite adalah database yang isinya disimpan dalam **satu file** (di proyek ini `library.db`). Tidak perlu install atau menjalankan server database seperti Postgres/MySQL. Kode Go kita langsung membaca dan menulis file itu.

### `database/sql`, driver, dan `sqlex`

Ada tiga lapisan yang bekerja sama:

| Lapisan | Peran |
|---|---|
| `database/sql` | Bawaan Go. Menyediakan cara standar untuk bicara dengan database apa pun: `Query`, `Exec`, `Ping`, transaksi. |
| Driver `modernc.org/sqlite` | Penerjemah dari `database/sql` ke SQLite. Ditulis murni dalam Go, jadi tidak butuh `gcc`/CGO (di laptop ini CGO mati). |
| `github.com/go-sqlex/sqlex` | Tambahan di atas `database/sql`. Bisa langsung mengisi hasil query ke struct (`db.Get`, `db.Select`). Akan sangat terasa manfaatnya mulai tugas 4. |

### Kenapa import driver pakai `_`?

```go
_ "modernc.org/sqlite"
```

Kita tidak memanggil fungsi apa pun dari package driver secara langsung. Kita hanya butuh package itu **dijalankan** sekali saat program start, karena di dalamnya ada fungsi `init()` yang mendaftarkan driver bernama `"sqlite"` ke `database/sql`. Tanda `_` artinya: "import package ini untuk efek sampingnya saja". Tanpa baris ini, Go akan error `unknown driver "sqlite"`.

### DSN (Data Source Name)

DSN adalah "alamat" database dalam bentuk string. Untuk SQLite isinya path file plus opsi:

```
file:library.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)
```

| Bagian | Arti |
|---|---|
| `file:library.db` | Lokasi file. Kalau belum ada, dibuat otomatis. |
| `_pragma=foreign_keys(1)` | Menyalakan foreign key. **Di SQLite foreign key MATI secara default.** Tanpa ini, nanti kamu bisa membuat data peminjaman untuk buku yang tidak ada, dan database diam saja. |
| `_pragma=busy_timeout(5000)` | Kalau database sedang dipakai menulis oleh proses lain, tunggu sampai 5000 ms dulu sebelum menyerah. Tanpa ini, langsung error `database is locked`. |

### Connection pool: kenapa pragma ditaruh di DSN?

`*sqlex.DB` yang kita dapat **bukan satu koneksi**. Isinya kumpulan koneksi (pool) yang dibuka dan ditutup otomatis oleh Go sesuai kebutuhan.

Pragma SQLite berlaku **per koneksi**. Kalau kamu menjalankan `db.Exec("PRAGMA foreign_keys = ON")` sekali, hanya satu koneksi di pool yang terpengaruh, dan koneksi lain tetap mati foreign key-nya. Dengan menaruh pragma di DSN, driver otomatis menjalankannya setiap kali membuka koneksi baru.

Akibat lain dari pool: **buka database sekali saat aplikasi start, lalu pakai bersama.** Jangan membuka database baru di setiap request.

---

## Langkah

### 1. Install library

Jalankan dari root proyek:

```powershell
go get github.com/go-sqlex/sqlex@v1.5.5 modernc.org/sqlite
```

### 2. Buat `internal/database/sqlite.go`

```go
package database

import (
	"github.com/go-sqlex/sqlex"
	_ "modernc.org/sqlite" // mendaftarkan driver bernama "sqlite"
)

// Open membuka file SQLite di path; file dibuat otomatis kalau belum ada.
func Open(path string) (*sqlex.DB, error) {
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	return sqlex.Connect("sqlite", dsn)
}
```

Penjelasan:

- `sqlex.Connect` melakukan dua hal: membuat pool koneksi, lalu langsung **ping** ke database. Jadi kalau path-nya salah, error muncul di sini saat start, bukan nanti saat request pertama datang.
- Nama driver harus `"sqlite"` (nama dari modernc). `"sqlite3"` adalah nama driver lain (`mattn/go-sqlite3`) yang tidak kita pakai.
- Fungsi ini mengembalikan `error` dan **tidak** memanggil `log.Fatal` sendiri. Package selain `main` sebaiknya melaporkan error ke pemanggilnya, dan `main` yang memutuskan apakah aplikasi harus berhenti.

### 3. Hubungkan di `cmd/api/main.go`

Bagian yang baru ditandai `// BARU`:

```go
package main

import (
	"errors"
	"io/fs"
	"log"

	"github.com/gofiber/fiber/v3"
	"github.com/joho/godotenv"
	"github.com/rafli024/go-library-api/internal/config"
	"github.com/rafli024/go-library-api/internal/database" // BARU
)

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatal("Gagal membaca .env ", err)
	}

	cfg := config.Load()

	// BARU: buka database sekali saat start. Kalau gagal, aplikasi tidak ada gunanya jalan.
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		log.Fatal("Gagal membuka database: ", err)
	}

	app := fiber.New()

	app.Get("/health", func(c fiber.Ctx) error {
		// BARU: cek database masih bisa diakses
		if err := db.Ping(); err != nil {
			log.Println("health: ping database gagal:", err)
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "db down"})
		}
		return c.JSON(fiber.Map{"status": "ok"})
	})

	log.Fatal(app.Listen(":" + cfg.Port))
}
```

Penjelasan:

- **Kenapa handler `/health` bisa memakai `db`?** Fungsi handler ditulis di dalam `main`, jadi ia bisa "menangkap" variabel `db` dari luar (disebut *closure*). Di tugas 4 kita akan memberikan `db` ke modul lewat parameter, bukan lewat closure.
- **Kenapa status `503`?** `503 Service Unavailable` adalah kode HTTP standar untuk "server hidup tapi belum bisa melayani". Tools monitoring di tempat kerja biasanya membaca kode status ini, bukan isi JSON-nya.
- **Kenapa error asli ditulis ke log, tidak dikirim ke client?** Pesan error database bisa berisi detail internal (path file, nama tabel). Client cukup tahu "db down". Detailnya untuk developer, dan tempatnya di log.

### 4. Rapikan `go.mod`

```powershell
go mod tidy
```

Setelah ini `sqlex` dan `modernc.org/sqlite` tercatat sebagai dependency langsung, tanpa tanda `// indirect`.

---

## Cara mengecek

### Jalur normal

```powershell
go run ./cmd/api
```

1. File `library.db` muncul di root proyek.
2. Di terminal lain: `curl.exe http://localhost:8080/health` (port sesuai `.env`) mengembalikan `{"status":"ok"}`.

### Jalur gagal (penting juga dicoba)

Pastikan aplikasi benar-benar berhenti kalau database tidak bisa dibuka:

```powershell
$env:DB_PATH="folder-tidak-ada/library.db"; go run ./cmd/api
```

Harus berhenti dengan pesan:

```
Gagal membuka database: unable to open database file (14)
```

Lalu hapus lagi env var-nya (ingat urutan prioritas: env var asli mengalahkan `.env`):

```powershell
Remove-Item Env:DB_PATH
```

---

## Error yang sering muncul

| Pesan error | Penyebab | Solusi |
|---|---|---|
| `sql: unknown driver "sqlite" (forgotten import?)` | Lupa `_ "modernc.org/sqlite"` | Tambahkan blank import di `sqlite.go` |
| `sql: unknown driver "sqlite3" (forgotten import?)` | Salah nama driver | Pakai `"sqlite"`, bukan `"sqlite3"` |
| `unable to open database file (14)` | Folder di `DB_PATH` tidak ada | Perbaiki path, atau buat foldernya dulu |
| `library.db` muncul di folder yang salah | `go run` dijalankan dari folder lain | Selalu jalankan dari root proyek |
| `database is locked` | Program lain sedang menulis ke file yang sama, misalnya DB Browser for SQLite dengan perubahan yang belum di-*Write Changes* | Simpan atau batalkan perubahan di program itu, lalu tutup |

---

## Pertanyaan yang mungkin muncul

**"Di tutorial lain selalu ada `defer db.Close()`. Kenapa di sini tidak ada?"**

`defer` hanya jalan kalau fungsi selesai secara normal. Di `main` kita, program hanya berhenti lewat dua cara:

- `log.Fatal(...)`: memanggil `os.Exit`, yang **melewati semua `defer`**.
- Ctrl+C: proses dihentikan langsung, dan `defer` juga tidak jalan.

Jadi `defer db.Close()` di sini tidak akan pernah dieksekusi. Menulisnya hanya memberi rasa aman palsu. Untuk SQLite ini aman: setiap transaksi yang sudah selesai sudah tertulis ke file, dan transaksi yang terpotong di tengah otomatis dibatalkan saat database dibuka lagi. Cara yang benar (*graceful shutdown*: tangkap Ctrl+C, hentikan server, lalu tutup database) akan kita tambahkan nanti setelah modul-modul jalan.

**"Bagaimana cara melihat isi `library.db`?"**

Opsional, tapi membantu: install [DB Browser for SQLite](https://sqlitebrowser.org/) atau extension SQLite viewer di editor. Saat ini isinya masih kosong karena belum ada tabel.

---

## Checklist selesai

- [ ] `internal/database/sqlite.go` berisi fungsi `Open`
- [ ] `main.go` membuka database sebelum `fiber.New()` dan berhenti kalau gagal
- [ ] `/health` mengembalikan `ok` saat normal, dan `503` + `db down` kalau ping gagal
- [ ] `go build ./...` tidak ada error
- [ ] `library.db` muncul saat aplikasi dijalankan, dan tidak ikut ter-commit (sudah ada `*.db` di `.gitignore`)
- [ ] Sudah mencoba jalur gagal dengan `DB_PATH` yang salah
- [ ] Commit: `git commit -m "feat: koneksi database sqlite"`

Berikutnya, **tugas 4**: membuat tabel `books` lewat file migrasi, lalu modul book dengan lima file (`model`, `repository`, `service`, `handler`, `module`).
