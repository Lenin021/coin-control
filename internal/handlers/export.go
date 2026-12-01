package handlers

import (
	"encoding/csv"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"app/internal/store"
)

func (a *App) Export(w http.ResponseWriter, r *http.Request) {
	filter := filterOf(r)

	list, err := a.items.GetAll(UserFrom(r), filter)
	if err != nil {
		log.Printf("выгрузка трат: %s", err)
		a.serverError(w, r)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="traty.csv"; filename*=UTF-8''`+url.PathEscape(exportName(filter)))

	w.Write([]byte("\xEF\xBB\xBF"))

	out := csv.NewWriter(w)
	if err := out.Write([]string{"дата", "категория", "описание", "сумма"}); err != nil {
		log.Printf("запись csv: %s", err)
		return
	}

	for _, e := range list {
		category := e.Category
		if category == "" {
			category = "без категории"
		}

		if err := out.Write([]string{e.Date, category, e.Description, strconv.FormatFloat(e.Amount, 'f', 2, 64)}); err != nil {
			log.Printf("запись csv: %s", err)
			return
		}
	}

	out.Flush()
	if err := out.Error(); err != nil {
		log.Printf("запись csv: %s", err)
	}
}

func exportName(filter store.Filter) string {
	name := "траты"

	if filter.From != "" {
		name += "-" + safePart(filter.From)
	}
	if filter.To != "" {
		name += "-" + safePart(filter.To)
	}
	if filter.Category != "" {
		name += "-категория-" + safePart(filter.Category)
	}

	return safePart(name) + ".csv"
}

func safePart(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r >= 0x400 && r <= 0x4FF:
			return r
		case r == '-', r == '.':
			return r
		}

		return '-'
	}, s)
}

func exportURL(r *http.Request) string {
	if err := r.ParseForm(); err != nil {
		return "/export.csv"
	}

	values := url.Values{}
	for _, name := range []string{"category", "from", "to"} {
		if value := r.Form.Get(name); value != "" {
			values.Set(name, value)
		}
	}

	if len(values) == 0 {
		return "/export.csv"
	}

	return "/export.csv?" + values.Encode()
}
