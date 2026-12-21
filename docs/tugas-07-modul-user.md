# Tugas 7: Modul User, Login JWT, dan Hak Akses Admin

## Tujuan

| Method | URL | Siapa | Fungsi | Sukses |
|---|---|---|---|---|
| `POST` | `/users/register` | Siapa saja | Daftar akun baru (selalu sebagai `member`) | `201` |
| `POST` | `/users/login` | Siapa saja | Login, mendapat token | `200` |
| `GET` | `/users/me` | Wajib login | Lihat profil sendiri | `200` |
| `GET` | `/books`, `/books/:id` | Siapa saja | Sama seperti tugas 5 | `200` |
| `POST`/`PUT`/`DELETE` | `/books...` | **Hanya admin** | Sama seperti tugas 5 | `201`/`200`/`204` |

> Berikutnya, **tugas 8**: modul loan (peminjaman), yang memakai user yang sedang login dan stok dari modul book.

---

## Konsep yang perlu dipahami dulu

### Password tidak pernah disimpan, hanya hash-nya

Kalau database bocor dan isinya password asli, semua akun langsung bisa dipakai penyerang, termasuk di situs lain kalau user memakai password yang sama. Karena itu kita menyimpan **hash**, yaitu hasil olahan satu arah dari password:

```
"rahasia123"  ──bcrypt──▶  "$2a$10$N9qo8uLOickgx2ZMRZoMye..."  (disimpan)
```

- Dari hash, password asli **tidak bisa** dihitung balik.
- Saat login, password yang diketik di-hash lagi lalu dicocokkan dengan hash di database (`bcrypt.CompareHashAndPassword`).
- bcrypt sengaja **lambat** (sekitar puluhan milidetik per percobaan). Untuk satu login itu tidak terasa, tapi untuk penyerang yang mencoba jutaan password, itu sangat menghambat.
- bcrypt hanya membaca **72 byte pertama** password. Karena itu ada validasi "password maksimal 72 byte".

### JWT (JSON Web Token)

Setelah login berhasil, server memberi client sebuah **token**. Di setiap request berikutnya, client mengirim token itu di header:

```
Authorization: Bearer eyJhbGciOiJIUzI1NiIs...
```

Token JWT terdiri dari tiga bagian yang dipisah titik:

```
eyJhbGciOiJIUzI1NiJ9 . eyJyb2xlIjoibWVtYmVyIiwic3ViIjoiMSJ9 . Ws1-kax2hHCN_wjs...
      header                       payload (isi)                    tanda tangan
```

