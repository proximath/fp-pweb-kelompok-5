package main

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"testing"
)

func TestDemo(t *testing.T) {
	db := testdb.New(t, "000001_foundation", "000002_books")
	if e := demo(db); e != nil {
		t.Fatal(e)
	}
	testdb.Loans(t, db)
	testdb.Apply(t, db, "000004_reviews", "up")
	testdb.Exec(t, db, `INSERT INTO users(name,email,password_hash) VALUES('Demo','demo@example.org','x'); INSERT INTO loans(user_id,book_id,status) VALUES(1,1,'returned')`)
	for range 2 {
		if e := demo(db); e != nil {
			t.Fatal(e)
		}
	}
	var books, authors, reviews int
	if e := db.QueryRow(`SELECT (SELECT COUNT(*) FROM books),(SELECT COUNT(*) FROM authors),(SELECT COUNT(*) FROM reviews WHERE user_id=1 AND book_id=1)`).Scan(&books, &authors, &reviews); e != nil || books != 2 || authors != 2 || reviews != 1 {
		t.Fatal(books, authors, reviews, e)
	}
}
