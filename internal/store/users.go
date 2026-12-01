package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"app/internal/models"
)

var ErrNoUser = errors.New("такого пользователя нет")

func (s *Store) CreateUser(email, hash string) (models.User, error) {
	res, err := s.db.Exec(`INSERT INTO users (email, password_hash) VALUES (?, ?)`, email, hash)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return models.User{}, errors.New("почта уже занята")
		}
		return models.User{}, err
	}

	id, err := res.LastInsertId()

	return models.User{ID: int(id), Email: email, PasswordHash: hash}, err
}

func (s *Store) UserByEmail(email string) (models.User, error) {
	row := s.db.QueryRow(`SELECT id, email, password_hash FROM users WHERE email = ?`, email)

	var u models.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return models.User{}, ErrNoUser
	}

	return u, err
}

func (s *Store) UserByID(id int) (models.User, error) {
	row := s.db.QueryRow(`SELECT id, email, password_hash FROM users WHERE id = ?`, id)

	var u models.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return models.User{}, ErrNoUser
	}

	return u, err
}

func (s *Store) NewSession(userID int, lifetime time.Duration) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}

	_, err = s.db.Exec(
		`INSERT INTO sessions (token, user_id, expires_at) VALUES (?, ?, ?)`,
		s.tokenHash(token), userID, time.Now().Add(lifetime).UTC().Format(time.RFC3339),
	)
	if err != nil {
		return "", err
	}

	return token, nil
}

func (s *Store) SessionUser(token string) (int, error) {
	row := s.db.QueryRow(`SELECT user_id FROM sessions WHERE token = ?`, s.tokenHash(token))

	var userID int
	err := row.Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoUser
	}
	if err != nil {
		return 0, err
	}

	var expires string
	if err := s.db.QueryRow(`SELECT expires_at FROM sessions WHERE token = ?`, s.tokenHash(token)).Scan(&expires); err != nil {
		return 0, err
	}

	at, err := time.Parse(time.RFC3339, expires)
	if err != nil {
		return 0, err
	}

	if time.Now().After(at) {
		s.DropSession(token)
		return 0, ErrNoUser
	}

	return userID, nil
}

func (s *Store) DropSession(token string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token = ?`, s.tokenHash(token))

	return err
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}
func (s *Store) tokenHash(token string) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(token))

	return hex.EncodeToString(mac.Sum(nil))
}
