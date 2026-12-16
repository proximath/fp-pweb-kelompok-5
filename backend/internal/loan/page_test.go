package loan

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/books"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/reviews"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

type pageFixture struct {
	apiFixture
	member []*http.Cookie
}

func setupPages(t *testing.T) pageFixture {
	t.Helper()
	db := testDB(t)
	testdb.Apply(t, db, "000004_reviews", "up")
	testdb.Apply(t, db, "000005_reading_list", "up")
	renderer, err := web.NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatalf("templates: %v", err)
	}
	sessions := auth.New(db, []byte(strings.Repeat("x", 32)))
	mux := http.NewServeMux()
	sessions.RegisterRoutes(mux)
	lending := &Service{DB: db, Auth: sessions}
	lending.RegisterRoutes(mux)
	lending.RegisterPages(mux, renderer)
	catalog := &books.Service{DB: db, Auth: sessions, Borrow: lending.Check, HasReviews: true, HasReadingList: true}
	catalog.RegisterPages(mux, renderer, &reviews.Service{DB: db, Auth: sessions})
	f := pageFixture{apiFixture: apiFixture{db: db, mux: mux}}
	f.member = f.signUp(t, "ayu")
	return f
}

func TestBorrowBox(t *testing.T) {
	f := setupPages(t)
	book := addBook(t, f.db, "Bumi Manusia", 1)
	page := "/books/1"

	w := f.call(f.member, "GET", page, "")
	testdb.Check(t, w, 200)
	body := w.Body.String()
	for _, want := range []string{`id="loan-box" data-book="1"`, "data-borrow", "Due back " + web.Date(today(f.db, 7)) + " if you borrow today.", "/static/js/book-loan.js"} {
		if !strings.Contains(body, want) {
			t.Errorf("can borrow: missing %q", want)
		}
	}

	testdb.Check(t, f.call(f.member, "POST", "/api/loans", `{"book_id":1}`), 201)
	body = f.call(f.member, "GET", page, "").Body.String()
	if !strings.Contains(body, "You're borrowing this") || strings.Contains(body, "data-borrow") {
		t.Error("borrowing: box does not say so")
	}

	budi := f.signUp(t, "budi")
	body = f.call(budi, "GET", page, "").Body.String()
	if !strings.Contains(body, "All copies are on loan.") || !strings.Contains(body, "disabled>Borrow this book") {
		t.Error("no copies: reason or disabled button missing")
	}

	testdb.Exec(t, f.db, `UPDATE users SET blocked_until = '2099-12-22 10:00:00' WHERE email = 'budi@example.org'`)
	testdb.Exec(t, f.db, `UPDATE books SET stock_available = 1, stock_total = 2 WHERE id = ?`, book)
	body = f.call(budi, "GET", page, "").Body.String()
	if !strings.Contains(body, "Borrowing is paused until 22 Dec 2099.") {
		t.Error("paused: reason missing")
	}
	if !strings.Contains(body, `data-reading data-current=""`) {
		t.Error("reading list control missing")
	}
	testdb.Exec(t, f.db, `INSERT INTO reading_list_items (user_id, book_id, status) VALUES (2, ?, 'reading')`, book)
	body = f.call(budi, "GET", page, "").Body.String()
	if !strings.Contains(body, `data-reading data-current="reading"`) {
		t.Error("reading list status not passed to the page")
	}
}

func TestMyLoansPage(t *testing.T) {
	f := setupPages(t)
	ayu := uint64(1)
	other := addUser(t, f.db, "budi")
	addLoan(t, f.db, ayu, addBook(t, f.db, "Bumi <Manusia>", 1), -2)
	addLoan(t, f.db, ayu, addBook(t, f.db, "Atomic Habits", 1), 4)
	addLoan(t, f.db, other, addBook(t, f.db, "Budi's book", 1), 1)
	done := addLoan(t, f.db, ayu, addBook(t, f.db, "Sapiens", 1), -1)
	if _, err := (&Service{DB: f.db}).Return(context.Background(), auth.User{ID: ayu}, done); err != nil {
		t.Fatal(err)
	}

	w := f.call(nil, "GET", "/loans", "")
	if w.Code != http.StatusSeeOther && w.Code != http.StatusFound {
		t.Fatalf("logged out: %d", w.Code)
	}

	w = f.call(f.member, "GET", "/loans", "")
	testdb.Check(t, w, 200)
	body := w.Body.String()
	for _, want := range []string{
		"2 of 3",
		"1 book",
		"After you return it",
		"Borrowing is paused",
		"“Bumi &lt;Manusia&gt;” is 2 days overdue.",
		"2 days overdue",
		"Due in 4 days",
		`data-return="1"`,
		"/static/js/loans.js",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("active tab is missing %q", want)
		}
	}
	if strings.Contains(body, "Budi&#39;s book") || strings.Contains(body, "Sapiens") {
		t.Error("active tab shows another member's loan or a returned one")
	}

	body = f.call(f.member, "GET", "/loans?tab=history", "").Body.String()
	for _, want := range []string{"Sapiens", "1 day late", "+2 days paused", `href="/books/4#reviews"`} {
		if !strings.Contains(body, want) {
			t.Errorf("history tab is missing %q", want)
		}
	}
	if strings.Contains(body, "data-return") {
		t.Error("history tab has a Return button")
	}
}

