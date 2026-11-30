package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"app/internal/models"

	_ "modernc.org/sqlite"
)

var ErrNoExpense = errors.New("такой траты нет")

type Store struct {
	db *sql.DB
}

func Open(path string, migrations string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	s := &Store{db: db}
	if err := s.migrate(migrations); err != nil {
		s.Close()
		return nil, err
	}

	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate(dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return err
	}

	sort.Strings(files)

	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}

		_, err = s.db.Exec(string(text))
		if err == nil {
			continue
		}

		if strings.Contains(err.Error(), "duplicate column name") {
			continue
		}

		return fmt.Errorf("миграция %s: %w", filepath.Base(file), err)
	}

	return nil
}

func (s *Store) Create(e models.Expense) (models.Expense, error) {
	res, err := s.db.Exec(
		`INSERT INTO expenses (amount, description, date, category_id) VALUES (?, ?, ?, ?)`,
		e.Amount, e.Description, e.Date, e.CategoryID,
	)
	if err != nil {
		return models.Expense{}, err
	}

	id, err := res.LastInsertId()
	e.ID = int(id)

	return e, err
}

func (s *Store) GetAll(filter Filter) ([]models.Expense, error) {
	where, args := filter.where()

	rows, err := s.db.Query(selection()+where+` ORDER BY e.date DESC, e.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Expense
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}

	return list, rows.Err()
}

func (s *Store) GetByID(id int) (models.Expense, error) {
	row := s.db.QueryRow(selection()+` WHERE e.id = ?`, id)

	e, err := scanExpense(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Expense{}, ErrNoExpense
	}

	return e, err
}

func (s *Store) Update(e models.Expense) error {
	_, err := s.db.Exec(
		`UPDATE expenses SET amount = ?, description = ?, date = ?, category_id = ? WHERE id = ?`,
		e.Amount, e.Description, e.Date, e.CategoryID, e.ID,
	)

	return err
}

func (s *Store) Delete(id int) error {
	_, err := s.db.Exec(`DELETE FROM expenses WHERE id = ?`, id)

	return err
}

func (s *Store) Categories() ([]models.Category, error) {
	rows, err := s.db.Query(`SELECT id, name FROM categories ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		list = append(list, c)
	}

	return list, rows.Err()
}

type Filter struct {
	Category string
	From     string
	To       string
}

func (f Filter) where() (string, []any) {
	var parts []string
	var args []any

	if id, err := strconv.Atoi(f.Category); err == nil && id > 0 {
		parts = append(parts, `e.category_id = ?`)
		args = append(args, id)
	}

	if f.From != "" {
		parts = append(parts, `e.date >= ?`)
		args = append(args, f.From)
	}

	if f.To != "" {
		parts = append(parts, `e.date <= ?`)
		args = append(args, f.To)
	}

	if len(parts) == 0 {
		return "", args
	}

	return " WHERE " + strings.Join(parts, " AND "), args
}

func selection() string {
	return `SELECT e.id, e.amount, e.description, e.date, e.category_id, COALESCE(c.name, '')
FROM expenses e
LEFT JOIN categories c ON c.id = e.category_id`
}

type row interface {
	Scan(dest ...any) error
}

func scanExpense(r row) (models.Expense, error) {
	var e models.Expense
	err := r.Scan(&e.ID, &e.Amount, &e.Description, &e.Date, &e.CategoryID, &e.Category)

	return e, err
}
