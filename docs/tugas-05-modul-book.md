# Tugas 5: Modul Book (CRUD pertama)

> **Catatan:** sejak tugas 6, proyek ini memakai **MySQL**. Pola lima file di dokumen ini tetap sama, tapi `repository.go` berubah: MySQL tidak punya `RETURNING`, dan error ISBN dobel dikenali dari kode `1062`. Lihat `docs/tugas-06-docker-mysql.md` untuk versi terbarunya. Perintah curl di dokumen ini juga berlaku untuk backend yang jalan di Docker.

## Tujuan

Membuat modul pertama yang lengkap, dengan lima endpoint untuk mengelola buku:

| Method | URL | Fungsi | Sukses |
|---|---|---|---|
| `GET` | `/books?q=golang&page=1&limit=10` | Daftar buku + pencarian judul/penulis + pagination | `200` |
| `GET` | `/books/:id` | Detail satu buku | `200` |
| `POST` | `/books` | Tambah buku | `201` |
| `PUT` | `/books/:id` | Ubah buku | `200` |
| `DELETE` | `/books/:id` | Hapus buku | `204` |

Untuk sekarang semua endpoint **terbuka untuk siapa saja**. Di tugas 6, `POST`, `PUT`, dan `DELETE` akan kita kunci supaya hanya admin yang bisa memakainya.

Pola yang kamu pelajari di sini akan **diulang persis** di modul user dan loan. Kalau tugas ini sudah paham, dua modul berikutnya jauh lebih ringan.

---

## Konsep yang perlu dipahami dulu

### Lima file, lima tanggung jawab

```
internal/modules/book/
├── model.go       # bentuk data + daftar error modul
├── repository.go  # SQL ke tabel books (petugas gudang)
├── service.go     # aturan bisnis (kepala perpustakaan)
├── handler.go     # HTTP masuk/keluar (petugas meja depan)
└── module.go      # merakit semuanya + daftar route
```

Contoh perjalanan `POST /books`:

```
client kirim JSON
   │
   ▼
handler.create     → ubah JSON jadi BookInput. JSON rusak? → 400
   │
   ▼
Service.Create     → cek aturan: judul kosong? stok negatif? → 400
   │
   ▼
repository.create  → INSERT ke tabel books. ISBN dobel? → ErrDuplicateISBN
   │
   ▼
handler            → ubah hasil/error jadi respons HTTP (201 / 400 / 409 / 500)
```

Setiap lapisan **hanya bicara dengan lapisan tepat di sebelahnya**. Handler tidak pernah menulis SQL, dan repository tidak pernah tahu soal HTTP.

### Huruf besar vs huruf kecil = batas modul

Di Go, nama yang diawali **huruf besar** bisa dipakai dari package lain (*exported*). Nama yang diawali **huruf kecil** hanya bisa dipakai di dalam package itu sendiri.

| Bisa dipakai modul lain | Hanya untuk dalam modul book |
|---|---|
| `Book`, `BookInput`, `BookList` | `repository` |
| `Service` dan method-nya | `handler` |
| `Register` | `validate`, `parseID`, `sendError` |
| `ErrNotFound`, `ErrDuplicateISBN`, `ErrInvalidInput` | |

Inilah cara kita **memaksa aturan modular monolith lewat compiler**. Kalau nanti modul loan mencoba memakai `book.repository`, kodenya tidak akan bisa di-compile. Modul lain hanya bisa lewat pintu resmi: `book.Service`.

### Error sebagai nilai biasa

Di Go, error adalah nilai yang dikembalikan, bukan *exception* yang dilempar. Modul kita punya tiga error "resmi" di `model.go`:

```go
ErrNotFound      = errors.New("buku tidak ditemukan")
ErrDuplicateISBN = errors.New("ISBN sudah terdaftar")
ErrInvalidInput  = errors.New("data tidak valid")
```

Setiap lapisan punya peran berbeda terhadap error:

- **repository** menerjemahkan error database (misalnya `sql.ErrNoRows` atau error UNIQUE dari SQLite) menjadi error modul.
- **service** menambahkan error validasi, dengan detail: `fmt.Errorf("%w: judul wajib diisi", ErrInvalidInput)`.
- **handler** memetakan error ke status HTTP **di satu tempat saja** (`sendError`).

`%w` membungkus error sambil tetap menyimpan "identitas" aslinya. Jadi `errors.Is(err, ErrInvalidInput)` tetap bernilai `true` walaupun pesannya sudah ditambah detail.

**Kenapa service tidak langsung mengembalikan status HTTP?** Karena service tidak boleh tahu soal HTTP. Di tugas 7, modul loan akan memanggil `book.Service` secara langsung sebagai fungsi Go biasa, tanpa lewat HTTP sama sekali.

### `context.Context`

Setiap fungsi yang mengakses database menerima `ctx context.Context` sebagai **parameter pertama**. Ini konvensi standar Go yang akan kamu temui di hampir semua kode Go di tempat kerja. `ctx` membawa informasi tentang request yang sedang berjalan, dan nanti bisa dipakai untuk memberi batas waktu (*timeout*) pada query. Di handler, kita mengambilnya dari Fiber dengan `c.Context()`.

### Status HTTP yang dipakai

| Kode | Arti | Kapan |
|---|---|---|
| `200 OK` | Berhasil | GET, PUT |
| `201 Created` | Berhasil membuat data baru | POST |
| `204 No Content` | Berhasil, tidak ada isi yang dikembalikan | DELETE |
| `400 Bad Request` | Kesalahan dari sisi client | JSON rusak, field kosong, id bukan angka |
| `404 Not Found` | Data tidak ada | id tidak ditemukan |
| `409 Conflict` | Bentrok dengan data yang sudah ada | ISBN sudah dipakai buku lain |
| `500 Internal Server Error` | Kesalahan di server | Error tak terduga (bug, database bermasalah) |

---

## Langkah

Hapus `internal/modules/book/.gitkeep`, lalu buat lima file berikut.

### 1. `model.go`

```go
package book

import (
	"errors"
	"time"
)

// Book adalah bentuk data satu buku, sama persis dengan kolom di tabel books.
type Book struct {
	ID        int64     `db:"id"         json:"id"`
	Title     string    `db:"title"      json:"title"`
	Author    string    `db:"author"     json:"author"`
	ISBN      string    `db:"isbn"       json:"isbn"`
	Stock     int       `db:"stock"      json:"stock"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// BookInput adalah data yang dikirim client saat membuat atau mengubah buku.
// Sengaja dipisah dari Book: client tidak boleh mengatur id dan waktu.
type BookInput struct {
	Title  string `json:"title"`
	Author string `json:"author"`
	ISBN   string `json:"isbn"`
	Stock  int    `json:"stock"`
}

// BookList adalah hasil GET /books: satu halaman data plus info pagination.
type BookList struct {
	Data  []Book `json:"data"`
	Page  int    `json:"page"`
	Limit int    `json:"limit"`
	Total int    `json:"total"`
}

// Error yang bisa terjadi di modul ini. Handler mengubahnya menjadi status HTTP.
var (
	ErrNotFound      = errors.New("buku tidak ditemukan")
	ErrDuplicateISBN = errors.New("ISBN sudah terdaftar")
	ErrInvalidInput  = errors.New("data tidak valid")
)
```

- **Struct tag** (teks di antara backtick) adalah petunjuk untuk library. `db:"created_at"` dipakai `sqlex` untuk mencocokkan kolom database dengan field. `json:"created_at"` dipakai saat struct diubah menjadi JSON. Tanpa tag `json`, nama field di JSON akan menjadi `CreatedAt`.
- **Kenapa `BookInput` dipisah dari `Book`?** Kalau handler langsung menerima `Book`, client bisa ikut mengirim `"id": 99` atau `"created_at"` palsu. Dengan struct khusus input, field yang tidak ada di `BookInput` otomatis diabaikan.

### 2. `repository.go`

```go
package book

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-sqlex/sqlex"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// repository adalah satu-satunya bagian yang menyentuh tabel books.
// Namanya huruf kecil, jadi tidak bisa dipakai dari luar package book.
type repository struct {
	db *sqlex.DB
}