- **Payload berisi `sub` (id user), `role`, dan `exp` (waktu kedaluwarsa).**
- ⚠️ **Payload TIDAK dienkripsi.** Isinya hanya di-encode base64, jadi siapa pun yang memegang token bisa membacanya (coba tempel token ke [jwt.io](https://jwt.io)). Jangan pernah menaruh password atau data rahasia di sana.
- **Tanda tangan** dibuat dari header + payload + `JWT_SECRET` yang hanya diketahui server. Kalau ada yang mengubah payload (misalnya `"role":"member"` diganti `"role":"admin"`), tanda tangannya tidak cocok lagi dan server menolak token itu.

Akibatnya, siapa pun yang tahu `JWT_SECRET` bisa membuat token admin palsu. Secret ini harus panjang, acak, dan **tidak pernah di-commit**.

### Middleware

Middleware adalah handler yang berjalan **sebelum** handler utama. Ia bisa memeriksa request, lalu memilih untuk meneruskan (`c.Next()`) atau menghentikannya dengan respons error.

```
POST /books
   │
   ▼
a.Required()    → token ada dan valid?        Tidak → 401
   │  simpan {ID, Role} ke c.Locals
   ▼
auth.AdminOnly  → role == "admin"?            Tidak → 403
   │
   ▼
h.create        → sama seperti tugas 5
```

**Urutan penting.** `AdminOnly` membaca user yang disimpan oleh `Required`. Kalau urutannya terbalik, `AdminOnly` tidak menemukan user dan selalu menolak.

### 401 vs 403

| Kode | Arti | Contoh |
|---|---|---|
| `401 Unauthorized` | "Saya tidak tahu kamu siapa" | Tidak ada token, token rusak, token kedaluwarsa, password salah |
| `403 Forbidden` | "Saya tahu kamu siapa, tapi kamu tidak boleh" | Member mencoba menambah buku |

### Kenapa `auth` ada di `internal/shared`, bukan di modul user?

Modul book butuh mengecek token, tapi aturan modular monolith melarang modul saling memakai bagian dalam. Kalau kode pengecekan token ada di modul user, book harus meng-import user, dan nanti loan juga. Modul jadi saling terikat.

Solusinya, kode token ditaruh di tempat netral yang boleh dipakai semua modul:

```
          internal/shared/auth   (membuat & mengecek token)
             ▲        ▲       ▲
             │        │       │
          user      book    loan (tugas 8)
   (membuat token)  (mengecek token)
```

`auth` **tidak boleh** meng-import modul mana pun. Kalau `auth` meng-import `user` sementara `user` meng-import `auth`, Go menolak dengan error `import cycle not allowed`.

### Siapa yang bisa menjadi admin?

Endpoint register **selalu** membuat akun `member`. `RegisterInput` sengaja tidak punya field `Role`, jadi kalau client mengirim `"role":"admin"`, field itu diabaikan. Kalau client bisa memilih role sendiri, siapa saja bisa mendaftar sebagai admin.

Admin pertama dibuat langsung lewat SQL oleh orang yang punya akses ke database (kamu). Caranya ada di bagian "Cara mengecek".

---

## Langkah

### 1. Install library JWT

```powershell
go get github.com/golang-jwt/jwt/v5
```

bcrypt sudah ada di `golang.org/x/crypto`, yang sudah tercatat di `go.mod`. Setelah semua file selesai, `go mod tidy` akan memindahkannya menjadi dependency langsung.

### 2. Tambahkan `JWT_SECRET`

Buat secret acak 64 karakter dengan generator yang aman secara kriptografi:

```powershell
$b = New-Object byte[] 32; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); -join ($b | ForEach-Object { $_.ToString('x2') })
```

Jangan pakai `Get-Random` untuk ini, karena hasilnya bisa ditebak.

Tambahkan hasilnya ke **`.env`**:

```
JWT_SECRET=hasil-perintah-di-atas
```

Tambahkan ke **`.env.example`** dalam keadaan **kosong**, supaya orang yang menyalin file contoh terpaksa membuat secret sendiri:

```
# Secret untuk tanda tangan token login. Wajib minimal 32 karakter.
# Buat dengan perintah di docs/tugas-07-modul-user.md, langkah 2.
JWT_SECRET=
```

Tambahkan ke **`compose.yaml`**, di bagian `environment` milik service `backend`:

```yaml
      JWT_SECRET: ${JWT_SECRET:?isi JWT_SECRET di file .env}
```

### 3. `internal/config/config.go`

Tambahkan field `JWTSecret` di struct, dan isinya di `Load()`:

```go
type Config struct {
	// ... field lama tetap
	JWTSecret  string
}

func Load() Config {
	return Config{
		// ... field lama tetap
		JWTSecret:  os.Getenv("JWT_SECRET"), // rahasia: sengaja tanpa nilai default
	}
}
```

### 4. `migrations/002_create_users.sql`

```sql
CREATE TABLE users (
    id            BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name          VARCHAR(100) NOT NULL,
    email         VARCHAR(255) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(10)  NOT NULL DEFAULT 'member' CHECK (role IN ('member', 'admin')),
    created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

- **`DEFAULT 'member'`**: insert yang tidak menyebut role otomatis menjadi member.
- **`CHECK (role IN (...))`**: database menolak role selain `member` dan `admin`, termasuk salah ketik seperti `'Admin'`.
- **`password_hash VARCHAR(255)`**: hash bcrypt panjangnya 60 karakter. 255 memberi ruang kalau nanti pindah ke algoritma lain.
- Ingat aturan tugas 6: satu file migrasi = satu perintah SQL. File `001` jangan diubah.

### 5. `internal/shared/auth/auth.go`

Hapus `internal/shared/.gitkeep`, lalu buat folder `auth` dan file ini:

```go
// Package auth membuat dan mengecek token JWT.
// Ditaruh di shared karena dipakai lebih dari satu modul: user membuat token, book (dan nanti loan) mengeceknya.
package auth

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

const tokenTTL = 24 * time.Hour

// User adalah info user yang sedang login, diambil dari token.
type User struct {
	ID   int64
	Role string
}

// claims adalah isi token. Subject berisi id user.
type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// localsKey adalah kunci untuk menyimpan User di c.Locals.
// Tipe sendiri yang tidak diekspor, supaya tidak mungkin bentrok dengan kunci dari package lain.
type localsKey struct{}

type Auth struct {
	secret []byte
}

// New membuat Auth. Secret minimal 32 karakter supaya tidak bisa ditebak.
func New(secret string) (*Auth, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET wajib diisi, minimal 32 karakter")
	}
	return &Auth{secret: []byte(secret)}, nil
}

// Sign membuat token untuk user yang berhasil login.
//
// ponytail: role ikut disimpan di token. Kalau role user diubah di database,
// token lama tetap membawa role lama sampai kedaluwarsa (24 jam).
// Kalau perubahan role harus langsung berlaku, cek role ke database di setiap request.
func (a *Auth) Sign(userID int64, role string) (string, error) {
	now := time.Now()
	c := claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(a.secret)
}

// Required adalah middleware: request wajib membawa header "Authorization: Bearer <token>" yang valid.
func (a *Auth) Required() fiber.Handler {
	return func(c fiber.Ctx) error {
		scheme, token, ok := strings.Cut(c.Get("Authorization"), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "login diperlukan"})
		}

		var cl claims
		_, err := jwt.ParseWithClaims(token, &cl,
			func(*jwt.Token) (any, error) { return a.secret, nil },
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), // tolak token dengan algoritma lain, termasuk "none"
			jwt.WithExpirationRequired(),
		)
		id, idErr := strconv.ParseInt(cl.Subject, 10, 64)
		if err != nil || idErr != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "token tidak valid atau sudah kedaluwarsa"})
		}

		fiber.Locals(c, localsKey{}, User{ID: id, Role: cl.Role})
		return c.Next()
	}
}

