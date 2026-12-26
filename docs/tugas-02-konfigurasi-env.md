# Tugas 2: Konfigurasi dengan File `.env`

> **Catatan:** sejak tugas 6, `DB_PATH` diganti `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, dan `DB_NAME` untuk MySQL, dan file `.env.example` mulai dibuat. Sejak tugas 7 ada `JWT_SECRET`. Fungsi `getEnv` dan urutan prioritas di dokumen ini tetap sama sampai sekarang.

## Tujuan

Pengaturan aplikasi tidak lagi ditulis langsung di kode, tapi dibaca dari **environment variable** atau file **`.env`**:

| Variabel | Default | Dipakai untuk |
|---|---|---|
| `PORT` | `3000` | Port server HTTP |
| `DB_PATH` | `library.db` | Lokasi file database SQLite. Baru dipakai di tugas 3 |

Urutan prioritasnya:

```
1. environment variable asli   ($env:PORT = "9000")   ← paling kuat
2. file .env                   (PORT=8080)
3. nilai default di config.go  ("3000")               ← dipakai kalau 1 dan 2 kosong
```

Di tugas ini belum ada endpoint baru. `/health` tetap sama seperti tugas 1.

---

## Konsep yang perlu dipahami dulu

### Kenapa pengaturan tidak ditulis di kode

Kode yang sama akan berjalan di beberapa tempat dengan pengaturan berbeda:

| Tempat | Contoh pengaturan |
|---|---|
| Laptopmu | port 8080, database di `127.0.0.1` |
| Container Docker (tugas 6) | database di host bernama `mysql` |
| Test (tugas 9) | database khusus test di port 3307 |

Selain itu, sebagian pengaturan adalah **rahasia**: password database (tugas 6) dan secret untuk token login (tugas 7). Rahasia tidak boleh ada di kode, karena kode di-commit dan bisa dibaca siapa saja yang punya akses ke repository.

Solusinya: kode hanya tahu **nama** pengaturannya (`PORT`), sedangkan **nilainya** diberikan dari luar saat aplikasi dijalankan.

### Environment variable

Environment variable adalah pasangan nama dan nilai yang diberikan sistem operasi ke setiap program yang dijalankan. Di PowerShell:

```powershell
$env:PORT = "9000"     # isi, hanya berlaku di jendela terminal ini
$env:PORT              # lihat isinya
Remove-Item Env:PORT   # hapus
```

Program yang dijalankan dari terminal itu, termasuk `go run`, ikut menerima `PORT=9000`. Di Go, nilainya dibaca dengan `os.Getenv("PORT")`. Kalau variabelnya tidak ada, hasilnya string kosong `""`.

### File `.env` dan `godotenv`

Mengetik `$env:...` setiap kali membuka terminal itu merepotkan. Karena itu pengaturan untuk laptop sendiri ditulis di file `.env` di root proyek:

```
PORT=8080
DB_PATH=library.db
```

Library [`godotenv`](https://github.com/joho/godotenv) membaca file ini saat aplikasi start, lalu mengisinya sebagai environment variable untuk program kita. Setelah itu, kode cukup memakai `os.Getenv` seperti biasa.

**Kunci urutan prioritas:** `godotenv.Load()` **tidak menimpa** environment variable yang sudah ada. Jadi kalau kamu mengisi `$env:PORT = "9000"`, isi `PORT=8080` di `.env` dilewati. Tugas 3 memakai sifat ini untuk mencoba `DB_PATH` yang salah tanpa mengubah `.env`.

### `.env` boleh tidak ada, tapi tidak boleh rusak

```go
if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
	log.Fatal("Gagal membaca .env ", err)
}
```

- **File tidak ada** (`fs.ErrNotExist`): tidak apa-apa, aplikasi lanjut. Di server dan di container Docker, pengaturan diberikan lewat environment variable sungguhan, dan file `.env` memang sengaja tidak ada. Di tugas 6, `.dockerignore` mencegah `.env` ikut masuk ke image.
- **File ada tapi isinya rusak**: aplikasi berhenti. Lebih baik berhenti dengan pesan yang jelas daripada jalan dengan pengaturan yang salah.

`errors.Is` mengecek jenis error, walaupun error-nya sudah dibungkus dengan pesan tambahan. Kita akan sering memakainya mulai tugas 5.

### `.env` dibaca dari folder tempat perintah dijalankan

`godotenv.Load()` mencari file bernama `.env` di **folder kerja saat ini**, bukan di folder tempat `main.go` berada. Kalau `go run` dijalankan dari folder lain, `.env` tidak ditemukan dan semua pengaturan memakai nilai default, **tanpa pesan error**. Selalu jalankan perintah dari root proyek.

### `.env` tidak boleh di-commit

Mulai tugas 6, `.env` berisi password. Karena itu `.env` dimasukkan ke `.gitignore` **sekarang**, sebelum isinya rahasia. File yang pernah di-commit tetap tersimpan di riwayat Git walaupun nanti dihapus, jadi mencegah lebih mudah daripada membersihkan.

Di `.gitignore` kita juga menambahkan `*.db`. File `library.db` dari tugas 3 berisi data, bukan kode.

### Package `config`: satu pintu untuk semua pengaturan

Semua `os.Getenv` dikumpulkan di satu file, `internal/config/config.go`. Bagian lain aplikasi tidak membaca environment variable sendiri, tapi menerima struct `Config`:

```
.env / environment variable
        │
        ▼
