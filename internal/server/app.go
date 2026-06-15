// Package server wires foundry's HTTP layer together and exposes the App that
// feature modules (crm, analytics, …) register themselves onto. server does
// NOT import the modules — main does the wiring — so there is no import cycle.
package server

import (
	"io/fs"
	"net/http"

	"github.com/Dukotah/foundry/internal/config"
	"github.com/Dukotah/foundry/internal/store"
	"github.com/Dukotah/foundry/internal/web"
)

// App is the shared context handed to every module's Register function.
type App struct {
	Cfg   *config.Config
	Store *store.Store
	Mux   *http.ServeMux

	tpl *templates
}

// New builds the App, loads templates, and mounts the base routes (static
// assets, auth, health, and the home dashboard). Modules are registered by the
// caller afterwards.
func New(cfg *config.Config, st *store.Store) (*App, error) {
	tpl, err := loadTemplates()
	if err != nil {
		return nil, err
	}
	a := &App{Cfg: cfg, Store: st, Mux: http.NewServeMux(), tpl: tpl}

	staticFS, err := fs.Sub(web.FS, "static")
	if err != nil {
		return nil, err
	}
	a.Mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(staticFS)))

	a.Mux.HandleFunc("GET /login", a.handleLogin)
	a.Mux.HandleFunc("POST /login", a.handleLogin)
	a.Mux.HandleFunc("POST /logout", a.handleLogout)
	a.Mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	a.Mux.HandleFunc("GET /{$}", a.RequireAuth(a.handleHome))

	return a, nil
}

// Handler returns the root http.Handler with light middleware.
func (a *App) Handler() http.Handler {
	return securityHeaders(a.Mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

type homeStage struct {
	Stage string
	Count int
	Value int64
}

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	contacts, err := a.Store.ListContacts()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	byStage := map[string]*homeStage{}
	for _, s := range store.Stages {
		byStage[s] = &homeStage{Stage: s}
	}
	var openValue int64
	for _, c := range contacts {
		hs := byStage[c.Stage]
		if hs == nil {
			hs = &homeStage{Stage: c.Stage}
			byStage[c.Stage] = hs
		}
		hs.Count++
		hs.Value += c.ValueCents
		if c.Stage != "won" && c.Stage != "lost" {
			openValue += c.ValueCents
		}
	}
	var stages []homeStage
	for _, s := range store.Stages {
		stages = append(stages, *byStage[s])
	}

	data := map[string]any{
		"Total":     len(contacts),
		"Stages":    stages,
		"OpenValue": openValue,
	}
	a.Render(w, r, "home", View{Title: "Dashboard", Active: "home", Data: data})
}
