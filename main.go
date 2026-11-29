package main

import (
	"fmt"
	"html/template"
	"log"
	"net/http"

	"app/internal/handlers"
)

const addr = ":8080"

func main() {
	tpl := template.Must(template.ParseGlob("web/templates/*.html"))

	app := handlers.NewApp(tpl)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", app.List)
	mux.HandleFunc("POST /add", app.Add)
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
