package user

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strings"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"golang.org/x/crypto/bcrypt"
)

var errUserMissing = httpx.Err(404, "We couldn't find that user.")

type Service struct {
	DB   *sql.DB
	Auth *auth.Service
}

func (s *Service) Profile(ctx context.Context, id uint64) (auth.User, error) {
	u, err := NewRepository(s.DB).ByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return auth.User{}, errUserMissing
	}
	if err != nil {
		return auth.User{}, err
	}
	return publicUser(u), nil
}

func (s *Service) UpdateProfile(ctx context.Context, id uint64, name, email string) (auth.User, error) {
	name = strings.TrimSpace(name)
	email = strings.ToLower(strings.TrimSpace(email))
	fields := map[string]string{}
	if !httpx.Text(name, 1, 100) {
		fields["name"] = "Use 1 to 100 characters."
	}
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 255 {
		fields["email"] = "Enter a valid email."
	}
	if len(fields) > 0 {
		return auth.User{}, httpx.Invalid(fields)
	}

	err := NewRepository(s.DB).UpdateProfile(ctx, id, name, email)
	if errors.Is(err, ErrEmailTaken) {
		return auth.User{}, httpx.Err(409, "An account with this email already exists.")
	}
	if err != nil {
		return auth.User{}, err
	}
	return s.Profile(ctx, id)
}

func (s *Service) ChangePassword(ctx context.Context, id uint64, current, next, keepTokenHash string) error {
	fields := map[string]string{}
	if current == "" {
		fields["current_password"] = "Enter your current password."
	}
	if len(next) < 8 || len(next) > 72 {
		fields["new_password"] = "Use 8 to 72 bytes."
	}
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}

	u, err := NewRepository(s.DB).ByID(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return errUserMissing
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
		return httpx.Field("current_password", "Current password is incorrect.")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	repo := NewRepository(tx)
	if err := repo.UpdatePasswordHash(ctx, id, string(hash)); err != nil {
		return err
	}
	if err := repo.RevokeRefreshTokens(ctx, id, keepTokenHash); err != nil {
		return err
	}
	return tx.Commit()
}

func publicUser(u User) auth.User {
	return auth.User{
		ID:      u.ID,
		Name:    u.Name,
		Email:   u.Email,
		Role:    u.Role,
		Active:  u.IsActive,
		Blocked: u.BlockedUntil,
		Created: u.CreatedAt,
	}
}
