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
	"strings"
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
	Export     string
	Form       input
	Problems   []string
}

type editPage struct {
	auth
	Title      string
	Expense    models.Expense
	Categories []models.Category
	Filter     store.Filter
	Form       input
	Problems   []string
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
		if cookie, err := r.Cookie(sessionCookie); err == nil {
			userID, _ = a.items.SessionUser(cookie.Value)
		}
	}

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

	if !strings.Contains(email, "@") {
		a.render(w, "register", formPage{Title: "Регистрация", Error: "в почте нужен знак @", Email: email})
		return
	}

	if len(password) > 72 {
		a.render(w, "register", formPage{Title: "Регистрация", Error: "пароль длиннее 72 символов", Email: email})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("хеш пароля: %s", err)
		a.serverError(w, r)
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
		a.serverError(w, r)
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
		a.serverError(w, r)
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

	filter := filterOf(r)

	list, err := a.items.GetAll(userID, filter)
	if err != nil {
		log.Printf("выборка трат: %s", err)
		a.serverError(w, r)
		return
	}

	categories, err := a.items.Categories()
	if err != nil {
		log.Printf("выборка категорий: %s", err)
		a.serverError(w, r)
		return
	}

	a.list(w, http.StatusOK, listPage{
		auth:       a.authOf(r),
		Title:      "Траты",
		Expenses:   list,
		Categories: categories,
		Filter:     filter,
		Export:     exportURL(r),
	})
}

func (a *App) Add(w http.ResponseWriter, r *http.Request) {
	in := inputFrom(r)

	e, problems := a.validate(in)
	if len(problems) > 0 {
		a.showList(w, r, in, problems)
		return
	}

	e.UserID = UserFrom(r)

	if _, err := a.items.Create(e); err != nil {
		log.Printf("запись траты: %s", err)
		a.serverError(w, r)
		return
	}

	http.Redirect(w, r, a.listPath(r), http.StatusFound)
}

func (a *App) showList(w http.ResponseWriter, r *http.Request, in input, problems []string) {
	list, err := a.items.GetAll(UserFrom(r), filterOf(r))
	if err != nil {
		log.Printf("выборка трат: %s", err)
		a.serverError(w, r)
		return
	}

	categories, err := a.items.Categories()
	if err != nil {
		log.Printf("выборка категорий: %s", err)
		a.serverError(w, r)
		return
	}

	a.list(w, http.StatusBadRequest, listPage{
		auth:       a.authOf(r),
		Title:      "Траты",
		Expenses:   list,
		Categories: categories,
		Filter:     filterOf(r),
		Export:     exportURL(r),
		Form:       in,
		Problems:   problems,
	})
}

func (a *App) showEdit(w http.ResponseWriter, r *http.Request, id int, in input, problems []string) {
	e, err := a.items.GetByID(id, UserFrom(r))
	if errors.Is(err, store.ErrNoExpense) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		log.Printf("выборка траты %d: %s", id, err)
		a.serverError(w, r)
		return
	}

	categories, err := a.items.Categories()
	if err != nil {
		log.Printf("выборка категорий: %s", err)
		a.serverError(w, r)
		return
	}

	w.WriteHeader(http.StatusBadRequest)
	a.render(w, "edit", editPage{
		auth:       a.authOf(r),
		Title:      "Изменение траты",
		Expense:    e,
		Categories: categories,
		Filter:     filterOf(r),
		Form:       in,
		Problems:   problems,
	})
}
func (a *App) Edit(w http.ResponseWriter, r *http.Request) {
	id, ok := a.id(w, r)
	if !ok {
		return
	}

	e, err := a.items.GetByID(id, UserFrom(r))
	if errors.Is(err, store.ErrNoExpense) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		log.Printf("выборка траты %d: %s", id, err)
		a.serverError(w, r)
		return
	}

	categories, err := a.items.Categories()
	if err != nil {
		log.Printf("выборка категорий: %s", err)
		a.serverError(w, r)
		return
	}

	a.render(w, "edit", editPage{
		auth:       a.authOf(r),
		Title:      "Изменение траты",
		Expense:    e,
		Categories: categories,
		Form:       inputFromExpense(e),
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

	in := inputFrom(r)

	e, problems := a.validate(in)
	if len(problems) > 0 {
		a.showEdit(w, r, id, in, problems)
		return
	}

	e.ID = id
	e.UserID = UserFrom(r)

	if err := a.items.Update(e); err != nil {
		if errors.Is(err, store.ErrNoExpense) {
			a.notFound(w, r)
			return
		}

		log.Printf("изменение траты %d: %s", id, err)
		a.serverError(w, r)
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
			a.notFound(w, r)
			return
		}

		log.Printf("удаление траты %d: %s", id, err)
		a.serverError(w, r)
		return
	}

	http.Redirect(w, r, a.listPath(r), http.StatusFound)
}

func (a *App) list(w http.ResponseWriter, status int, page listPage) {
	if status != http.StatusOK {
		w.WriteHeader(status)
	}

	a.render(w, "index", page)
}

func (a *App) notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	a.render(w, "404", struct {
		auth
		Title string
	}{a.authOf(r), "Страница не найдена"})
}

func (a *App) serverError(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	a.render(w, "500", struct {
		auth
		Title string
	}{a.authOf(r), "Внутренняя ошибка"})
}

func (a *App) id(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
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

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tpl.ExecuteTemplate(w, "layout", data); err != nil {
		log.Printf("вывод страницы %s: %s", page, err)
	}
}

func (a *App) NotFound(w http.ResponseWriter, r *http.Request) {
	a.notFound(w, r)
}
func WithUser(ctx context.Context, userID int) context.Context {
	return context.WithValue(ctx, userKey, userID)
}

func UserFrom(r *http.Request) int {
	userID, _ := r.Context().Value(userKey).(int)

	return userID
}
