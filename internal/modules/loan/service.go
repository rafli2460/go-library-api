package loan

import (
	"context"
	"fmt"
	"time"

	"github.com/go-sqlex/sqlex"
	"github.com/rafli024/go-library-api/internal/modules/book"
	"github.com/rafli024/go-library-api/internal/shared/auth"
)

const (
	maxActiveLoans = 3
	loadPeriod     = 7 * 24 * time.Hour
	finePerDay     = 1000
)

type Service struct {
	db    *sqlex.DB
	repo  *repository
	books *book.Service
}

func (s *Service) Borrow(ctx context.Context, userID, bookID int64) (Loan, error) {
	if bookID <= 0 {
		return Loan{}, fmt.Errorf("%w: book_id wajib diisi", ErrInvalidInput)
	}

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Loan{}, err
	}
	defer tx.Rollback()

	active, err := s.repo.countActive(ctx, tx, userID)
	if err != nil {
		return Loan{}, err
	}
	if active >= maxActiveLoans {
		return Loan{}, ErrLimitReached
	}

	if err := s.books.TakeStock(ctx, tx, bookID); err != nil {
		return Loan{}, err
	}

	now := time.Now().UTC().Truncate(time.Second)
	id, err := s.repo.create(ctx, tx, userID, bookID, now, now.Add(loadPeriod))
	if err != nil {
		return Loan{}, err
	}

	if err := tx.Commit(); err != nil {
		return Loan{}, err
	}
	return s.repo.getByID(ctx, id)
}

func (s *Service) Return(ctx context.Context, user auth.User, loanID int64) (Loan, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Loan{}, err
	}
	defer tx.Rollback()

	l, err := s.repo.getForUpdate(ctx, tx, loanID)
	if err != nil {
		return Loan{}, err
	}
	if l.UserID != user.ID && !user.IsAdmin() {
		return Loan{}, ErrNotFound
	}
	if l.ReturnedAt != nil {
		return Loan{}, ErrAlreadyReturned
	}

	now := time.Now().UTC().Truncate(time.Second)
	if err := s.repo.markReturned(ctx, tx, l.ID, now, calculateFine(l.DueAt, now)); err != nil {
		return Loan{}, err
	}
	if err := s.books.ReturnStock(ctx, tx, l.BookID); err != nil {
		return Loan{}, err
	}

	if err := tx.Commit(); err != nil {
		return Loan{}, err
	}
	return s.repo.getByID(ctx, l.ID)
}

func (s *Service) ListMine(ctx context.Context, userID int64) ([]Loan, error) {
	return s.repo.listByUser(ctx, userID)
}

func calculateFine(dueAt, returnedAt time.Time) int {
	late := returnedAt.Sub(dueAt)
	if late <= 0 {
		return 0
	}
	const day = 24 * time.Hour
	days := (late + day - 1) / day
	return int(days) * finePerDay
}
