package loan

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/go-sqlex/sqlex"
)

type repository struct {
	db *sqlex.DB
}

func (r *repository) countActive(ctx context.Context, q sqlex.ExtContext, userID int64) (int, error) {
	var n int
	err := sqlex.GetContext(ctx, q, &n, "SELECT COUNT(*) FROM loans WHERE user_id = ? and returned_at IS NULL", userID)
	return n, err
}

func (r *repository) create(ctx context.Context, q sqlex.ExtContext, userID, bookID int64, borrowedAt, dueAt time.Time) (int64, error) {
	res, err := q.ExecContext(ctx, "INSERT INTO loans (user_id, book_id, borrowed_at, due_at) VALUES (?, ?, ?, ?)", userID, bookID, borrowedAt, dueAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *repository) getForUpdate(ctx context.Context, q sqlex.ExtContext, id int64) (Loan, error) {
	var l Loan
	err := sqlex.GetContext(ctx, q, &l, "SELECT * FROM loans WHERE id = ? FOR UPDATE", id)
	return l, translateError(err)
}

func (r *repository) markReturned(ctx context.Context, q sqlex.ExtContext, id int64, returnedAt time.Time, fine int) error {
	_, err := q.ExecContext(ctx, "UPDATE loans SET returned_at = ?, fine = ? WHERE id = ?", returnedAt, fine, id)
	return err
}

func (r *repository) getByID(ctx context.Context, id int64) (Loan, error) {
	var l Loan
	err := r.db.GetContext(ctx, &l, "SELECT * FROM loans WHERE id = ?", id)
	return l, translateError(err)
}

func (r *repository) listByUser(ctx context.Context, userID int64) ([]Loan, error) {
	loans := []Loan{}
	err := r.db.SelectContext(ctx, &loans, "SELECT * FROM loans WHERE user_us = ? ORDER BY id DESC", userID)
	return loans, err
}

func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
