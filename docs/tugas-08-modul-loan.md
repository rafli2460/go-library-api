# Tugas 8: Modul Loan (Peminjaman dan Pengembalian Buku)

## Tujuan

| Method | URL | Siapa | Fungsi | Sukses |
|---|---|---|---|---|
| `POST` | `/loans` | Wajib login | Pinjam buku. Body: `{"book_id": 1}` | `201` |
| `GET` | `/loans/me` | Wajib login | Riwayat pinjaman milik sendiri, terbaru di atas | `200` |
| `POST` | `/loans/:id/return` | Peminjamnya sendiri, atau admin | Kembalikan buku, denda dihitung otomatis | `200` |

**Aturan perpustakaan:**

1. Satu anggota boleh meminjam **maksimal 3 buku** yang belum dikembalikan.
2. Masa pinjam **7 hari**.
3. Denda **Rp1.000 per hari** keterlambatan. Terlambat sebagian hari dihitung 1 hari penuh.
4. Stok buku berkurang 1 saat dipinjam dan bertambah 1 saat dikembalikan.

Tugas ini adalah inti dari "modular monolith": untuk pertama kalinya **satu modul memakai modul lain**.

---

## Konsep yang perlu dipahami dulu

### Loan tidak boleh menyentuh tabel `books`

Saat meminjam, stok buku harus berkurang. Cara yang terlihat paling cepat adalah menulis `UPDATE books SET stock = stock - 1` langsung di modul loan. **Itu dilarang.** Tabel `books` milik modul book, dan hanya modul book yang tahu aturan stok.

Modul loan meminta tolong lewat pintu resmi, yaitu method di `book.Service`:

```
POST /loans
   │
   ▼
loan.handler.borrow
   │
   ▼
loan.Service.Borrow ──── mulai transaksi (tx)
   │   1. hitung pinjaman aktif   → tabel loans  (milik loan)
   │   2. books.TakeStock(tx, id) → tabel books  (lewat book.Service)
   │   3. simpan pinjaman         → tabel loans  (milik loan)
   │
   └── commit: semua tersimpan, ATAU rollback: semua batal
```

Arah ketergantungannya **satu arah**: loan meng-import book, tapi book **tidak pernah** meng-import loan. Kalau keduanya saling meng-import, Go menolak dengan error `import cycle not allowed`.

Kalau suatu hari modul book dipecah menjadi microservice, cukup isi `book.Service.TakeStock` yang diganti menjadi pemanggilan HTTP. Kode loan hampir tidak berubah.

### Transaksi lintas modul

Bayangkan stok sudah dikurangi, lalu menyimpan data pinjaman gagal (misalnya koneksi database putus). Tanpa transaksi, stok berkurang tapi tidak ada yang tercatat meminjam, sehingga buku "hilang" dari sistem.

Karena itu langkah 1–3 di atas dijalankan dalam **satu transaksi**. Transaksi dimulai oleh `loan.Service`, lalu objek transaksinya (`tx`) dikirim ke `book.Service.TakeStock`. Dengan begitu perubahan stok ikut dalam transaksi yang sama.

Pola standar transaksi di Go:

```go
tx, err := s.db.BeginTxx(ctx, nil)
if err != nil {
	return Loan{}, err
}
defer tx.Rollback() // dijalankan otomatis saat fungsi selesai

// ... semua query memakai tx ...
// kalau ada error: cukup `return`, defer di atas membatalkan semuanya

if err := tx.Commit(); err != nil {
	return Loan{}, err
}
```

**Kenapa `defer tx.Rollback()` aman walaupun Commit sudah sukses?** Setelah Commit, transaksi sudah selesai, jadi Rollback tidak melakukan apa-apa (hanya mengembalikan error `sql.ErrTxDone` yang kita abaikan). Dengan satu baris `defer` ini, **setiap** jalan keluar sebelum Commit (semua `return` karena error) otomatis membatalkan transaksi. Kamu tidak perlu menulis `tx.Rollback()` di setiap `if err != nil`.

> Ingat dari tugas 6: di MySQL, `CREATE TABLE` tidak bisa dibatalkan transaksi. Tapi `INSERT`, `UPDATE`, dan `DELETE` **bisa**. Transaksi di tugas ini hanya berisi perintah-perintah itu.

### `sqlex.ExtContext`: satu tipe untuk DB dan transaksi

Fungsi repository yang dipakai di dalam transaksi menerima parameter `q sqlex.ExtContext`. Itu adalah *interface* dari library sqlex yang dipenuhi oleh `*sqlex.DB` **maupun** `*sqlex.Tx`. Jadi fungsi yang sama bisa dipanggil dengan atau tanpa transaksi.

Interface ini tidak punya method `GetContext`, jadi untuk mengambil satu baris kita memakai fungsi package-level:

```go
sqlex.GetContext(ctx, q, &hasil, "SELECT ...", args...)  // q bisa DB atau Tx
```

### Stok tidak boleh minus walau banyak orang meminjam bersamaan

Cara yang **salah**:

```go
// SALAH: ada celah waktu di antara SELECT dan UPDATE
stock := SELECT stock FROM books WHERE id = ?
if stock > 0 {
	UPDATE books SET stock = stock - 1 WHERE id = ?
}
```

Kalau stok tinggal 1 dan dua orang meminjam di detik yang sama, keduanya bisa sama-sama membaca `stock = 1`, lalu keduanya mengurangi. Stok jadi -1. Untungnya `CHECK (stock >= 0)` dari tugas 4 akan menolak, tapi hasilnya error `500`.

Cara yang **benar**, cukup satu perintah:

```sql
UPDATE books SET stock = stock - 1 WHERE id = ? AND stock > 0
```

