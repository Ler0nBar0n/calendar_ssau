package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Location    string    `json:"location"`
	CategoryID  int64     `json:"category_id"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Capacity    *int      `json:"capacity"`
	Status      string    `json:"status"`
	CreatedBy   int64     `json:"created_by"`
}

//карточка мероприятия для текущего пользователя
type EventDetail struct {
	Event
	RegisteredCount int  `json:"registered_count"`
	IsRegistered    bool `json:"is_registered"`
}

//запись студента на мероприятие.
type Registration struct {
	ID        int64     `json:"id"`
	EventID   int64     `json:"event_id"`
	UserID    int64     `json:"user_id"`
	Status    string    `json:"status"`
	Attended  *bool     `json:"attended"`
	CreatedAt time.Time `json:"created_at"`
}

const eventCols = `e.id, e.title, e.description, e.location, e.category_id, e.starts_at, e.ends_at, e.capacity, e.status, e.created_by`

func eventDests(e *Event) []any {
	return []any{&e.ID, &e.Title, &e.Description, &e.Location, &e.CategoryID, &e.StartsAt, &e.EndsAt, &e.Capacity, &e.Status, &e.CreatedBy}
}

func scanEvent(row scanner) (*Event, error) {
	var e Event
	if err := row.Scan(eventDests(&e)...); err != nil {
		return nil, err
	}
	e.StartsAt = e.StartsAt.UTC()
	e.EndsAt = e.EndsAt.UTC()
	return &e, nil
}

func (s *Server) loadEvent(ctx context.Context, id int64) (*Event, error) {
	e, err := scanEvent(s.DB.QueryRow(ctx, `SELECT `+eventCols+` FROM events e WHERE e.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, newErr(http.StatusNotFound, "Мероприятие не найдено")
	}
	if err != nil {
		return nil, err
	}
	return e, nil
}

