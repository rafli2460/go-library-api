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