MySQL mengunci baris buku selama `UPDATE` berjalan. Orang kedua menunggu, lalu melihat `stock = 0`, sehingga kondisi `stock > 0` tidak terpenuhi dan tidak ada baris yang berubah. Dari `RowsAffected()` kita tahu hasilnya: `1` berarti berhasil, `0` berarti stok habis (atau bukunya tidak ada).

### Foreign key

```sql
CONSTRAINT fk_loans_book FOREIGN KEY (book_id) REFERENCES books (id)
```

Foreign key adalah aturan di database: `loans.book_id` **harus** berisi id yang memang ada di tabel `books`. Akibatnya:

- Pinjaman untuk buku yang tidak ada tidak bisa tersimpan.
- Buku yang pernah dipinjam **tidak bisa dihapus**. MySQL menolak dengan error `1451`. Modul book menerjemahkannya menjadi `409` dengan pesan yang jelas.

Kalau buku yang masih dipinjam boleh dihapus, nanti pengembaliannya gagal karena stoknya tidak bisa dikembalikan ke buku yang sudah tidak ada. Untuk "menghapus" buku yang punya riwayat, cukup ubah stoknya menjadi `0` lewat `PUT`.

### Kolom yang boleh kosong: `*time.Time`

`returned_at` kosong (`NULL`) selama buku belum dikembalikan. Tipe `time.Time` tidak bisa menampung `NULL`, jadi field-nya bertipe **pointer** `*time.Time`:

- `nil` berarti belum dikembalikan, dan di JSON tampil sebagai `null`.
- Setelah dikembalikan, isinya waktu pengembalian.

### Pinjaman orang lain: jawab 404, bukan 403

Kalau Siti mencoba mengembalikan pinjaman milik Budi, server menjawab `404 peminjaman tidak ditemukan`, bukan `403`. Dengan `403`, Siti jadi tahu bahwa pinjaman dengan id itu ada. Dengan `404`, Siti tidak bisa membedakan "milik orang lain" dengan "tidak ada", jadi dia tidak bisa mengintip data orang lain dengan menebak-nebak id.

Admin (pustakawan) boleh mengembalikan pinjaman siapa saja, karena di perpustakaan sungguhan pengembalian diproses di meja petugas.

### Unit test pertama

Rumus denda adalah logika murni: masukan dua waktu, keluar angka. Logika seperti ini paling mudah dan paling penting untuk dites, karena salah pembulatan satu hari berarti denda salah untuk semua orang.

File yang namanya berakhiran `_test.go` berisi test. Jalankan semuanya dengan:

```powershell
go test ./...
```

File test **tidak** ikut masuk ke binary aplikasi.

---

## Langkah

### 0. Perbaikan kecil dari tugas 7

1. **`.env.example` belum punya baris `JWT_SECRET`.** Orang yang menyalin file contoh akan langsung terkena error saat `docker compose up`. Tambahkan:
   ```
   # Secret untuk tanda tangan token login. Wajib minimal 32 karakter.
   # Buat dengan perintah di docs/tugas-07-modul-user.md, langkah 2.
   JWT_SECRET=
   ```
2. **Empat file di modul user belum dirapikan `gofmt`**: `handler.go`, `module.go`, `repository.go`, `service.go`. Jalankan `gofmt -w .` (langkah 9 nanti juga melakukannya).
3. **Opsional, merapikan nama:** di `user/model.go`, `CreateAt` sebaiknya `CreatedAt`. Di `user/handler.go` dan `user/module.go`, `h.Login` sebaiknya `h.login` (huruf kecil), karena handler tidak dipakai dari luar package. Kolom `password` di tabel `users` biarkan saja: isinya memang hash dan tidak pernah dikirim ke client (`json:"-"`). Mengganti namanya butuh migrasi baru, karena file `002` sudah jalan.

### 1. `migrations/003_create_loans.sql`

```sql
CREATE TABLE loans (
    id          BIGINT   NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id     BIGINT   NOT NULL,
    book_id     BIGINT   NOT NULL,
    borrowed_at DATETIME NOT NULL,
    due_at      DATETIME NOT NULL,
    returned_at DATETIME NULL,
    fine        INT      NOT NULL DEFAULT 0 CHECK (fine >= 0),
    INDEX idx_loans_user_returned (user_id, returned_at),
    CONSTRAINT fk_loans_user FOREIGN KEY (user_id) REFERENCES users (id),
    CONSTRAINT fk_loans_book FOREIGN KEY (book_id) REFERENCES books (id)
);
```

- **`user_id` dan `book_id` harus `BIGINT`**, sama persis dengan tipe `id` di tabel yang dirujuk. Kalau berbeda (misalnya `INT`), MySQL menolak membuat foreign key.
- **`returned_at DATETIME NULL`**: boleh kosong.
- **`INDEX idx_loans_user_returned`** mempercepat query "berapa pinjaman aktif milik user ini" (`WHERE user_id = ? AND returned_at IS NULL`), yang dijalankan setiap kali ada yang meminjam.
- Index dan foreign key ditulis **di dalam** `CREATE TABLE`, jadi file ini tetap satu perintah SQL (aturan dari tugas 6).

### 2. Tambahan di modul book

#### `book/model.go`: dua error baru

Tambahkan ke dalam blok `var (...)`:

```go
	ErrOutOfStock    = errors.New("stok buku habis")
	ErrInUse         = errors.New("buku tidak bisa dihapus karena tercatat di data peminjaman")
```

#### `book/repository.go`

**a.** Di fungsi `remove`, error dari `DELETE` sekarang diterjemahkan:

```go
	res, err := r.db.ExecContext(ctx, "DELETE FROM books WHERE id = ?", id)
	if err != nil {
		return translateError(err) // sebelumnya: return err
	}
```