func TestMyLoansSummary(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	later := now.AddDate(0, 0, 4)
	earlier := now.AddDate(0, 0, -1)
	active := Loan{Status: "borrowed", DueIn: 3}

	tests := []struct {
		name      string
		loans     []Loan
		blocked   *time.Time
		canBorrow string
		notice    bool
	}{
		{"free", nil, nil, "Now", false},
		{"old pause is over", []Loan{active}, &earlier, "Now", false},
		{"paused", []Loan{active}, &later, "After 20 Dec", true},
		{"at the limit", []Loan{active, active, active}, nil, "After you return one", false},
		{"overdue wins", []Loan{active, {Status: "borrowed", Overdue: true, DaysOverdue: 1, Book: BookRef{Title: "X"}}}, &later, "After you return it", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := myLoans(tt.loans, tt.blocked, now)
			if v.CanBorrow != tt.canBorrow || (v.Notice != nil) != tt.notice || v.CanBorrowNow != (tt.canBorrow == "Now") {
				t.Errorf("got %q notice=%v", v.CanBorrow, v.Notice)
			}
		})
	}
}

func TestAdminLoansPage(t *testing.T) {
	f := setupPages(t)
	ayu := uint64(1)
	addLoan(t, f.db, ayu, addBook(t, f.db, "Bumi Manusia", 1), -2)
	addLoan(t, f.db, addUser(t, f.db, "budi"), addBook(t, f.db, "Sapiens", 1), 3)

	testdb.Check(t, f.call(f.member, "GET", "/admin/loans", ""), 403)
	testdb.Exec(t, f.db, `UPDATE users SET role = 'admin' WHERE id = ?`, ayu)

	body := f.call(f.member, "GET", "/admin/loans", "").Body.String()
	for _, want := range []string{"Bumi Manusia", "Sapiens", "2 days late", "Due in 3 days", `data-name="budi"`, "2 loans", "/static/js/loans.js"} {
		if !strings.Contains(body, want) {
			t.Errorf("all loans: missing %q", want)
		}
	}

	body = f.call(f.member, "GET", "/admin/loans?overdue=true&q=bumi", "").Body.String()
	if !strings.Contains(body, "Bumi Manusia") || strings.Contains(body, "Sapiens") || !strings.Contains(body, `aria-pressed="true"`) {
		t.Error("overdue filter with search is wrong")
	}
	if !strings.Contains(body, `href="/admin/loans?q=bumi"`) {
		t.Error("turning overdue off should keep the search")
	}

	body = f.call(f.member, "GET", "/admin/loans?status=returned", "").Body.String()
	if !strings.Contains(body, "No loans found") {
		t.Error("empty state missing")
	}
	testdb.Check(t, f.call(f.member, "GET", "/admin/loans?status=lost", ""), 400)
}

func TestFilterLinks(t *testing.T) {
	v := adminLoans(LoanPage{Page: 2, PerPage: 10, Total: 35}, "a b", "", false)
	want := FilterLinks{
		All:      "/admin/loans?q=a+b",
		Borrowed: "/admin/loans?q=a+b&status=borrowed",
		Returned: "/admin/loans?q=a+b&status=returned",
		Overdue:  "/admin/loans?overdue=true&q=a+b&status=borrowed",
	}
	if v.Links != want {
		t.Errorf("links = %+v", v.Links)
	}
	if v.Previous != "/admin/loans?q=a+b" || v.Next != "/admin/loans?page=3&q=a+b" {
		t.Errorf("pager = %q, %q", v.Previous, v.Next)
	}
	on := adminLoans(LoanPage{Page: 1, PerPage: 10}, "", "borrowed", true)
	if on.Links.Overdue != "/admin/loans?status=borrowed" || on.Links.Borrowed != "/admin/loans?overdue=true&status=borrowed" || on.Links.Returned != "/admin/loans?status=returned" {
		t.Errorf("overdue on: %+v", on.Links)
	}
}
