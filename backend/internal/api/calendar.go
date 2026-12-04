package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"calendar-backend/internal/services/ics"
)

const (
	levelYellowFrom = 2
	levelOrangeFrom = 3
	levelRedFrom    = 5
)

func dayLevel(n int) string {
	switch {
	case n >= levelRedFrom:
		return "red"
	case n >= levelOrangeFrom:
		return "orange"
	case n >= levelYellowFrom:
		return "yellow"
	default:
		return "green"
	}
}

type CalItem struct {
	Type        string    `json:"type"`
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	StartsAt    time.Time `json:"starts_at"`
	EndsAt      time.Time `json:"ends_at"`
	Location    string    `json:"location"`
	Description string    `json:"description"`
}

func startOfDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func itemDays(it CalItem) (time.Time, time.Time) {
	first := startOfDay(it.StartsAt)
	end := it.EndsAt.UTC().Add(-time.Microsecond)
	if end.Before(it.StartsAt) {
		end = it.StartsAt
	}
	return first, startOfDay(end)
}

func (s *Server) loadItems(ctx context.Context, userID int64, from, to time.Time) ([]CalItem, error) {
	items := make([]CalItem, 0)

	rows, err := s.DB.Query(ctx,
		`SELECT e.id, e.title, e.location, e.description, e.starts_at, e.ends_at
		 FROM registrations r JOIN events e ON e.id = r.event_id
		 WHERE r.user_id = $1 AND r.status = 'registered' AND e.status <> 'cancelled'
		   AND e.starts_at < $3 AND e.ends_at > $2`, userID, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		it := CalItem{Type: "event"}
		if err := rows.Scan(&it.ID, &it.Title, &it.Location, &it.Description, &it.StartsAt, &it.EndsAt); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.DB.Query(ctx,
		`SELECT id, title, note, starts_at, ends_at FROM personal_plans
		 WHERE user_id = $1 AND starts_at < $3 AND ends_at > $2`, userID, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		it := CalItem{Type: "plan"}
		if err := rows.Scan(&it.ID, &it.Title, &it.Description, &it.StartsAt, &it.EndsAt); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range items {
		items[i].StartsAt = items[i].StartsAt.UTC()
		items[i].EndsAt = items[i].EndsAt.UTC()
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].StartsAt.Equal(items[j].StartsAt) {
			return items[i].StartsAt.Before(items[j].StartsAt)
		}
		if items[i].Type != items[j].Type {
			return items[i].Type < items[j].Type
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

// GET /calendar/month?year=2026&month=11 — по записи на каждый день месяца.
func (s *Server) calendarMonth(w http.ResponseWriter, r *http.Request, u *User) error {
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil || year < 1970 || year > 2200 {
		return newErr(http.StatusBadRequest, "Параметр year обязателен (например 2026)")
	}
	month, err := strconv.Atoi(r.URL.Query().Get("month"))
	if err != nil || month < 1 || month > 12 {
		return newErr(http.StatusBadRequest, "Параметр month должен быть от 1 до 12")
	}
	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	next := first.AddDate(0, 1, 0)
	days := int(next.Sub(first).Hours() / 24)

	items, err := s.loadItems(r.Context(), u.ID, first, next)
	if err != nil {
		return err
	}
	events := make([]int, days)
	plans := make([]int, days)
	lastDay := next.AddDate(0, 0, -1)
	for _, it := range items {
		from, to := itemDays(it)
		if from.Before(first) {
			from = first
		}
		if to.After(lastDay) {
			to = lastDay
		}
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			if it.Type == "event" {
				events[d.Day()-1]++
			} else {
				plans[d.Day()-1]++
			}
		}
	}
	type dayInfo struct {
		Date        string `json:"date"`
		EventsCount int    `json:"events_count"`
		PlansCount  int    `json:"plans_count"`
		Level       string `json:"level"`
	}
	out := make([]dayInfo, days)
	for i := 0; i < days; i++ {
		out[i] = dayInfo{
			Date:        first.AddDate(0, 0, i).Format("2006-01-02"),
			EventsCount: events[i],
			PlansCount:  plans[i],
			Level:       dayLevel(events[i] + plans[i]),
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": out})
	return nil
}

func parseDateParam(r *http.Request, name string) (time.Time, error) {
	v := r.URL.Query().Get(name)
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return time.Time{}, newErr(http.StatusBadRequest, "Параметр "+name+" обязателен в формате YYYY-MM-DD")
	}
	return t.UTC(), nil
}

// GET /calendar/day?date=YYYY-MM-DD
func (s *Server) calendarDay(w http.ResponseWriter, r *http.Request, u *User) error {
	day, err := parseDateParam(r, "date")
	if err != nil {
		return err
	}
	items, err := s.loadItems(r.Context(), u.ID, day, day.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": day.Format("2006-01-02"), "items": items})
	return nil
}

// GET /calendar/week?date=YYYY-MM-DD — неделя с понедельника, 7 дней.
func (s *Server) calendarWeek(w http.ResponseWriter, r *http.Request, u *User) error {
	d, err := parseDateParam(r, "date")
	if err != nil {
		return err
	}
	monday := d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
	end := monday.AddDate(0, 0, 7)
	items, err := s.loadItems(r.Context(), u.ID, monday, end)
	if err != nil {
		return err
	}
	type dayItems struct {
		Date  string    `json:"date"`
		Items []CalItem `json:"items"`
	}
	days := make([]dayItems, 7)
	for i := range days {
		days[i] = dayItems{Date: monday.AddDate(0, 0, i).Format("2006-01-02"), Items: make([]CalItem, 0)}
	}
	for _, it := range items {
		from, to := itemDays(it)
		for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
			idx := int(day.Sub(monday).Hours() / 24)
			if idx >= 0 && idx < 7 {
				days[idx].Items = append(days[idx].Items, it)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"date_from": monday.Format("2006-01-02"),
		"date_to":   monday.AddDate(0, 0, 6).Format("2006-01-02"),
		"days":      days,
	})
	return nil
}

// Plan — личный план студента.
type Plan struct {
	ID       int64     `json:"id"`
	Title    string    `json:"title"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Note     string    `json:"note"`
}

func validatePlan(p *Plan) error {
	p.Title = strings.TrimSpace(p.Title)
	if p.Title == "" {
		return newErr(http.StatusBadRequest, "Название плана обязательно")
	}
	if p.StartsAt.IsZero() || p.EndsAt.IsZero() {
		return newErr(http.StatusBadRequest, "Укажите время начала и окончания")
	}
	if !p.EndsAt.After(p.StartsAt) {
		return newErr(http.StatusBadRequest, "Время окончания должно быть позже начала")
	}
	return nil
}

// POST /calendar/plans
func (s *Server) createPlan(w http.ResponseWriter, r *http.Request, u *User) error {
	var p Plan
	if err := decodeJSON(w, r, &p); err != nil {
		return err
	}
	p.StartsAt, p.EndsAt = p.StartsAt.UTC(), p.EndsAt.UTC()
	if err := validatePlan(&p); err != nil {
		return err
	}
	err := s.DB.QueryRow(r.Context(),
		`INSERT INTO personal_plans (user_id, title, starts_at, ends_at, note) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		u.ID, p.Title, p.StartsAt, p.EndsAt, p.Note).Scan(&p.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, p)
	return nil
}

// PATCH /calendar/plans/{id} — чужой план даёт 404.
func (s *Server) patchPlan(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var p Plan
	err = s.DB.QueryRow(r.Context(),
		`SELECT id, title, starts_at, ends_at, note FROM personal_plans WHERE id = $1 AND user_id = $2`, id, u.ID).
		Scan(&p.ID, &p.Title, &p.StartsAt, &p.EndsAt, &p.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return newErr(http.StatusNotFound, "План не найден")
	}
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
			err = unmarshalField(val, key, &p.Title)
		case "starts_at":
			err = unmarshalField(val, key, &p.StartsAt)
		case "ends_at":
			err = unmarshalField(val, key, &p.EndsAt)
		case "note":
			err = unmarshalField(val, key, &p.Note)
		}
		if err != nil {
			return err
		}
	}
	p.StartsAt, p.EndsAt = p.StartsAt.UTC(), p.EndsAt.UTC()
	if err := validatePlan(&p); err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(),
		`UPDATE personal_plans SET title = $1, starts_at = $2, ends_at = $3, note = $4 WHERE id = $5 AND user_id = $6`,
		p.Title, p.StartsAt, p.EndsAt, p.Note, id, u.ID); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

// DELETE /calendar/plans/{id}
func (s *Server) deletePlan(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM personal_plans WHERE id = $1 AND user_id = $2`, id, u.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return newErr(http.StatusNotFound, "План не найден")
	}
	noContent(w)
	return nil
}

// GET /calendar/export.ics?date_from=&date_to= — мои мероприятия и планы в формате iCalendar.
func (s *Server) exportICS(w http.ResponseWriter, r *http.Request, u *User) error {
	from := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
	if v := r.URL.Query().Get("date_from"); v != "" {
		t, _, err := parseTimeParam(v)
		if err != nil {
			return err
		}
		from = t
	}
	if v := r.URL.Query().Get("date_to"); v != "" {
		t, dateOnly, err := parseTimeParam(v)
		if err != nil {
			return err
		}
		if dateOnly {
			t = t.AddDate(0, 0, 1)
		}
		to = t
	}
	items, err := s.loadItems(r.Context(), u.ID, from, to)
	if err != nil {
		return err
	}
	var events []ics.Event
	var plans []ics.Plan
	for _, it := range items {
		if it.Type == "event" {
			events = append(events, ics.Event{ID: it.ID, Title: it.Title, Description: it.Description, Location: it.Location, StartsAt: it.StartsAt, EndsAt: it.EndsAt})
		} else {
			plans = append(plans, ics.Plan{ID: it.ID, Title: it.Title, Note: it.Description, StartsAt: it.StartsAt, EndsAt: it.EndsAt})
		}
	}
	data := ics.Build(events, plans, "Календарь: "+u.FullName)
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="calendar.ics"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