// AdminOnly adalah middleware yang dipasang SETELAH Required: hanya role admin yang boleh lewat.
func AdminOnly(c fiber.Ctx) error {
	if CurrentUser(c).Role != "admin" {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "khusus admin"})
	}
	return c.Next()
}

// CurrentUser mengambil user yang sedang login. Hanya berisi data di route yang memakai Required.
func CurrentUser(c fiber.Ctx) User {
	return fiber.Locals[User](c, localsKey{})
}
```

Penjelasan:

- **`New` mengembalikan error kalau secret terlalu pendek.** `main.go` memanggilnya paling awal, sehingga salah konfigurasi langsung ketahuan saat start. Itu lebih baik daripada aplikasi jalan dengan secret kosong, karena token dengan secret kosong bisa dipalsukan siapa saja.
- **`Required()` mengembalikan `fiber.Handler`** (fungsi di dalam fungsi), karena middleware butuh akses ke `a.secret`. Fungsi dalam itu "mengingat" variabel `a`, sama seperti closure `/health` di tugas 3.
- **`strings.Cut(..., " ")` + `EqualFold`** memisahkan `"Bearer xxx"` menjadi `"Bearer"` dan `"xxx"`. Menurut standar HTTP, kata `Bearer` tidak membedakan huruf besar dan kecil, jadi `bearer xxx` juga diterima.
- **`WithValidMethods`** adalah pengaman penting. Tanpa ini, penyerang bisa mengirim token dengan header `"alg":"none"` (tanpa tanda tangan) atau algoritma lain, dan library yang tidak dikonfigurasi dengan benar bisa tertipu. Pengujian di tugas ini mencoba token `alg: none`, dan hasilnya ditolak `401`.
- **`WithExpirationRequired`** menolak token yang tidak punya `exp`, karena token tanpa batas waktu berlaku selamanya.
- **Satu pesan untuk semua token rusak.** Token palsu, kedaluwarsa, atau secret salah semuanya mendapat pesan yang sama. Penyerang tidak perlu tahu bagian mana yang salah.
- **`c.Locals`** adalah tempat menitip data selama satu request. `Required` menyimpan user di sana, lalu `AdminOnly` dan handler mengambilnya dengan `CurrentUser(c)`. Datanya otomatis hilang setelah request selesai.

### 6. Modul user

Hapus `internal/modules/user/.gitkeep`, lalu buat lima file dengan pola yang sama seperti modul book.

#### `model.go`

```go
package user

