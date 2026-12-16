package main

import (
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/books"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/database"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/gramedia"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/loan"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/readinglist"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/reviews"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/user"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

func main() {
	db := database.Connect()
	defer db.Close()
	mux := http.NewServeMux()
	sessions := auth.New(db, []byte(os.Getenv("JWT_SECRET")))
	if limit := os.Getenv("SIGNUP_LIMIT"); limit != "" {
		n, e := strconv.Atoi(limit)
		if e != nil || n < 1 {
			log.Fatal("Invalid SIGNUP_LIMIT")
		}
		sessions.SignupLimit = n
	}
	sessions.RegisterRoutes(mux)
	store := gramedia.New()
	catalog := &books.Service{DB: db, Auth: sessions, Store: store}
	if err := db.QueryRow(`SELECT COUNT(IF(table_name IN ('loans','reviews'),1,NULL))=2,COUNT(IF(table_name='reading_list_items',1,NULL))>0 FROM information_schema.tables WHERE table_schema=DATABASE()`).Scan(&catalog.HasReviews, &catalog.HasReadingList); err != nil {
		log.Fatal("Cannot read schema")
	}
	ratings := &reviews.Service{DB: db, Auth: sessions}
	ratings.RegisterRoutes(mux)
	catalog.RegisterRoutes(mux)
	people := &user.Service{DB: db, Auth: sessions}
	people.RegisterRoutes(mux)
	lending := &loan.Service{DB: db, Auth: sessions}
	lending.RegisterRoutes(mux)
	catalog.Borrow = lending.Check
	shelf := &readinglist.Service{DB: db, Auth: sessions, Store: store}
	shelf.RegisterRoutes(mux)
	renderer, err := registerFrontend(mux, os.DirFS("frontend"))
	if err != nil {
		log.Fatal(err)
	}
	catalog.RegisterPages(mux, renderer, ratings)
	people.RegisterPages(mux, renderer)
	lending.RegisterPages(mux, renderer)
	shelf.RegisterPages(mux, renderer)
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := http.Server{Addr: addr, Handler: httpx.Headers(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Print("Listening on ", addr)
	log.Fatal(server.ListenAndServe())
}
