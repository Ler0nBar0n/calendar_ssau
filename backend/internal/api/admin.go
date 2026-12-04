package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var validStatuses = []string{"draft", "published", "cancelled"}
var validRoles = []string{roleStudent, roleOrganizer, roleAdmin}

func validateEvent(e *Event) error {
	e.Title = strings.TrimSpace(e.Title)
	if e.Title == "" {
		return newErr(http.StatusBadRequest, "Название мероприятия обязательно")
	}
	if e.CategoryID <= 0 {
		return newErr(http.StatusBadRequest, "Укажите категорию")
	}
	if e.StartsAt.IsZero() || e.EndsAt.IsZero() {
		return newErr(http.StatusBadRequest, "Укажите время начала и окончания")
	}
	if !e.EndsAt.After(e.StartsAt) {
		return newErr(http.StatusBadRequest, "Время окончания должно быть позже начала")
	}
	if e.Capacity != nil && *e.Capacity <= 0 {
		return newErr(http.StatusBadRequest, "Вместимость должна быть больше нуля")
	}
	if !contains(validStatuses, e.Status) {
		return newErr(http.StatusBadRequest, "Статус должен быть draft, published или cancelled")
	}
	return nil
}

func checkOwn(u *User, e *Event) error {
	if u.Role == roleOrganizer && e.CreatedBy != u.ID {
		return newErr(http.StatusForbidden, "Организатор может работать только со своими мероприятиями")
	}
	return nil
}

func (s *Server) loadOwnEvent(r *http.Request, u *User) (*Event, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	e, err := s.loadEvent(r.Context(), id)
	if err != nil {
		return nil, err
	}
	if err := checkOwn(u, e); err != nil {
		return nil, err
	}
	return e, nil
}

func (s *Server) createEvent(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Title       string    `json:"title"`
		Description string    `json:"description"`
		Location    string    `json:"location"`
		CategoryID  int64     `json:"category_id"`
		StartsAt    time.Time `json:"starts_at"`
		EndsAt      time.Time `json:"ends_at"`
		Capacity    *int      `json:"capacity"`
		Status      string    `json:"status"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	e := &Event{
		Title: in.Title, Description: in.Description, Location: in.Location,
		CategoryID: in.CategoryID, StartsAt: in.StartsAt.UTC(), EndsAt: in.EndsAt.UTC(),
		Capacity: in.Capacity, Status: in.Status, CreatedBy: u.ID,
	}
	if e.Status == "" {
		e.Status = "draft"
	}
	if err := validateEvent(e); err != nil {
		return err
	}
	err := s.DB.QueryRow(r.Context(),
		`INSERT INTO events (title, description, location, category_id, starts_at, ends_at, capacity, status, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		e.Title, e.Description, e.Location, e.CategoryID, e.StartsAt, e.EndsAt, e.Capacity, e.Status, e.CreatedBy).Scan(&e.ID)
	if err != nil {
		if pgCode(err) == "23503" {
			return newErr(http.StatusBadRequest, "Категория не найдена")
		}
		return err
	}
	writeJSON(w, http.StatusCreated, e)
	return nil
}

func unmarshalField(raw json.RawMessage, key string, dst any) error {
	if err := json.Unmarshal(raw, dst); err != nil {
		return newErr(http.StatusBadRequest, "Неверное значение поля "+key)
	}
	return nil
}

func (s *Server) patchEvent(w http.ResponseWriter, r *http.Request, u *User) error {
	e, err := s.loadOwnEvent(r, u)
	if err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		return err
	}
	for key, val := range raw {
		var err error
		switch key {
		case "title":
			err = unmarshalField(val, key, &e.Title)
		case "description":
			err = unmarshalField(val, key, &e.Description)
		case "location":
			err = unmarshalField(val, key, &e.Location)
		case "category_id":
			err = unmarshalField(val, key, &e.CategoryID)
		case "starts_at":
			err = unmarshalField(val, key, &e.StartsAt)
		case "ends_at":
			err = unmarshalField(val, key, &e.EndsAt)
		case "status":
			err = unmarshalField(val, key, &e.Status)
		case "capacity":
			e.Capacity = nil
			if string(val) != "null" {
				var c int
				if err = unmarshalField(val, key, &c); err == nil {
					e.Capacity = &c
				}
			}
		}
		if err != nil {
			return err
		}
	}
	e.StartsAt = e.StartsAt.UTC()
	e.EndsAt = e.EndsAt.UTC()
	if err := validateEvent(e); err != nil {
		return err
	}
	_, err = s.DB.Exec(r.Context(),
		`UPDATE events SET title = $2, description = $3, location = $4, category_id = $5,
		 starts_at = $6, ends_at = $7, capacity = $8, status = $9 WHERE id = $1`,
		e.ID, e.Title, e.Description, e.Location, e.CategoryID, e.StartsAt, e.EndsAt, e.Capacity, e.Status)
	if err != nil {
		if pgCode(err) == "23503" {
			return newErr(http.StatusBadRequest, "Категория не найдена")
		}
		return err
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}

