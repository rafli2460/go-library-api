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
