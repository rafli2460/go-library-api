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

	loans := router.Group("/loans", a.Required())
	loans.Post("/", h.borrow)
	loans.Get("/me", h.mine)
	loans.Post("/:id/return", h.returnBook)
}
