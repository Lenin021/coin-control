package handlers

import (
	"html/template"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"app/internal/models"
)

type page struct {
	Title    string
	Expenses []models.Expense
}

type App struct {
	tpl    *template.Template
	mu     sync.Mutex
	items  []models.Expense
	nextID int
}

func NewApp(tpl *template.Template) *App {
	return &App{tpl: tpl, nextID: 1}
}

func (a *App) List(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	items := make([]models.Expense, len(a.items))
	copy(items, a.items)
	a.mu.Unlock()

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	err := a.tpl.ExecuteTemplate(w, "layout", page{Title: "Траты", Expenses: items})
	if err != nil {
		log.Printf("рендер не получился: %s", err)
	}
}

func (a *App) Add(w http.ResponseWriter, r *http.Request) {
	amount, err := strconv.ParseFloat(r.FormValue("amount"), 64)
	if err != nil {
		http.Error(w, "сумма должна быть числом", http.StatusBadRequest)
		return
	}

	date := r.FormValue("date")
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	a.mu.Lock()
	a.items = append(a.items, models.Expense{
		ID:          a.nextID,
		Amount:      amount,
		Description: r.FormValue("description"),
		Date:        date,
	})
	a.nextID++
	a.mu.Unlock()

	http.Redirect(w, r, "/", http.StatusFound)
}
