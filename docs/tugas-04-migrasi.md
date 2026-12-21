# Tugas 4: Migrasi Database dan Tabel `books`

> **Catatan:** sejak tugas 6, proyek ini memakai **MySQL**. Versi migrasi dicatat di tabel `schema_migrations` (bukan `PRAGMA user_version`), dan migrasi **tidak lagi dibungkus transaksi** karena MySQL tidak bisa membatalkan `CREATE TABLE`. Aturannya sekarang: satu file migrasi = satu perintah SQL. Penjelasannya ada di `docs/tugas-06-docker-mysql.md`.

## Tujuan

Saat aplikasi start, tabel yang dibutuhkan **dibuat otomatis** dari file SQL di folder `migrations/`. Tabel pertama yang dibuat adalah `books`.

Di tugas ini belum ada endpoint baru. Endpoint buku (`GET /books`, dan seterusnya) dibuat di tugas 5.

> Urutan tugas berikutnya: **5** modul book, **6** modul user + login, **7** modul loan.

---

## Konsep yang perlu dipahami dulu

### Kenapa butuh migrasi?

Struktur database akan terus berubah. Hari ini tabel `books`, minggu depan `users` dan `loans`, bulan depan mungkin tambah kolom `category`. Tanpa migrasi, setiap developer dan setiap server harus menjalankan SQL itu secara manual. Lupa satu, aplikasi error.

**Migrasi** adalah file SQL yang diberi nomor urut dan dijalankan otomatis. Aplikasi mencatat nomor mana yang sudah dijalankan, jadi setiap file hanya dijalankan **satu kali**. Anggap saja seperti riwayat commit git, tapi untuk struktur database.

```
migrations/
├── 001_create_books.sql   ← tugas ini
├── 002_create_users.sql   ← tugas 6
└── 003_create_loans.sql   ← tugas 7
```

### Aturan emas: jangan edit file migrasi yang sudah jalan

Database yang sudah menjalankan `001` **tidak akan menjalankannya lagi**. Kalau kamu mengedit `001` setelah itu, perubahannya tidak akan pernah sampai ke database tersebut. Untuk mengubah struktur, **selalu buat file baru** dengan nomor berikutnya, misalnya `004_add_category_to_books.sql`.

Pengecualian selama belajar: kalau `001` salah tulis dan baru jalan di laptopmu sendiri (belum dipakai orang lain), cara termudah adalah menghapus `library.db` lalu menjalankan aplikasi lagi. **Jangan pernah lakukan ini di server yang datanya penting.**

### Bagaimana aplikasi tahu migrasi mana yang sudah jalan?

SQLite punya angka bawaan di dalam file database bernama `user_version`. Nilai awalnya `0`, dan kita bebas memakainya. Kita simpan **nomor migrasi terakhir yang sukses** di sana, jadi tidak perlu tabel pencatat tambahan.

Alurnya:

```
baca user_version (misal 0)
untuk setiap file .sql, urut dari nomor terkecil:
    nomor <= user_version?      → lewati (sudah pernah jalan)
    nomor != user_version + 1?  → error (ada nomor yang loncat)
    jalankan isi file + set user_version = nomor   ← dalam SATU transaksi
```

### Kenapa harus dalam transaksi?

Satu file migrasi bisa berisi beberapa perintah SQL. Kalau perintah pertama sukses tapi yang kedua gagal tanpa transaksi, database tertinggal dalam keadaan setengah jadi dan `user_version` tidak jelas. Dengan transaksi, **semua sukses atau semua dibatalkan**.

SQLite mendukung `CREATE TABLE` di dalam transaksi. Tidak semua database bisa begitu (MySQL tidak bisa), jadi ini salah satu kelebihan SQLite.

### Kenapa file SQL di-*embed*?

`//go:embed` memasukkan isi file `.sql` **ke dalam binary aplikasi** saat compile. Hasilnya, aplikasi bisa dijalankan dari folder mana saja tanpa harus membawa folder `migrations/`.

Batasannya: `go:embed` hanya bisa mengambil file **di folder yang sama atau di bawahnya**, tidak bisa naik dengan `../`. Karena itu kita membuat file Go kecil langsung di dalam folder `migrations/`.

---

## Desain tabel `books`