**b.** Ganti bagian MySQL di `translateError` supaya mengenali dua kode error:

```go
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		switch mysqlErr.Number {
		case 1062: // ER_DUP_ENTRY: nilai UNIQUE dobel
			return ErrDuplicateISBN
		case 1451: // ER_ROW_IS_REFERENCED_2: baris masih dirujuk foreign key (tabel loans)
			return ErrInUse
		}
	}
	return err
```

**c.** Tambahkan dua fungsi di akhir file:

```go
// takeStock mengurangi stok 1, hanya kalau stok masih ada. Cukup satu UPDATE:
// MySQL mengunci baris buku selama UPDATE, jadi dua peminjam bersamaan tidak bisa membuat stok minus.
func (r *repository) takeStock(ctx context.Context, tx sqlex.ExtContext, id int64) error {
	res, err := tx.ExecContext(ctx, "UPDATE books SET stock = stock - 1 WHERE id = ? AND stock > 0", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}

	// Tidak ada baris yang berubah: bukunya tidak ada, atau stoknya 0. Cek yang mana.
	var exists bool
	if err := sqlex.GetContext(ctx, tx, &exists, "SELECT EXISTS(SELECT 1 FROM books WHERE id = ?)", id); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return ErrOutOfStock
}

func (r *repository) returnStock(ctx context.Context, tx sqlex.ExtContext, id int64) error {
	res, err := tx.ExecContext(ctx, "UPDATE books SET stock = stock + 1 WHERE id = ?", id)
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
```

Kedua fungsi ini memakai `tx` dari parameter, **bukan** `r.db`. Kalau memakai `r.db`, query-nya berjalan di luar transaksi milik loan, dan rollback tidak akan membatalkannya.

#### `book/service.go`: pintu untuk modul loan

Tambahkan import `"github.com/go-sqlex/sqlex"`, lalu tambahkan dua method:

```go
// TakeStock dan ReturnStock adalah pintu untuk modul loan. Keduanya berjalan di dalam
// transaksi milik pemanggil (tx), supaya perubahan stok dan data peminjaman
// tersimpan bersama-sama atau batal bersama-sama.
func (s *Service) TakeStock(ctx context.Context, tx sqlex.ExtContext, id int64) error {
	return s.repo.takeStock(ctx, tx, id)
}

func (s *Service) ReturnStock(ctx context.Context, tx sqlex.ExtContext, id int64) error {
	return s.repo.returnStock(ctx, tx, id)
}
```

#### `book/handler.go`: buku yang tidak bisa dihapus → 409

Di `sendError`, ubah baris `ErrDuplicateISBN` menjadi:

```go
	case errors.Is(err, ErrDuplicateISBN), errors.Is(err, ErrInUse):
		status = fiber.StatusConflict
```

#### `book/module.go`: kembalikan Service, dan pakai pointer

```go
package book

import (
	"github.com/go-sqlex/sqlex"
	"github.com/gofiber/fiber/v3"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

// Register memasang route book dan mengembalikan Service-nya, supaya modul lain (loan) bisa memakainya.
func Register(router fiber.Router, db *sqlex.DB, a *auth.Auth) *Service {
	service := &Service{repo: &repository{db: db}}
	h := &handler{service: service}

	books := router.Group("/books")
	books.Get("/", h.list)
	books.Get("/:id", h.get)
	books.Post("/", a.Required(), auth.AdminOnly, h.create)
	books.Put("/:id", a.Required(), auth.AdminOnly, h.update)
	books.Delete("/:id", a.Required(), auth.AdminOnly, h.remove)

	return service
}
```

Dua perubahan:

- **Return `*Service`.** Modul loan butuh `book.Service`, dan `Register` adalah satu-satunya tempat Service itu dibuat. `main.go` menerimanya lalu meneruskannya ke loan.
- **`a auth.Auth` menjadi `a *auth.Auth`.** Di tugas 7 kamu menulis `book.Register(app, db, *a)` dengan parameter `a auth.Auth`. Kodenya jalan, tapi `*a` membuat **salinan** struct `Auth`. Modul user memakai pointer (`*auth.Auth`). Semua modul sebaiknya memakai objek `Auth` yang sama, jadi samakan semuanya menjadi pointer.

### 3. `internal/shared/auth/auth.go`: method `IsAdmin`

Tambahkan method ini, lalu pakai di `AdminOnly`:

```go
func (u User) IsAdmin() bool {
	return u.Role == "admin"
}

func AdminOnly(c fiber.Ctx) error {
	if !CurrentUser(c).IsAdmin() {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "khusus admin"})
	}
	return c.Next()
}
```

Modul loan juga perlu mengecek admin. Dengan `IsAdmin()`, teks `"admin"` hanya ditulis di satu tempat. Kalau suatu hari namanya berubah (misalnya `"librarian"`), cukup diubah di sini.

### 4. Modul loan

Hapus `internal/modules/loan/.gitkeep`, lalu buat file-file berikut.

#### `model.go`

```go
package loan

import (
	"errors"
	"fmt"
	"time"
)

type Loan struct {
	ID         int64      `db:"id"          json:"id"`
	UserID     int64      `db:"user_id"     json:"user_id"`
	BookID     int64      `db:"book_id"     json:"book_id"`
	BorrowedAt time.Time  `db:"borrowed_at" json:"borrowed_at"`
	DueAt      time.Time  `db:"due_at"      json:"due_at"`
	ReturnedAt *time.Time `db:"returned_at" json:"returned_at"` // nil (JSON: null) = belum dikembalikan
	Fine       int        `db:"fine"        json:"fine"`        // denda dalam rupiah
}

type BorrowInput struct {
	BookID int64 `json:"book_id"`
}

var (
	ErrNotFound        = errors.New("peminjaman tidak ditemukan")
	ErrLimitReached    = fmt.Errorf("maksimal %d buku boleh dipinjam bersamaan", maxActiveLoans)
	ErrAlreadyReturned = errors.New("buku ini sudah dikembalikan")
	ErrInvalidInput    = errors.New("data tidak valid")
)
```

