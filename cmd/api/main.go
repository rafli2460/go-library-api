package main

import (
	"errors"
	"io/fs"
	"log"

	"github.com/go-sqlex/sqlex"
	"github.com/gofiber/fiber/v3"
	"github.com/joho/godotenv"
	"github.com/rafli024/go-library-api/internal/config"
	"github.com/rafli024/go-library-api/internal/database"
	"github.com/rafli024/go-library-api/internal/modules/book"
	"github.com/rafli024/go-library-api/internal/modules/loan"
	"github.com/rafli024/go-library-api/internal/modules/user"
	"github.com/rafli024/go-library-api/internal/shared/auth"
	"github.com/rafli024/go-library-api/migrations"
)

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatal("Gagal membaca .env ", err)
	}

	cfg := config.Load()

	a, err := auth.New(cfg.JWTSecret)
	if err != nil {
		log.Fatal(err)
	}

	db, err := database.Open(cfg)
	if err != nil {
		log.Fatal("Gagal membuka database: ", err)
	}

	if err := database.Migrate(db, migrations.Files); err != nil {
		log.Fatal("Gagal menjalankan migrasi: ", err)
	}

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