config.Load()  →  Config{Port: "8080", DBPath: "library.db"}
        │
        ▼
main.go memberikan nilainya ke bagian yang butuh
```

Keuntungannya:

- **Semua pengaturan terlihat di satu file**, beserta nilai default-nya.
- **Mudah dites.** Test bisa membuat `Config` sendiri tanpa menyentuh environment variable. Di tugas 9, test integrasi melakukan persis ini untuk menunjuk ke database test.

### Kenapa `DB_PATH` dibuat sekarang

`DB_PATH` baru dipakai di tugas 3. Kita tambahkan sekarang supaya semua pengaturan dibahas di satu tugas, dan tugas 3 bisa fokus ke database.

---

## Langkah

### 1. Install `godotenv`

```powershell
go get github.com/joho/godotenv@v1.5.1
```

### 2. Buat `internal/config/config.go`

Buat folder `internal/config`, lalu file ini:

```go
package config

import "os"

// Config berisi semua pengaturan aplikasi. Nilainya dibaca dari environment variable.
type Config struct {
	Port   string
	DBPath string
}

// Load membaca pengaturan dari environment variable. Kalau kosong, dipakai nilai default.
func Load() Config {
	return Config{
		Port:   getEnv("PORT", "3000"),
		DBPath: getEnv("DB_PATH", "library.db"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
```

Penjelasan:

- **`Config`, `Port`, `DBPath`, `Load`** diawali huruf besar supaya bisa dipakai dari package lain (`main`). **`getEnv`** diawali huruf kecil karena hanya dipakai di dalam package `config`. Aturan huruf besar dan kecil ini dibahas lebih dalam di tugas 5.
- **`if v := ...; v != ""`** adalah bentuk `if` dengan pernyataan pendek. Variabel `v` hanya hidup di dalam `if` itu.
- **Nilai kosong dianggap tidak diisi.** Baris `PORT=` di `.env` membuat aplikasi memakai default `3000`.

### 3. Ubah `cmd/api/main.go`

```go
package main

import (
	"errors"
	"io/fs"
	"log"

	"github.com/gofiber/fiber/v3"
	"github.com/joho/godotenv"
	"github.com/rafli024/go-library-api/internal/config"
)

func main() {
	// .env boleh tidak ada (misalnya di server yang memakai environment variable sungguhan).
	// Tapi kalau ada dan isinya rusak, lebih baik berhenti daripada jalan dengan pengaturan yang salah.
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatal("Gagal membaca .env ", err)
	}

	cfg := config.Load()

	app := fiber.New()

	app.Get("/health", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	log.Fatal(app.Listen(":" + cfg.Port))
}
```

Yang berubah dari tugas 1:

- **`godotenv.Load()` dipanggil paling awal**, sebelum `config.Load()`. Kalau urutannya terbalik, `config.Load()` membaca environment variable sebelum isi `.env` dimasukkan, sehingga `.env` tidak berpengaruh.
- **`":" + cfg.Port`** menggantikan `":3000"`. Titik dua di depan artinya "semua alamat jaringan di laptop ini, port sekian".
- **Import ditulis dalam dua kelompok**: library bawaan Go di atas, library luar dan package kita sendiri di bawah, dipisah satu baris kosong. `gofmt` mengurutkan isi setiap kelompok, tapi tidak memindahkan import antar-kelompok.

### 4. Buat file `.env`

Buat file baru bernama `.env` di root proyek **lewat editor** (bukan lewat perintah PowerShell), lalu isi:

```
PORT=8080
DB_PATH=library.db
```

> ⚠️ **Jangan membuat `.env` dengan `>` atau `Out-File` di Windows PowerShell.** Perintah itu menyimpan file dengan *encoding* yang tidak bisa dibaca `godotenv` (UTF-16, atau UTF-8 dengan BOM), sehingga aplikasi berhenti dengan pesan `unexpected character`. Editor menyimpan file sebagai UTF-8 biasa.

Format `.env`:

- Satu pengaturan per baris: `NAMA=nilai`.
- Baris yang diawali `#` adalah komentar.
- Nilai tidak perlu diberi tanda kutip.

Kenapa `8080`, padahal default-nya `3000`? Supaya saat mengecek nanti, terlihat jelas nilai mana yang sedang dipakai.

### 5. Buat `.gitignore`

Buat file `.gitignore` di root proyek, juga lewat editor:

```
*.db
.env
```

### 6. Rapikan, build, dan cek

```powershell
go mod tidy
gofmt -w .
go build ./...
go vet ./...
```

Setelah `go mod tidy`, `go.mod` punya dua dependency langsung:

```
require (
	github.com/gofiber/fiber/v3 v3.7.0
	github.com/joho/godotenv v1.5.1
)
```

Sekarang proyek punya dua package (`cmd/api` dan `internal/config`), jadi `go build ./...` hanya mengecek dan **tidak** membuat `api.exe`.

---

## Cara mengecek

Untuk setiap percobaan, jalankan server di terminal pertama, cek dengan `curl.exe` di terminal kedua, lalu hentikan server dengan Ctrl+C sebelum percobaan berikutnya.

### 1. Nilai dari `.env`

```powershell
go run ./cmd/api
```

Di log harus muncul port dari `.env`:

```
INFO Server started on: 	http://127.0.0.1:8080 (bound on host 0.0.0.0 and port 8080)
```

`curl.exe http://localhost:8080/health` menjawab `{"status":"ok"}`.

### 2. Environment variable mengalahkan `.env`

```powershell
$env:PORT = "9000"; go run ./cmd/api
```

Log menampilkan `port 9000`, walaupun `.env` berisi `8080`. Setelah selesai, hapus lagi variabelnya:

```powershell
Remove-Item Env:PORT
```

Kalau lupa dihapus, semua percobaan berikutnya di jendela ini tetap memakai 9000.

### 3. Tanpa `.env`, dipakai nilai default

```powershell
Rename-Item .env .env.bak
go run ./cmd/api
```

Log menampilkan `port 3000`, dan tidak ada error walaupun `.env` tidak ada. Kembalikan namanya:

```powershell
Rename-Item .env.bak .env
```

### 4. `.env` rusak, aplikasi berhenti

Ubah isi `.env` di editor menjadi satu baris tanpa `=`:

```
PORT 8080
```

Jalankan `go run ./cmd/api`. Aplikasi harus langsung berhenti dengan pesan:

```
Gagal membaca .env unexpected character "\n" in variable name near "PORT 8080\n"
exit status 1
```

Kembalikan isi `.env` seperti langkah 4.

### 5. `.env` tidak ikut ter-commit

```powershell
git status
```

`.gitignore`, `internal/config/config.go`, dan file yang berubah harus muncul. `.env` **tidak boleh** muncul.

---

## Error yang sering muncul

| Gejala / pesan error | Penyebab | Solusi |
|---|---|---|
| `Gagal membaca .env unexpected character "\n" in variable name near ...` | Ada baris tanpa `=` | Tulis dengan format `NAMA=nilai` |
| `Gagal membaca .env unexpected character "\x00" in variable name near "\xff\xfeP\x00O\x00...` | `.env` disimpan sebagai UTF-16, karena dibuat dengan `>` atau `Out-File` di Windows PowerShell | Hapus filenya, buat ulang lewat editor |
| `Gagal membaca .env unexpected character "»" in variable name near "\ufeffPORT=...` | `.env` disimpan sebagai UTF-8 dengan BOM, misalnya dengan `Set-Content -Encoding utf8` di Windows PowerShell | Hapus filenya, buat ulang lewat editor |
| Server jalan di port 3000 padahal `.env` berisi 8080 | `go run` dijalankan dari folder lain, atau nama file sebenarnya `.env.txt` | Jalankan dari root proyek. Cek nama file dengan `Get-ChildItem -Force` |
| Port tidak berubah walau `.env` sudah diubah | `$env:PORT` dari percobaan 2 masih terisi | `Remove-Item Env:PORT`, atau buka jendela PowerShell baru |
| `.env` muncul di `git status` | `.gitignore` belum disimpan, namanya salah (`.gitignore.txt`), atau `.env` sudah terlanjur di-commit | Perbaiki `.gitignore`. Kalau sudah ter-commit: `git rm --cached .env`, lalu commit |
| `no required module provides package github.com/joho/godotenv` | Langkah 1 belum dijalankan | `go get github.com/joho/godotenv@v1.5.1` |
| `"github.com/rafli024/go-library-api/internal/config" imported and not used`, atau `undefined: config` | Import dan pemakaiannya tidak cocok | Pastikan ada import `.../internal/config` **dan** baris `cfg := config.Load()` |

---

## Pertanyaan yang mungkin muncul

**"Kenapa tidak memakai library konfigurasi seperti Viper?"**

Viper bisa membaca YAML, JSON, flag, dan banyak sumber lain. Kita hanya butuh environment variable, dan itu cukup dengan `os.Getenv` ditambah satu fungsi `getEnv` sepanjang lima baris. Library besar baru sepadan kalau pengaturannya memang rumit.

**"Kalau `.env` tidak di-commit, bagaimana orang lain tahu harus mengisi apa?"**

Pertanyaan bagus, dan jawabannya ada di tugas 6: file `.env.example` berisi semua nama variabel dengan nilai contoh, tanpa rahasia. File itu yang di-commit, lalu setiap orang menyalinnya menjadi `.env`.

**"Kenapa nilai kosong dianggap tidak diisi?"**

Karena `PORT=` tanpa nilai hampir selalu berarti lupa diisi. Server tanpa port tidak bisa jalan, jadi lebih masuk akal memakai default. Untuk rahasia seperti password, aturannya berbeda: di tugas 6 dan 7, `DB_PASSWORD` dan `JWT_SECRET` **sengaja tidak punya default**, supaya aplikasi tidak pernah jalan dengan password bawaan.

**"`.env` sudah terlanjur di-commit. Apakah cukup dihapus?"**

`git rm --cached .env` menghentikan Git mencatat file itu, tapi isinya masih ada di commit-commit lama. Kalau isinya sudah berupa password atau secret, anggap rahasia itu bocor dan **ganti nilainya**.

---

## Checklist selesai

- [ ] `internal/config/config.go` berisi `Config`, `Load`, dan `getEnv`
- [ ] `main.go` memanggil `godotenv.Load()` sebelum `config.Load()`, dan memakai `cfg.Port`
- [ ] `.env` berisi `PORT=8080` dan `DB_PATH=library.db`, dibuat lewat editor
- [ ] `.gitignore` berisi `*.db` dan `.env`
- [ ] `go mod tidy`, `gofmt -w .`, `go build ./...`, `go vet ./...` bersih
- [ ] Keempat percobaan memberi hasil yang benar: 8080 dari `.env`, 9000 dari `$env:PORT`, 3000 tanpa `.env`, dan berhenti saat `.env` rusak
- [ ] `git status` tidak menampilkan `.env`
- [ ] Commit: `git commit -m "feat: konfigurasi dari .env"`

Berikutnya, **tugas 3**: aplikasi terhubung ke database SQLite saat start, dan `/health` ikut mengecek database.