func (r *repository) list(ctx context.Context, search string, limit, offset int) ([]Book, int, error) {
	pattern := "%" + search + "%"

	var total int
	err := r.db.GetContext(ctx, &total,
		"SELECT COUNT(*) FROM books WHERE title LIKE ? OR author LIKE ?", pattern, pattern)
	if err != nil {
		return nil, 0, err
	}

	books := []Book{} // bukan nil, supaya JSON-nya [] dan bukan null
	err = r.db.SelectContext(ctx, &books,
		"SELECT * FROM books WHERE title LIKE ? OR author LIKE ? ORDER BY id LIMIT ? OFFSET ?",
		pattern, pattern, limit, offset)
	return books, total, err
}

func (r *repository) getByID(ctx context.Context, id int64) (Book, error) {
	var b Book
	err := r.db.GetContext(ctx, &b, "SELECT * FROM books WHERE id = ?", id)
	return b, translateError(err)
}

func (r *repository) create(ctx context.Context, in BookInput) (Book, error) {
	var b Book
	err := r.db.GetContext(ctx, &b,
		"INSERT INTO books (title, author, isbn, stock) VALUES (?, ?, ?, ?) RETURNING *",
		in.Title, in.Author, in.ISBN, in.Stock)
	return b, translateError(err)
}

func (r *repository) update(ctx context.Context, id int64, in BookInput) (Book, error) {
	var b Book
	err := r.db.GetContext(ctx, &b,
		`UPDATE books
		 SET title = ?, author = ?, isbn = ?, stock = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?
		 RETURNING *`,
		in.Title, in.Author, in.ISBN, in.Stock, id)
	return b, translateError(err)
}

func (r *repository) remove(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM books WHERE id = ?", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// translateError mengubah error bawaan database menjadi error modul book,
// supaya service dan handler tidak perlu tahu database apa yang dipakai.
func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrDuplicateISBN // satu-satunya kolom UNIQUE di tabel books adalah isbn
	}
	return err
}
```

- **`GetContext`** mengambil **satu** baris (atau satu nilai, seperti `COUNT(*)`). **`SelectContext`** mengambil **banyak** baris ke dalam slice. **`ExecContext`** menjalankan perintah yang tidak mengembalikan baris.
- **Selalu pakai `?` untuk nilai dari luar.** Driver mengirim nilai secara terpisah dari teks SQL, jadi input seperti `'; DROP TABLE books; --` hanya dianggap teks biasa. Jangan pernah menyusun SQL dengan `+` atau `fmt.Sprintf` dari input pengguna, karena itu membuka celah **SQL injection**.
- **`RETURNING *`** membuat `INSERT` dan `UPDATE` langsung mengembalikan baris hasilnya, termasuk `id` dan waktu yang diisi database. Kita tidak perlu menjalankan `SELECT` lagi.
- **`UPDATE ... RETURNING` pada id yang tidak ada** tidak mengembalikan baris, sehingga hasilnya `sql.ErrNoRows`. Error itu diterjemahkan menjadi `ErrNotFound`.
- **`LIKE`** di SQLite tidak membedakan huruf besar dan kecil untuk huruf A–Z, jadi `q=ROBERT` tetap menemukan "Robert Martin".
- **`books := []Book{}`, bukan `var books []Book`.** Slice `nil` diubah menjadi `null` di JSON, sedangkan slice kosong menjadi `[]`. Client (misalnya frontend) lebih mudah menangani `[]`.
- **`RowsAffected`** memberi tahu berapa baris yang terhapus. Kalau `0`, berarti id-nya memang tidak ada.
- **`translateError`** adalah satu-satunya tempat yang tahu soal error khusus SQLite. Kalau suatu hari pindah ke Postgres, cukup fungsi ini yang diubah.

