package auth

import (
	"context"
	"testing"

	"diary/internal/db"

	"golang.org/x/crypto/bcrypt"
)

func TestUsersAndSessions(t *testing.T) {
	ctx := context.Background()
	s := New(db.OpenTest(t))
	s.Cost = bcrypt.MinCost

	if has, _ := s.HasUsers(ctx); has {
		t.Fatal("в пустой базе не должно быть пользователей")
	}
	tests := []struct {
		name, pass string
		wantErr    error
	}{
		{"", "password1", ErrNameEmpty},
		{"Шамик", "short", ErrPassShort},
		{"Шамик", "password1", nil},
		{"шамик", "password2", ErrNameTaken},
	}
	for _, tt := range tests {
		_, err := s.CreateUser(ctx, tt.name, tt.pass)
		if err != tt.wantErr {
			t.Errorf("CreateUser(%q) err=%v want %v", tt.name, err, tt.wantErr)
		}
	}
	if _, err := s.Authenticate(ctx, "Шамик", "wrong-pass"); err != ErrBadLogin {
		t.Errorf("неверный пароль: %v", err)
	}
	if _, err := s.Authenticate(ctx, "нет такого", "password1"); err != ErrBadLogin {
		t.Errorf("нет пользователя: %v", err)
	}
	u, err := s.Authenticate(ctx, "Шамик", "password1")
	if err != nil {
		t.Fatal(err)
	}
	tok, _, err := s.NewSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.UserBySession(ctx, tok)
	if err != nil || got == nil || got.ID != u.ID {
		t.Fatalf("UserBySession=%v %v", got, err)
	}
	var stored string
	s.DB.QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored)
	if stored == tok {
		t.Error("токен сессии не должен храниться в открытом виде")
	}
	s.DeleteSession(ctx, tok)
	if got, _ := s.UserBySession(ctx, tok); got != nil {
		t.Error("после выхода сессия должна пропасть")
	}
}
