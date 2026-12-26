# Tugas 9: Test Integrasi dengan MySQL Sungguhan

## Tujuan

Satu perintah `go test ./...` memanggil setiap endpoint ke database MySQL sungguhan, lalu memastikan status dan isi responsnya benar. Bug seperti `user_us` di tugas 8 langsung ketahuan di laptop, sebelum kode di-push.

| Test | Yang dicek |
|---|---|
| `TestRegisterAndLogin` | `GET /health`, register, email dobel (`409`), password salah (`401`), `GET /users/me`, dan password tidak ikut terkirim di respons |
| `TestBookPermissions` | `POST /books` tanpa token (`401`), oleh member (`403`), oleh admin (`201`), ISBN dobel (`409`), pencarian `?q=`, ubah buku (`PUT`), dan hapus buku (`DELETE`) |
| `TestBorrowAndReturn` | Pinjam, stok berkurang, stok habis (`409`), riwayat `GET /loans/me` hanya milik sendiri, pengembalian, stok kembali, dan buku yang punya riwayat tidak bisa dihapus |
| `TestBorrowLimit` | Pinjaman ke-4 ditolak (`409`) dan tidak mengurangi stok |
| `TestLateReturnFine` | Terlambat 2 hari 2 jam didenda Rp3.000 |

Semua test ini berada di **satu file baru**, `cmd/api/main_test.go`. Kode aplikasi hanya berubah sedikit di `main.go`.

---

## Prasyarat: Kiri harus menyala

Proyek ini dijalankan dengan **Kiri**, engine Docker yang berjalan di WSL2. Perintah `docker` dan `docker compose` dipakai seperti biasa. Sebelum mulai, cek engine-nya:

```powershell
docker context ls   # baris kiri harus bertanda *
docker version      # bagian Server harus muncul: Server: Kiri
```

Kalau bagian `Server` tidak muncul, buka Kiri atau jalankan `kiri start`. Kalau masih gagal, `kiri doctor` menunjukkan bagian yang bermasalah dan perintah untuk memperbaikinya.

---

## Konsep yang perlu dipahami dulu

### Kenapa bug `user_us` lolos

Bagi Go, query SQL hanyalah string biasa:

```go
"SELECT * FROM loans WHERE user_us = ? ORDER BY id DESC"
```

`go build` dan `go vet` tidak membaca isi string, jadi keduanya tetap bersih. `go test` juga lulus, karena test yang ada hanya mengecek `calculateFine`. Kesalahannya baru muncul saat MySQL menjalankan query itu, yaitu ketika ada yang memanggil `GET /loans/me`.

Satu-satunya cara menangkap bug seperti ini secara otomatis adalah **benar-benar menjalankan query-nya** ke MySQL.

### Unit test dan test integrasi

| | Unit test (tugas 8) | Test integrasi (tugas ini) |
|---|---|---|
| Yang dites | Satu fungsi, misalnya `calculateFine` | Satu request utuh: router → middleware → handler → service → repository → MySQL |
| Butuh database | Tidak | Ya |
| Kecepatan | Milidetik | Sekitar 1 detik per test |
| Bug yang tertangkap | Rumus atau logika salah | Juga: SQL salah, nama kolom salah, route lupa didaftarkan, middleware salah pasang, error tidak diterjemahkan ke status yang benar |

Keduanya saling melengkapi. Rumus denda tetap paling enak dites dengan unit test, karena bisa mencoba banyak kasus dalam sekejap. Test integrasi memastikan semua bagian benar-benar tersambung.

### Database khusus test

Test akan **menghapus semua tabel** di awal setiap test. Karena itu test tidak boleh memakai database development, karena buku dan user yang kamu buat selama tugas 5 sampai 8 akan hilang.

Kita menambah service kedua di `compose.yaml`, yaitu `mysql-test`:

```
docker compose up            → mysql (3306, data di volume)  + backend (8080)
docker compose up mysql-test → mysql-test (3307, data di RAM)
```

- **Port berbeda (3307)**, sehingga test tidak mungkin tersambung ke database development secara tidak sengaja.
- **`tmpfs`**: data disimpan di RAM, bukan di volume. Cepat, dan hilang begitu container berhenti (`docker compose stop` atau `down`). Memang itu yang kita mau untuk data test.
- **`profiles: [test]`**: service ini tidak ikut jalan saat `docker compose up` biasa. Ia hanya jalan kalau dipanggil namanya.

### Setiap test mulai dari database kosong

Di awal setiap test, helper `newTestAPI` menjalankan:

```sql
DROP TABLE IF EXISTS loans, users, books, schema_migrations
```