### 3. `service.go`

```go
package book

import (
	"context"
	"fmt"
	"strings"
)

// Service berisi aturan bisnis modul book.
// Huruf besar: inilah "pintu" resmi modul book untuk modul lain (misalnya loan di tugas 7).
type Service struct {
	repo *repository
}

func (s *Service) List(ctx context.Context, search string, page, limit int) (BookList, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100 // cegah client meminta jutaan baris sekaligus
	}

	books, total, err := s.repo.list(ctx, strings.TrimSpace(search), limit, (page-1)*limit)
	if err != nil {
		return BookList{}, err
	}
	return BookList{Data: books, Page: page, Limit: limit, Total: total}, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Book, error) {
	return s.repo.getByID(ctx, id)
}

func (s *Service) Create(ctx context.Context, in BookInput) (Book, error) {
	in, err := validate(in)
	if err != nil {
		return Book{}, err
	}
	return s.repo.create(ctx, in)
}

func (s *Service) Update(ctx context.Context, id int64, in BookInput) (Book, error) {
	in, err := validate(in)
	if err != nil {
		return Book{}, err
	}
	return s.repo.update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.remove(ctx, id)
}

// validate merapikan input (hapus spasi di awal/akhir), lalu mengecek aturannya.
func validate(in BookInput) (BookInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Author = strings.TrimSpace(in.Author)
	in.ISBN = strings.TrimSpace(in.ISBN)

	switch {
	case in.Title == "":
		return in, fmt.Errorf("%w: judul wajib diisi", ErrInvalidInput)
	case in.Author == "":
		return in, fmt.Errorf("%w: penulis wajib diisi", ErrInvalidInput)
	case in.ISBN == "":
		return in, fmt.Errorf("%w: ISBN wajib diisi", ErrInvalidInput)
	case in.Stock < 0:
		return in, fmt.Errorf("%w: stok tidak boleh negatif", ErrInvalidInput)
	}
	return in, nil
}
```

- **Pagination:** halaman 1 dengan limit 10 berarti `OFFSET 0`, dan halaman 2 berarti `OFFSET 10`. Rumusnya `(page-1)*limit`. Batas `limit` maksimal 100 melindungi server dari permintaan yang terlalu besar.
- **`TrimSpace`** membuat judul `"   "` (hanya spasi) dianggap kosong dan ditolak.
- **`stock < 0` sudah dijaga `CHECK` di database, kenapa dicek lagi di sini?** Pesan error dari service jelas untuk client (`400` + "stok tidak boleh negatif"). Pesan dari database hanya akan menjadi `500`. Aturan di database tetap dipertahankan sebagai jaring pengaman terakhir.

### 4. `handler.go`