func (s *Server) deleteEvent(w http.ResponseWriter, r *http.Request, u *User) error {
	e, err := s.loadOwnEvent(r, u)
	if err != nil {
		return err
	}
	var hasRegs bool
	if err := s.DB.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM registrations WHERE event_id = $1)`, e.ID).Scan(&hasRegs); err != nil {
		return err
	}
	if hasRegs {
		_, err = s.DB.Exec(r.Context(), `UPDATE events SET status = 'cancelled' WHERE id = $1`, e.ID)
	} else {
		_, err = s.DB.Exec(r.Context(), `DELETE FROM events WHERE id = $1`, e.ID)
	}
	if err != nil {
		return err
	}
	noContent(w)
	return nil
}

func (s *Server) listRegistrations(w http.ResponseWriter, r *http.Request, u *User) error {
	e, err := s.loadOwnEvent(r, u)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(),
		`SELECT r.id, r.user_id, us.full_name, us.group_name, r.attended, r.created_at
		 FROM registrations r JOIN users us ON us.id = r.user_id
		 WHERE r.event_id = $1 AND r.status = 'registered'
		 ORDER BY us.full_name, r.id`, e.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type item struct {
		RegistrationID int64     `json:"registration_id"`
		UserID         int64     `json:"user_id"`
		FullName       string    `json:"full_name"`
		GroupName      string    `json:"group_name"`
		Attended       *bool     `json:"attended"`
		RegisteredAt   time.Time `json:"registered_at"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.RegistrationID, &it.UserID, &it.FullName, &it.GroupName, &it.Attended, &it.RegisteredAt); err != nil {
			return err
		}
		it.RegisteredAt = it.RegisteredAt.UTC()
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (s *Server) putAttendance(w http.ResponseWriter, r *http.Request, u *User) error {
	e, err := s.loadOwnEvent(r, u)
	if err != nil {
		return err
	}
	var in struct {
		Items []struct {
			UserID   int64 `json:"user_id"`
			Attended *bool `json:"attended"`
		} `json:"items"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if len(in.Items) == 0 {
		return newErr(http.StatusBadRequest, "Список items пуст")
	}
	if e.StartsAt.After(time.Now()) {
		return newErr(http.StatusBadRequest, "Посещаемость можно отмечать только после начала мероприятия")
	}

	marks := map[int64]bool{}
	for _, it := range in.Items {
		if it.Attended == nil {
			return newErr(http.StatusBadRequest, "Для каждого пользователя нужно поле attended")
		}
		marks[it.UserID] = *it.Attended
	}

	rows, err := s.DB.Query(r.Context(), `SELECT user_id FROM registrations WHERE event_id = $1 AND status = 'registered'`, e.ID)
	if err != nil {
		return err
	}
	registered := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		registered[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var extra []int64
	for id := range marks {
		if !registered[id] {
			extra = append(extra, id)
		}
	}
	if len(extra) > 0 {
		sort.Slice(extra, func(i, j int) bool { return extra[i] < extra[j] })
		parts := make([]string, len(extra))
		for i, id := range extra {
			parts[i] = fmt.Sprint(id)
		}
		return newErr(http.StatusBadRequest, "Пользователи не записаны на мероприятие: "+strings.Join(parts, ", "))
	}

	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context())
	updated := 0
	for id, attended := range marks {
		tag, err := tx.Exec(r.Context(),
			`UPDATE registrations SET attended = $1 WHERE event_id = $2 AND user_id = $3 AND status = 'registered'`,
			attended, e.ID, id)
		if err != nil {
			return err
		}
		updated += int(tag.RowsAffected())
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int{"updated": updated})
	return nil
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, u *User) error {
	q := r.URL.Query()
	var b qb
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		like := "%" + escapeLike(v) + "%"
		b.args = append(b.args, like)
		b.raw(fmt.Sprintf("(email ILIKE $%d OR full_name ILIKE $%d)", len(b.args), len(b.args)))
	}
	if v := q.Get("role"); v != "" {
		if !contains(validRoles, v) {
			return newErr(http.StatusBadRequest, "Неизвестная роль")
		}
		b.add("role = ?", v)
	}
	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		return err
	}
	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM users`+b.where(), b.args...).Scan(&total); err != nil {
		return err
	}
	limitArg := b.next(limit)
	offsetArg := b.next(offset)
	rows, err := s.DB.Query(r.Context(),
		`SELECT `+userCols+` FROM users`+b.where()+` ORDER BY id LIMIT `+limitArg+` OFFSET `+offsetArg, b.args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]*User, 0)
	for rows.Next() {
		usr, err := scanUser(rows)
		if err != nil {
			return err
		}
		items = append(items, usr)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
	return nil
}

func (s *Server) patchUserRole(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if !contains(validRoles, in.Role) {
		return newErr(http.StatusBadRequest, "Роль должна быть student, organizer или admin")
	}
	if id == u.ID && in.Role != roleAdmin {
		return newErr(http.StatusBadRequest, "Нельзя снять роль admin у самого себя")
	}
	updated, err := scanUser(s.DB.QueryRow(r.Context(),
		`UPDATE users SET role = $1 WHERE id = $2 RETURNING `+userCols, in.Role, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return newErr(http.StatusNotFound, "Пользователь не найден")
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, updated)
	return nil
}
