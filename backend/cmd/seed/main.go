package main

import (
	"flag"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/database"
	"golang.org/x/crypto/bcrypt"
	"log"
	"net/mail"
	"os"
	"strings"
)

func main() {
	withDemo := flag.Bool("demo", false, "add sample books, demo members with loans and reading lists, and eligible demo reviews")
	flag.Parse()
	db := database.Connect()
	defer db.Close()
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	pass := os.Getenv("ADMIN_PASSWORD")
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > 255 || len(pass) < 8 || len(pass) > 72 {
		log.Fatal("Set ADMIN_EMAIL and ADMIN_PASSWORD (8–72 bytes).")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal("Cannot hash password")
	}
	_, err = db.Exec(`INSERT INTO users(name,email,password_hash,role) VALUES('Librarian',?,?,'admin') ON DUPLICATE KEY UPDATE id=id`, email, hash)
	if err != nil {
		log.Fatal("Cannot seed admin. Check migrations.")
	}
	var ok bool
	if db.QueryRow(`SELECT role='admin' AND is_active AND deleted_at IS NULL FROM users WHERE email=?`, email).Scan(&ok) != nil || !ok {
		log.Fatal("Email belongs to an existing non-admin or inactive user.")
	}
	log.Print("Admin present. Existing passwords preserved.")
	if *withDemo {
		if err := demo(db); err != nil {
			log.Fatal("Could not seed sample books. Check migrations.")
		}
		log.Print("Demo catalog ready.")
		demoPass := os.Getenv("DEMO_PASSWORD")
		if len(demoPass) < 8 || len(demoPass) > 72 {
			log.Print("Set DEMO_PASSWORD (8–72 bytes) to add demo members, loans and reading lists.")
			return
		}
		if err := members(db, demoPass); err != nil {
			log.Fatal("Could not seed demo members. Check migrations.")
		}
		if err := demo(db); err != nil {
			log.Fatal("Could not seed demo reviews. Check migrations.")
		}
		log.Print("Demo members, loans and reading lists ready.")
	}
}