import (
	"errors"
	"time"
)

type User struct {
	ID           int64     `db:"id"            json:"id"`
	Name         string    `db:"name"          json:"name"`
	Email        string    `db:"email"         json:"email"`
	PasswordHash string    `db:"password_hash" json:"-"` // "-" = tidak pernah ikut dikirim ke client
	Role         string    `db:"role"          json:"role"`
	CreatedAt    time.Time `db:"created_at"    json:"created_at"`
}

// RegisterInput sengaja tidak punya field Role: client tidak boleh memilih role sendiri.
type RegisterInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResult struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

var (
	ErrNotFound           = errors.New("user tidak ditemukan")
	ErrEmailTaken         = errors.New("email sudah terdaftar")
	ErrInvalidCredentials = errors.New("email atau password salah")
	ErrInvalidInput       = errors.New("data tidak valid")
)
```

**`json:"-"`** membuat field `PasswordHash` tidak pernah muncul di JSON. Walaupun handler mengirim struct `User` utuh, hash password tetap aman.

#### `repository.go`

```go
package user

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"
	"github.com/go-sqlex/sqlex"
)

type repository struct {
	db *sqlex.DB
}

// Kolom role tidak diisi: database otomatis memakai DEFAULT 'member'.
func (r *repository) create(ctx context.Context, name, email, passwordHash string) (User, error) {
	res, err := r.db.ExecContext(ctx, "INSERT INTO users (name, email, password_hash) VALUES (?, ?, ?)", name, email, passwordHash)
	if err != nil {
		return User{}, translateError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	return r.getByID(ctx, id)
}

func (r *repository) getByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := r.db.GetContext(ctx, &u, "SELECT * FROM users WHERE id = ?", id)
	return u, translateError(err)
}

func (r *repository) getByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := r.db.GetContext(ctx, &u, "SELECT * FROM users WHERE email = ?", email)
	return u, translateError(err)
}

func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 { // satu-satunya kolom UNIQUE di tabel users adalah email
		return ErrEmailTaken
	}
	return err
}
```

Polanya sama persis dengan `book/repository.go`: `INSERT` lalu ambil lagi dengan `LastInsertId`, dan error `1062` diterjemahkan menjadi error modul.

#### `service.go`

```go
package user

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/rafli024/go-library-api/internal/shared/auth"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repo *repository
	auth *auth.Auth
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (User, error) {
	in, err := validateRegister(in)
	if err != nil {
		return User{}, err
	}

	// Password tidak pernah disimpan apa adanya, hanya hash-nya.
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	return s.repo.create(ctx, in.Name, in.Email, string(hash))
}

func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	u, err := s.repo.getByEmail(ctx, normalizeEmail(in.Email))
	if errors.Is(err, ErrNotFound) {
		return LoginResult{}, ErrInvalidCredentials // pesan sama dengan password salah: jangan bocorkan email mana yang terdaftar
	}
	if err != nil {
		return LoginResult{}, err
	}

	err = bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(in.Password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}

	token, err := s.auth.Sign(u.ID, u.Role)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Token: token, User: u}, nil
}

func (s *Service) Get(ctx context.Context, id int64) (User, error) {
	return s.repo.getByID(ctx, id)
}