```go
package book

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"github.com/gofiber/fiber/v3"
)

// handler menerjemahkan HTTP <-> Service. Tidak ada aturan bisnis di sini.
type handler struct {
	service *Service
}

// GET /books?q=golang&page=1&limit=10
func (h *handler) list(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	limit := fiber.Query[int](c, "limit", 10)

	result, err := h.service.List(c.Context(), c.Query("q"), page, limit)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(result)
}

// GET /books/:id
func (h *handler) get(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return sendError(c, err)
	}

	b, err := h.service.Get(c.Context(), id)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(b)
}

// POST /books
func (h *handler) create(c fiber.Ctx) error {
	var in BookInput
	if err := c.Bind().JSON(&in); err != nil {
		return sendError(c, fmt.Errorf("%w: format JSON salah", ErrInvalidInput))
	}

	b, err := h.service.Create(c.Context(), in)
	if err != nil {
		return sendError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(b)
}

// PUT /books/:id
func (h *handler) update(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return sendError(c, err)
	}

	var in BookInput
	if err := c.Bind().JSON(&in); err != nil {
		return sendError(c, fmt.Errorf("%w: format JSON salah", ErrInvalidInput))
	}

	b, err := h.service.Update(c.Context(), id, in)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(b)
}

// DELETE /books/:id
func (h *handler) remove(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return sendError(c, err)
	}

	if err := h.service.Delete(c.Context(), id); err != nil {
		return sendError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// parseID membaca :id dari URL. Kalau bukan angka, hasilnya error 400.
func parseID(c fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: id harus berupa angka", ErrInvalidInput)
	}
	return id, nil
}

// sendError adalah satu-satunya tempat yang memetakan error ke status HTTP.
func sendError(c fiber.Ctx, err error) error {
	var status int
	switch {
	case errors.Is(err, ErrInvalidInput):
		status = fiber.StatusBadRequest
	case errors.Is(err, ErrNotFound):
		status = fiber.StatusNotFound
	case errors.Is(err, ErrDuplicateISBN):
		status = fiber.StatusConflict
	default:
		// Error tak terduga: detailnya hanya untuk log, client cukup tahu ada masalah.
		log.Println("book:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "terjadi kesalahan di server"})
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}
```

- **`fiber.Query[int](c, "page", 1)`** membaca `?page=` sebagai angka. Kalau parameter tidak ada atau bukan angka, hasilnya nilai default `1`.
- **`parseID` memakai `strconv.ParseInt`, bukan cara di atas.** Untuk id kita ingin tegas: `/books/abc` adalah kesalahan client (`400`), bukan diam-diam dianggap id lain.
- **`c.Bind().JSON(&in)`** mengisi `in` dari body JSON. Body kosong, JSON rusak, atau tipe yang salah (misalnya `"stock": "tiga"`) semuanya menghasilkan error, yang kita jadikan `400`.
- **Semua handler mengikuti pola yang sama:** baca input → panggil service → kalau error, `sendError` → kalau sukses, kirim hasil. Pola yang konsisten membuat kode mudah dibaca orang lain.
- **Untuk error `500`, pesan asli hanya ditulis ke log.** Pesan error database bisa membocorkan detail internal. Untuk error 400/404/409, pesannya memang ditulis untuk client, jadi aman dikirim.

### 5. `module.go`

```go
package book

import (
	"github.com/go-sqlex/sqlex"
	"github.com/gofiber/fiber/v3"
)

// Register merakit modul book (repository -> service -> handler) lalu memasang route-nya.
func Register(router fiber.Router, db *sqlex.DB) {
	service := &Service{repo: &repository{db: db}}
	h := &handler{service: service}

	books := router.Group("/books")
	books.Get("/", h.list)
	books.Get("/:id", h.get)
	books.Post("/", h.create)
	books.Put("/:id", h.update)
	books.Delete("/:id", h.remove)
}
```

- File ini adalah "tempat perakitan". Bagian lain modul tidak perlu tahu cara membuat dirinya sendiri.
- **`router.Group("/books")`** membuat semua route di bawahnya otomatis berawalan `/books`.
- `main.go` cukup tahu satu fungsi dari modul ini: `book.Register`.

### 6. Daftarkan modul di `cmd/api/main.go`

> ⚠️ **Tulis import-nya DULU, baru pemakaiannya.** Kalau kamu mengetik `book.Register(...)` dan menyimpan file sebelum import-nya ada, fitur auto-import editor bisa menambahkan baris rusak seperti `book "command-line-arguments..."`. Kalau sudah terlanjur, hapus baris itu.

Tambahkan import:

```go
"github.com/rafli024/go-library-api/internal/modules/book"
```

Lalu daftarkan modul setelah route `/health`, sebelum `app.Listen`:

```go
book.Register(app, db)
```

---

## Cara mengecek

### Perhatian untuk Windows PowerShell 5.1

Di PowerShell versi 5.1 (versi bawaan Windows, yang kamu pakai), perintah ini **tidak akan berhasil**:

