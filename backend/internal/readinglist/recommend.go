package readinglist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/gramedia"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
)

const (
	suggestionCount = 5
	searchSize      = 20
)

type Store interface {
	Search(ctx context.Context, q string, size int, inStock bool) ([]gramedia.Product, error)
	BestSellers(ctx context.Context, size int) ([]gramedia.Product, error)
}

type Suggestion struct {
	Title    string  `json:"title"`
	Author   string  `json:"author"`
	Cover    *string `json:"cover_url"`
	Price    int     `json:"price"`
	Currency string  `json:"currency"`
	URL      *string `json:"gramedia_url"`
}

type Recommendations struct {
	Available bool         `json:"available"`
	Basis     string       `json:"basis,omitempty"`
	Author    string       `json:"author,omitempty"`
	Items     []Suggestion `json:"items,omitempty"`
}

func (r *Repository) TopAuthor(ctx context.Context, userID uint64) (string, error) {
	var name string
	err := r.db.QueryRowContext(ctx, `
SELECT a.name
FROM (
  SELECT book_id, updated_at AS seen_at FROM reading_list_items WHERE user_id = ?
  UNION ALL
  SELECT book_id, borrowed_at FROM loans WHERE user_id = ?
) mine
JOIN book_authors ba ON ba.book_id = mine.book_id
JOIN authors a ON a.id = ba.author_id
GROUP BY a.id, a.name
ORDER BY COUNT(*) DESC, MAX(mine.seen_at) DESC, a.id
LIMIT 1`, userID, userID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find top author of user %d: %w", userID, err)
	}
	return name, nil
}

func (r *Repository) OwnedTitles(ctx context.Context, userID uint64) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT DISTINCT b.title
FROM books b
WHERE b.id IN (
  SELECT book_id FROM reading_list_items WHERE user_id = ?
  UNION
  SELECT book_id FROM loans WHERE user_id = ?
)`, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("list titles of user %d: %w", userID, err)
	}
	defer rows.Close()
	var titles []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, fmt.Errorf("scan title: %w", err)
		}
		titles = append(titles, t)
	}
	return titles, rows.Err()
}

func (s *Service) Recommend(ctx context.Context, userID uint64) (Recommendations, error) {
	repo := NewRepository(s.DB)
	author, err := repo.TopAuthor(ctx, userID)
	if err != nil {
		return Recommendations{}, err
	}
	if s.Store == nil {
		return Recommendations{}, nil
	}

	if author == "" {
		products, err := s.Store.BestSellers(ctx, suggestionCount)
		if err != nil {
			return Recommendations{}, nil
		}
		return result("best_sellers", "", products), nil
	}

	owned, err := repo.OwnedTitles(ctx, userID)
	if err != nil {
		return Recommendations{}, err
	}
	products, err := s.Store.Search(ctx, author, searchSize, true)
	if err != nil {
		return Recommendations{}, nil
	}
	return result("author", author, byAuthorNotOwned(products, author, owned)), nil
}

func byAuthorNotOwned(products []gramedia.Product, author string, owned []string) []gramedia.Product {
	author = strings.ToLower(author)
	kept := []gramedia.Product{}
	for _, p := range products {
		if !strings.Contains(strings.ToLower(p.Author), author) || hasOwnedTitle(p.Title, owned) {
			continue
		}
		kept = append(kept, p)
	}
	return kept
}

func hasOwnedTitle(title string, owned []string) bool {
	title = strings.ToLower(title)
	for _, t := range owned {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && strings.Contains(title, t) {
			return true
		}
	}
	return false
}

func result(basis, author string, products []gramedia.Product) Recommendations {
	if len(products) == 0 {
		return Recommendations{}
	}
	r := Recommendations{Available: true, Basis: basis, Author: author}
	for _, p := range products[:min(len(products), suggestionCount)] {
		s := Suggestion{Title: p.Title, Author: p.Author, Cover: p.Image, Price: p.Price.Current, Currency: p.Price.Currency}
		if p.URL != "" {
			link := p.URL
			s.URL = &link
		}
		r.Items = append(r.Items, s)
	}
	return r
}

func (s *Service) recommendations(w http.ResponseWriter, r *http.Request) error {
	result, err := s.Recommend(r.Context(), auth.Current(r.Context()).ID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, result)
	return nil
}
