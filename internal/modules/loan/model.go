package loan

import (
	"errors"
	"fmt"
	"time"
)

type Loan struct {
	ID         int64      `db:"id"          json:"id"`
	UserID     int64      `db:"user_id"     json:"user_id"`
	BookID     int64      `db:"book_id"     json:"book_id"`
	BorrowedAt time.Time  `db:"borrowed_at" json:"borrowed_at"`
	DueAt      time.Time  `db:"due_at"      json:"due_at"`
	ReturnedAt *time.Time `db:"returned_at" json:"returned_at"` // nil (JSON: null) = belum dikembalikan
	Fine       int        `db:"fine"        json:"fine"`        // denda dalam rupiah
}

type BorrowInput struct {
	BookID int64 `json:"book_id"`
}

var (
	ErrNotFound        = errors.New("peminjaman tidak ditemukan")
	ErrLimitReached    = fmt.Errorf("maksimal %d buku boleh dipinjam bersamaan", maxActiveLoans)
	ErrAlreadyReturned = errors.New("buku ini sudah dikembalikan")
	ErrInvalidInput    = errors.New("data tidak valid")
)