lalu menjalankan migrasi dari awal. Ada dua manfaat:

1. **Setiap test berdiri sendiri.** Hasil `TestBorrowLimit` tidak bergantung pada buku atau pinjaman sisa test sebelumnya. Kamu juga bisa menjalankan satu test saja, dan hasilnya tetap sama.
2. **Migrasi ikut dites.** Kalau suatu hari file `004_...sql` berisi SQL yang salah, semua test langsung gagal.

Semua tabel dihapus dalam **satu perintah**. `loans` punya foreign key ke `users` dan `books`, jadi menghapus `books` sendirian ditolak MySQL selama `loans` masih ada. Kalau semuanya disebut dalam satu `DROP TABLE`, MySQL menerimanya.

Karena semua test memakai database yang sama dan saling menghapus isinya, test-test ini **tidak boleh** dijalankan paralel. Jangan menambahkan `t.Parallel()`.

### `app.Test`: request tanpa membuka port

Fiber punya method `app.Test(req)`. Request dikirim langsung ke app di dalam memori, tanpa `Listen` dan tanpa port 8080. Hasilnya `*http.Response` biasa, sehingga status dan body-nya bisa dibaca.

Supaya test memakai app yang **sama persis** dengan yang dijalankan `main`, kode yang merakit route kita pindahkan ke fungsi `newApp`:

```
main()                         main_test.go
  │ baca .env, buka DB           │ buka DB test, kosongkan, migrasi
  └─► newApp(db, a) ◄────────────┘
        /health, book, user, loan
```

Kalau suatu hari kamu lupa mendaftarkan modul di `newApp`, test langsung gagal dengan `404`.

### `t.Helper`, `t.Fatalf`, `t.Errorf`, dan `t.Cleanup`

- **`t.Fatalf`** menandai test gagal dan langsung menghentikan test itu. Dipakai kalau langkah berikutnya tidak ada artinya lagi, misalnya login gagal sehingga tidak ada token.
- **`t.Errorf`** menandai test gagal tapi test tetap jalan. Dipakai untuk mengecek isi, misalnya stok salah, supaya pengecekan berikutnya masih sempat jalan.
- **`t.Helper()`** di awal fungsi helper membuat pesan error menunjuk ke **baris di test** yang memanggil helper, bukan ke baris di dalam helper. Tanpa ini, semua error akan menunjuk ke baris yang sama di `do`.
- **`t.Cleanup(fn)`** menjalankan `fn` setelah test selesai, baik lulus maupun gagal. Dipakai untuk menutup koneksi database.

### Kalau database test mati: gagal, bukan dilewati

Test bisa saja dibuat diam-diam melewati dirinya sendiri (*skip*) kalau database tidak bisa dihubungi. Itu berbahaya: kamu melihat `ok`, padahal tidak ada satu pun endpoint yang dites.

Jadi aturannya:

- `go test ./...` → semua test jalan. Kalau `mysql-test` mati, test **gagal** dengan pesan yang memberi tahu cara menyalakannya.
- `go test -short ./...` → test integrasi dilewati **dengan sengaja**, hanya unit test yang jalan. Flag `-short` adalah fitur bawaan Go untuk melewati test yang lambat.

---

## Langkah

### 0. Perbaikan kecil dari tugas 8

1. **Salah ketik di pesan error masih ada.** Di `internal/modules/loan/service.go` baris 27 masih tertulis `"book_id waji diisi"`. Ganti menjadi `wajib`.
2. **Opsional, merapikan nama:** `loadPeriod` di `loan/service.go` sebaiknya `loanPeriod`, dan `ErrOutofStock` di `book/model.go` sebaiknya `ErrOutOfStock`. Pakai **F2 (Rename Symbol)** di editor, supaya semua tempat yang memakainya ikut berubah.

### 1. `compose.yaml`: service `mysql-test`

Tambahkan di bawah service `backend`, **sebelum** baris `volumes:` yang paling bawah. Jarak dari kiri sama dengan `backend:` (dua spasi).

```yaml
  # Database khusus test integrasi (tugas 9). Tidak ikut jalan saat `docker compose up`.
  # Jalankan dengan: docker compose up -d mysql-test
  mysql-test:
    image: mysql:8.4
    profiles: [test]
    environment:
      # Password tetap di sini tidak apa-apa: database ini hanya bisa diakses dari laptop ini,
      # tidak berisi data asli, dan dikosongkan setiap kali test jalan.
      MYSQL_ROOT_PASSWORD: test
      MYSQL_DATABASE: library_test
      MYSQL_USER: library
      MYSQL_PASSWORD: test
    ports:
      - "127.0.0.1:3307:3306"
    tmpfs:
      - /var/lib/mysql # data disimpan di RAM: cepat, dan hilang saat container berhenti
    healthcheck:
      test: ["CMD", "mysqladmin", "ping", "-h", "127.0.0.1", "--silent"]
      interval: 2s
      timeout: 5s
      retries: 60
```

