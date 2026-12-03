package security

import (
	"strings"
	"testing"
	"time"
)

func TestPasswords(t *testing.T) {
	h, err := HashPassword("secret-password")
	if err != nil {
		t.Fatal(err)
	}
	if h == "secret-password" || !VerifyPassword("secret-password", h) || VerifyPassword("other", h) {
		t.Fatal("проверка пароля работает неверно")
	}
}

func TestTokens(t *testing.T) {
	m := NewManager("test-secret", 5)
	tok, err := m.CreateAccessToken(42, "organizer", 0)
	if err != nil {
		t.Fatal(err)
	}
	c, err := m.DecodeToken(tok)
	if err != nil || c.Subject != "42" || c.Role != "organizer" {
		t.Fatalf("claims: %+v, %v", c, err)
	}
	expired, _ := m.CreateAccessToken(42, "student", -time.Minute)
	if _, err := m.DecodeToken(expired); err == nil {
		t.Error("просроченный токен должен отклоняться")
	}
	if _, err := NewManager("another-secret", 5).DecodeToken(tok); err == nil {
		t.Error("токен с чужой подписью должен отклоняться")
	}
	if _, err := m.DecodeToken(strings.Repeat("a", 10)); err == nil {
		t.Error("мусор вместо токена должен отклоняться")
	}
}
