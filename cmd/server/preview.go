package main

import (
	"github.com/proximath/fp-pweb-kelompok-5/internal/books"
	"html/template"
	"io"
)

// Replace this adapter with the shared web renderer when integrating B's layout.
func preview() books.Renderer {
	base := template.Must(template.New("preview").Parse(`{{define "loan_box"}}{{end}}
{{define "start"}}<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Libra · Books</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/bootstrap@5.3.3/dist/css/bootstrap.min.css"></head><body>{{end}}`))
	template.Must(base.ParseFiles("templates/catalog.html", "templates/admin_books.html", "templates/book_form.html", "templates/book.html"))
	return func(w io.Writer, name string, v books.View) error {
		if e := base.ExecuteTemplate(w, "start", v); e != nil {
			return e
		}
		if e := base.ExecuteTemplate(w, name, v); e != nil {
			return e
		}
		_, e := io.WriteString(w, "</body></html>")
		return e
	}
}