`ErrLimitReached` memakai `fmt.Errorf` supaya angka di pesannya selalu sama dengan konstanta `maxActiveLoans` (didefinisikan di `service.go`). Kalau batasnya diubah menjadi 5, pesannya ikut berubah.

#### `repository.go`

```go
package loan

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/go-sqlex/sqlex"
)

type repository struct {
	db *sqlex.DB
}

// Fungsi yang menerima q dipakai di dalam transaksi: q adalah *sqlex.Tx milik service.
// sqlex.ExtContext adalah interface yang dipenuhi *sqlex.DB maupun *sqlex.Tx.

func (r *repository) countActive(ctx context.Context, q sqlex.ExtContext, userID int64) (int, error) {
	var n int
	err := sqlex.GetContext(ctx, q, &n, "SELECT COUNT(*) FROM loans WHERE user_id = ? AND returned_at IS NULL", userID)
	return n, err
}

func (r *repository) create(ctx context.Context, q sqlex.ExtContext, userID, bookID int64, borrowedAt, dueAt time.Time) (int64, error) {
	res, err := q.ExecContext(ctx, "INSERT INTO loans (user_id, book_id, borrowed_at, due_at) VALUES (?, ?, ?, ?)", userID, bookID, borrowedAt, dueAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// getForUpdate mengunci baris pinjaman sampai transaksi selesai, supaya dua request
// pengembalian yang datang bersamaan tidak bisa sama-sama lolos.
func (r *repository) getForUpdate(ctx context.Context, q sqlex.ExtContext, id int64) (Loan, error) {
	var l Loan
	err := sqlex.GetContext(ctx, q, &l, "SELECT * FROM loans WHERE id = ? FOR UPDATE", id)
	return l, translateError(err)
}

func (r *repository) markReturned(ctx context.Context, q sqlex.ExtContext, id int64, returnedAt time.Time, fine int) error {
	_, err := q.ExecContext(ctx, "UPDATE loans SET returned_at = ?, fine = ? WHERE id = ?", returnedAt, fine, id)
	return err
}

func (r *repository) getByID(ctx context.Context, id int64) (Loan, error) {
	var l Loan
	err := r.db.GetContext(ctx, &l, "SELECT * FROM loans WHERE id = ?", id)
	return l, translateError(err)
}

func (r *repository) listByUser(ctx context.Context, userID int64) ([]Loan, error) {
	loans := []Loan{}
	err := r.db.SelectContext(ctx, &loans, "SELECT * FROM loans WHERE user_id = ? ORDER BY id DESC", userID)
	return loans, err
}

func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
```

- **`FOR UPDATE`** mengunci baris yang dibaca sampai transaksi selesai. Kalau Budi menekan tombol "kembalikan" dua kali dengan cepat, request kedua menunggu sampai request pertama selesai, lalu melihat `returned_at` sudah terisi dan mendapat `409`. Tanpa kunci ini, keduanya bisa lolos dan stok bertambah 2 padahal bukunya hanya satu.
- **Tidak ada satu pun query yang menyebut tabel `books`.** Semua urusan stok lewat `book.Service`.

#### `service.go`

```go
package loan

import (
	"context"
	"fmt"
	"time"

	"github.com/go-sqlex/sqlex"
	"github.com/rafli024/go-library-api/internal/modules/book"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

// Aturan peminjaman perpustakaan.
const (
	maxActiveLoans = 3
	loanPeriod     = 7 * 24 * time.Hour
	finePerDay     = 1000 // rupiah
)

type Service struct {
	db    *sqlex.DB     // untuk memulai transaksi
	repo  *repository   // tabel loans
	books *book.Service // pintu resmi ke modul book; loan TIDAK menyentuh tabel books langsung
}

func (s *Service) Borrow(ctx context.Context, userID, bookID int64) (Loan, error) {
	if bookID <= 0 {
		return Loan{}, fmt.Errorf("%w: book_id wajib diisi", ErrInvalidInput)
	}

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Loan{}, err
	}
	defer tx.Rollback() // batalkan semua kalau keluar sebelum Commit; setelah Commit, baris ini tidak berefek

	// ponytail: cek batas lalu insert tidak dikunci per user. Dua request pinjam dari user yang sama
	// pada detik yang sama bisa sama-sama lolos (jadi 4 pinjaman). Kalau itu jadi masalah,
	// tambahkan kunci per user (misalnya GET_LOCK) sebelum menghitung.
	active, err := s.repo.countActive(ctx, tx, userID)
	if err != nil {
		return Loan{}, err
	}
	if active >= maxActiveLoans {
		return Loan{}, ErrLimitReached
	}

	if err := s.books.TakeStock(ctx, tx, bookID); err != nil {
		return Loan{}, err // book.ErrNotFound atau book.ErrOutOfStock
	}

	now := time.Now().UTC().Truncate(time.Second) // DATETIME hanya menyimpan sampai detik
	id, err := s.repo.create(ctx, tx, userID, bookID, now, now.Add(loanPeriod))
	if err != nil {
		return Loan{}, err
	}

	if err := tx.Commit(); err != nil {
		return Loan{}, err
	}
	return s.repo.getByID(ctx, id)
}

// Return mengembalikan buku. Yang boleh: peminjamnya sendiri, atau admin.
func (s *Service) Return(ctx context.Context, user auth.User, loanID int64) (Loan, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Loan{}, err
	}
	defer tx.Rollback()

	l, err := s.repo.getForUpdate(ctx, tx, loanID)
	if err != nil {
		return Loan{}, err
	}
	if l.UserID != user.ID && !user.IsAdmin() {
		return Loan{}, ErrNotFound // pinjaman orang lain: jawab "tidak ada", jangan bocorkan bahwa id itu ada
	}
	if l.ReturnedAt != nil {
		return Loan{}, ErrAlreadyReturned
	}

	now := time.Now().UTC().Truncate(time.Second)
	if err := s.repo.markReturned(ctx, tx, l.ID, now, calculateFine(l.DueAt, now)); err != nil {
		return Loan{}, err
	}
	if err := s.books.ReturnStock(ctx, tx, l.BookID); err != nil {
		return Loan{}, err
	}

	if err := tx.Commit(); err != nil {
		return Loan{}, err
	}
	return s.repo.getByID(ctx, l.ID)
}

func (s *Service) ListMine(ctx context.Context, userID int64) ([]Loan, error) {
	return s.repo.listByUser(ctx, userID)
}

// calculateFine: Rp1.000 per hari terlambat. Terlambat sebagian hari dihitung 1 hari penuh.
func calculateFine(dueAt, returnedAt time.Time) int {
	late := returnedAt.Sub(dueAt)
	if late <= 0 {
		return 0
	}
	const day = 24 * time.Hour
	days := (late + day - 1) / day // pembagian bulat ke atas
	return int(days) * finePerDay
}
```

