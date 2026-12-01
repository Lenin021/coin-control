package handlers

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"app/internal/models"
)

const dateLayout = "2006-01-02"

type input struct {
	Amount      string
	Description string
	Date        string
	Category    string
}

func inputFrom(r *http.Request) input {
	return input{
		Amount:      r.FormValue("amount"),
		Description: r.FormValue("description"),
		Date:        r.FormValue("date"),
		Category:    r.FormValue("category_id"),
	}
}

func (a *App) validate(in input) (models.Expense, []string) {
	var problems []string

	amount, err := strconv.ParseFloat(strings.TrimSpace(in.Amount), 64)
	switch {
	case err != nil, math.IsNaN(amount), math.IsInf(amount, 0):
		problems = append(problems, "сумма должна быть числом")
	case amount <= 0:
		problems = append(problems, "сумма должна быть больше нуля")
	}

	description := strings.TrimSpace(in.Description)
	if description == "" {
		problems = append(problems, "нужно описание траты")
	}

	date := strings.TrimSpace(in.Date)
	if date == "" {
		date = time.Now().Format(dateLayout)
	}
	if _, err := time.Parse(dateLayout, date); err != nil {
		problems = append(problems, "дата должна быть в формате 2026-12-31")
	}

	category, err := strconv.Atoi(strings.TrimSpace(in.Category))
	if err != nil || category <= 0 {
		problems = append(problems, "нужно выбрать категорию")
	} else {
		found, err := a.items.HasCategory(category)
		if err != nil {
			problems = append(problems, "не удалось проверять категорию")
		} else if !found {
			problems = append(problems, "такой категории нет в списке")
		}
	}

	if len(problems) > 0 {
		return models.Expense{}, problems
	}

	return models.Expense{
		Amount:      amount,
		Description: description,
		Date:        date,
		CategoryID:  category,
	}, nil
}
func inputFromExpense(e models.Expense) input {
	return input{
		Amount:      strconv.FormatFloat(e.Amount, 'f', -1, 64),
		Description: e.Description,
		Date:        e.Date,
		Category:    strconv.Itoa(e.CategoryID),
	}
}
