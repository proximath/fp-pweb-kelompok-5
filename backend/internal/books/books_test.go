package books

import (
	"database/sql"
	"encoding/json"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	db *sql.DB
	m  *http.ServeMux
	c  []*http.Cookie
	s  *Service
}

func setup(t *testing.T) fixture {
	db := testdb.New(t, "000001_foundation", "000002_books")
	a := auth.New(db, []byte(strings.Repeat("x", 32)))
	m := http.NewServeMux()
	a.RegisterRoutes(m)
	s := &Service{DB: db, Auth: a}
	s.RegisterRoutes(m)
	testdb.Exec(t, db, `INSERT INTO authors(name) VALUES('Andrea Hirata');INSERT INTO categories(name) VALUES('Fiction')`)
	return fixture{db, m, testdb.Register(t, m), s}
}
func (f fixture) call(method, path, body string) *httptest.ResponseRecorder {
	return testdb.Call(f.m, f.c, method, path, body)
}
func (f fixture) admin(t *testing.T) { testdb.Exec(t, f.db, `UPDATE users SET role='admin'`) }
func TestBookDetail(t *testing.T) {
	f := setup(t)
	f.admin(t)
	testdb.Check(t, f.call("POST", "/api/books", book), 201)
	w := f.call("GET", "/api/books/1", "")
	if !strings.Contains(w.Body.String(), `"average":null`) {
		t.Fatal(w.Body.String())
	}
	testdb.Apply(t, f.db, "000004_reviews", "up")
	testdb.Loans(t, f.db)
	testdb.Exec(t, f.db, `INSERT INTO loans(user_id,book_id,status) VALUES(1,1,'borrowed'); INSERT INTO reviews(user_id,book_id,rating,body) VALUES(1,1,4,'Good')`)
	f.s.HasReviews = true
	w = f.call("GET", "/api/books/1", "")
	for _, value := range []string{`"average":4`, `"review_id":1`, `"active_loan_id":1`, `"has_borrowed":true`} {
		if !strings.Contains(w.Body.String(), value) {
			t.Error(w.Body.String())
		}
	}
}

const book = `{"title":"Laskar Pelangi","isbn":"9789793062792","author_ids":[1],"category_ids":[1],"stock_total":3}`

func TestISBN(t *testing.T) {
	for s, want := range map[string]bool{"9789793062792": true, "9789793062793": false, "0306406152": true, "123": false, "978979306279a": false} {
		if validISBN(s) != want {
			t.Error(s)
		}
	}
}
func TestCatalog(t *testing.T) {
	f := setup(t)
	f.admin(t)
	testdb.Check(t, f.call("POST", "/api/books", book), 201)
	testdb.Check(t, f.call("GET", "/api/books?sort=isbn", ""), 400)
	for _, path := range []string{"?q=Hirata", "?category=1&available=true", "?q=9789793062792"} {
		w := f.call("GET", "/api/books"+path, "")
		testdb.Check(t, w, 200)
		var p Page
		if json.Unmarshal(w.Body.Bytes(), &p) != nil || len(p.Items) != 1 || p.Items[0].Authors[0].Name != "Andrea Hirata" {
			t.Fatal(w.Body.String())
		}
	}
	w := f.call("GET", "/api/books?page=2", "")
	if !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatal(w.Body.String())
	}
}
func TestBookWrites(t *testing.T) {
	f := setup(t)
	testdb.Check(t, f.call("POST", "/api/books", book), 403)
	f.admin(t)
	testdb.Check(t, f.call("POST", "/api/books", strings.Replace(book, "[1]", "[99]", 1)), 400)
	w := f.call("POST", "/api/books", book)
	testdb.Check(t, w, 201)
	p := w.Header().Get("Location")
	testdb.Check(t, f.call("POST", "/api/books", book), 409)
	testdb.Check(t, f.call("DELETE", p, ""), 204)
	testdb.Check(t, f.call("GET", p, ""), 404)
}
func TestConcurrentStock(t *testing.T) {
	f := setup(t)
	f.admin(t)
	testdb.Check(t, f.call("POST", "/api/books", book), 201)
	tx, e := f.db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`UPDATE books SET stock_available=1 WHERE id=1`); e != nil {
		t.Fatal(e)
	}
	ch := make(chan *httptest.ResponseRecorder, 1)
	go func() { ch <- f.call("PUT", "/api/books/1", strings.Replace(book, ":3}", ":5}", 1)) }()
	// Observe the edit waiting on this database's book row before releasing it.
	// The process list shows our own sessions without global PROCESS privileges.
	deadline := time.Now().Add(5 * time.Second)
	for {
		var waiting bool
		err := f.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM information_schema.PROCESSLIST
			WHERE DB=DATABASE() AND ID<>CONNECTION_ID() AND COMMAND IN ('Query','Execute')
			AND (INFO LIKE 'SELECT%FROM books%FOR UPDATE%' OR INFO LIKE 'UPDATE books SET%'))`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case w := <-ch:
			t.Fatalf("edit finished before borrow committed: %d", w.Code)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("edit never reached the locked book")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	w := <-ch
	testdb.Check(t, w, 200)
	if !strings.Contains(w.Body.String(), `"stock_available":3`) {
		t.Fatal(w.Body.String())
	}
	var total, available int
	if err := f.db.QueryRow("SELECT stock_total,stock_available FROM books WHERE id=1").Scan(&total, &available); err != nil || total != 5 || available != 3 {
		t.Fatalf("persisted total=%d available=%d: %v", total, available, err)
	}
	testdb.Check(t, f.call("PUT", "/api/books/1", strings.Replace(book, ":3}", ":1}", 1)), 409)
	testdb.Check(t, f.call("DELETE", "/api/books/1", ""), 409)
}