Penjelasan:

- **Aturan bisnis ada di konstanta** di atas file. Siapa pun yang membaca kode langsung tahu batas pinjam, masa pinjam, dan besar denda tanpa mencari angka di tengah fungsi.
- **Urutan di `Borrow` disengaja:** cek batas dulu (murah, hanya membaca), baru mengurangi stok. Kalau batas sudah tercapai, kita tidak perlu menyentuh tabel books sama sekali.
- **`err` dari `TakeStock` dikembalikan apa adanya.** Isinya `book.ErrNotFound` atau `book.ErrOutOfStock`, yaitu error resmi modul book. Handler loan yang memutuskan status HTTP-nya.
- **`time.Now().UTC()`**: semua waktu disimpan dalam UTC, sama seperti `CURRENT_TIMESTAMP` di container MySQL. Di JSON tampil dengan akhiran `Z`, jadi jamnya terlihat 7 jam lebih awal dari WIB. Itu normal; mengubah ke zona waktu lokal adalah tugas tampilan (frontend).
- **`.Truncate(time.Second)`**: kolom `DATETIME` hanya menyimpan sampai detik. Memotong milidetik di Go membuat nilai yang disimpan sama persis dengan nilai yang dipakai untuk menghitung `due_at`.
- **Rumus pembulatan ke atas `(late + day - 1) / day`.** Pembagian bilangan bulat di Go selalu membulatkan ke bawah: telat 1 detik ÷ 1 hari = 0. Menambahkan `day - 1` sebelum membagi membuat setiap sisa, sekecil apa pun, naik menjadi 1 hari.
- **Komentar `ponytail:`** mencatat batasan yang sengaja dibiarkan: dua request pinjam dari user yang sama di detik yang sama bisa sama-sama lolos cek batas. Stok tetap aman (dijaga `UPDATE ... AND stock > 0`), hanya batas 3 buku yang bisa terlewati. Untuk perpustakaan kecil ini bisa diterima.

#### `service_test.go`

```go
package loan

import (
	"testing"
	"time"
)

func TestCalculateFine(t *testing.T) {
	due := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		returned time.Time
		want     int
	}{
		{"dikembalikan lebih awal", due.Add(-48 * time.Hour), 0},
		{"tepat waktu", due, 0},
		{"telat 1 detik dihitung 1 hari", due.Add(time.Second), 1000},
		{"telat tepat 1 hari", due.Add(24 * time.Hour), 1000},
		{"telat 1 hari 1 detik dihitung 2 hari", due.Add(24*time.Hour + time.Second), 2000},
		{"telat 3 hari", due.Add(72 * time.Hour), 3000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := calculateFine(due, tt.returned); got != tt.want {
				t.Errorf("calculateFine() = %d, seharusnya %d", got, tt.want)
			}
		})
	}
}
```

- Ini disebut **table-driven test**, gaya test yang paling umum di Go. Setiap baris tabel adalah satu kasus: nama, masukan, dan hasil yang diharapkan. Menambah kasus cukup menambah satu baris.
- Kasus yang dipilih adalah **batas-batasnya**: tepat waktu, telat 1 detik, tepat 1 hari, dan 1 hari lebih 1 detik. Bug pembulatan hampir selalu muncul di batas seperti ini.
- Test berada di `package loan` yang sama, jadi bisa memanggil `calculateFine` walaupun namanya huruf kecil.

#### `handler.go`

