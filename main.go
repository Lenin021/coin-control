package main

import (
	"fmt"
	"log"
	"net/http"

	"app/internal/handlers"
	"app/internal/store"
)

const (
	addr       = ":8080"
	dbPath     = "app.db"
	migrations = "db/migrations"
	templates  = "web/templates"
)

func main() {
	base, err := store.Open(dbPath, migrations)
	if err != nil {
		log.Fatalf("база: %s", err)
	}
	defer base.Close()

	app := handlers.NewApp(templates, base)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", app.Protected(app.List))
	mux.HandleFunc("POST /add", app.Protected(app.Add))
	mux.HandleFunc("GET /expenses/{id}/edit", app.Protected(app.Edit))
	mux.HandleFunc("POST /expenses/{id}/edit", app.Protected(app.Update))
	mux.HandleFunc("POST /expenses/{id}/delete", app.Protected(app.Remove))
	mux.HandleFunc("GET /register", app.Register)
	mux.HandleFunc("POST /register", app.Register)
	mux.HandleFunc("GET /login", app.Login)
	mux.HandleFunc("POST /login", app.Login)
	mux.HandleFunc("POST /logout", app.Protected(app.Logout))
	mux.HandleFunc("GET /stats", app.Protected(app.Stats))
	mux.HandleFunc("GET /api/stats/by-category", app.Protected(app.StatsByCategory))
	mux.HandleFunc("GET /api/stats/by-month", app.Protected(app.StatsByMonth))
	mux.HandleFunc("GET /about", about)
	mux.HandleFunc("GET /ping", ping)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))
	log.Printf("сервер слушает http://localhost%s", addr)

	server := &http.Server{
		Addr:    addr,
		Handler: app.Logged(app.Recovered(mux)),
	}

	log.Fatal(server.ListenAndServe())
}

func about(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, "Проект ведёт список личных трат: категории, фильтры по датам, статистика, выгрузка в CSV")
}

func ping(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, "pong")
}
