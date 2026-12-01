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
	db     *sql.DB
	secret []byte
}

func Open(path string, migrations string, secret []byte) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	s := &Store{db: db, secret: secret}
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
		`INSERT INTO expenses (amount, description, date, category_id, user_id) VALUES (?, ?, ?, ?, ?)`,
		e.Amount, e.Description, e.Date, e.CategoryID, e.UserID,
	)
	if err != nil {
		return models.Expense{}, err
	}

	id, err := res.LastInsertId()
	e.ID = int(id)

	return e, err
}

func (s *Store) GetAll(userID int, filter Filter) ([]models.Expense, error) {
	where, args := filter.where()

	args = append([]any{userID}, args...)

	rows, err := s.db.Query(selection()+" WHERE e.user_id = ?"+where+` ORDER BY e.date DESC, e.id DESC`, args...)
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

func (s *Store) GetByID(id int, userID int) (models.Expense, error) {
	row := s.db.QueryRow(selection()+` WHERE e.id = ? AND e.user_id = ?`, id, userID)

	e, err := scanExpense(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Expense{}, ErrNoExpense
	}

	return e, err
}

func (s *Store) Update(e models.Expense) error {
	res, err := s.db.Exec(
		`UPDATE expenses SET amount = ?, description = ?, date = ?, category_id = ? WHERE id = ? AND user_id = ?`,
		e.Amount, e.Description, e.Date, e.CategoryID, e.ID, e.UserID,
	)
	if err != nil {
		return err
	}

	return touched(res)
}

func (s *Store) Delete(id int, userID int) error {
	res, err := s.db.Exec(`DELETE FROM expenses WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}

	return touched(res)
}

func touched(res sql.Result) error {
	count, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if count == 0 {
		return ErrNoExpense
	}

	return nil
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

func (s *Store) HasCategory(id int) (bool, error) {
	var found int

	err := s.db.QueryRow(`SELECT 1 FROM categories WHERE id = ? LIMIT 1`, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return true, nil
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

	return " AND " + strings.Join(parts, " AND "), args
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
