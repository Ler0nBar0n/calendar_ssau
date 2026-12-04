package api

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"calendar-backend/internal/security"
)

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	FullName     string    `json:"full_name"`
	Role         string    `json:"role"`
	GroupName    string    `json:"group_name"`
	CreatedAt    time.Time `json:"created_at"`
	PasswordHash string    `json:"-"`
}

const userCols = "id, email, full_name, role, group_name, created_at, password_hash"

func scanUser(row scanner) (*User, error) {
	var u User
	if err := row.Scan(&u.ID, &u.Email, &u.FullName, &u.Role, &u.GroupName, &u.CreatedAt, &u.PasswordHash); err != nil {
		return nil, err
	}
	u.CreatedAt = u.CreatedAt.UTC()
	return &u, nil
}

func (s *Server) getUserByID(ctx context.Context, id int64) (*User, error) {
	return scanUser(s.DB.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

func validEmail(e string) bool {
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e
}

// POST /auth/register — роль всегда student.
func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		FullName  string `json:"full_name"`
		GroupName string `json:"group_name"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	fullName := strings.TrimSpace(in.FullName)
	if !validEmail(email) {
		return newErr(http.StatusBadRequest, "Некорректный email")
	}
	if utf8.RuneCountInString(in.Password) < 8 {
		return newErr(http.StatusBadRequest, "Пароль должен быть не короче 8 символов")
	}
	if len(in.Password) > 72 {
		return newErr(http.StatusBadRequest, "Пароль не должен быть длиннее 72 байт")
	}
	if fullName == "" {
		return newErr(http.StatusBadRequest, "Укажите ФИО")
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		return err
	}
	var id int64
	err = s.DB.QueryRow(r.Context(),
		`INSERT INTO users (email, password_hash, full_name, role, group_name)
		 VALUES ($1, $2, $3, 'student', $4) RETURNING id`,
		email, hash, fullName, strings.TrimSpace(in.GroupName)).Scan(&id)
	if err != nil {
		if pgCode(err) == "23505" {
			return newErr(http.StatusConflict, "Email уже занят")
		}
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": id, "email": email, "full_name": fullName, "role": roleStudent,
	})
	return nil
}

// POST /auth/login
func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	u, err := scanUser(s.DB.QueryRow(r.Context(), `SELECT `+userCols+` FROM users WHERE email = $1`, email))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !security.VerifyPassword(in.Password, u.PasswordHash)) {
		return newErr(http.StatusUnauthorized, "Неверный email или пароль")
	}
	if err != nil {
		return err
	}
	token, err := s.Sec.CreateAccessToken(u.ID, u.Role, 0)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "bearer",
		"user":         u,
	})
	return nil
}

// GET /auth/me
func (s *Server) me(w http.ResponseWriter, r *http.Request, u *User) error {
	writeJSON(w, http.StatusOK, u)
	return nil
}

// PATCH /auth/me — можно менять full_name и group_name.
func (s *Server) patchMe(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		FullName  *string `json:"full_name"`
		GroupName *string `json:"group_name"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.FullName != nil {
		v := strings.TrimSpace(*in.FullName)
		if v == "" {
			return newErr(http.StatusBadRequest, "ФИО не может быть пустым")
		}
		in.FullName = &v
	}
	if in.GroupName != nil {
		v := strings.TrimSpace(*in.GroupName)
		in.GroupName = &v
	}
	if _, err := s.DB.Exec(r.Context(),
		`UPDATE users SET full_name = COALESCE($1, full_name), group_name = COALESCE($2, group_name) WHERE id = $3`,
		in.FullName, in.GroupName, u.ID); err != nil {
		return err
	}
	updated, err := s.getUserByID(r.Context(), u.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, updated)
	return nil
}
