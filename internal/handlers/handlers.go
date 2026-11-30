package handlers

import (
	"context"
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

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookie   = "session"
	sessionLifetime = 72 * time.Hour
)

type ctxKey string

const userKey ctxKey = "user"

type auth struct {
	Email  string
	Signed bool
}

type listPage struct {
	auth
	Title      string
	Expenses   []models.Expense
	Categories []models.Category
	Filter     store.Filter
}

type editPage struct {
	auth
	Title      string
	Expense    models.Expense
	Categories []models.Category
	Filter     store.Filter
}

type formPage struct {
	auth
	Title string
	Error string
	Email string
}

type App struct {
	dir   string
	items *store.Store
}

func NewApp(dir string, items *store.Store) *App {
	return &App{dir: dir, items: items}
}

func (a *App) authOf(r *http.Request) auth {
	userID := UserFrom(r)

	if userID == 0 {
		return auth{}
	}

	user, err := a.items.UserByID(userID)
	if err != nil {
		return auth{}
	}

	return auth{Email: user.Email, Signed: true}
}

func (a *App) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		a.render(w, "register", formPage{Title: "Регистрация"})
		return
	}

	email := r.FormValue("email")
	password := r.FormValue("password")

	if email == "" || password == "" {
		a.render(w, "register", formPage{Title: "Регистрация", Error: "нужны почта и пароль", Email: email})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("хеш пароля: %s", err)
		http.Error(w, "не получилось сохранить пользователя", http.StatusInternalServerError)
		return
	}

	if _, err := a.items.CreateUser(email, string(hash)); err != nil {
		a.render(w, "register", formPage{Title: "Регистрация", Error: err.Error(), Email: email})
		return
	}

	http.Redirect(w, r, "/login", http.StatusFound)
}

func (a *App) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		a.render(w, "login", formPage{Title: "Вход"})
		return
	}

	email := r.FormValue("email")

	user, err := a.items.UserByEmail(email)
	if errors.Is(err, store.ErrNoUser) {
		a.render(w, "login", formPage{Title: "Вход", Error: "неверная почта или пароль", Email: email})
		return
	}
	if err != nil {
		log.Printf("поиск пользователя: %s", err)
		http.Error(w, "не получилось проверить пользователя", http.StatusInternalServerError)
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(r.FormValue("password")))
	if err != nil {
		a.render(w, "login", formPage{Title: "Вход", Error: "неверная почта или пароль", Email: email})
		return
	}

	token, err := a.items.NewSession(user.ID, sessionLifetime)
	if err != nil {
		log.Printf("сессия: %s", err)
		http.Error(w, "не получилось войти", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Expires:  time.Now().Add(sessionLifetime),
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, "/", http.StatusFound)
}

func (a *App) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		a.items.DropSession(cookie.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:   sessionCookie,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})

	http.Redirect(w, r, "/login", http.StatusFound)
}

func (a *App) Protected(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		userID, err := a.items.SessionUser(cookie.Value)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		next(w, r.WithContext(WithUser(r.Context(), userID)))
	}
}

func (a *App) List(w http.ResponseWriter, r *http.Request) {
	userID := UserFrom(r)

	filter := store.Filter{
		Category: r.URL.Query().Get("category"),
		From:     r.URL.Query().Get("from"),
		To:       r.URL.Query().Get("to"),
	}

	list, err := a.items.GetAll(userID, filter)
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
		auth:       a.authOf(r),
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

	e.UserID = UserFrom(r)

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

	e, err := a.items.GetByID(id, UserFrom(r))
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
		auth:       a.authOf(r),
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
	e.UserID = UserFrom(r)

	if err := a.items.Update(e); err != nil {
		if errors.Is(err, store.ErrNoExpense) {
			http.Error(w, "такой траты нет", http.StatusNotFound)
			return
		}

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

	if err := a.items.Delete(id, UserFrom(r)); err != nil {
		if errors.Is(err, store.ErrNoExpense) {
			http.Error(w, "такой траты нет", http.StatusNotFound)
			return
		}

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

func WithUser(ctx context.Context, userID int) context.Context {
	return context.WithValue(ctx, userKey, userID)
}

func UserFrom(r *http.Request) int {
	userID, _ := r.Context().Value(userKey).(int)

	return userID
}
