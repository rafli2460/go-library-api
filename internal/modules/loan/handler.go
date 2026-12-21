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

func (h *handler) mine(c fiber.Ctx) error {
	loans, err := h.service.ListMine(c.Context(), auth.CurrentUser(c).ID)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(loans)
}

func sendError(c fiber.Ctx, err error) error {
	var status int
	switch {
	case errors.Is(err, ErrInvalidInput):
		status = fiber.StatusBadRequest
	case errors.Is(err, ErrNotFound), errors.Is(err, book.ErrNotFound):
		status = fiber.StatusNotFound
	case errors.Is(err, ErrLimitReached), errors.Is(err, ErrAlreadyReturned), errors.Is(err, book.ErrOutofStock):
		status = fiber.StatusConflict
	default:
		log.Println("loan:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "terjadi kesalahan di server"})
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}