Healthcheck-nya memakai perintah yang sama dengan service `mysql` dari tugas 6. Bedanya, di sini dicek lebih sering (`interval: 2s`), supaya test bisa lebih cepat dimulai.

> Password di `.env` tetap rahasia dan tidak diubah. Password `test` di sini hanya untuk database kosong yang tidak bisa diakses dari luar laptop.

### 2. `cmd/api/main.go`: pisahkan `newApp`

> ⚠️ Tulis import-nya **dulu**, baru pemakaiannya.

Tambahkan import:

```go
"github.com/go-sqlex/sqlex"
```

Lalu ganti semua kode mulai dari `app := fiber.New()` sampai akhir file dengan:

```go
	log.Fatal(newApp(db, a).Listen(":" + cfg.Port))
}

// newApp merakit semua route. Dipisah dari main supaya test memakai app yang sama persis.
func newApp(db *sqlex.DB, a *auth.Auth) *fiber.App {
	app := fiber.New()

	app.Get("/health", func(c fiber.Ctx) error {
		if err := db.Ping(); err != nil {
			log.Println("health: ping database gagal: ", err)
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"status": "db down"})
		}
		return c.JSON(fiber.Map{"status": "ok"})
	})

	books := book.Register(app, db, a)
	user.Register(app, db, a)
	loan.Register(app, db, a, books)

	return app
}
```

`main` sekarang hanya mengurus hal yang **tidak** dibutuhkan test: membaca `.env`, membuka database development, dan membuka port.

Pastikan aplikasinya masih jalan seperti biasa sebelum lanjut: `go build ./...` harus bersih.

### 3. `cmd/api/main_test.go`: persiapan dan helper

Buat file baru `cmd/api/main_test.go`. File ini memakai `package main`, sama dengan `main.go`, supaya bisa memanggil `newApp` yang huruf awalnya kecil.

> ⚠️ **Langkah 3 dan 4 mengisi file yang sama.** Setelah langkah 3 saja, file ini belum bisa di-compile: `"…/internal/modules/loan" imported and not used`. Import itu baru dipakai di langkah 4. Kalau editor menghapusnya otomatis saat file disimpan, tambahkan lagi.

```go
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-sqlex/sqlex"
	"github.com/gofiber/fiber/v3"
	"github.com/rafli024/go-library-api/internal/config"
	"github.com/rafli024/go-library-api/internal/database"
	"github.com/rafli024/go-library-api/internal/modules/book"
	"github.com/rafli024/go-library-api/internal/modules/loan"
	"github.com/rafli024/go-library-api/internal/modules/user"
	"github.com/rafli024/go-library-api/internal/shared/auth"
	"github.com/rafli024/go-library-api/migrations"
)

// Service mysql-test di compose.yaml. Semua tabelnya dihapus di awal setiap test,
// jadi jangan pernah ganti nilai ini ke database development.
var testDB = config.Config{
	DBHost:     "127.0.0.1",
	DBPort:     "3307",
	DBUser:     "library",
	DBPassword: "test",
	DBName:     "library_test",
}

type testAPI struct {
	t   *testing.T
	app *fiber.App
	db  *sqlex.DB
}

// newTestAPI menyiapkan database kosong dan app yang sama persis dengan yang dipakai main.
func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	if testing.Short() {
		t.Skip("test integrasi dilewati karena -short")
	}

	db, err := database.Open(testDB)
	if err != nil {
		t.Fatalf("tidak bisa terhubung ke database test: %v\nJalankan dulu: docker compose up -d mysql-test", err)
	}
	t.Cleanup(func() { db.Close() })

	// Mulai dari nol: hapus semua tabel, lalu jalankan migrasi dari awal.
	// Semua disebut dalam satu perintah, supaya foreign key antar tabel ini tidak menghalangi.
	if _, err := db.Exec("DROP TABLE IF EXISTS loans, users, books, schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db, migrations.Files); err != nil {
		t.Fatal(err)
	}

	a, err := auth.New("secret-khusus-test-minimal-32-karakter")
	if err != nil {
		t.Fatal(err)
	}
	return &testAPI{t: t, app: newApp(db, a), db: db}
}

// do mengirim request ke app tanpa membuka port, lalu memastikan status-nya sama dengan want.
// Kalau out tidak nil, body JSON dari respons diisikan ke out.
func (api *testAPI) do(method, path, token, body string, want int, out any) {
	api.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	// Batas bawaan Fiber 1 detik. Dinaikkan supaya test tidak gagal hanya karena laptop sedang lambat.
	res, err := api.app.Test(req, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		api.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		api.t.Fatal(err)
	}

	if res.StatusCode != want {
		api.t.Fatalf("%s %s: status %d, seharusnya %d. Isi respons: %s", method, path, res.StatusCode, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			api.t.Fatalf("%s %s: JSON tidak bisa dibaca: %v. Isi respons: %s", method, path, err, raw)
		}
	}
}

// login mengembalikan token untuk user yang sudah terdaftar. Semua user test memakai password yang sama.
func (api *testAPI) login(email string) string {
	api.t.Helper()
	var res user.LoginResult
	api.do("POST", "/users/login", "", `{"email":"`+email+`","password":"rahasia123"}`, 200, &res)
	return res.Token
}

// member mendaftarkan user baru, lalu login.
func (api *testAPI) member(email string) string {
	api.t.Helper()
	api.do("POST", "/users/register", "", `{"name":"Tes","email":"`+email+`","password":"rahasia123"}`, 201, nil)
	return api.login(email)
}

// admin membuat user, menjadikannya admin langsung di database seperti di tugas 7, lalu login ulang
// supaya token-nya membawa role admin.
func (api *testAPI) admin() string {
	api.t.Helper()
	api.member("admin@mail.com")
	if _, err := api.db.Exec("UPDATE users SET role = 'admin' WHERE email = 'admin@mail.com'"); err != nil {
		api.t.Fatal(err)
	}
	return api.login("admin@mail.com")
}

// newBook membuat buku lewat API dan mengembalikan id-nya.
func (api *testAPI) newBook(admin, title, isbn string, stock int) int64 {
	api.t.Helper()
	var b book.Book
	body := fmt.Sprintf(`{"title":%q,"author":"Penulis","isbn":%q,"stock":%d}`, title, isbn, stock)
	api.do("POST", "/books", admin, body, 201, &b)
	return b.ID
}
```

