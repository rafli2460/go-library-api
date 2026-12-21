package book

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/go-sqlex/sqlex"
)

type Service struct {
	repo *repository
}

func (s *Service) List(ctx context.Context, search string, page, limit int) (BookList, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	books, total, err := s.repo.list(ctx, strings.TrimSpace(search), limit, (page-1)*limit)
	if err != nil {
		return BookList{}, err
	}
	return BookList{Data: books, Page: page, Limit: limit, Total: total}, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Book, error) {
	return s.repo.getByID(ctx, id)
}

func (s *Service) Create(ctx context.Context, in BookInput) (Book, error) {
	in, err := validate(in)
	if err != nil {
		return Book{}, err
	}
	return s.repo.create(ctx, in)
}

func (s *Service) Update(ctx context.Context, id int64, in BookInput) (Book, error) {
	in, err := validate(in)
	if err != nil {
		return Book{}, err
	}
	return s.repo.update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.remove(ctx, id)
}

func (s *Service) TakeStock(ctx context.Context, tx sqlex.ExtContext, id int64) error {
	return s.repo.takeStock(ctx, tx, id)
}

func (s *Service) ReturnStock(ctx context.Context, tx sqlex.ExtContext, id int64) error {
	return s.repo.returnStock(ctx, tx, id)
}

func validate(in BookInput) (BookInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Author = strings.TrimSpace(in.Author)
	in.ISBN = strings.TrimSpace(in.ISBN)

	switch {
	case in.Title == "":
		return in, fmt.Errorf("%w: judul wajib diisi", ErrInvalidInput)
	case in.Author == "":
		return in, fmt.Errorf("%w: penulis wajib diisi", ErrInvalidInput)
	case in.ISBN == "":
		return in, fmt.Errorf("%w: ISBN wajib diisi", ErrInvalidInput)
	case in.Stock < 0:
		return in, fmt.Errorf("%w: stok tidak boleh negatif", ErrInvalidInput)
	// Batas panjang sama dengan VARCHAR di migrasi. Tanpa ini, MySQL menolak dengan error 500.
	case utf8.RuneCountInString(in.Title) > 255, utf8.RuneCountInString(in.Author) > 255:
		return in, fmt.Errorf("%w: judul dan penulis maksimal 255 karakter", ErrInvalidInput)
	case utf8.RuneCountInString(in.ISBN) > 20:
		return in, fmt.Errorf("%w: ISBN maksimal 20 karakter", ErrInvalidInput)
	}
	return in, nil
}
