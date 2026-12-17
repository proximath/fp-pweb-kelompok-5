package loan

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/books"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
)

const (
	LoanDays      = 7
	MaxActive     = 3
	PenaltyPerDay = 2
	perPage       = 10
)

var (
	errLoanMissing = httpx.Err(404, "We couldn't find that loan.")
	errBookMissing = httpx.Err(404, "We couldn't find that book.")
	errNoAccount   = httpx.Err(401, "Log in to continue.")
)

type Service struct {
	DB   *sql.DB
	Auth *auth.Service
}

type Returned struct {
	Loan         Loan       `json:"loan"`
	PenaltyDays  int        `json:"penalty_days"`
	BlockedUntil *time.Time `json:"blocked_until"`
}

type LoanPage struct {
	Items   []Loan `json:"items"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
	Total   int    `json:"total"`
}

func (s *Service) Check(ctx context.Context, userID, bookID uint64) (*books.BorrowCheck, error) {
	repo := NewRepository(s.DB)
	b, err := repo.Borrower(ctx, userID)
	if err != nil {
		return nil, err
	}
	stock, err := repo.Stock(ctx, bookID)
	if errors.Is(err, ErrBookNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	reason, err := refusal(ctx, repo, b, userID, bookID, stock)
	if err != nil {
		return nil, err
	}
	due, err := repo.DueDate(ctx, LoanDays)
	if err != nil {
		return nil, err
	}
	check := &books.BorrowCheck{Allowed: reason == "", Due: &due}
	if reason != "" {
		check.Reason = &reason
	}
	return check, nil
}

func refusal(ctx context.Context, repo *Repository, b Borrower, userID, bookID uint64, stock int) (string, error) {
	if !b.Active {
		return "Your account is deactivated. Ask a librarian.", nil
	}
	if b.Paused {
		return "Borrowing is paused until " + b.BlockedUntil.Format("2 Jan 2006") + ".", nil
	}
	overdue, err := repo.OldestOverdue(ctx, userID)
	if err != nil {
		return "", err
	}
	if overdue != nil {
		return fmt.Sprintf("Return “%s” first. It is %s overdue.", overdue.Title, Days(overdue.Days)), nil
	}
	active, err := repo.ActiveCount(ctx, userID)
	if err != nil {
		return "", err
	}
	if active >= MaxActive {
		return fmt.Sprintf("You already have %d books. Return one to borrow more.", MaxActive), nil
	}
	borrowing, err := repo.IsBorrowing(ctx, userID, bookID)
	if err != nil {
		return "", err
	}
	if borrowing {
		return "You're already borrowing this book.", nil
	}
	if stock <= 0 {
		return "All copies are on loan.", nil
	}
	return "", nil
}

func (s *Service) Borrow(ctx context.Context, userID, bookID uint64) (Loan, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Loan{}, err
	}
	defer tx.Rollback()
	repo := NewRepository(tx)

	b, err := repo.LockBorrower(ctx, userID)
	if errors.Is(err, ErrUserNotFound) {
		return Loan{}, errNoAccount
	}
	if err != nil {
		return Loan{}, err
	}
	stock, err := repo.LockStock(ctx, bookID)
	if errors.Is(err, ErrBookNotFound) {
		return Loan{}, errBookMissing
	}
	if err != nil {
		return Loan{}, err
	}
	reason, err := refusal(ctx, repo, b, userID, bookID, stock)
	if err != nil {
		return Loan{}, err
	}
	if reason != "" {
		return Loan{}, httpx.Err(409, reason)
	}

	id, err := repo.Insert(ctx, userID, bookID, LoanDays)
	if errors.Is(err, ErrAlreadyActive) {
		return Loan{}, httpx.Err(409, "You're already borrowing this book.")
	}
	if err != nil {
		return Loan{}, err
	}
	if err := repo.TakeCopy(ctx, bookID); err != nil {
		return Loan{}, err
	}
	if err := tx.Commit(); err != nil {
		return Loan{}, err
	}
	return NewRepository(s.DB).ByID(ctx, id)
}

func (s *Service) Return(ctx context.Context, actor auth.User, loanID uint64) (Returned, error) {
	l, err := NewRepository(s.DB).ByID(ctx, loanID)
	if errors.Is(err, ErrNotFound) {
		return Returned{}, errLoanMissing
	}
	if err != nil {
		return Returned{}, err
	}
	if l.Owner.ID != actor.ID && actor.Role != "admin" {
		return Returned{}, httpx.Err(403, "You can only return your own loans.")
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Returned{}, err
	}
	defer tx.Rollback()
	repo := NewRepository(tx)

	if _, err := repo.LockBorrower(ctx, l.Owner.ID); err != nil && !errors.Is(err, ErrUserNotFound) {
		return Returned{}, err
	}
	if _, err := repo.LockStock(ctx, l.Book.ID); err != nil {
		return Returned{}, err
	}
	locked, err := repo.LockByID(ctx, loanID)
	if err != nil {
		return Returned{}, err
	}
	if locked.Status != "borrowed" {
		return Returned{}, httpx.Err(409, "This loan was already returned.")
	}
	if err := repo.MarkReturned(ctx, loanID, PenaltyPerDay); err != nil {
		return Returned{}, err
	}
	if err := repo.PutCopyBack(ctx, l.Book.ID); err != nil {
		return Returned{}, err
	}
	if err := repo.ApplyPenalty(ctx, loanID); err != nil {
		return Returned{}, err
	}
	if err := tx.Commit(); err != nil {
		return Returned{}, err
	}

	repo = NewRepository(s.DB)
	done, err := repo.ByID(ctx, loanID)
	if err != nil {
		return Returned{}, err
	}
	b, err := repo.Borrower(ctx, done.Owner.ID)
	if err != nil && !errors.Is(err, ErrUserNotFound) {
		return Returned{}, err
	}
	if actor.Role == "admin" {
		done.User = &done.Owner
	}
	return Returned{Loan: done, PenaltyDays: done.PenaltyDays, BlockedUntil: b.BlockedUntil}, nil
}

func (s *Service) Mine(ctx context.Context, userID uint64, status string) ([]Loan, error) {
	if !validStatus(status) {
		return nil, httpx.Field("status", "Choose borrowed or returned.")
	}
	return NewRepository(s.DB).ListMine(ctx, userID, status)
}

func (s *Service) List(ctx context.Context, status, overdue, query string, page int) (LoanPage, error) {
	query = strings.TrimSpace(query)
	fields := map[string]string{}
	if !validStatus(status) {
		fields["status"] = "Choose borrowed or returned."
	}
	if overdue != "" && overdue != "true" && overdue != "false" {
		fields["overdue"] = "Use true or false."
	}
	if utf8.RuneCountInString(query) > 100 {
		fields["q"] = "Use up to 100 characters."
	}
	if len(fields) > 0 {
		return LoanPage{}, httpx.Invalid(fields)
	}

	items, total, err := NewRepository(s.DB).List(ctx, ListFilter{
		Status:  status,
		Overdue: overdue == "true",
		Query:   query,
		Limit:   perPage,
		Offset:  (page - 1) * perPage,
	})
	if err != nil {
		return LoanPage{}, err
	}
	for i := range items {
		items[i].User = &items[i].Owner
	}
	return LoanPage{Items: items, Page: page, PerPage: perPage, Total: total}, nil
}

func validStatus(status string) bool {
	return status == "" || status == "borrowed" || status == "returned"
}

func Days(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}
