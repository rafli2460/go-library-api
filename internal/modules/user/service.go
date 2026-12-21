package user

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/rafli024/go-library-api/internal/shared/auth"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repo *repository
	auth *auth.Auth
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (User, error) {
	in, err := validateRegister(in)
	if err != nil {
		return User{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	return s.repo.create(ctx, in.Name, in.Email, string(hash))
}

func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	u, err := s.repo.getByEmail(ctx, normalizeEmail(in.Email))
	if errors.Is(err, ErrNotFound) {
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}

	err = bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(in.Password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}

	token, err := s.auth.Sign(u.ID, u.Role)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Token: token, User: u}, nil
}

func (s *Service) Get(ctx context.Context, id int64) (User, error) {
	return s.repo.getByID(ctx, id)
}

func validateRegister(in RegisterInput) (RegisterInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = normalizeEmail(in.Email)
	// Password sengaja tidak di-TrimSpace: spasi boleh menjadi bagian dari password.

	switch {
	case in.Name == "":
		return in, fmt.Errorf("%w: nama wajib diisi", ErrInvalidInput)
	case utf8.RuneCountInString(in.Name) > 100:
		return in, fmt.Errorf("%w: nama maksimal 100 karakter", ErrInvalidInput)
	case !validEmail(in.Email):
		return in, fmt.Errorf("%w: format email salah", ErrInvalidInput)
	case utf8.RuneCountInString(in.Password) < 8:
		return in, fmt.Errorf("%w: password minimal 8 karakter", ErrInvalidInput)
	case len(in.Password) > 72:
		return in, fmt.Errorf("%w: password maksimal 72 byte", ErrInvalidInput) // batas bcrypt
	}
	return in, nil
}
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && utf8.RuneCountInString(email) <= 255
}
