package book

import (
	"github.com/go-sqlex/sqlex"
	"github.com/gofiber/fiber/v3"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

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
