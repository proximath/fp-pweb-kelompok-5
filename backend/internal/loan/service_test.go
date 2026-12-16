package loan

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	return testdb.New(t, "000001_foundation", "000002_books", "000003_loans")
}

func addUser(t *testing.T, db *sql.DB, name string) uint64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users (name, email, password_hash) VALUES (?, ?, 'x')`, name, name+"@example.org")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return uint64(id)
}

func addBook(t *testing.T, db *sql.DB, title string, copies int) uint64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO books (title, stock_total, stock_available) VALUES (?, ?, ?)`, title, copies, copies)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return uint64(id)
}

func addLoan(t *testing.T, db *sql.DB, userID, bookID uint64, dueInDays int) uint64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO loans (user_id, book_id, borrowed_at, due_date) VALUES (?, ?, NOW() - INTERVAL 7 DAY, CURDATE() + INTERVAL ? DAY)`, userID, bookID, dueInDays)
	if err != nil {
		t.Fatal(err)
	}
	testdb.Exec(t, db, `UPDATE books SET stock_available = stock_available - 1 WHERE id = ?`, bookID)
	id, _ := res.LastInsertId()
	return uint64(id)
}

func stockOf(t *testing.T, db *sql.DB, bookID uint64) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT stock_available FROM books WHERE id = ?`, bookID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countLoans(t *testing.T, db *sql.DB, where string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM loans WHERE `+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func wantProblem(t *testing.T, err error, status int, message string) {
	t.Helper()
	var p *httpx.Problem
	if !errors.As(err, &p) || p.Status != status || (message != "" && p.Message != message) {
		t.Fatalf("err = %v, want %d %q", err, status, message)
	}
}

func today(db *sql.DB, days int) string {
	var d time.Time
	db.QueryRow(`SELECT CURDATE() + INTERVAL ? DAY`, days).Scan(&d)
	return d.Format("2006-01-02")
}

func TestBorrow(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ayu := addUser(t, db, "ayu")
	book := addBook(t, db, "Bumi Manusia", 2)

	l, err := s.Borrow(context.Background(), ayu, book)
	if err != nil {
		t.Fatalf("Borrow: %v", err)
	}
	if l.Status != "borrowed" || l.Book.Title != "Bumi Manusia" || l.DueDate != today(db, 7) || l.Overdue || l.ReturnedAt != nil || l.User != nil {
		t.Errorf("unexpected loan: %+v", l)
	}
	if got := stockOf(t, db, book); got != 1 {
		t.Errorf("stock = %d, want 1", got)
	}
}

func TestBorrowRules(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, db *sql.DB, user, book uint64)
		want  string
	}{
		{"deactivated comes first", func(t *testing.T, db *sql.DB, user, book uint64) {
			testdb.Exec(t, db, `UPDATE users SET is_active = 0, blocked_until = NOW() + INTERVAL 3 DAY WHERE id = ?`, user)
		}, "Your account is deactivated. Ask a librarian."},
		{"paused before overdue", func(t *testing.T, db *sql.DB, user, book uint64) {
			testdb.Exec(t, db, `UPDATE users SET blocked_until = '2099-12-22 10:00:00' WHERE id = ?`, user)
			addLoan(t, db, user, addBook(t, db, "Other", 1), -2)
		}, "Borrowing is paused until 22 Dec 2099."},
		{"overdue before the limit", func(t *testing.T, db *sql.DB, user, book uint64) {
			addLoan(t, db, user, addBook(t, db, "Laskar Pelangi", 1), -2)
			addLoan(t, db, user, addBook(t, db, "Sapiens", 1), -1)
			addLoan(t, db, user, addBook(t, db, "Atomic Habits", 1), 3)
		}, "Return “Laskar Pelangi” first. It is 2 days overdue."},
		{"one day overdue", func(t *testing.T, db *sql.DB, user, book uint64) {
			addLoan(t, db, user, addBook(t, db, "Sapiens", 1), -1)
		}, "Return “Sapiens” first. It is 1 day overdue."},
		{"three active loans", func(t *testing.T, db *sql.DB, user, book uint64) {
			for i := 0; i < 3; i++ {
				addLoan(t, db, user, addBook(t, db, fmt.Sprint("Book ", i), 1), 0)
			}
		}, "You already have 3 books. Return one to borrow more."},
		{"already borrowing before stock", func(t *testing.T, db *sql.DB, user, book uint64) {
			addLoan(t, db, user, book, 5)
		}, "You're already borrowing this book."},
		{"no copies", func(t *testing.T, db *sql.DB, user, book uint64) {
			addLoan(t, db, addUser(t, db, "budi"), book, 5)
		}, "All copies are on loan."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := testDB(t)
			s := &Service{DB: db}
			user := addUser(t, db, "ayu")
			book := addBook(t, db, "Bumi Manusia", 1)
			tt.setup(t, db, user, book)
			before := stockOf(t, db, book)
			loans := countLoans(t, db, "TRUE")

			check, err := s.Check(context.Background(), user, book)
			if err != nil || check == nil || check.Allowed || check.Reason == nil || *check.Reason != tt.want {
				t.Errorf("Check = %+v, %v; want reason %q", check, err, tt.want)
			}

			_, err = s.Borrow(context.Background(), user, book)
			wantProblem(t, err, 409, tt.want)
			if stockOf(t, db, book) != before || countLoans(t, db, "TRUE") != loans {
				t.Error("a refused borrow changed the database")
			}
		})
	}
}

func TestBorrowAllowedAfterPause(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ayu := addUser(t, db, "ayu")
	book := addBook(t, db, "Bumi Manusia", 1)
	testdb.Exec(t, db, `UPDATE users SET blocked_until = NOW() - INTERVAL 1 MINUTE WHERE id = ?`, ayu)
	addLoan(t, db, ayu, addBook(t, db, "Due today", 1), 0)

	check, err := s.Check(context.Background(), ayu, book)
	if err != nil || !check.Allowed || check.Reason != nil || *check.Due != today(db, 7) {
		t.Fatalf("Check = %+v, %v", check, err)
	}
	if _, err := s.Borrow(context.Background(), ayu, book); err != nil {
		t.Fatalf("Borrow: %v", err)
	}
}

func TestBorrowMissingBook(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ayu := addUser(t, db, "ayu")
	gone := addBook(t, db, "Gone", 1)
	testdb.Exec(t, db, `UPDATE books SET deleted_at = NOW() WHERE id = ?`, gone)

	_, err := s.Borrow(context.Background(), ayu, gone)
	wantProblem(t, err, 404, "")
	_, err = s.Borrow(context.Background(), ayu, 999)
	wantProblem(t, err, 404, "")
	if check, err := s.Check(context.Background(), ayu, gone); check != nil || err != nil {
		t.Errorf("Check on a deleted book = %+v, %v", check, err)
	}
}

func TestReturn(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	ayuID := addUser(t, db, "ayu")
	ayu := auth.User{ID: ayuID, Role: "member"}
	budi := auth.User{ID: addUser(t, db, "budi"), Role: "member"}
	admin := auth.User{ID: addUser(t, db, "dewi"), Role: "admin"}
	book := addBook(t, db, "Bumi Manusia", 2)
	onTime := addLoan(t, db, ayuID, book, 0)

	_, err := s.Return(ctx, budi, onTime)
	wantProblem(t, err, 403, "You can only return your own loans.")
	if stockOf(t, db, book) != 1 || countLoans(t, db, "status = 'borrowed'") != 1 {
		t.Fatal("another member's return changed the loan")
	}

	r, err := s.Return(ctx, ayu, onTime)
	if err != nil {
		t.Fatalf("Return: %v", err)
	}
	if r.Loan.Status != "returned" || r.Loan.ReturnedAt == nil || r.PenaltyDays != 0 || r.BlockedUntil != nil || r.Loan.User != nil {
		t.Errorf("on-time return: %+v", r)
	}
	if stockOf(t, db, book) != 2 {
		t.Error("copy not put back")
	}

	_, err = s.Return(ctx, ayu, onTime)
	wantProblem(t, err, 409, "This loan was already returned.")
	_, err = s.Return(ctx, admin, onTime)
	wantProblem(t, err, 409, "This loan was already returned.")
	if stockOf(t, db, book) != 2 {
		t.Error("returning twice changed the stock")
	}

	_, err = s.Return(ctx, ayu, 999)
	wantProblem(t, err, 404, "")
}

func TestReturnLatePenalty(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	ayuID := addUser(t, db, "ayu")
	admin := auth.User{ID: addUser(t, db, "dewi"), Role: "admin"}
	book := addBook(t, db, "Bumi Manusia", 1)
	late := addLoan(t, db, ayuID, book, -3)

	r, err := s.Return(ctx, admin, late)
	if err != nil {
		t.Fatalf("Return: %v", err)
	}
	if r.PenaltyDays != 6 || r.Loan.PenaltyDays != 6 || r.Loan.User == nil || r.Loan.User.ID != ayuID {
		t.Errorf("late return: %+v", r)
	}
	if r.BlockedUntil == nil || !r.BlockedUntil.Equal(r.Loan.ReturnedAt.AddDate(0, 0, 6)) {
		t.Errorf("blocked_until = %v, want returned_at + 6 days (%v)", r.BlockedUntil, r.Loan.ReturnedAt.AddDate(0, 0, 6))
	}

	testdb.Exec(t, db, `UPDATE users SET blocked_until = '2099-01-01 00:00:00' WHERE id = ?`, ayuID)
	again := addLoan(t, db, ayuID, book, -1)
	r, err = s.Return(ctx, auth.User{ID: ayuID, Role: "member"}, again)
	if err != nil {
		t.Fatalf("Return: %v", err)
	}
	if r.PenaltyDays != 2 || r.BlockedUntil == nil || r.BlockedUntil.Year() != 2099 {
		t.Errorf("a later pause must be kept: %+v", r)
	}
}

func TestMineAndList(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ctx := context.Background()
	ayu := addUser(t, db, "ayu")
	budi := addUser(t, db, "budi")
	addLoan(t, db, ayu, addBook(t, db, "Bumi Manusia", 1), -2)
	addLoan(t, db, ayu, addBook(t, db, "Sapiens", 1), 4)
	returned := addLoan(t, db, budi, addBook(t, db, "Clean Code", 1), -5)
	if _, err := s.Return(ctx, auth.User{ID: budi}, returned); err != nil {
		t.Fatal(err)
	}
	addLoan(t, db, budi, addBook(t, db, "Atomic Habits", 1), -1)

	mine, err := s.Mine(ctx, ayu, "")
	if err != nil || len(mine) != 2 {
		t.Fatalf("Mine = %d loans, %v", len(mine), err)
	}
	for _, l := range mine {
		if l.User != nil {
			t.Error("member response includes the user")
		}
		if l.Book.Title == "Bumi Manusia" && (!l.Overdue || l.DaysOverdue != 2) {
			t.Errorf("overdue not computed: %+v", l)
		}
		if l.Book.Title == "Sapiens" && (l.Overdue || l.DueIn != 4) {
			t.Errorf("due in 4 days: %+v", l)
		}
	}
	if got, _ := s.Mine(ctx, budi, "returned"); len(got) != 1 || got[0].PenaltyDays != 10 {
		t.Errorf("budi's history = %+v", got)
	}
	_, err = s.Mine(ctx, ayu, "lost")
	wantProblem(t, err, 400, "")

	titles := func(p LoanPage) string {
		out := ""
		for _, l := range p.Items {
			out += l.Book.Title + ";"
		}
		return out
	}
	page, err := s.List(ctx, "", "true", "", 1)
	if err != nil || titles(page) != "Bumi Manusia;Atomic Habits;" || page.Total != 2 {
		t.Errorf("overdue list, oldest due first = %q (total %d), %v", titles(page), page.Total, err)
	}
	if page.Items[0].User == nil || page.Items[0].User.Name != "ayu" {
		t.Error("admin list is missing the user")
	}
	page, _ = s.List(ctx, "returned", "", "", 1)
	if titles(page) != "Clean Code;" {
		t.Errorf("returned = %q", titles(page))
	}
	page, _ = s.List(ctx, "", "", "budi@", 1)
	if page.Total != 2 {
		t.Errorf("search by email: total %d", page.Total)
	}
	page, _ = s.List(ctx, "", "", "sapi", 1)
	if titles(page) != "Sapiens;" {
		t.Errorf("search by title = %q", titles(page))
	}
	page, _ = s.List(ctx, "", "", "", 2)
	if page.Total != 4 || len(page.Items) != 0 || page.Items == nil {
		t.Errorf("page past the end: %+v", page)
	}
	_, err = s.List(ctx, "lost", "maybe", "", 1)
	wantProblem(t, err, 400, "")
}

func race(n int, run func(i int) error) []error {
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = run(i)
		}(i)
	}
	close(start)
	wg.Wait()
	return errs
}

func tally(t *testing.T, errs []error, message string) int {
	t.Helper()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantProblem(t, err, 409, message)
	}
	return ok
}

func TestConcurrentBorrowOfLastCopy(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	book := addBook(t, db, "Bumi Manusia", 1)
	users := make([]uint64, 10)
	for i := range users {
		users[i] = addUser(t, db, fmt.Sprint("member", i))
	}

	errs := race(len(users), func(i int) error {
		_, err := s.Borrow(context.Background(), users[i], book)
		return err
	})
	if ok := tally(t, errs, "All copies are on loan."); ok != 1 {
		t.Errorf("%d borrows succeeded, want 1", ok)
	}
	if stock := stockOf(t, db, book); stock != 0 {
		t.Errorf("stock = %d, want 0", stock)
	}
	if n := countLoans(t, db, "book_id = ?", book); n != 1 {
		t.Errorf("loans = %d, want 1", n)
	}
}

func TestConcurrentBorrowBySameUser(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ayu := addUser(t, db, "ayu")
	book := addBook(t, db, "Bumi Manusia", 5)

	errs := race(8, func(int) error {
		_, err := s.Borrow(context.Background(), ayu, book)
		return err
	})
	if ok := tally(t, errs, "You're already borrowing this book."); ok != 1 {
		t.Errorf("%d borrows succeeded, want 1", ok)
	}
	if stock := stockOf(t, db, book); stock != 4 {
		t.Errorf("stock = %d, want 4", stock)
	}
}

func TestConcurrentBorrowLimit(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ayu := addUser(t, db, "ayu")
	shelf := make([]uint64, 6)
	for i := range shelf {
		shelf[i] = addBook(t, db, fmt.Sprint("Book ", i), 1)
	}

	errs := race(len(shelf), func(i int) error {
		_, err := s.Borrow(context.Background(), ayu, shelf[i])
		return err
	})
	if ok := tally(t, errs, "You already have 3 books. Return one to borrow more."); ok != MaxActive {
		t.Errorf("%d borrows succeeded, want %d", ok, MaxActive)
	}
}

func TestConcurrentReturn(t *testing.T) {
	db := testDB(t)
	s := &Service{DB: db}
	ayu := addUser(t, db, "ayu")
	book := addBook(t, db, "Bumi Manusia", 3)
	loan := addLoan(t, db, ayu, book, -1)

	errs := race(8, func(int) error {
		_, err := s.Return(context.Background(), auth.User{ID: ayu, Role: "member"}, loan)
		return err
	})
	if ok := tally(t, errs, "This loan was already returned."); ok != 1 {
		t.Errorf("%d returns succeeded, want 1", ok)
	}
	if stock := stockOf(t, db, book); stock != 3 {
		t.Errorf("stock = %d, want 3", stock)
	}
	var penalty int
	db.QueryRow(`SELECT penalty_days FROM loans WHERE id = ?`, loan).Scan(&penalty)
	if penalty != 2 {
		t.Errorf("penalty_days = %d, want 2", penalty)
	}
}
