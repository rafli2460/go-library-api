package book

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"
	"github.com/go-sqlex/sqlex"
)

type repository struct {
	db *sqlex.DB
}

func (r *repository) list(ctx context.Context, search string, limit, offset int) ([]Book, int, error) {
	pattern := "%" + search + "%"

	var total int
	err := r.db.GetContext(ctx, &total, "SELECT COUNT(*) FROM books WHERE title LIKE ? OR author LIKE ?", pattern, pattern)
	if err != nil {
		return nil, 0, err
	}

	books := []Book{}
	err = r.db.SelectContext(ctx, &books, "SELECT * FROM books WHERE title LIKE ? OR author LIKE ? ORDER BY id LIMIT ? OFFSET ?", pattern, pattern, limit, offset)
	return books, total, err
}

func (r *repository) getByID(ctx context.Context, id int64) (Book, error) {
	var b Book
	err := r.db.GetContext(ctx, &b, "SELECT * FROM books WHERE id = ?", id)
	return b, translateError(err)
}

// MySQL tidak punya RETURNING: simpan dulu, lalu ambil lagi barisnya pakai id yang baru dibuat.
func (r *repository) create(ctx context.Context, in BookInput) (Book, error) {
	res, err := r.db.ExecContext(ctx, "INSERT INTO books (title, author, isbn, stock) VALUES (?, ?, ?, ?)", in.Title, in.Author, in.ISBN, in.Stock)
	if err != nil {
		return Book{}, translateError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Book{}, err
	}
	return r.getByID(ctx, id)
}

func (r *repository) update(ctx context.Context, id int64, in BookInput) (Book, error) {
	_, err := r.db.ExecContext(ctx, `
		UPDATE books
		SET title = ?, author = ?, isbn = ?, stock = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`,
		in.Title, in.Author, in.ISBN, in.Stock, id)
	if err != nil {
		return Book{}, translateError(err)
	}
	return r.getByID(ctx, id) // kalau id tidak ada, hasilnya ErrNotFound
}

func (r *repository) remove(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM books WHERE id = ?", id)
	if err != nil {
		return translateError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *repository) takeStock(ctx context.Context, tx sqlex.ExtContext, id int64) error {
	res, err := tx.ExecContext(ctx, "UPDATE books SET stock = stock - 1 WHERE id = ? AND stock > 0", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}

	var exists bool
	if err := sqlex.GetContext(ctx, tx, &exists, "SELECT EXISTS(SELECT 1 FROM books WHERE id = ?)", id); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return ErrOutofStock
}

func (r *repository) returnStock(ctx context.Context, tx sqlex.ExtContext, id int64) error {
	res, err := tx.ExecContext(ctx, "UPDATE books SET stock = stock + 1 WHERE id = ?", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) { // 1062 = ER_DUP_ENTRY (nilai UNIQUE dobel)
		switch mysqlErr.Number {
		case 1062:
			return ErrDuplicateISBN
		case 1451:
			return ErrInUse
		}
	}
	return err
}