```sql
CREATE TABLE books (
    id         INTEGER  PRIMARY KEY,
    title      TEXT     NOT NULL,
    author     TEXT     NOT NULL,
    isbn       TEXT     NOT NULL UNIQUE,
    stock      INTEGER  NOT NULL DEFAULT 0 CHECK (stock >= 0),
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

| Kolom | Penjelasan |
|---|---|
| `id INTEGER PRIMARY KEY` | SQLite otomatis mengisi angka unik yang terus naik. Tidak perlu `AUTOINCREMENT`; dokumentasi SQLite sendiri menyarankan tidak memakainya kecuali benar-benar perlu. |
| `title`, `author` | `NOT NULL` artinya wajib diisi. |
| `isbn ... UNIQUE` | ISBN adalah nomor unik buku. Database akan **menolak** dua buku dengan ISBN yang sama, dan di tugas 5 kita akan mengubah penolakan ini menjadi respons `409 Conflict`. |
| `stock ... CHECK (stock >= 0)` | **Jaring pengaman terakhir.** Kalaupun kode kita punya bug, database tetap menolak stok negatif. Ini sangat penting nanti di modul loan. |
| `created_at`, `updated_at` | Diisi otomatis dengan waktu sekarang dalam **UTC**. Tipe ditulis `DATETIME` supaya driver otomatis mengubahnya menjadi `time.Time` di Go. |

---

## Langkah

### 1. Buat `migrations/001_create_books.sql`

Isinya persis SQL di atas. Hapus `migrations/.gitkeep` karena foldernya sudah tidak kosong.

Format nama file: **3 digit angka + `_` + deskripsi**. Tiga digit (`001`, bukan `1`) penting karena file diurutkan berdasarkan nama. Tanpa nol di depan, `10_...` akan terurut sebelum `2_...`.

### 2. Buat `migrations/migrations.go`

```go
// Package migrations menyimpan semua file .sql ke dalam binary aplikasi.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
```

- `//go:embed *.sql` harus ditulis **tepat di atas** variabel, tanpa spasi setelah `//`. Ini instruksi untuk compiler, bukan komentar biasa.
- `embed.FS` berperilaku seperti folder read-only berisi file-file tadi.

### 3. Buat `internal/database/migrate.go`

```go
package database

import (
	"fmt"
	"io/fs"
	"log"
	"strconv"
	"strings"

	"github.com/go-sqlex/sqlex"
)

// Migrate menjalankan file .sql yang belum pernah dijalankan, berurutan dari nomor terkecil.
// Nomor migrasi terakhir yang sukses disimpan di PRAGMA user_version (bawaan SQLite).
func Migrate(db *sqlex.DB, files fs.FS) error {
	var current int
	if err := db.Get(&current, "PRAGMA user_version"); err != nil {
		return err
	}

	names, err := fs.Glob(files, "*.sql") // hasilnya sudah urut nama: 001_..., 002_..., dst.
	if err != nil {
		return err
	}

	for _, name := range names {
		version, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			return fmt.Errorf("nama file %s harus diawali angka, contoh 001_create_books.sql", name)
		}
		if version <= current {
			continue // sudah pernah dijalankan
		}
		if version != current+1 {
			return fmt.Errorf("migrasi %s loncat nomor: versi database %d, seharusnya berikutnya %03d", name, current, current+1)
		}

		query, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}

		// Isi file dan update versi dijalankan dalam satu transaksi:
		// kalau ada yang gagal, semuanya dibatalkan dan versi tidak berubah.
		tx, err := db.Beginx()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(query)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migrasi %s gagal: %w", name, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}

		log.Printf("migrasi %s selesai", name)
		current = version
	}
	return nil
}
```

Penjelasan bagian yang mungkin membingungkan:

- **`files fs.FS`, bukan `embed.FS`.** `fs.FS` adalah *interface*: "apa pun yang bisa dibaca seperti folder". `embed.FS` memenuhinya, folder biasa (`os.DirFS`) juga, dan begitu pula folder palsu untuk testing (`fstest.MapFS`). Fungsi kita jadi tidak terikat ke satu jenis sumber file.
- **`db.Get(&current, ...)`.** Ini fitur `sqlex`: menjalankan query lalu langsung mengisi hasilnya ke variabel. Ini pertama kalinya kita memakai `sqlex` untuk membaca data.
- **`strings.SplitN(name, "_", 2)[0]`.** Dari `"001_create_books.sql"` diambil bagian sebelum `_` pertama, yaitu `"001"`, lalu `strconv.Atoi` mengubahnya menjadi angka `1`.
- **`%w` di `fmt.Errorf`.** Membungkus error asli sambil menambah konteks (nama file). Pesan akhirnya jadi jelas: *file mana* yang gagal dan *kenapa*.
- **Kenapa `fmt.Sprintf` untuk `PRAGMA`, bukan `?`.** `PRAGMA` tidak menerima parameter `?`. Ini aman karena `version` adalah `int` hasil `strconv.Atoi`, bukan teks dari pengguna. **Untuk query biasa, selalu pakai `?`**, jangan pernah `Sprintf`, supaya terhindar dari SQL injection.

### 4. Panggil di `cmd/api/main.go`

Tambahkan import:

```go
"github.com/rafli024/go-library-api/migrations"
```

Lalu panggil `Migrate` tepat setelah database dibuka:

```go
db, err := database.Open(cfg.DBPath)
if err != nil {
	log.Fatal("Gagal membuka database: ", err)
}

if err := database.Migrate(db, migrations.Files); err != nil {
	log.Fatal("Gagal menjalankan migrasi: ", err)
}
```

