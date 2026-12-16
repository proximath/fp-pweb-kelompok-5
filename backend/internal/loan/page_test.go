package loan

import (
	"net/http"
	"os"
	"strings"
	"testing"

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
	renderer, err := web.NewRenderer(os.DirFS("../../../frontend/templates"))
	if err != nil {
		t.Fatalf("templates: %v", err)
	}
	sessions := auth.New(db, []byte(strings.Repeat("x", 32)))
	mux := http.NewServeMux()
	sessions.RegisterRoutes(mux)
	lending := &Service{DB: db, Auth: sessions}
	lending.RegisterRoutes(mux)
	catalog := &books.Service{DB: db, Auth: sessions, Borrow: lending.Check, HasReviews: true}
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
}