```powershell
# SALAH di PowerShell 5.1: tanda kutip di dalam JSON dihapus sebelum sampai ke curl
curl.exe -X POST http://localhost:8080/books -H "Content-Type: application/json" -d '{"title":"Belajar Golang"}'
```

Server akan membalas `{"error":"data tidak valid: format JSON salah"}`, karena yang sampai ke server adalah `{title:Belajar Golang}`.

**Solusinya: kirim JSON lewat pipe `|`**, lalu suruh curl membaca body dari situ dengan `-d '@-'`:

```powershell
'{"title":"Belajar Golang","author":"Budi","isbn":"978-1","stock":3}' | curl.exe -i -X POST http://localhost:8080/books -H "Content-Type: application/json" -d '@-'
```

Opsi `-i` menampilkan status HTTP di baris pertama respons. Catatan: lewat pipe di PowerShell 5.1, huruf non-ASCII (misalnya `é`) bisa berubah menjadi `?`. Untuk data seperti itu, pakai aplikasi seperti Postman.

### Skenario uji

Jalankan `go run ./cmd/api`, lalu di terminal lain jalankan perintah berikut **berurutan**. Buat dua buku dulu:

```powershell
'{"title":"Belajar Golang","author":"Budi","isbn":"978-1","stock":3}' | curl.exe -i -X POST http://localhost:8080/books -H "Content-Type: application/json" -d '@-'
'{"title":"Clean Code","author":"Robert Martin","isbn":"978-2","stock":5}' | curl.exe -i -X POST http://localhost:8080/books -H "Content-Type: application/json" -d '@-'
```

Hasil yang diharapkan:

| # | Perintah | Status | Isi respons |
|---|---|---|---|
| 1 | 2 perintah `POST` di atas | `201` | Buku lengkap dengan `id`, `created_at`, `updated_at` |
| 2 | `POST` dengan `"isbn":"978-1"` lagi | `409` | `ISBN sudah terdaftar` |
| 3 | `POST` dengan `"title":"  "` | `400` | `data tidak valid: judul wajib diisi` |
| 4 | `POST` dengan `"stock":-1` | `400` | `data tidak valid: stok tidak boleh negatif` |
| 5 | `POST` dengan `"stock":"tiga"` | `400` | `data tidak valid: format JSON salah` |
| 6 | `curl.exe -i http://localhost:8080/books` | `200` | `data` berisi 2 buku, `total: 2` |
| 7 | `curl.exe -i "http://localhost:8080/books?q=ROBERT"` | `200` | Hanya "Clean Code" |
| 8 | `curl.exe -i "http://localhost:8080/books?page=2&limit=1"` | `200` | Hanya buku ke-2, `page: 2`, `total: 2` |
| 9 | `curl.exe -i "http://localhost:8080/books?limit=1000"` | `200` | `limit: 100` (dibatasi) |
| 10 | `curl.exe -i http://localhost:8080/books/1` | `200` | Buku id 1 |
| 11 | `curl.exe -i http://localhost:8080/books/999` | `404` | `buku tidak ditemukan` |
| 12 | `curl.exe -i http://localhost:8080/books/abc` | `400` | `data tidak valid: id harus berupa angka` |
| 13 | `PUT /books/1` dengan judul baru, ISBN tetap `978-1` | `200` | Judul berubah |
| 14 | `PUT /books/1` dengan `"isbn":"978-2"` | `409` | `ISBN sudah terdaftar` (milik buku lain) |
| 15 | `curl.exe -i -X DELETE http://localhost:8080/books/2` | `204` | Kosong |
| 16 | Perintah `DELETE` yang sama sekali lagi | `404` | `buku tidak ditemukan` |

Contoh perintah `PUT` (nomor 13):

```powershell
'{"title":"Belajar Golang Edisi 2","author":"Budi","isbn":"978-1","stock":4}' | curl.exe -i -X PUT http://localhost:8080/books/1 -H "Content-Type: application/json" -d '@-'
```

