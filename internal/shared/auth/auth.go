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

type User struct {
	ID   int64
	Role string
}

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type localsKey struct{}

type Auth struct {
	secret []byte
}

func New(secret string) (*Auth, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET wajib diisi minimal 32 karakter")
	}
	return &Auth{secret: []byte(secret)}, nil
}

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

func (u User) IsAdmin() bool {
	return u.Role == "admin"
}

func AdminOnly(c fiber.Ctx) error {
	if !CurrentUser(c).IsAdmin() {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "khusus admin"})
	}
	return c.Next()
}

func CurrentUser(c fiber.Ctx) User {
	return fiber.Locals[User](c, localsKey{})
}
