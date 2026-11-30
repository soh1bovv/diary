package auth

import (
	"context"
	"errors"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// ErrBadCurrent — неверный текущий пароль при смене.
var ErrBadCurrent = errors.New("Текущий пароль указан неверно")

// ChangePassword меняет пароль, если текущий указан верно, и завершает все остальные сессии
// пользователя (кроме keepToken — сессии, из которой меняют пароль).
func (s *Service) ChangePassword(ctx context.Context, uid int64, current, next, keepToken string) error {
	var hash string
	if err := s.DB.QueryRowContext(ctx, `SELECT pass_hash FROM users WHERE id = ?`, uid).Scan(&hash); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return ErrBadCurrent
	}
	if utf8.RuneCountInString(next) < 8 {
		return ErrPassShort
	}
	if len(next) > 72 {
		return ErrPassTooLong
	}
	nh, err := bcrypt.GenerateFromPassword([]byte(next), s.Cost)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE users SET pass_hash = ? WHERE id = ?`, string(nh), uid); err != nil {
		return err
	}
	_, err = s.DeleteOtherSessions(ctx, uid, keepToken)
	return err
}

// DeleteOtherSessions завершает все сессии пользователя, кроме keepToken. Возвращает число завершённых.
func (s *Service) DeleteOtherSessions(ctx context.Context, uid int64, keepToken string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, uid, hashToken(keepToken))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// OtherSessions — сколько ещё активных сессий у пользователя, кроме текущей.
func (s *Service) OtherSessions(ctx context.Context, uid int64, keepToken string) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions WHERE user_id = ? AND token_hash <> ? AND expires_at > datetime('now')`,
		uid, hashToken(keepToken)).Scan(&n)
	return n, err
}