Penjelasan bagian-bagiannya:

- **`testAPI`** menyimpan tiga hal yang dibutuhkan hampir setiap baris test: `t` untuk melaporkan kegagalan, `app` untuk dikirimi request, dan `db` untuk hal yang memang tidak punya endpoint, misalnya menjadikan user admin.
- **`do`** adalah inti semua test. Urutan argumennya mengikuti tabel skenario uji di tugas 8: method, path, token, body, lalu status yang diharapkan. Kalau status-nya tidak sesuai, test berhenti dan **isi respons ikut ditampilkan**, jadi kamu langsung tahu penyebabnya.
- **`httptest.NewRequest`** dari library bawaan Go membuat `*http.Request` tanpa koneksi jaringan.
- **`user.LoginResult`, `book.Book`, `loan.Loan`** adalah struct yang sama dengan yang dipakai handler untuk membuat JSON. Test membaca respons ke struct yang sama, jadi kalau nama field JSON berubah, test ikut ketahuan.
- **`admin()`** membuang token dari `member()`, karena token itu masih membawa role `member` (ingat tugas 7: setelah role diubah, harus login ulang).
- **`%q`** di `fmt.Sprintf` menambahkan tanda kutip di sekitar teks. Untuk teks biasa seperti judul dan ISBN di test ini, hasilnya sama dengan string JSON.

### 4. `cmd/api/main_test.go`: kelima test

Tambahkan di bawah helper tadi, masih di file yang sama:

```go
func TestRegisterAndLogin(t *testing.T) {
	api := newTestAPI(t)
	api.do("GET", "/health", "", "", 200, nil)

	var registered map[string]any
	api.do("POST", "/users/register", "", `{"name":"Budi","email":"budi@mail.com","password":"rahasia123"}`, 201, &registered)
	if _, ok := registered["password"]; ok {
		t.Errorf("respons register membocorkan password: %v", registered)
	}

	api.do("POST", "/users/register", "", `{"name":"Budi","email":" BUDI@Mail.com ","password":"rahasia123"}`, 409, nil)
	api.do("POST", "/users/login", "", `{"email":"budi@mail.com","password":"salah12345"}`, 401, nil)

	token := api.login("budi@mail.com")
	api.do("GET", "/users/me", "", "", 401, nil)

	var me user.User
	api.do("GET", "/users/me", token, "", 200, &me)
	if me.Email != "budi@mail.com" || me.Role != "member" {
		t.Errorf("GET /users/me = %+v, seharusnya budi@mail.com dengan role member", me)
	}
}

func TestBookPermissions(t *testing.T) {
	api := newTestAPI(t)
	admin := api.admin()
	budi := api.member("budi@mail.com")
	body := `{"title":"Belajar Golang","author":"Budi","isbn":"978-1","stock":1}`

	api.do("POST", "/books", "", body, 401, nil)
	api.do("POST", "/books", budi, body, 403, nil)
	api.do("POST", "/books", admin, body, 201, nil)
	api.do("POST", "/books", admin, body, 409, nil) // ISBN sama
	otherID := api.newBook(admin, "Clean Code", "978-2", 1)

	var list book.BookList
	api.do("GET", "/books?q=golang", "", "", 200, &list)
	if list.Total != 1 || len(list.Data) != 1 || list.Data[0].Title != "Belajar Golang" {
		t.Errorf("pencarian golang = %+v, seharusnya hanya buku Belajar Golang", list)
	}

	// PUT dan DELETE punya query SQL sendiri, jadi keduanya ikut dijalankan.
	path := fmt.Sprintf("/books/%d", otherID)
	var updated book.Book
	api.do("PUT", path, admin, `{"title":"Clean Architecture","author":"Penulis","isbn":"978-2","stock":5}`, 200, &updated)
	if updated.Title != "Clean Architecture" || updated.Stock != 5 {
		t.Errorf("hasil PUT = %+v, seharusnya judul Clean Architecture dengan stok 5", updated)
	}
	api.do("DELETE", path, admin, "", 204, nil)
	api.do("GET", path, "", "", 404, nil)
}

func TestBorrowAndReturn(t *testing.T) {
	api := newTestAPI(t)
	admin := api.admin()
	budi := api.member("budi@mail.com")
	siti := api.member("siti@mail.com")
	bookID := api.newBook(admin, "Belajar Golang", "978-1", 1)
	bookPath := fmt.Sprintf("/books/%d", bookID)
	borrow := fmt.Sprintf(`{"book_id":%d}`, bookID)

	// Budi meminjam satu-satunya salinan.
	var borrowed loan.Loan
	api.do("POST", "/loans", budi, borrow, 201, &borrowed)
	if got := borrowed.DueAt.Sub(borrowed.BorrowedAt); got != 7*24*time.Hour {
		t.Errorf("masa pinjam = %v, seharusnya 7 hari", got)
	}

	var b book.Book
	api.do("GET", bookPath, "", "", 200, &b)
	if b.Stock != 0 {
		t.Errorf("stok setelah dipinjam = %d, seharusnya 0", b.Stock)
	}

	api.do("POST", "/loans", siti, borrow, 409, nil) // stok habis

	// Riwayat hanya berisi pinjaman milik sendiri.
	var budiLoans, sitiLoans []loan.Loan
	api.do("GET", "/loans/me", budi, "", 200, &budiLoans)
	if len(budiLoans) != 1 || budiLoans[0].ID != borrowed.ID {
		t.Errorf("riwayat Budi = %+v, seharusnya hanya pinjaman id %d", budiLoans, borrowed.ID)
	}
	api.do("GET", "/loans/me", siti, "", 200, &sitiLoans)
	if len(sitiLoans) != 0 {
		t.Errorf("riwayat Siti = %+v, seharusnya kosong", sitiLoans)
	}

	returnPath := fmt.Sprintf("/loans/%d/return", borrowed.ID)
	api.do("POST", returnPath, siti, "", 404, nil) // milik Budi, bukan Siti

	var returned loan.Loan
	api.do("POST", returnPath, budi, "", 200, &returned)
	if returned.ReturnedAt == nil || returned.Fine != 0 {
		t.Errorf("pengembalian tepat waktu = %+v, seharusnya returned_at terisi dan fine 0", returned)
	}
	api.do("POST", returnPath, budi, "", 409, nil) // sudah dikembalikan

	api.do("GET", bookPath, "", "", 200, &b)
	if b.Stock != 1 {
		t.Errorf("stok setelah dikembalikan = %d, seharusnya 1", b.Stock)
	}

	api.do("DELETE", bookPath, admin, "", 409, nil) // punya riwayat pinjaman
}

func TestBorrowLimit(t *testing.T) {
	api := newTestAPI(t)
	admin := api.admin()
	budi := api.member("budi@mail.com")
	bookID := api.newBook(admin, "Belajar Golang", "978-1", 10)
	borrow := fmt.Sprintf(`{"book_id":%d}`, bookID)

	for range 3 {
		api.do("POST", "/loans", budi, borrow, 201, nil)
	}
	api.do("POST", "/loans", budi, borrow, 409, nil)

	var b book.Book
	api.do("GET", fmt.Sprintf("/books/%d", bookID), "", "", 200, &b)
	if b.Stock != 7 {
		t.Errorf("stok = %d, seharusnya 7: pinjaman yang ditolak tidak boleh mengurangi stok", b.Stock)
	}
}

func TestLateReturnFine(t *testing.T) {
	api := newTestAPI(t)
	admin := api.admin()
	budi := api.member("budi@mail.com")
	bookID := api.newBook(admin, "Belajar Golang", "978-1", 1)

	var borrowed loan.Loan
	api.do("POST", "/loans", budi, fmt.Sprintf(`{"book_id":%d}`, bookID), 201, &borrowed)

	// Sama seperti langkah 20 di tugas 8: mundurkan jatuh tempo 50 jam (2 hari 2 jam).
	dueAt := time.Now().UTC().Add(-50 * time.Hour)
	if _, err := api.db.Exec("UPDATE loans SET due_at = ? WHERE id = ?", dueAt, borrowed.ID); err != nil {
		t.Fatal(err)
	}

	var returned loan.Loan
	api.do("POST", fmt.Sprintf("/loans/%d/return", borrowed.ID), budi, "", 200, &returned)
	if returned.Fine != 3000 {
		t.Errorf("denda = %d, seharusnya 3000", returned.Fine)
	}
}
```

