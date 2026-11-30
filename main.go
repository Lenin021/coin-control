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
	dbPath     = "budget.db"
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
	mux.HandleFunc("GET /{$}", app.List)
	mux.HandleFunc("POST /add", app.Add)
	mux.HandleFunc("GET /expenses/{id}/edit", app.Edit)
	mux.HandleFunc("POST /expenses/{id}/edit", app.Update)
	mux.HandleFunc("POST /expenses/{id}/delete", app.Remove)
	mux.HandleFunc("GET /about", about)
	mux.HandleFunc("GET /ping", ping)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))

	log.Printf("сервер слушает http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func about(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, "Проект ведёт список личных трат: категории, фильтры по датам, статистика, выгрузка в CSV")
}

func ping(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintln(w, "pong")
}
