package books

import (
	"context"
	"database/sql"
	"strings"
)

type relation struct {
	table, key string
	max        int
	ids        func(input) []uint64
}

// Only these identifiers are interpolated into SQL.
var relations = []relation{
	{"authors", "author", 150, func(i input) []uint64 { return i.Authors }},
	{"categories", "category", 100, func(i input) []uint64 { return i.Categories }},
}

const columns = `b.id,b.title,b.cover_url,b.stock_total,b.stock_available`

func (s *Service) List(ctx context.Context, f Filter) (Page, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	p := Page{Items: []Summary{}, Page: f.Page, PerPage: 10}
	where := " FROM books b WHERE b.deleted_at IS NULL"
	var args []any
	if f.Available {
		where += " AND b.stock_available>0"
	}
	if f.Category != 0 {
		where += " AND EXISTS (SELECT 1 FROM book_categories bc WHERE bc.book_id=b.id AND bc.category_id=?)"
		args = append(args, f.Category)
	}
	if f.Q != "" {
		where += ` AND (INSTR(b.title,?)>0 OR INSTR(b.isbn,?)>0 OR EXISTS
(SELECT 1 FROM book_authors ba JOIN authors a ON ba.author_id=a.id WHERE ba.book_id=b.id AND INSTR(a.name,?)>0))`
		args = append(args, f.Q, f.Q, f.Q)
	}
	if e := s.DB.QueryRowContext(ctx, "SELECT COUNT(*)"+where, args...).Scan(&p.Total); e != nil {
		return p, e
	}
	order := "b.title,b.id"
	if f.Sort == "newest" {
		order = "b.created_at DESC,b.id DESC"
	}
	rows, e := s.DB.QueryContext(ctx, "SELECT "+columns+",b.isbn"+where+" ORDER BY "+order+" LIMIT 10 OFFSET ?", append(args, (p.Page-1)*10)...)
	if e != nil {
		return p, e
	}
	defer rows.Close()
	for rows.Next() {
		var b Summary
		if e = rows.Scan(&b.ID, &b.Title, &b.Cover, &b.Total, &b.Available, &b.ListISBN); e != nil {
			return p, e
		}
		p.Items = append(p.Items, b)
	}
	if e = rows.Err(); e != nil {
		return p, e
	}
	e = s.populate(ctx, p.Items)
	return p, e
}
func (s *Service) populate(ctx context.Context, items []Summary) error {
	if len(items) == 0 {
		return nil
	}
	index := map[uint64]*Summary{}
	var args []any
	for i := range items {
		b := &items[i]
		index[b.ID] = b
		args = append(args, b.ID)
		b.Authors = []Name{}
		b.Categories = []Name{}
	}
	for _, rel := range relations {
		q := "SELECT j.book_id,n.id,n.name FROM book_" + rel.table + " j JOIN " + rel.table + " n ON n.id=j." + rel.key + "_id WHERE j.book_id IN (?" + strings.Repeat(",?", len(args)-1) + ") ORDER BY n.id"
		rows, e := s.DB.QueryContext(ctx, q, args...)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var id uint64
			var n Name
			if e = rows.Scan(&id, &n.ID, &n.Name); e != nil {
				return e
			}
			b := index[id]
			if rel.key == "author" {
				b.Authors = append(b.Authors, n)
			} else {
				b.Categories = append(b.Categories, n)
			}
		}
		if e = rows.Err(); e != nil {
			return e
		}
	}
	return nil
}
func (s *Service) book(ctx context.Context, id uint64) (Detail, error) {
	var d Detail
	e := s.DB.QueryRowContext(ctx, "SELECT "+columns+`,isbn,publisher,published_year,synopsis,pages,language,shelf_location FROM books b WHERE b.id=? AND b.deleted_at IS NULL`, id).Scan(&d.ID, &d.Title, &d.Cover, &d.Total, &d.Available, &d.ISBN, &d.Publisher, &d.Year, &d.Synopsis, &d.Pages, &d.Language, &d.Shelf)
	if e == sql.ErrNoRows {
		return d, missing
	}
	if e != nil {
		return d, e
	}
	items := []Summary{d.Summary}
	e = s.populate(ctx, items)
	d.Summary = items[0]
	return d, e
}
func (s *Service) names(ctx context.Context, rel relation, q string) ([]Name, error) {
	query := "SELECT id,name FROM " + rel.table + " WHERE INSTR(name,?)>0 ORDER BY name,id"
	if rel.key == "author" {
		query += " LIMIT 50"
	}
	rows, e := s.DB.QueryContext(ctx, query, q)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Name{}
	for rows.Next() {
		var n Name
		if e = rows.Scan(&n.ID, &n.Name); e != nil {
			return nil, e
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