func validateRegister(in RegisterInput) (RegisterInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = normalizeEmail(in.Email)
	// Password sengaja tidak di-TrimSpace: spasi boleh menjadi bagian dari password.

	switch {
	case in.Name == "":
		return in, fmt.Errorf("%w: nama wajib diisi", ErrInvalidInput)
	case utf8.RuneCountInString(in.Name) > 100:
		return in, fmt.Errorf("%w: nama maksimal 100 karakter", ErrInvalidInput)
	case !validEmail(in.Email):
		return in, fmt.Errorf("%w: format email salah", ErrInvalidInput)
	case utf8.RuneCountInString(in.Password) < 8:
		return in, fmt.Errorf("%w: password minimal 8 karakter", ErrInvalidInput)
	case len(in.Password) > 72:
		return in, fmt.Errorf("%w: password maksimal 72 byte", ErrInvalidInput) // batas bcrypt
	}
	return in, nil
}

// normalizeEmail membuat "  Budi@Mail.com " dan "budi@mail.com" dianggap email yang sama.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// validEmail memakai parser email bawaan Go. Hasilnya dibandingkan dengan input
// supaya bentuk seperti "Budi <budi@mail.com>" ikut ditolak.
func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && utf8.RuneCountInString(email) <= 255
}
```

Penjelasan:

- **Email dinormalisasi di register DAN login.** Tanpa ini, `Budi@Mail.com` dan `budi@mail.com` bisa menjadi dua akun berbeda, atau user gagal login hanya karena huruf besar.
- **Email tidak terdaftar dan password salah mendapat pesan yang sama.** Kalau pesannya berbeda ("email tidak ditemukan"), penyerang bisa mengecek email siapa saja yang terdaftar di perpustakaanmu.
- **`errors.Is(err, bcrypt.ErrMismatchedHashAndPassword)`**: hanya "password tidak cocok" yang dianggap salah login. Error lain (misalnya hash di database rusak) diteruskan sebagai error server, supaya masalahnya tidak tersembunyi.
- **`net/mail.ParseAddress`** adalah parser email bawaan Go, jadi kita tidak perlu menulis regex sendiri. Parser ini juga menerima bentuk `"Budi <budi@mail.com>"`, karena itu hasilnya dibandingkan lagi dengan input.
- **`utf8.RuneCountInString` untuk minimal, `len` untuk maksimal.** "8 karakter" dihitung per huruf. Batas bcrypt dihitung per **byte**, dan satu huruf non-Latin bisa 3 byte.

#### `handler.go`

```go
package user