> Perintah `GET` dan `DELETE` di tabel tidak punya body, jadi bisa langsung dipakai. URL yang mengandung `?` atau `&` harus diberi tanda kutip `"..."`, karena `&` punya arti khusus di PowerShell.

---

## Error yang sering muncul

| Gejala / pesan error | Penyebab | Solusi |
|---|---|---|
| Import aneh `book "command-line-arguments..."` di `main.go` | Auto-import editor, karena `book.Register` diketik sebelum import-nya ada | Hapus baris itu, tulis import yang benar |
| `{"error":"data tidak valid: format JSON salah"}` padahal JSON-nya terlihat benar | Masalah tanda kutip di PowerShell 5.1 | Kirim JSON lewat pipe dan `-d '@-'` |
| `404` dengan isi teks `Not Found` (bukan JSON) | Modul belum didaftarkan, jadi route-nya tidak ada | Pastikan ada `book.Register(app, db)` di `main.go` |
| `undefined: book.Register` | Nama fungsi ditulis huruf kecil, atau baris pertama file bukan `package book` | Periksa nama fungsi dan nama package |
| `name repository not exported by package book` | Mencoba memakai bagian internal modul dari luar | Ini batas modul yang sedang bekerja. Lewat `book.Service` |
| `unsupported Scan, storing driver.Value type string into type *time.Time` | Kolom waktu di migrasi bertipe `TEXT`, bukan `DATETIME` | Periksa `001_create_books.sql` (di laptop sendiri: perbaiki, hapus `library.db`, jalankan lagi) |
| `{"error":"terjadi kesalahan di server"}` | Error tak terduga | Lihat terminal tempat `go run`, karena detailnya ada di log `book: ...` |

---

## Pertanyaan yang mungkin muncul

**"Kenapa validasi ditaruh di service, bukan di handler?"**

Handler hanya satu dari beberapa jalan masuk ke service. Di tugas 7, modul loan akan memanggil `book.Service` secara langsung. Kalau validasinya ada di handler, jalan lewat loan akan melewati validasi itu. Aturan bisnis harus ada di tempat yang pasti dilewati semua jalan masuk, yaitu service.

**"Kenapa tidak cek dulu dengan `SELECT` apakah ISBN sudah ada, baru `INSERT`?"**

Karena ada celah waktu di antara kedua query. Dua request yang datang bersamaan bisa sama-sama lolos pengecekan `SELECT`, lalu sama-sama melakukan `INSERT`. Constraint `UNIQUE` di database adalah satu-satunya penjaga yang benar-benar bisa diandalkan, jadi kita langsung `INSERT` dan menerjemahkan error-nya.

**"Kenapa `PUT` harus mengirim semua field?"**

`PUT` berarti "ganti seluruh data buku dengan ini". Untuk mengubah sebagian field saja, biasanya dipakai `PATCH`. Itu tidak kita buat sekarang supaya kodenya tetap sederhana.

**"Kenapa repository tidak memakai interface seperti di tutorial lain?"**

Interface berguna kalau ada lebih dari satu implementasi, misalnya repository palsu untuk unit test. Kita belum membutuhkannya. Kalau nanti kita menulis unit test untuk service, saat itulah interface ditambahkan.

---

## Checklist selesai

- [ ] Lima file di `internal/modules/book/` sudah dibuat, `.gitkeep` dihapus
- [ ] `book.Register(app, db)` dipanggil di `main.go`
- [ ] `go build ./...` dan `go vet ./...` tidak ada error
- [ ] Ke-16 skenario uji memberi status yang sesuai tabel
- [ ] Kamu bisa menjelaskan dengan kata-katamu sendiri: kenapa `repository` huruf kecil tapi `Service` huruf besar
- [ ] Commit: `git commit -m "feat: modul book CRUD"`

Berikutnya, **tugas 6**: modul user, yaitu register, login dengan JWT, dan middleware supaya `POST/PUT/DELETE /books` hanya bisa dipakai admin.
