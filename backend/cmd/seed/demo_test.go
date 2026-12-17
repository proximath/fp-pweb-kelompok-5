package main

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/testdb"
	"testing"
)

func TestDemoLoanStock(t *testing.T) {
	db := testdb.New(t, "000001_foundation", "000002_books")
	if err := demo(db); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM books WHERE isbn IN ('9789793062792','9789799731234')
AND stock_total=3 AND stock_available=3`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected two demo loan titles with three available copies, got %d: %v", count, err)
	}
}

func TestDemo(t *testing.T) {
	db := testdb.New(t, "000001_foundation", "000002_books")
	testdb.Exec(t, db, `INSERT INTO books(title,isbn,stock_total,stock_available) VALUES ('Laskar Pelangi','9789793062792',6,4);
	INSERT INTO authors(name) VALUES ('Andrea Hirata'); INSERT INTO book_authors VALUES(1,1);
	INSERT INTO categories(name) VALUES('Fiction'); INSERT INTO book_categories VALUES(1,1)`)
	if e := demo(db); e != nil {
		t.Fatal(e)
	}
	var cover string
	if err := db.QueryRow(`SELECT cover_url FROM books WHERE id=1`).Scan(&cover); err != nil || cover == "" {
		t.Fatal("missing cover for existing demo entry", err)
	}
	testdb.Exec(t, db, `UPDATE books SET title='My edition',cover_url='https://example.org/custom.jpg' WHERE id=1`)
	testdb.Loans(t, db)
	testdb.Apply(t, db, "000004_reviews", "up")
	testdb.Exec(t, db, `INSERT INTO users(name,email,password_hash) VALUES('Demo','demo@example.org','x'); INSERT INTO loans(user_id,book_id,status) VALUES(1,1,'returned')`)
	for range 2 {
		if e := demo(db); e != nil {
			t.Fatal(e)
		}
	}
	var books, authors, reviews, categories int
	if e := db.QueryRow(`SELECT (SELECT COUNT(*) FROM books),(SELECT COUNT(*) FROM authors),(SELECT COUNT(*) FROM reviews WHERE user_id=1 AND book_id=1),(SELECT COUNT(*) FROM categories)`).Scan(&books, &authors, &reviews, &categories); e != nil || books < 21 || books > 30 || authors < 15 || authors >= books || reviews != 1 || categories < 5 {
		t.Fatal(books, authors, reviews, categories, e)
	}
	var complete int
	if e := db.QueryRow(`SELECT COUNT(DISTINCT b.id) FROM books b JOIN book_authors a ON a.book_id=b.id JOIN book_categories c ON c.book_id=b.id
	WHERE publisher IS NOT NULL AND pages>0 AND published_year>0 AND cover_url LIKE 'https://cdn.gramedia.com/%' AND synopsis<>'' AND shelf_location<>''`).Scan(&complete); e != nil || complete != books-1 {
		t.Fatal("incomplete records", complete, e)
	}
	var preserved bool
	if e := db.QueryRow(`SELECT title='My edition' AND cover_url='https://example.org/custom.jpg' AND stock_total=6 AND stock_available=4 FROM books WHERE id=1`).Scan(&preserved); e != nil || !preserved {
		t.Fatal("demo overwrote user edits or outstanding loans", e)
	}
}