Hal-hal yang perlu diperhatikan:

- **Pengecekan password di `TestRegisterAndLogin`** memakai `map[string]any`, bukan `user.User`. Field `Password` di struct `User` bertanda `json:"-"`, jadi kalau dibaca ke struct, field itu selalu kosong walaupun server mengirimnya. Dengan map, kita melihat JSON apa adanya.
- **`" BUDI@Mail.com "`** menguji bahwa email dirapikan (spasi dan huruf besar) sebelum dicek dobel, sama seperti skenario 2 di tugas 7.
- **`GET /loans/me` di `TestBorrowAndReturn`** adalah baris yang akan menangkap bug `user_us`.
- **Stok 7 di `TestBorrowLimit`**: 10 dikurangi 3 pinjaman yang berhasil. Pinjaman ke-4 ditolak **sebelum** stok diambil, jadi stok tidak boleh berkurang lagi.
- **`TestLateReturnFine`** mengubah `due_at` langsung lewat `api.db`, sama seperti cara manual di tugas 8. Waktunya ditulis dalam UTC, karena `Borrow` dan `Return` juga memakai `time.Now().UTC()`.
- **`for range 3`** artinya ulangi 3 kali. Bentuk ini tersedia sejak Go 1.22.

### 5. `README.md`: bagian Tests

Ganti bagian `## Tests` di README dengan:

````markdown
## Tests

The integration tests in `cmd/api` call every endpoint against a real MySQL database. Start the test database first. It runs on port 3307 and keeps its data in memory, so your development data is never touched.

```bash
docker compose up -d --wait mysql-test
go test ./...
```

To run only the unit tests, without a database:

```bash
go test -short ./...
```
````

### 6. Rapikan, build, dan test

```powershell
gofmt -w .
go build ./...
go vet ./...
docker compose up -d --wait mysql-test
go test ./...
```

`--wait` membuat perintah `docker compose up` menunggu sampai healthcheck lulus, jadi `go test` tidak mulai sebelum MySQL siap. Pada start pertama, langkah ini butuh sekitar 10 detik.

---

## Cara mengecek

### Semua test lulus

Hasil `go test ./...` yang diharapkan (urutan baris bisa berbeda):

```
ok   github.com/rafli024/go-library-api/cmd/api                5.1s
?    github.com/rafli024/go-library-api/internal/config        [no test files]
...
ok   github.com/rafli024/go-library-api/internal/modules/loan  0.6s
```

Untuk melihat setiap test satu per satu, tambahkan `-v`:

```powershell
go test -v ./cmd/api/
```

```
=== RUN   TestRegisterAndLogin
2026/12/21 09:51:56 migrasi 001_create_books.sql selesai
2026/12/21 09:51:56 migrasi 002_create_users.sql selesai
2026/12/21 09:51:56 migrasi 003_create_loans.sql selesai
--- PASS: TestRegisterAndLogin (0.40s)
=== RUN   TestBookPermissions
...
PASS
```

Log migrasi muncul di setiap test karena setiap test memulai database dari nol.

Untuk menjalankan satu test saja, pakai `-run` dengan nama test-nya:

```powershell
go test -run TestBorrowAndReturn ./cmd/api/
```

