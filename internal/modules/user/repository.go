package user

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

func (r *repository) create(ctx context.Context, name, email, password string) (User, error) {
	res, err := r.db.ExecContext(ctx, "INSERT INTO users (name, email, password) VALUES (?, ?, ?)", name, email, password)
	if err != nil {
		return User{}, translateError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	return r.getByID(ctx, id)
}

func (r *repository) getByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := r.db.GetContext(ctx, &u, "SELECT * FROM users WHERE id = ?", id)
	return u, translateError(err)
}

func (r *repository) getByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := r.db.GetContext(ctx, &u, "SELECT * FROM users WHERE email = ?", email)
	return u, translateError(err)
}

func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return ErrEmailTaken
	}
	return err
}
