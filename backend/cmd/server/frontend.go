package main

import (
	"io/fs"
	"net/http"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

func registerFrontend(mux *http.ServeMux, frontend fs.FS) (*web.Renderer, error) {
	templates, err := fs.Sub(frontend, "templates")
	if err != nil {
		return nil, err
	}
	renderer, err := web.NewRenderer(templates)
	if err != nil {
		return nil, err
	}
	static, err := fs.Sub(frontend, "static")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", web.Static(static)))
	for name, title := range map[string]string{"login": "Log in", "register": "Create account"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			renderer.Render(w, http.StatusOK, name, web.Page{Title: title, HideNavbar: true})
		})
	}
	return renderer, nil
}