> **Hasil `(cached)`.** Kalau kode tidak berubah sejak test terakhir lulus, Go menampilkan hasil lama tanpa menjalankan test lagi, dan **tanpa menghubungi database**. Tambahkan `-count=1` kalau kamu ingin test benar-benar dijalankan ulang:
> ```powershell
> go test -count=1 ./...
> ```

### Buktikan test-nya bisa menangkap bug `user_us`

Di `internal/modules/loan/repository.go`, fungsi `listByUser`, ganti lagi `user_id` menjadi `user_us`. Lalu jalankan:

```powershell
go test ./cmd/api/
```

Hasilnya harus `FAIL`, kurang lebih seperti ini (nomor baris dan waktu bisa berbeda):

```
2026/12/21 09:52:28 loan: Error 1054 (42S22): Unknown column 'user_us' in 'where clause'
--- FAIL: TestBorrowAndReturn (1.15s)
    main_test.go:212: GET /loans/me: status 500, seharusnya 200. Isi respons: {"error":"terjadi kesalahan di server"}
FAIL
```

Perhatikan bahwa pesan ini memberi tahu tiga hal sekaligus: **endpoint** yang rusak (`GET /loans/me`), **status** yang didapat (`500`), dan **penyebab** dari log server (`Unknown column 'user_us'`). Dengan test ini, bug di tugas 8 tadi akan ketahuan dalam 5 detik, bukan setelah kode di-push.

Kembalikan `user_id` setelah itu.

### Coba rusak aturan peminjaman

Di `loan/service.go`, ubah `maxActiveLoans = 3` menjadi `4`, lalu jalankan `go test ./cmd/api/`. Hasilnya:

```
--- FAIL: TestBorrowLimit (...)
    main_test.go:249: POST /loans: status 201, seharusnya 409. Isi respons: {"id":4,...}
```

Kembalikan menjadi `3`.

### Tanpa database test

Matikan database test, lalu jalankan ulang:

```powershell
docker compose stop mysql-test
go test -count=1 ./cmd/api/
```

Semua test integrasi harus **gagal** dengan pesan:

```
--- FAIL: TestRegisterAndLogin (0.00s)
    main_test.go:135: tidak bisa terhubung ke database test: dial tcp 127.0.0.1:3307: connectex: No connection could be made because the target machine actively refused it.
        Jalankan dulu: docker compose up -d mysql-test
```

Sedangkan `go test -short ./...` harus tetap `ok`, karena test integrasi dilewati dengan sengaja.

Nyalakan lagi dengan `docker compose up -d --wait mysql-test`.

---

## Error yang sering muncul

| Gejala / pesan error | Penyebab | Solusi |
|---|---|---|
| `failed to connect to the docker API at npipe:////./pipe/kiri` | Engine Kiri belum menyala | Buka Kiri atau jalankan `kiri start`, lalu cek dengan `docker version` |
| `dial tcp 127.0.0.1:3307: connectex: No connection could be made...` | `mysql-test` belum jalan, atau belum selesai inisialisasi | `docker compose up -d --wait mysql-test` |
| `"…/internal/modules/loan" imported and not used` | Langkah 4 belum dikerjakan | Lanjutkan ke langkah 4 |
| `no such service: mysql-test` | Perubahan `compose.yaml` belum disimpan, atau jarak dari kiri salah sehingga `mysql-test` tidak berada di bawah `services:` | Samakan jaraknya dengan `backend:` (dua spasi) |
| `required variable MYSQL_ROOT_PASSWORD is missing a value: isi MYSQL_ROOT_PASSWORD di file .env` | Docker Compose membaca seluruh `compose.yaml`, termasuk service lain yang butuh `.env` | Pastikan file `.env` ada dan terisi (tugas 6) |
| `ports are not available` / `port is already allocated` saat menyalakan `mysql-test` | Port 3307 sudah dipakai program lain | Hentikan program itu, atau ganti `3307` di `compose.yaml` **dan** di `testDB` |
| `Error 1045 (28000): Access denied for user 'library'` | `DBPassword` di `testDB` tidak sama dengan `MYSQL_PASSWORD` di `mysql-test` | Samakan keduanya (`test`) |
| `Error 1049 (42000): Unknown database 'library_test'` | `DBName` di `testDB` salah ketik, atau port 3307 ternyata MySQL lain | Cek `DBName` dan `docker compose ps` |
| `undefined: newApp` | Langkah 2 belum dikerjakan, atau nama fungsinya berbeda | Pastikan `func newApp(...)` ada di `main.go` |
| `[no test files]` untuk `cmd/api` | Nama file tidak berakhiran `_test.go` | Nama file harus persis `main_test.go` |
| `POST /users/register: status 404, seharusnya 201` | Modul user tidak didaftarkan di `newApp` | Cek tiga baris `Register` di `newApp` |
| Pesan error yang menyebut *timeout* dari `app.Test` | Laptop atau Docker sedang lambat, misalnya tepat setelah Kiri dinyalakan | Jalankan ulang. Kalau sering terjadi, naikkan `Timeout` di `do` |
| Test lulus kalau dijalankan satu per satu, tapi gagal kalau bersamaan | Ada `t.Parallel()`, sehingga test saling menghapus tabel | Hapus `t.Parallel()` |
| Hasil `ok (cached)` padahal `mysql-test` sudah dimatikan | Go memakai hasil test sebelumnya | Tambahkan `-count=1` |

