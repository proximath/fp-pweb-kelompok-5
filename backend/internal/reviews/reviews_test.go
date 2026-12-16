package reviews_test

import (
	"database/sql"
	"fmt"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/reviews"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"net/http"
	"strings"
	"testing"
)

const body = `{"rating":4,"body":" Good "}`
const path = "/api/books/1/reviews"

func setup(t *testing.T) (*sql.DB, *http.ServeMux, []*http.Cookie) {
	db := testdb.New(t, "000001_foundation", "000002_books", "000004_reviews")
	a := auth.New(db, []byte(strings.Repeat("a", 32)))
	m := http.NewServeMux()
	a.RegisterRoutes(m)
	s := &reviews.Service{DB: db, Auth: a}
	s.RegisterRoutes(m)
	testdb.Exec(t, db, `INSERT INTO books(title) VALUES('B')`)
	return db, m, testdb.Register(t, m)
}
func TestEligibility(t *testing.T) {
	db, m, c := setup(t)
	testdb.Check(t, testdb.Call(m, c, "POST", path, body), 500)
	testdb.Loans(t, db)
	testdb.Check(t, testdb.Call(m, c, "POST", path, body), 403)
	testdb.Exec(t, db, `INSERT INTO loans(user_id,book_id,status) VALUES(1,1,'returned')`)
	testdb.Check(t, testdb.Call(m, c, "POST", path, body), 201)
	testdb.Check(t, testdb.Call(m, c, "POST", path, body), 409)
	w := testdb.Call(m, c, "GET", path, "")
	testdb.Check(t, w, 200)
	if !strings.Contains(w.Body.String(), `"mine":true`) {
		t.Fatal(w.Body.String())
	}
	testdb.Check(t, testdb.Call(m, c, "PUT", "/api/reviews/1", `{"rating":1,"body":"changed"}`), 200)
}
func TestReviewOwnership(t *testing.T) {
	db, m, c := setup(t)
	testdb.Exec(t, db, `INSERT INTO users(name,email,password_hash) VALUES('Other','o@example.org','x');INSERT INTO reviews(user_id,book_id,rating,body) VALUES(2,1,3,'Ok')`)
	testdb.Check(t, testdb.Call(m, c, "DELETE", "/api/reviews/1", ""), 403)
	testdb.Exec(t, db, "UPDATE users SET role='admin' WHERE id=1")
	testdb.Check(t, testdb.Call(m, c, "PUT", "/api/reviews/1", body), 403)
	testdb.Check(t, testdb.Call(m, c, "DELETE", "/api/reviews/1", ""), 204)
	var n int
	if db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE entity='review' AND entity_id=1 AND user_id=1").Scan(&n) != nil || n != 1 {
		t.Fatal("audit missing")
	}
}
func TestReviewLimit(t *testing.T) {
	db, m, c := setup(t)
	testdb.Loans(t, db)
	for i := 1; i <= 6; i++ {
		if i > 1 {
			testdb.Exec(t, db, `INSERT INTO books(title) VALUES('B')`)
		}
		testdb.Exec(t, db, `INSERT INTO loans(user_id,book_id,status) VALUES(1,?,'borrowed')`, i)
		w := testdb.Call(m, c, "POST", fmt.Sprintf("/api/books/%d/reviews", i), body)
		if i <= 5 {
			testdb.Check(t, w, 201)
		} else {
			testdb.Check(t, w, 429)
			if w.Header().Get("Retry-After") == "" {
				t.Fatal("missing retry")
			}
		}
	}
}
