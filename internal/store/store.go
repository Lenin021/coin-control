package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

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

		if _, err := s.db.Exec(string(text)); err != nil {
			return fmt.Errorf("миграция %s: %w", filepath.Base(file), err)
		}
	}

	return nil
}

func (s *Store) Create(e models.Expense) (models.Expense, error) {
	res, err := s.db.Exec(
		`INSERT INTO expenses (amount, description, date) VALUES (?, ?, ?)`,
		e.Amount, e.Description, e.Date,
	)
	if err != nil {
		return models.Expense{}, err
	}

	id, err := res.LastInsertId()
	e.ID = int(id)

	return e, err
}

func (s *Store) GetAll() ([]models.Expense, error) {
	rows, err := s.db.Query(selection() + ` ORDER BY date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Expense
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}

	return list, rows.Err()
}

func (s *Store) GetByID(id int) (models.Expense, error) {
	row := s.db.QueryRow(selection()+` WHERE e.id = ?`, id)

	e, err := scan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Expense{}, ErrNoExpense
	}

	return e, err
}

func (s *Store) Update(e models.Expense) error {
	_, err := s.db.Exec(
		`UPDATE expenses SET amount = ?, description = ?, date = ? WHERE id = ?`,
		e.Amount, e.Description, e.Date, e.ID,
	)

	return err
}

func (s *Store) Delete(id int) error {
	_, err := s.db.Exec(`DELETE FROM expenses WHERE id = ?`, id)

	return err
}

func selection() string {
	return `SELECT e.id, e.amount, e.description, e.date
FROM expenses e`
}

type row interface {
	Scan(dest ...any) error
}

func scan(r row) (models.Expense, error) {
	var e models.Expense
	err := r.Scan(&e.ID, &e.Amount, &e.Description, &e.Date)

	return e, err
}