// GET /events 
func (s *Server) listEvents(w http.ResponseWriter, r *http.Request, u *User) error {
	q := r.URL.Query()
	var b qb
	if u.Role == roleStudent {
		b.raw("e.status = 'published'")
	}
	if v := q.Get("date_from"); v != "" {
		t, _, err := parseTimeParam(v)
		if err != nil {
			return err
		}
		b.add("e.starts_at >= ?", t)
	}
	if v := q.Get("date_to"); v != "" {
		t, dateOnly, err := parseTimeParam(v)
		if err != nil {
			return err
		}
		if dateOnly {
			t = t.AddDate(0, 0, 1)
		} else {
			t = t.Add(time.Microsecond)
		}
		b.add("e.starts_at < ?", t)
	}
	if v := q.Get("category_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return newErr(http.StatusBadRequest, "category_id должен быть числом")
		}
		b.add("e.category_id = ?", id)
	}
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		b.add("e.title ILIKE ?", "%"+escapeLike(v)+"%")
	}
	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		return err
	}

	var total int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM events e`+b.where(), b.args...).Scan(&total); err != nil {
		return err
	}
	limitArg := b.next(limit)
	offsetArg := b.next(offset)
	rows, err := s.DB.Query(r.Context(),
		`SELECT `+eventCols+` FROM events e`+b.where()+` ORDER BY e.starts_at, e.id LIMIT `+limitArg+` OFFSET `+offsetArg, b.args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]*Event, 0)
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return err
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
	return nil
}

// GET /events/{id}
func (s *Server) getEvent(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	e, err := s.loadEvent(r.Context(), id)
	if err != nil {
		return err
	}
	if u.Role == roleStudent && e.Status != "published" {
		return newErr(http.StatusNotFound, "Мероприятие не найдено")
	}
	detail := EventDetail{Event: *e}
	if err := s.DB.QueryRow(r.Context(),
		`SELECT count(*) FROM registrations WHERE event_id = $1 AND status = 'registered'`, id).Scan(&detail.RegisteredCount); err != nil {
		return err
	}
	if err := s.DB.QueryRow(r.Context(),
		`SELECT EXISTS (SELECT 1 FROM registrations WHERE event_id = $1 AND user_id = $2 AND status = 'registered')`,
		id, u.ID).Scan(&detail.IsRegistered); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, detail)
	return nil
}

//	404 мероприятия нет или оно не опубликовано
//	400 мероприятие уже закончилось
//	409 студент уже записан / мест нет
func RegisterForEvent(ctx context.Context, pool *pgxpool.Pool, eventID, userID int64) (*Registration, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var status string
	var endsAt time.Time
	var capacity *int
	err = tx.QueryRow(ctx, `SELECT status, ends_at, capacity FROM events WHERE id = $1 FOR UPDATE`, eventID).
		Scan(&status, &endsAt, &capacity)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "published") {
		return nil, newErr(http.StatusNotFound, "Мероприятие не найдено")
	}
	if err != nil {
		return nil, err
	}
	if !endsAt.After(time.Now()) {
		return nil, newErr(http.StatusBadRequest, "Мероприятие уже закончилось")
	}

	var regID int64
	var regStatus string
	found := true
	err = tx.QueryRow(ctx, `SELECT id, status FROM registrations WHERE event_id = $1 AND user_id = $2`, eventID, userID).
		Scan(&regID, &regStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		found = false
	} else if err != nil {
		return nil, err
	}
	if found && regStatus == "registered" {
		return nil, newErr(http.StatusConflict, "Вы уже записаны на это мероприятие")
	}

	if capacity != nil {
		var taken int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM registrations WHERE event_id = $1 AND status = 'registered'`, eventID).Scan(&taken); err != nil {
			return nil, err
		}
		if taken >= *capacity {
			return nil, newErr(http.StatusConflict, "Мест нет")
		}
	}

	reg := &Registration{EventID: eventID, UserID: userID, Status: "registered"}
	if found {
		err = tx.QueryRow(ctx,
			`UPDATE registrations SET status = 'registered', attended = NULL, created_at = now() WHERE id = $1 RETURNING id, created_at`,
			regID).Scan(&reg.ID, &reg.CreatedAt)
	} else {
		err = tx.QueryRow(ctx,
			`INSERT INTO registrations (event_id, user_id, status) VALUES ($1, $2, 'registered') RETURNING id, created_at`,
			eventID, userID).Scan(&reg.ID, &reg.CreatedAt)
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	reg.CreatedAt = reg.CreatedAt.UTC()
	return reg, nil
}

// POST /events/{id}/register
func (s *Server) registerHandler(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := RegisterForEvent(r.Context(), s.DB, id, u.ID); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "registered"})
	return nil
}

// DELETE /events/{id}/register
func (s *Server) unregisterHandler(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(r.Context(),
		`UPDATE registrations SET status = 'cancelled', attended = NULL
		 WHERE event_id = $1 AND user_id = $2 AND status = 'registered'`, id, u.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return newErr(http.StatusNotFound, "Запись не найдена")
	}
	noContent(w)
	return nil
}

// GET /events/my
func (s *Server) myRegistrations(w http.ResponseWriter, r *http.Request, u *User) error {
	rows, err := s.DB.Query(r.Context(),
		`SELECT r.id, r.status, r.attended, r.created_at, `+eventCols+`
		 FROM registrations r JOIN events e ON e.id = r.event_id
		 WHERE r.user_id = $1 AND r.status = 'registered'
		 ORDER BY e.starts_at, e.id`, u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()

	type item struct {
		RegistrationID int64     `json:"registration_id"`
		Status         string    `json:"status"`
		Attended       *bool     `json:"attended"`
		RegisteredAt   time.Time `json:"registered_at"`
		Event          Event     `json:"event"`
	}
	items := make([]item, 0)
	for rows.Next() {
		var it item
		dest := append([]any{&it.RegistrationID, &it.Status, &it.Attended, &it.RegisteredAt}, eventDests(&it.Event)...)
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		it.RegisteredAt = it.RegisteredAt.UTC()
		it.Event.StartsAt = it.Event.StartsAt.UTC()
		it.Event.EndsAt = it.Event.EndsAt.UTC()
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}