import (
	"errors"
	"fmt"
	"log"

	"github.com/gofiber/fiber/v3"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

type handler struct {
	service *Service
}

// POST /users/register
func (h *handler) register(c fiber.Ctx) error {
	var in RegisterInput
	if err := c.Bind().JSON(&in); err != nil {
		return sendError(c, fmt.Errorf("%w: format JSON salah", ErrInvalidInput))
	}

	u, err := h.service.Register(c.Context(), in)
	if err != nil {
		return sendError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(u)
}

// POST /users/login
func (h *handler) login(c fiber.Ctx) error {
	var in LoginInput
	if err := c.Bind().JSON(&in); err != nil {
		return sendError(c, fmt.Errorf("%w: format JSON salah", ErrInvalidInput))
	}

	result, err := h.service.Login(c.Context(), in)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(result)
}

// GET /users/me (wajib login)
func (h *handler) me(c fiber.Ctx) error {
	u, err := h.service.Get(c.Context(), auth.CurrentUser(c).ID)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(u)
}

func sendError(c fiber.Ctx, err error) error {
	var status int
	switch {
	case errors.Is(err, ErrInvalidInput):
		status = fiber.StatusBadRequest
	case errors.Is(err, ErrInvalidCredentials):
		status = fiber.StatusUnauthorized
	case errors.Is(err, ErrNotFound):
		status = fiber.StatusNotFound
	case errors.Is(err, ErrEmailTaken):
		status = fiber.StatusConflict
	default:
		log.Println("user:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "terjadi kesalahan di server"})
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}
```

**`me` mengambil id dari token, bukan dari URL.** Endpointnya `/users/me`, bukan `/users/:id`, supaya user tidak bisa melihat profil orang lain hanya dengan mengganti angka di URL.

#### `module.go`

```go
package user

import (
	"github.com/go-sqlex/sqlex"
	"github.com/gofiber/fiber/v3"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

func Register(router fiber.Router, db *sqlex.DB, a *auth.Auth) {
	service := &Service{repo: &repository{db: db}, auth: a}
	h := &handler{service: service}

	users := router.Group("/users")
	users.Post("/register", h.register)
	users.Post("/login", h.login)
	users.Get("/me", a.Required(), h.me)
}
```

Middleware dipasang dengan menuliskannya **sebelum** handler: `users.Get("/me", a.Required(), h.me)`.

### 7. Kunci route tulis di `internal/modules/book/module.go`

```go
package book

import (
	"github.com/go-sqlex/sqlex"
	"github.com/gofiber/fiber/v3"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

func Register(router fiber.Router, db *sqlex.DB, a *auth.Auth) {
	service := &Service{repo: &repository{db: db}}
	h := &handler{service: service}

	books := router.Group("/books")
	books.Get("/", h.list)
	books.Get("/:id", h.get)

	// Mengubah data buku: wajib login (Required), lalu wajib admin (AdminOnly). Urutannya penting.
	books.Post("/", a.Required(), auth.AdminOnly, h.create)
	books.Put("/:id", a.Required(), auth.AdminOnly, h.update)
	books.Delete("/:id", a.Required(), auth.AdminOnly, h.remove)
}
```

Perhatikan: book hanya meng-import `internal/shared/auth`, **tidak** meng-import modul `user`. File lain di modul book tidak berubah sama sekali.

### 8. `cmd/api/main.go`

> ⚠️ Seperti biasa: tulis import-nya **dulu**, baru pemakaiannya, supaya auto-import editor tidak menambahkan baris rusak `command-line-arguments...`.

Tambahkan dua import:

```go
"github.com/rafli024/go-library-api/internal/modules/user"
"github.com/rafli024/go-library-api/internal/shared/auth"
```

Buat `auth` tepat setelah `config.Load()`, **sebelum** membuka database:

```go
cfg := config.Load()

a, err := auth.New(cfg.JWTSecret)
if err != nil {
	log.Fatal(err)
}

db, err := database.Open(cfg) // baris ini sudah ada, tidak perlu diubah
```

**Kenapa `db, err :=` tetap boleh, padahal `err` sudah dibuat oleh `a, err :=`?** `:=` boleh dipakai selama minimal satu variabel di kiri masih baru, di sini `db`. Go hanya protes `no new variables on left side of :=` kalau semua variabel di kiri sudah ada.

Lalu daftarkan modul:

```go
book.Register(app, db, a)
user.Register(app, db, a)
```

### 9. Rapikan dan build

```powershell
go mod tidy
gofmt -w .
go build ./...
go vet ./...
```

`gofmt -w .` merapikan spasi dan indentasi semua file `.go`. Contohnya, baris `Stock     int    ...` di `book/model.go` yang kolomnya tidak sejajar akan dirapikan otomatis. Di tempat kerja, kode yang belum di-`gofmt` biasanya langsung ditolak saat review.

---

## Cara mengecek

Jalankan `docker compose up --build`. Di log harus muncul `migrasi 002_create_users.sql selesai`. Migrasi `001` tidak muncul lagi karena sudah pernah jalan.

### Menyimpan token di variabel PowerShell

Supaya tidak perlu menyalin token panjang secara manual:

```powershell
$login = '{"email":"budi@mail.com","password":"rahasia123"}' | curl.exe -s -X POST http://localhost:8080/users/login -H "Content-Type: application/json" -d '@-' | ConvertFrom-Json
$member = $login.token
curl.exe -i http://localhost:8080/users/me -H "Authorization: Bearer $member"
```

`ConvertFrom-Json` mengubah teks JSON menjadi objek PowerShell, sehingga `$login.token` langsung berisi token.

### Membuat admin pertama

1. Daftarkan akun biasa:
   ```powershell
   '{"name":"Admin","email":"admin@mail.com","password":"admin12345"}' | curl.exe -i -X POST http://localhost:8080/users/register -H "Content-Type: application/json" -d '@-'
   ```
2. Jadikan admin lewat console MySQL. Masukkan `DB_PASSWORD` dari `.env` saat diminta:
   ```powershell
   docker compose exec mysql mysql -u library -p library -e "UPDATE users SET role = 'admin' WHERE email = 'admin@mail.com';"
   ```
3. **Login ulang** untuk mendapat token baru. Token yang dibuat sebelum langkah 2 masih membawa `"role":"member"` (lihat komentar `ponytail:` di `auth.go`).
   ```powershell
   $admin = ('{"email":"admin@mail.com","password":"admin12345"}' | curl.exe -s -X POST http://localhost:8080/users/login -H "Content-Type: application/json" -d '@-' | ConvertFrom-Json).token
   ```

### Skenario uji

Perintah register dan login mengikuti pola pipe seperti di atas.

| # | Skenario | Status | Isi respons |
|---|---|---|---|
| 1 | Register `budi@mail.com` | `201` | User dengan `"role":"member"`, **tanpa** `password_hash` |
| 2 | Register lagi dengan `"  BUDI@Mail.com "` | `409` | `email sudah terdaftar` |
| 3 | Register dengan email `bukan-email` | `400` | `format email salah` |
| 4 | Register dengan email `Budi <budi2@mail.com>` | `400` | `format email salah` |
| 5 | Register dengan password `pendek` | `400` | `password minimal 8 karakter` |
| 6 | Register dengan password 73 huruf | `400` | `password maksimal 72 byte` |
| 7 | Register dengan nama `"  "` | `400` | `nama wajib diisi` |
| 8 | Register dengan tambahan `"role":"admin"` | `201` | `"role":"member"`, field role diabaikan |
| 9 | Login dengan password salah | `401` | `email atau password salah` |
| 10 | Login dengan email yang tidak terdaftar | `401` | Pesan **sama persis** dengan #9 |
| 11 | Login `BUDI@mail.com` + password benar | `200` | `token` + data user |
| 12 | `GET /users/me` tanpa header | `401` | `login diperlukan` |
| 13 | `GET /users/me` dengan `Bearer ngasal.token.ini` | `401` | `token tidak valid atau sudah kedaluwarsa` |
| 14 | `GET /users/me` dengan `Bearer $member` | `200` | Data Budi |
| 15 | `GET /books` tanpa token | `200` | Tetap terbuka untuk umum |
| 16 | `POST /books` tanpa token | `401` | `login diperlukan` |
| 17 | `POST /books` dengan token member | `403` | `khusus admin` |
| 18 | `POST /books` dengan token admin (setelah login ulang) | `201` | Buku baru |
| 19 | `PUT /books/:id` dengan token admin | `200` | Buku berubah |
| 20 | `DELETE /books/:id` dengan token member | `403` | `khusus admin` |
| 21 | `DELETE /books/:id` dengan token admin | `204` | Kosong |

Contoh perintah #17 dan #18:

```powershell
'{"title":"Belajar Golang","author":"Budi","isbn":"978-1","stock":3}' | curl.exe -i -X POST http://localhost:8080/books -H "Content-Type: application/json" -H "Authorization: Bearer $member" -d '@-'
'{"title":"Belajar Golang","author":"Budi","isbn":"978-1","stock":3}' | curl.exe -i -X POST http://localhost:8080/books -H "Content-Type: application/json" -H "Authorization: Bearer $admin" -d '@-'
```

> Variabel `$member` dan `$admin` hanya hidup selama jendela PowerShell itu terbuka. Kalau membuka terminal baru, login lagi.

### Jalur gagal: aplikasi menolak start tanpa secret

Hapus sementara baris `JWT_SECRET` dari `.env`, lalu jalankan `go run ./cmd/api`. Aplikasi harus langsung berhenti dengan pesan:

```
JWT_SECRET wajib diisi, minimal 32 karakter
```

Kembalikan baris itu setelahnya.

---

## Error yang sering muncul

| Gejala / pesan error | Penyebab | Solusi |
|---|---|---|
| `JWT_SECRET wajib diisi, minimal 32 karakter` | `JWT_SECRET` kosong atau terlalu pendek | Buat dengan perintah di langkah 2 |
| Pesan compose berisi `isi JWT_SECRET di file .env` | Baris `JWT_SECRET` ada di `compose.yaml` tapi belum ada di `.env` | Tambahkan ke `.env` |
| `401 login diperlukan` padahal token sudah dikirim | Lupa kata `Bearer ` di depan token, atau nama header salah | `-H "Authorization: Bearer $member"` |
| `401 token tidak valid...` dengan token yang kemarin masih bisa | Token sudah lewat 24 jam, atau `JWT_SECRET` diganti | Login ulang |
| `403 khusus admin` padahal role sudah diubah jadi admin di database | Masih memakai token lama yang dibuat sebelum role diubah | Login ulang untuk token baru |
| `not enough arguments in call to book.Register` | `main.go` belum mengirim `a` ke `book.Register` | `book.Register(app, db, a)` |
| `import cycle not allowed` | `auth` meng-import modul, atau dua modul saling meng-import | `auth` tidak boleh meng-import modul mana pun |
| `Check constraint 'users_chk_1' is violated` | Mengisi role selain `member`/`admin` lewat SQL, misalnya `'Admin'` | Pakai huruf kecil: `'admin'` |
| `$login.token` kosong | Login gagal, jadi responsnya berisi `error`, bukan `token` | Jalankan perintah login tanpa `ConvertFrom-Json` untuk melihat pesannya |

---

## Pertanyaan yang mungkin muncul

**"Bagaimana cara logout?"**

Token JWT tidak disimpan di server, jadi server tidak bisa "mencabutnya". Logout cukup dilakukan di sisi client dengan menghapus token. Token yang sudah dicuri tetap berlaku sampai kedaluwarsa, dan itulah alasan masa berlakunya dibatasi 24 jam. Kalau nanti butuh logout yang benar-benar mencabut token, server perlu menyimpan daftar token yang dicabut. Itu belum kita butuhkan sekarang.

**"Kenapa `sendError` ditulis ulang di modul user? Bukankah itu duplikasi?"**

Sengaja. Setiap modul punya error-nya sendiri, dan setiap modul memutuskan sendiri status HTTP-nya. Kalau dipindah ke `shared`, file itu harus tahu semua error dari semua modul, dan modul jadi saling terikat lagi lewat jalan belakang.

**"Kenapa role ditaruh di token, bukan dicek ke database setiap request?"**

Supaya setiap request tidak perlu query tambahan ke database. Konsekuensinya sudah ditulis di komentar `ponytail:`: perubahan role baru berlaku setelah user login ulang. Untuk perpustakaan kecil, itu bisa diterima.

---

## Checklist selesai

- [ ] `JWT_SECRET` ada di `.env` (acak, 64 karakter), kosong di `.env.example`, dan diteruskan di `compose.yaml`
- [ ] `migrations/002_create_users.sql` dibuat, `001` tidak diubah
- [ ] `internal/shared/auth/auth.go` dibuat, `.gitkeep` di `shared` dihapus
- [ ] Lima file di `internal/modules/user/` dibuat, `.gitkeep` dihapus
- [ ] `book/module.go` memasang `a.Required(), auth.AdminOnly` di POST/PUT/DELETE
- [ ] `go mod tidy`, `gofmt -w .`, `go build ./...`, `go vet ./...` tanpa error
- [ ] Log menampilkan `migrasi 002_create_users.sql selesai`
- [ ] Ke-21 skenario uji memberi status yang sesuai
- [ ] Aplikasi menolak start tanpa `JWT_SECRET`
- [ ] Kamu bisa menjelaskan dengan kata-katamu sendiri: kenapa payload JWT tidak boleh berisi data rahasia, dan apa beda 401 dan 403
