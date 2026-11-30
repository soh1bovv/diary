// Package auth — пользователи, пароли (bcrypt) и сессии.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"diary/internal/db"

	"golang.org/x/crypto/bcrypt"
)

// User — вошедший пользователь.
type User struct {
	ID   int64
	Name string
}

// SessionTTL — срок жизни сессии.
const SessionTTL = 30 * 24 * time.Hour

// Ошибки входа и регистрации (тексты показываются пользователю).
var (
	ErrBadLogin    = errors.New("Неверное имя или пароль")
	ErrNameTaken   = errors.New("Такое имя уже занято")
	ErrNameEmpty   = errors.New("Введите имя")
	ErrPassShort   = errors.New("Пароль должен быть не короче 8 символов")
	ErrPassTooLong = errors.New("Пароль слишком длинный")
)

// UserInit вызывается в транзакции создания пользователя (заводит счета, категории, теги).
type UserInit func(ctx context.Context, tx *sql.Tx, userID int64) error

// Service работает с пользователями и сессиями.
type Service struct {
	DB    *sql.DB
	inits []UserInit
	// Cost — стоимость bcrypt; в тестах уменьшается.
	Cost int
	// Limit — ограничение неудачных попыток входа.
	Limit *Limiter
}

// New создаёт сервис.
func New(d *sql.DB) *Service { return &Service{DB: d, Cost: bcrypt.DefaultCost, Limit: NewLimiter()} }

// OnUserCreated регистрирует начальное заполнение данных нового пользователя.
func (s *Service) OnUserCreated(f UserInit) { s.inits = append(s.inits, f) }

// HasUsers — есть ли хотя бы один пользователь (иначе показываем «Создайте первого пользователя»).
func (s *Service) HasUsers(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n > 0, err
}

// CreateUser создаёт пользователя и заполняет его начальные данные.
func (s *Service) CreateUser(ctx context.Context, name, password string) (*User, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNameEmpty
	}
	if utf8.RuneCountInString(password) < 8 {
		return nil, ErrPassShort
	}
	if len(password) > 72 {
		return nil, ErrPassTooLong
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.Cost)
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE name_key = ?`, nameKey(name)).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, ErrNameTaken
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO users(name, name_key, pass_hash, created_at) VALUES(?, ?, ?, ?)`, name, nameKey(name), string(hash), db.Now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	for _, f := range s.inits {
		if err := f(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &User{ID: id, Name: name}, nil
}

// Authenticate проверяет имя и пароль.
func (s *Service) Authenticate(ctx context.Context, name, password string) (*User, error) {
	var u User
	var hash string
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, pass_hash FROM users WHERE name_key = ?`, nameKey(name)).Scan(&u.ID, &u.Name, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		// Выравниваем время ответа, чтобы не раскрывать существование имени.
		dummyOnce.Do(func() { dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), s.Cost) })
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return nil, ErrBadLogin
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return nil, ErrBadLogin
	}
	return &u, nil
}

var (
	dummyOnce sync.Once
	dummyHash []byte
)

func nameKey(n string) string { return strings.ToLower(strings.TrimSpace(n)) }

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// RandomToken — случайная строка из 32 байт в hex.
func RandomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// NewSession создаёт сессию и возвращает токен для cookie (в базе хранится только хеш).
func (s *Service) NewSession(ctx context.Context, userID int64) (string, time.Time, error) {
	tok := RandomToken()
	exp := time.Now().Add(SessionTTL).UTC()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, expires_at, created_at) VALUES(?, ?, ?, ?)`,
		hashToken(tok), userID, exp.Format(time.RFC3339), db.Now())
	if err != nil {
		return "", time.Time{}, err
	}
	// Заодно чистим просроченные сессии.
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, db.Now())
	return tok, exp, nil
}

// UserBySession возвращает пользователя по токену из cookie или nil.
func (s *Service) UserBySession(ctx context.Context, tok string) (*User, error) {
	if tok == "" {
		return nil, nil
	}
	var u User
	err := s.DB.QueryRowContext(ctx, `SELECT u.id, u.name FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ? AND s.expires_at > ?`,
		hashToken(tok), db.Now()).Scan(&u.ID, &u.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// DeleteSession завершает сессию (выход).
func (s *Service) DeleteSession(ctx context.Context, tok string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(tok))
	return err
}
