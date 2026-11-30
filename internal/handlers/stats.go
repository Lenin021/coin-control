package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"app/internal/store"
)

func (a *App) Stats(w http.ResponseWriter, r *http.Request) {
	a.render(w, "stats", struct {
		auth
		Title string
	}{auth: a.authOf(r), Title: "Статистика"})
}

func (a *App) StatsByCategory(w http.ResponseWriter, r *http.Request) {
	list, err := a.items.TotalsByCategory(UserFrom(r), filterOf(r))
	a.writeJSON(w, list, err)
}

func (a *App) StatsByMonth(w http.ResponseWriter, r *http.Request) {
	list, err := a.items.TotalsByMonth(UserFrom(r), filterOf(r))
	a.writeJSON(w, list, err)
}

func filterOf(r *http.Request) store.Filter {
	return store.Filter{
		Category: r.URL.Query().Get("category"),
		From:     r.URL.Query().Get("from"),
		To:       r.URL.Query().Get("to"),
	}
}

func (a *App) writeJSON(w http.ResponseWriter, data any, err error) {
	if err != nil {
		if errors.Is(err, store.ErrNoExpense) {
			http.Error(w, "нет данных", http.StatusNotFound)
			return
		}
		log.Printf("статистика: %s", err)
		http.Error(w, "не получилось посчитать статистику", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("ответ json: %s", err)
	}
}