```go
package loan

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/rafli024/go-library-api/internal/modules/book"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

type handler struct {
	service *Service
}

// POST /loans  body: {"book_id": 1}
func (h *handler) borrow(c fiber.Ctx) error {
	var in BorrowInput
	if err := c.Bind().JSON(&in); err != nil {
		return sendError(c, fmt.Errorf("%w: format JSON salah", ErrInvalidInput))
	}

	l, err := h.service.Borrow(c.Context(), auth.CurrentUser(c).ID, in.BookID)
	if err != nil {
		return sendError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(l)
}

// POST /loans/:id/return
func (h *handler) returnBook(c fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return sendError(c, fmt.Errorf("%w: id harus berupa angka", ErrInvalidInput))
	}

	l, err := h.service.Return(c.Context(), auth.CurrentUser(c), id)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(l)
}

// GET /loans/me
func (h *handler) mine(c fiber.Ctx) error {
	loans, err := h.service.ListMine(c.Context(), auth.CurrentUser(c).ID)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(loans)
}

// sendError juga menangani error dari modul book, karena Borrow dan Return memanggil book.Service.
func sendError(c fiber.Ctx, err error) error {
	var status int
	switch {
	case errors.Is(err, ErrInvalidInput):
		status = fiber.StatusBadRequest
	case errors.Is(err, ErrNotFound), errors.Is(err, book.ErrNotFound):
		status = fiber.StatusNotFound
	case errors.Is(err, ErrLimitReached), errors.Is(err, ErrAlreadyReturned), errors.Is(err, book.ErrOutOfStock):
		status = fiber.StatusConflict
	default:
		log.Println("loan:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "terjadi kesalahan di server"})
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}
```

- **Handler bernama `returnBook`, bukan `return`**, karena `return` adalah kata kunci Go.
- **`book.ErrNotFound` dan `book.ErrOutOfStock` boleh dipakai di sini**, karena keduanya diekspor (huruf besar) dan memang bagian dari "kontrak" `book.Service`.
- **`user_id` diambil dari token**, tidak dari body. Kalau diambil dari body, siapa pun bisa meminjam atas nama orang lain.

#### `module.go`

```go
package loan

import (
	"github.com/go-sqlex/sqlex"
	"github.com/gofiber/fiber/v3"
	"github.com/rafli024/go-library-api/internal/modules/book"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

func Register(router fiber.Router, db *sqlex.DB, a *auth.Auth, books *book.Service) {
	service := &Service{db: db, repo: &repository{db: db}, books: books}
	h := &handler{service: service}

	loans := router.Group("/loans", a.Required()) // semua route di bawah /loans wajib login
	loans.Post("/", h.borrow)
	loans.Get("/me", h.mine)
	loans.Post("/:id/return", h.returnBook)
}
```

**`router.Group("/loans", a.Required())`** memasang middleware untuk seluruh grup, jadi tidak perlu ditulis di setiap route seperti di modul book. Cara ini cocok karena **semua** route loan wajib login.

### 5. `cmd/api/main.go`

> ⚠️ Tulis import-nya **dulu**, baru pemakaiannya.

Tambahkan import:

```go
"github.com/rafli024/go-library-api/internal/modules/loan"
```

Lalu ganti bagian pendaftaran modul:

```go
	books := book.Register(app, db, a)
	user.Register(app, db, a)
	loan.Register(app, db, a, books)
```

Perhatikan `a`, **bukan** `*a`.

`main.go` adalah satu-satunya tempat yang tahu cara merakit semua modul. Modul loan tidak membuat `book.Service` sendiri; ia menerima yang sudah jadi dari `main`. Dengan begitu loan dan book memakai Service yang **sama**.

### 6. Rapikan, build, dan test

```powershell
gofmt -w .
go build ./...
go vet ./...
go test ./...
```

Hasil `go test ./...` yang diharapkan (urutan baris bisa berbeda):

```
ok   github.com/rafli024/go-library-api/internal/modules/loan   0.6s
?    github.com/rafli024/go-library-api/internal/modules/book   [no test files]
...
```

**Coba rusak rumusnya** untuk membuktikan test-nya bekerja: ganti `days := (late + day - 1) / day` menjadi `days := late / day`, lalu jalankan `go test ./...` lagi. Hasilnya harus `FAIL` dengan pesan seperti:

```
--- FAIL: TestCalculateFine/telat_1_detik_dihitung_1_hari
    service_test.go:27: calculateFine() = 0, seharusnya 1000
```

Kembalikan rumusnya setelah itu. Test yang tidak pernah bisa gagal tidak berguna.

---

## Cara mengecek

Jalankan `docker compose up --build`. Di log harus muncul `migrasi 003_create_loans.sql selesai`.

### Persiapan di PowerShell

Salin blok ini ke **satu** jendela PowerShell. Fungsi-fungsinya hanya hidup selama jendela itu terbuka.

```powershell
$base = "http://localhost:8080"

function Api($method, $path, $token, $body) {
    $h = @("-H", "Content-Type: application/json")
    if ($token) { $h += @("-H", "Authorization: Bearer $token") }
    if ($body) { $body | curl.exe -s -i -X $method "$base$path" @h -d '@-' }
    else { curl.exe -s -i -X $method "$base$path" @h }
    ""
}

function Login($email, $password) {
    $body = '{"email":"' + $email + '","password":"' + $password + '"}'
    ($body | curl.exe -s -X POST "$base/users/login" -H "Content-Type: application/json" -d '@-' | ConvertFrom-Json).token
}

function NewBook($token, $body) {
    ($body | curl.exe -s -X POST "$base/books" -H "Content-Type: application/json" -H "Authorization: Bearer $token" -d '@-' | ConvertFrom-Json).id
}
```

- **`Api`** mengirim request dan menampilkan status + isi respons. Urutan argumennya: method, path, token (atau `$null`), body (boleh dikosongkan).
- **`Login`** dan **`NewBook`** langsung mengambil `token` / `id` dari respons dengan `ConvertFrom-Json`.

Buat akun kedua, login, dan buat empat buku. Ganti email dan password dengan akun yang kamu buat di tugas 7:

