package main

import (
	"database/sql"
	_ "embed"
	"encoding/csv"
	"fmt"
	"strings"
)

//go:embed books.csv
var catalog string

func demo(db *sql.DB) error {
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var ready bool
	if e = tx.QueryRow(`SELECT COUNT(*)=2 FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name IN ('loans','reviews')`).Scan(&ready); e != nil {
		return e
	}
	rows, e := csv.NewReader(strings.NewReader(catalog)).ReadAll()
	if e != nil {
		return e
	}
	for i, row := range rows[1:] {
		isbn, title, author, category := row[0], row[1], row[2], row[3]
		publisher, year, pages, language, cover, synopsis := row[4], row[5], row[6], row[7], row[8], row[9]
		copies := 1 + i%5
		originalDemo := isbn == "9789793062792" || isbn == "9789799731234"
		if originalDemo {
			// The demo members borrow one of three copies of each original title.
			copies = 3
		}
		shelf := fmt.Sprintf("%c-%02d", 'A'+i/5, i%5+1)
		res, e := tx.Exec(`INSERT INTO books(isbn,title,shelf_location,synopsis,published_year,language,stock_total,stock_available,publisher,pages,cover_url)
SELECT ?,?,?,?,?,?,?,?,?,?,? FROM DUAL WHERE NOT EXISTS(SELECT 1 FROM books WHERE isbn=?)`, isbn, title, shelf, synopsis, year, language, copies, copies, publisher, pages, cover, isbn)
		if e != nil {
			return e
		}
		count, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if count == 1 {
			id, e := res.LastInsertId()
			if e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO authors(name) SELECT ? FROM DUAL WHERE NOT EXISTS(SELECT 1 FROM authors WHERE name=?)`, author, author); e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO book_authors SELECT ?,MIN(id) FROM authors WHERE name=?`, id, author); e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO categories(name) VALUES(?) ON DUPLICATE KEY UPDATE id=id`, category); e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO book_categories SELECT ?,id FROM categories WHERE name=?`, id, category); e != nil {
				return e
			}
		} else if originalDemo {
			// Complete the two original demo entries without resetting edits or stock.
			_, e = tx.Exec(`UPDATE books SET publisher=COALESCE(publisher,?),pages=COALESCE(pages,?),cover_url=COALESCE(cover_url,?)
WHERE isbn=? AND title=? AND deleted_at IS NULL`, publisher, pages, cover, isbn, title)
			if e != nil {
				return e
			}
		}
		if ready {
			_, e = tx.Exec(`INSERT INTO reviews(user_id,book_id,rating,body)
SELECT u.id,b.id,5,'I loved the characters and the setting.'
FROM users u JOIN books b ON b.isbn=?
WHERE u.email='demo@example.org' AND b.deleted_at IS NULL
AND EXISTS(SELECT 1 FROM loans WHERE user_id=u.id AND book_id=b.id)
AND NOT EXISTS(SELECT 1 FROM reviews WHERE user_id=u.id AND book_id=b.id)`, isbn)
			if e != nil {
				return e
			}
		}
	}
	return tx.Commit()
}
