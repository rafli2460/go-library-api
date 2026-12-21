package book

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"github.com/gofiber/fiber/v3"
)

type handler struct {
	service *Service
}

func (h *handler) list(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	limit := fiber.Query[int](c, "limit", 10)

	result, err := h.service.List(c.Context(), c.Query("q"), page, limit)
	if err != nil {
		return sendError(c, err)
	}
	return c.JSON(result)
}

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

func parseID(c fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: id harus berupa angka", ErrInvalidInput)
	}
	return id, nil
}

func sendError(c fiber.Ctx, err error) error {
	var status int
	switch {
	case errors.Is(err, ErrInvalidInput):
		status = fiber.StatusBadRequest
	case errors.Is(err, ErrNotFound):
		status = fiber.StatusNotFound
	case errors.Is(err, ErrDuplicateISBN), errors.Is(err, ErrInUse):
		status = fiber.StatusConflict
	default:
		// Error tak terduga: detailnya hanya untuk log, client cukup tahu ada masalah.
		log.Println("book:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "terjadi kesalahan di server"})
	}
	return c.Status(status).JSON(fiber.Map{"error": err.Error()})
}