---

## Pertanyaan yang mungkin muncul

**"Kenapa tidak memakai mock repository saja, supaya tidak butuh database?"**

Mock adalah repository palsu yang menjawab tanpa menjalankan SQL. Masalahnya, bug `user_us` justru ada **di dalam SQL**. Dengan mock, SQL tidak pernah dijalankan, jadi bug itu tetap lolos. Mock berguna kalau ada bagian yang lambat atau berada di luar kendali kita, misalnya layanan pembayaran. Database kita sendiri bisa dinyalakan dalam 10 detik, jadi lebih baik dites langsung.

**"Kenapa tidak memakai library seperti testcontainers-go, yang menyalakan container langsung dari kode test?"**

Bisa, dan banyak tim memakainya. Tapi library itu menambah banyak dependency, sedangkan Docker Compose sudah kita pakai sejak tugas 6. Satu service tambahan di `compose.yaml` sudah cukup.

**"Kenapa test-nya di `cmd/api`, bukan di tiap modul?"**

Karena yang ingin kita pastikan adalah aplikasi yang **sudah dirakit**: route, middleware login, dan hubungan antar modul (loan memakai `book.Service`). Perakitan itu hanya ada di `newApp`. Test di dalam modul loan tidak akan tahu kalau, misalnya, `main` lupa mendaftarkan modul user.

**"Kenapa sebagian besar hanya mengecek status code, bukan pesan error-nya?"**

Status code adalah kesepakatan dengan client (frontend, aplikasi mobile). Kalau status berubah, client bisa rusak. Pesan error lebih sering diubah, misalnya untuk memperbaiki ejaan seperti `waji`, dan perubahan itu tidak seharusnya membuat test gagal. Kalau kamu ingin mengecek pesan tertentu, isi `out` dengan `&struct{ Error string }{}` lalu bandingkan isinya.

**"Data test dibuat lewat API, kecuali admin dan jatuh tempo yang lewat `api.db`. Kenapa?"**

Membuat data lewat API sekaligus mengetes endpoint-nya. Tapi menjadikan user admin dan memundurkan jatuh tempo memang tidak punya endpoint, dan sengaja tidak dibuatkan. Di tugas 7 dan 8 kamu melakukannya lewat SQL, jadi test melakukan hal yang sama.

**"Apakah test ini juga jalan di GitHub nanti?"**

Belum. Sekarang test hanya jalan di laptop saat kamu menjalankannya. Supaya jalan otomatis setiap kali ada push, dibutuhkan CI (misalnya GitHub Actions) yang menyalakan MySQL dengan pengaturan yang sama dengan `mysql-test`. Itu kandidat yang cocok untuk tugas 10.

---

## Checklist selesai

- [ ] Perbaikan kecil dari tugas 8: `waji` menjadi `wajib`
- [ ] Service `mysql-test` ada di `compose.yaml`, dan `docker compose up` biasa tidak ikut menyalakannya
- [ ] `main.go` memakai `newApp(db, a)`, dan aplikasi masih jalan seperti biasa dengan `docker compose up --build`
- [ ] `cmd/api/main_test.go` berisi helper (`newTestAPI`, `do`, `login`, `member`, `admin`, `newBook`) dan lima test
- [ ] Bagian Tests di `README.md` sudah diperbarui
- [ ] `gofmt -w .`, `go build ./...`, `go vet ./...` bersih
- [ ] `go test ./...` lulus dengan `mysql-test` menyala
- [ ] Test sudah dicoba digagalkan dengan `user_us` dan dengan `maxActiveLoans = 4`, lalu dikembalikan
- [ ] Tanpa `mysql-test`, test integrasi gagal dengan pesan yang jelas, dan `go test -short ./...` tetap `ok`
- [ ] Kamu bisa menjelaskan dengan kata-katamu sendiri: kenapa test memakai database terpisah di port 3307, dan kenapa test gagal (bukan dilewati) kalau database itu mati
