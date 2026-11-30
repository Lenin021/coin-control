package handlers

import (
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"app/internal/models"
	"app/internal/store"
)

type listPage struct {
	Title      string
	Expenses   []models.Expense
	Categories []models.Category
	Filter     store.Filter
}

type editPage struct {
	Title      string
	Expense    models.Expense
	Categories []models.Category
	Filter     store.Filter
}

type App struct {
	dir   string
	items *store.Store
}

func NewApp(dir string, items *store.Store) *App {
	return &App{dir: dir, items: items}
}

func (a *App) List(w http.ResponseWriter, r *http.Request) {
	filter := store.Filter{
		Category: r.URL.Query().Get("category"),
		From:     r.URL.Query().Get("from"),
		To:       r.URL.Query().Get("to"),
	}

	list, err := a.items.GetAll(filter)
	if err != nil {
		log.Printf("выборка трат: %s", err)
		http.Error(w, "не получилось получить список трат", http.StatusInternalServerError)
		return
	}

	categories, err := a.items.Categories()
	if err != nil {
		log.Printf("выборка категорий: %s", err)
		http.Error(w, "не получилось получить категории", http.StatusInternalServerError)
		return
	}

	a.render(w, "index", listPage{
		Title:      "Траты",
		Expenses:   list,
		Categories: categories,
		Filter:     filter,
	})
}

func (a *App) Add(w http.ResponseWriter, r *http.Request) {
	e, ok := a.form(w, r)
	if !ok {
		return
	}

	if _, err := a.items.Create(e); err != nil {
		log.Printf("запись траты: %s", err)
		http.Error(w, "не получилось сохранить трату", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, a.listPath(r), http.StatusFound)
}

func (a *App) Edit(w http.ResponseWriter, r *http.Request) {
	id, ok := a.id(w, r)
	if !ok {
		return
	}

	e, err := a.items.GetByID(id)
	if errors.Is(err, store.ErrNoExpense) {
		http.Error(w, "такой траты нет", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("выборка траты %d: %s", id, err)
		http.Error(w, "не получилось получить трату", http.StatusInternalServerError)
		return
	}

	categories, err := a.items.Categories()
	if err != nil {
		log.Printf("выборка категорий: %s", err)
		http.Error(w, "не получилось получить категории", http.StatusInternalServerError)
		return
	}

	a.render(w, "edit", editPage{
		Title:      "Изменение траты",
		Expense:    e,
		Categories: categories,
		Filter: store.Filter{
			Category: r.URL.Query().Get("category"),
			From:     r.URL.Query().Get("from"),
			To:       r.URL.Query().Get("to"),
		},
	})
}

func (a *App) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := a.id(w, r)
	if !ok {
		return
	}

	e, ok := a.form(w, r)
	if !ok {
		return
	}

	e.ID = id
	if err := a.items.Update(e); err != nil {
		log.Printf("изменение траты %d: %s", id, err)
		http.Error(w, "не получилось изменить трату", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, a.listPath(r), http.StatusFound)
}

func (a *App) Remove(w http.ResponseWriter, r *http.Request) {
	id, ok := a.id(w, r)
	if !ok {
		return
	}

	if err := a.items.Delete(id); err != nil {
		log.Printf("удаление траты %d: %s", id, err)
		http.Error(w, "не получилось удалить трату", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, a.listPath(r), http.StatusFound)
}

func (a *App) form(w http.ResponseWriter, r *http.Request) (models.Expense, bool) {
	amount, err := strconv.ParseFloat(r.FormValue("amount"), 64)
	if err != nil {
		http.Error(w, "сумма должна быть числом", http.StatusBadRequest)
		return models.Expense{}, false
	}

	category, err := strconv.Atoi(r.FormValue("category_id"))
	if err != nil {
		http.Error(w, "нужно выбрать категорию", http.StatusBadRequest)
		return models.Expense{}, false
	}

	date := r.FormValue("date")
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	return models.Expense{
		Amount:      amount,
		Description: r.FormValue("description"),
		Date:        date,
		CategoryID:  category,
	}, true
}

func (a *App) id(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "в адресе нужен номер траты", http.StatusBadRequest)
		return 0, false
	}

	return id, true
}

func (a *App) listPath(r *http.Request) string {
	if err := r.ParseForm(); err != nil {
		return "/"
	}

	values := url.Values{}
	for _, name := range []string{"category", "from", "to"} {
		if value := r.Form.Get(name); value != "" {
			values.Set(name, value)
		}
	}

	if len(values) == 0 {
		return "/"
	}

	return "/?" + values.Encode()
}

func (a *App) render(w http.ResponseWriter, page string, data any) {
	tpl, err := template.ParseFiles(
		filepath.Join(a.dir, "layout.html"),
		filepath.Join(a.dir, page+".html"),
	)
	if err != nil {
		log.Printf("шаблон %s: %s", page, err)
		http.Error(w, "не получилось собрать страницу", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tpl.ExecuteTemplate(w, "layout", data); err != nil {
		log.Printf("вывод страницы %s: %s", page, err)
	}
}
