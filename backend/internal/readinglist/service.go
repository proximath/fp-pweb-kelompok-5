package readinglist

import (
	"context"
	"database/sql"
	"errors"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
)

const statusMessage = "Choose Want to read, Reading or Read."

var errNotOnList = httpx.Err(404, "This book isn't on your reading list.")

type Service struct {
	DB    *sql.DB
	Auth  *auth.Service
	Store Store
}

type List struct {
	Items  []Item `json:"items"`
	Counts Counts `json:"counts"`
}

func ValidStatus(status string) bool {
	return status == "want_to_read" || status == "reading" || status == "read"
}

func (s *Service) List(ctx context.Context, userID uint64, status string) (List, error) {
	if status != "" && !ValidStatus(status) {
		return List{}, httpx.Field("status", statusMessage)
	}
	repo := NewRepository(s.DB)
	items, err := repo.List(ctx, userID, status)
	if err != nil {
		return List{}, err
	}
	counts, err := repo.Counts(ctx, userID)
	if err != nil {
		return List{}, err
	}
	return List{Items: items, Counts: counts}, nil
}

func (s *Service) Add(ctx context.Context, userID, bookID uint64, status string) (Item, error) {
	if status == "" {
		status = "want_to_read"
	}
	fields := map[string]string{}
	if bookID == 0 {
		fields["book_id"] = "Choose a book."
	}
	if !ValidStatus(status) {
		fields["status"] = statusMessage
	}
	if len(fields) > 0 {
		return Item{}, httpx.Invalid(fields)
	}

	repo := NewRepository(s.DB)
	exists, err := repo.BookExists(ctx, bookID)
	if err != nil {
		return Item{}, err
	}
	if !exists {
		return Item{}, httpx.Err(404, "We couldn't find that book.")
	}
	err = repo.Insert(ctx, userID, bookID, status)
	if errors.Is(err, ErrDuplicate) {
		return Item{}, httpx.Err(409, "This book is already on your reading list.")
	}
	if err != nil {
		return Item{}, err
	}
	return repo.Get(ctx, userID, bookID)
}

func (s *Service) Update(ctx context.Context, userID, bookID uint64, status string) (Item, error) {
	if !ValidStatus(status) {
		return Item{}, httpx.Field("status", statusMessage)
	}
	repo := NewRepository(s.DB)
	if _, err := repo.Get(ctx, userID, bookID); errors.Is(err, ErrNotFound) {
		return Item{}, errNotOnList
	} else if err != nil {
		return Item{}, err
	}
	if err := repo.SetStatus(ctx, userID, bookID, status); err != nil {
		return Item{}, err
	}
	return repo.Get(ctx, userID, bookID)
}

func (s *Service) Remove(ctx context.Context, userID, bookID uint64) error {
	err := NewRepository(s.DB).Delete(ctx, userID, bookID)
	if errors.Is(err, ErrNotFound) {
		return errNotOnList
	}
	return err
}
