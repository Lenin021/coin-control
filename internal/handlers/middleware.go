package handlers

import (
	"bytes"
	"log"
	"net/http"
	"strings"
	"time"
)

type loggedWriter struct {
	http.ResponseWriter
	status int
}

func (w *loggedWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}

	w.ResponseWriter.WriteHeader(status)
}

func (a *App) Logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &loggedWriter{ResponseWriter: w}
		start := time.Now()

		next.ServeHTTP(rec, r)

		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}

		log.Printf("%s %s %d %s", r.Method, r.URL.Path, status, time.Since(start))
	})
}

type bufferedWriter struct {
	http.ResponseWriter
	body   bytes.Buffer
	status int
	head   bool
}

func (w *bufferedWriter) WriteHeader(status int) {
	if w.head {
		return
	}

	w.status = status
	w.head = true
}

func (w *bufferedWriter) Write(data []byte) (int, error) {
	return w.body.Write(data)
}

func (w *bufferedWriter) restart(status int) {
	w.body.Reset()
	w.status = status
	w.head = true
}

func (w *bufferedWriter) html() bool {
	return strings.HasPrefix(w.Header().Get("Content-Type"), "text/html")
}

func (w *bufferedWriter) flush() {
	if w.status != 0 {
		w.ResponseWriter.WriteHeader(w.status)
	}

	if w.body.Len() > 0 {
		w.ResponseWriter.Write(w.body.Bytes())
	}
}

func (a *App) Recovered(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := &bufferedWriter{ResponseWriter: w}

		defer func() {
			if p := recover(); p != nil {
				log.Printf("авария на %s %s: %v", r.Method, r.URL.Path, p)
				buf.restart(http.StatusInternalServerError)
				a.render(buf, "500", struct {
					auth
					Title string
				}{a.authOf(r), "Внутренняя ошибка"})
			}

			if buf.status == http.StatusNotFound && !buf.html() {
				buf.restart(http.StatusNotFound)
				a.render(buf, "404", struct {
					auth
					Title string
				}{a.authOf(r), "Страница не найдена"})
			}

			buf.flush()
		}()

		next.ServeHTTP(buf, r)
	})
}
