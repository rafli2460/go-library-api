package book

import (
	"errors"
	"time"
)

type Book struct {
	ID        int64     `db:"id" json:"id"`
	Title     string    `db:"title" json:"title"`
	Author    string    `db:"author" json:"author"`
	ISBN      string    `db:"isbn" json:"isbn"`
	Stock     int       `db:"stock" json:"stock"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

type BookInput struct {
	Title  string `json:"title"`
	Author string `json:"author"`
	ISBN   string `json:"isbn"`
	Stock  int    `json:"stock"`
}

type BookList struct {
	Data  []Book `json:"data"`
	Page  int    `json:"page"`
	Limit int    `json:"limit"`
	Total int    `json:"total"`
}

var (
	ErrNotFound      = errors.New("buku tidak ditemukan")
	ErrDuplicateISBN = errors.New("ISBN sudah terdaftar")
	ErrInvalidInput  = errors.New("data tidak valid")
	ErrOutofStock    = errors.New("stok buku habis")
	ErrInUse         = errors.New("buku tidak bisa dihapus karena tercatat di data peminjaman")
)
