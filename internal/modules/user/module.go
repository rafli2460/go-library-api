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