```powershell
Api POST /users/register $null '{"name":"Siti","email":"siti@mail.com","password":"rahasia123"}'

$admin = Login "admin@mail.com" "admin12345"
$budi  = Login "budi@mail.com" "rahasia123"
$siti  = Login "siti@mail.com" "rahasia123"

$bookA = NewBook $admin '{"title":"Belajar Golang","author":"Budi","isbn":"978-A","stock":2}'
$bookB = NewBook $admin '{"title":"Clean Code","author":"Robert Martin","isbn":"978-B","stock":1}'
$bookC = NewBook $admin '{"title":"Buku C","author":"Penulis C","isbn":"978-C","stock":5}'
$bookD = NewBook $admin '{"title":"Buku D","author":"Penulis D","isbn":"978-D","stock":5}'
"buku: $bookA $bookB $bookC $bookD"
```

Baris terakhir harus menampilkan **empat angka**. Kalau ada yang kosong, ISBN-nya mungkin sudah pernah dipakai (ganti ISBN-nya), atau `$admin` kosong karena login gagal.

### Skenario uji

Jalankan **berurutan**, karena setiap langkah bergantung pada langkah sebelumnya.

| # | Perintah | Status | Isi respons |
|---|---|---|---|
| 1 | `Api POST /loans $null ('{"book_id":' + $bookA + '}')` | `401` | `login diperlukan` |
| 2 | `Api POST /loans $budi '{"book_id":0}'` | `400` | `book_id wajib diisi` |
| 3 | `Api POST /loans $budi '{"book_id":999999}'` | `404` | `buku tidak ditemukan` |
| 4 | `Api POST /loans $budi ('{"book_id":' + $bookA + '}')` | `201` | `due_at` = `borrowed_at` + 7 hari, `returned_at: null`, `fine: 0`. **Catat `id`-nya** |
| 5 | `Api GET "/books/$bookA"` | `200` | `stock: 1` (tadinya 2) |
| 6 | `Api POST /loans $siti ('{"book_id":' + $bookB + '}')` | `201` | Siti meminjam satu-satunya Buku B |
| 7 | `Api POST /loans $budi ('{"book_id":' + $bookB + '}')` | `409` | `stok buku habis` |
| 8 | `Api POST /loans $budi ('{"book_id":' + $bookA + '}')` | `201` | Budi pinjam salinan kedua Buku A. **Catat `id`-nya** |
| 9 | `Api POST /loans $budi ('{"book_id":' + $bookC + '}')` | `201` | Pinjaman ke-3 Budi. **Catat `id`-nya** |
| 10 | `Api POST /loans $budi ('{"book_id":' + $bookD + '}')` | `409` | `maksimal 3 buku boleh dipinjam bersamaan` |
| 11 | `Api GET /loans/me $budi` | `200` | 3 pinjaman, id terbesar paling atas |

Simpan id yang dicatat, misalnya:

```powershell
$p4 = 1   # ganti dengan id dari langkah 4
$p8 = 3   # ganti dengan id dari langkah 8
$p9 = 4   # ganti dengan id dari langkah 9
```

Lanjutkan:

| # | Perintah | Status | Isi respons |
|---|---|---|---|
| 12 | `Api POST "/loans/$p4/return" $siti` | `404` | `peminjaman tidak ditemukan` (milik Budi, bukan Siti) |
| 13 | `Api POST "/loans/$p4/return" $budi` | `200` | `returned_at` terisi, `fine: 0` |
| 14 | `Api GET "/books/$bookA"` | `200` | `stock: 1` (2 − 1 − 1 + 1) |
| 15 | `Api POST "/loans/$p4/return" $budi` | `409` | `buku ini sudah dikembalikan` |
| 16 | `Api POST /loans/abc/return $budi` | `400` | `id harus berupa angka` |
| 17 | `Api POST /loans/999999/return $budi` | `404` | `peminjaman tidak ditemukan` |
| 18 | `Api POST /loans $budi ('{"book_id":' + $bookD + '}')` | `201` | Sekarang bisa, karena satu pinjaman sudah dikembalikan |
| 19 | `Api POST "/loans/$p8/return" $admin` | `200` | Admin boleh memproses pengembalian milik Budi |
| 20 | Lihat "Menguji denda" di bawah | `200` | `fine: 3000` |
| 21 | `Api DELETE "/books/$bookA" $admin` | `409` | `buku tidak bisa dihapus karena tercatat di data peminjaman` |
| 22 | `Api GET /loans/me $siti` | `200` | Hanya pinjaman Siti (Buku B), tidak ada milik Budi |

### Menguji denda (langkah 20)

Supaya tidak perlu menunggu 7 hari, mundurkan jatuh tempo pinjaman `$p9` langsung di database. Masukkan `DB_PASSWORD` dari `.env` saat diminta, dan ganti `4` dengan id `$p9`:

```powershell
docker compose exec mysql mysql -u library -p library -e "UPDATE loans SET due_at = DATE_SUB(UTC_TIMESTAMP(), INTERVAL 50 HOUR) WHERE id = 4;"
```

Lalu kembalikan:

```powershell
Api POST "/loans/$p9/return" $budi
```

`fine` harus **3000**. Jatuh tempo dimundurkan 50 jam, yaitu 2 hari 2 jam. Sisa 2 jam dihitung 1 hari penuh, jadi totalnya 3 hari × Rp1.000.

> Mengubah data langsung lewat SQL seperti ini **hanya untuk pengujian** di laptop sendiri.

### Unit test

```powershell
go test ./...
```

Baris modul loan harus `ok`.

---

## Error yang sering muncul

