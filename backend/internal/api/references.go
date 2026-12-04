package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"calendar-backend/internal/services/documents"
)

type Category struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func cleanCategoryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", newErr(http.StatusBadRequest, "Название категории: от 1 до 100 символов")
	}
	return name, nil
}

// GET /references/categories
func (s *Server) listCategories(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.DB.Query(r.Context(), `SELECT id, name FROM categories ORDER BY name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]Category, 0)
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, items)
	return nil
}

// POST /references/categories (admin)
func (s *Server) createCategory(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	name, err := cleanCategoryName(in.Name)
	if err != nil {
		return err
	}
	c := Category{Name: name}
	if err := s.DB.QueryRow(r.Context(), `INSERT INTO categories (name) VALUES ($1) RETURNING id`, name).Scan(&c.ID); err != nil {
		if pgCode(err) == "23505" {
			return newErr(http.StatusConflict, "Категория с таким названием уже существует")
		}
		return err
	}
	writeJSON(w, http.StatusCreated, c)
	return nil
}

// PATCH /references/categories/{id} (admin)
func (s *Server) patchCategory(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	name, err := cleanCategoryName(in.Name)
	if err != nil {
		return err
	}
	var c Category
	err = s.DB.QueryRow(r.Context(), `UPDATE categories SET name = $1 WHERE id = $2 RETURNING id, name`, name, id).Scan(&c.ID, &c.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return newErr(http.StatusNotFound, "Категория не найдена")
	}
	if err != nil {
		if pgCode(err) == "23505" {
			return newErr(http.StatusConflict, "Категория с таким названием уже существует")
		}
		return err
	}
	writeJSON(w, http.StatusOK, c)
	return nil
}

// DELETE /references/categories/{id} (admin) 
func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM categories WHERE id = $1`, id)
	if err != nil {
		if pgCode(err) == "23503" {
			return newErr(http.StatusConflict, "Категория используется в мероприятиях")
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return newErr(http.StatusNotFound, "Категория не найдена")
	}
	noContent(w)
	return nil
}

// GET /references/groups
func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.DB.Query(r.Context(), `SELECT DISTINCT group_name FROM users WHERE group_name <> '' ORDER BY group_name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]string, 0)
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return err
		}
		items = append(items, g)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, items)
	return nil
}

// GET /references/document-kinds
func (s *Server) listDocumentKinds(w http.ResponseWriter, r *http.Request, u *User) error {
	writeJSON(w, http.StatusOK, documents.Kinds)
	return nil
}