Migrasi harus jalan **sebelum** server menerima request. Kalau migrasi gagal, aplikasi harus berhenti, karena kode yang berjalan di atas struktur database yang salah hanya akan menghasilkan error yang lebih membingungkan nanti.

---

## Cara mengecek

`library.db` dari tugas 3 tidak perlu dihapus. Isinya masih kosong dengan `user_version = 0`, jadi migrasi `001` akan jalan.

### Jalur normal

1. `go run ./cmd/api` → di log muncul `migrasi 001_create_books.sql selesai`.
2. Hentikan (Ctrl+C), lalu jalankan lagi → **tidak ada** log migrasi, karena sudah pernah jalan.
3. `/health` tetap mengembalikan `{"status":"ok"}`.
4. (Opsional) Buka `library.db` di DB Browser for SQLite: tabel `books` sudah ada, dan di tab *Edit Pragmas* nilai *User Version* adalah `1`.

### Jalur gagal: buktikan transaksi bekerja

1. Buat file sementara `migrations/002_coba_gagal.sql`:
   ```sql
   CREATE TABLE coba (id INTEGER);
   INSERT INTO tabel_tidak_ada VALUES (1);
   ```
2. `go run ./cmd/api` → aplikasi berhenti dengan pesan:
   ```
   Gagal menjalankan migrasi: migrasi 002_coba_gagal.sql gagal: SQL logic error: no such table: tabel_tidak_ada (1)
   ```
3. Cek di DB Browser: tabel `coba` **tidak ada**, padahal perintah pertama sebenarnya sukses. Itu karena transaksi membatalkannya. `user_version` tetap `1`.
4. **Hapus** `002_coba_gagal.sql`, lalu jalankan aplikasi lagi untuk memastikan normal kembali.

---

## Error yang sering muncul

| Pesan error | Penyebab | Solusi |
|---|---|---|
| `pattern *.sql: no matching files found` | Ada `migrations.go` tapi belum ada file `.sql` (atau ekstensinya salah, misalnya `.sql.txt`) | Buat `001_create_books.sql` |
| `pattern ../migrations/*.sql: invalid pattern syntax` | Mencoba `go:embed` dari folder lain dengan `../` | `go:embed` harus ditulis di `migrations/migrations.go` |
| `nama file books.sql harus diawali angka...` | Nama file tanpa nomor | Ganti nama, misalnya `001_create_books.sql` |
| `migrasi 003_x.sql loncat nomor...` | Ada nomor yang terlewat | Ganti nama file supaya nomornya berurutan |
| `... table books already exists` | Tabel sudah ada tapi `user_version` masih `0`. Biasanya karena tabel dibuat manual (misalnya lewat DB Browser), atau oleh versi `migrate.go` sebelumnya yang belum menyimpan `user_version` | Di laptop sendiri: hentikan aplikasi, hapus `library.db`, lalu jalankan lagi |
| Editor menambahkan import aneh seperti `migrations "command-line-arguments..."` | Fitur auto-import editor bingung dengan package baru | Hapus baris import itu, sisakan `".../migrations"` |

---

## Pertanyaan yang mungkin muncul

**"Kenapa tidak pakai library migrasi seperti `golang-migrate` atau `goose`?"**

Di tempat kerja itu pilihan yang umum, dan nanti layak dipelajari. Untuk sekarang, `Migrate` kita hanya sekitar 50 baris, tanpa dependency tambahan, dan kamu bisa membaca seluruh cara kerjanya. Setelah paham konsepnya, pindah ke library migrasi tinggal soal mempelajari perintahnya saja.

**"Bagaimana kalau aku mau membatalkan migrasi (*rollback* / *down migration*)?"**

Runner kita hanya mendukung maju. Ini disengaja: di banyak tim, perubahan yang salah diperbaiki dengan **migrasi baru** yang membalikkannya, bukan dengan menjalankan *down migration*.

---

## Checklist selesai

- [ ] `migrations/001_create_books.sql` dibuat, `migrations/.gitkeep` dihapus
- [ ] `migrations/migrations.go` berisi `//go:embed *.sql`
- [ ] `internal/database/migrate.go` berisi fungsi `Migrate`
- [ ] `main.go` memanggil `Migrate` setelah `Open` dan berhenti kalau gagal
- [ ] `go build ./...` dan `go vet ./...` tidak ada error
- [ ] Run pertama ada log migrasi, run kedua tidak ada
- [ ] Sudah mencoba jalur gagal dan memastikan tabel `coba` tidak terbentuk
- [ ] Commit: `git commit -m "feat: migrasi database dan tabel books"`

Berikutnya, **tugas 5**: modul book dengan lima file (`model`, `repository`, `service`, `handler`, `module`) dan endpoint CRUD pertama.