| Gejala / pesan error | Penyebab | Solusi |
|---|---|---|
| `cannot use *a (variable of struct type auth.Auth) as *auth.Auth value in argument to book.Register` | `main.go` masih memakai `*a` | Ganti menjadi `book.Register(app, db, a)` |
| `undefined: books` | Hasil `book.Register` belum disimpan ke variabel | `books := book.Register(app, db, a)` |
| `import cycle not allowed` | Modul book meng-import modul loan | Book tidak boleh tahu soal loan. Arah import hanya loan → book |
| `Referencing column 'user_id' and referenced column 'id' in foreign key constraint 'fk_loans_user' are incompatible` | Tipe kolom di `loans` berbeda dengan `id` di tabel yang dirujuk | Pakai `BIGINT` untuk `user_id` dan `book_id`. Di laptop sendiri, setelah migrasi gagal: `docker compose down -v`, lalu jalankan ulang |
| `unsupported Scan, storing driver.Value type <nil> into type *time.Time` | `ReturnedAt` bertipe `time.Time`, bukan `*time.Time` | Ubah menjadi `*time.Time` |
| Stok tidak kembali setelah pengembalian, atau stok berkurang walau peminjaman gagal | Query stok memakai `r.db`, bukan `tx` | `takeStock` dan `returnStock` harus memakai `tx` dari parameter |
| `401 login diperlukan` di semua `/loans` | Token kosong; `$budi` hilang karena membuka jendela PowerShell baru | Jalankan lagi blok persiapan dan `Login` |
| `500` dan di log `loan: Error 1451 ...` saat menghapus buku | `remove` belum memanggil `translateError`, atau `case 1451` belum ditambahkan | Lihat langkah 2, bagian `repository.go` |
| `go test` menampilkan `[no test files]` untuk loan | Nama file test tidak berakhiran `_test.go` | Nama file harus persis `service_test.go` |

---

## Pertanyaan yang mungkin muncul

**"Kenapa riwayat pinjaman hanya berisi `book_id`, tanpa judul buku? Bukankah tinggal `JOIN books`?"**

`JOIN books` di modul loan berarti loan membaca tabel milik book, dan itu melanggar aturan utama. Kalau nanti book dipecah menjadi microservice dengan database sendiri, `JOIN` itu langsung rusak. Untuk sekarang, client bisa memanggil `GET /books/:id` untuk detail bukunya. Kalau judul memang wajib ada di riwayat, caranya adalah menambah method seperti `book.Service.GetMany(ids)` lalu menggabungkan hasilnya di loan. Itu belum kita butuhkan.

**"Mengirim `tx` ke `book.Service` bukankah membocorkan urusan database ke luar modul?"**

Ya, sedikit. Ini kompromi yang umum di modular monolith: semua modul berbagi satu database, jadi satu transaksi bersama adalah cara paling sederhana dan paling aman untuk menjaga data konsisten. Kalau modul dipecah menjadi microservice, transaksi lintas service tidak mungkin lagi, dan diganti dengan pola lain (misalnya *saga*: kurangi stok, lalu kalau menyimpan pinjaman gagal, kirim perintah untuk mengembalikan stok). Pola itu jauh lebih rumit, dan itu salah satu alasan banyak tim memulai dari modular monolith.

**"Bukankah foreign key antar modul juga melanggar batas modul?"**

Ini juga kompromi. Foreign key tidak membuat kode loan membaca tabel books, tapi membuat database menjaga hubungan antar-tabel. Untuk sekarang, manfaatnya lebih besar: buku yang masih tercatat di peminjaman tidak bisa terhapus tanpa sengaja. Saat modul dipecah ke database terpisah, foreign key ini harus dihapus, dan penjagaannya pindah ke kode.

**"Kenapa denda dihitung di Go, bukan dengan SQL `DATEDIFF`?"**

Supaya bisa dites tanpa database. `calculateFine` adalah fungsi biasa, jadi `go test` bisa mengeceknya dalam hitungan milidetik. Aturan bisnis yang ditulis di SQL hanya bisa dites dengan database yang menyala.

**"Bolehkah satu anggota meminjam buku yang sama dua kali?"**

Boleh, selama stoknya ada (langkah 8 di skenario uji). Kalau perpustakaanmu tidak mengizinkan, tambahkan pengecekan di `Borrow` sebelum `TakeStock`: hitung pinjaman aktif user untuk `book_id` yang sama, lalu tolak kalau lebih dari 0.

---

## Checklist selesai

- [ ] Perbaikan kecil dari tugas 7: `JWT_SECRET=` di `.env.example`, dan `gofmt -w .`
- [ ] `migrations/003_create_loans.sql` dibuat, `001` dan `002` tidak diubah
- [ ] Modul book: `ErrOutOfStock`, `ErrInUse`, `takeStock`, `returnStock`, `TakeStock`, `ReturnStock`, `case 1451`, dan `Register` mengembalikan `*Service` dengan parameter `*auth.Auth`
- [ ] `auth.User.IsAdmin()` ditambahkan dan dipakai di `AdminOnly`
- [ ] Enam file di `internal/modules/loan/` (termasuk `service_test.go`), `.gitkeep` dihapus
- [ ] `main.go` memakai `books := book.Register(app, db, a)` dan `loan.Register(app, db, a, books)`
- [ ] `gofmt -w .`, `go build ./...`, `go vet ./...`, `go test ./...` semuanya bersih
- [ ] Test sudah dicoba digagalkan dengan merusak rumus, lalu dikembalikan
- [ ] Log menampilkan `migrasi 003_create_loans.sql selesai`
- [ ] Ke-22 skenario uji memberi status yang sesuai
- [ ] Kamu bisa menjelaskan dengan kata-katamu sendiri: kenapa loan memanggil `book.Service.TakeStock` dan bukan `UPDATE books` sendiri, dan kenapa `tx` ikut dikirim

Dengan tugas ini, ketiga modul perpustakaan (book, user, loan) sudah lengkap.
