package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"calendar-backend/internal/config"
	"calendar-backend/internal/docs"
	"calendar-backend/internal/security"
	"calendar-backend/internal/services/documents"
	"calendar-backend/internal/services/storage"
)

const (
	roleStudent   = "student"
	roleOrganizer = "organizer"
	roleAdmin     = "admin"
)

type Server struct {
	DB    *pgxpool.Pool
	Cfg   config.Config
	Sec   *security.Manager
	Docs  *documents.Service
	Store *storage.Storage
	Log   *log.Logger
}

func NewServer(pool *pgxpool.Pool, cfg config.Config, logger *log.Logger) *Server {
	return &Server{
		DB:    pool,
		Cfg:   cfg,
		Sec:   security.NewManager(cfg.SecretKey, cfg.AccessTokenExpireMinutes),
		Docs:  documents.New(cfg.TemplatesDir, cfg.SofficePath),
		Store: storage.New(cfg.StorageDir),
		Log:   logger,
	}
}

type scanner interface {
	Scan(dest ...any) error
}

type apiError struct {
	Status int
	Detail string
}

func (e *apiError) Error() string { return e.Detail }

func newErr(status int, detail string) error { return &apiError{Status: status, Detail: detail} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]string{"detail": detail})
}

func noContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

func (s *Server) handleErr(w http.ResponseWriter, r *http.Request, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		writeError(w, ae.Status, ae.Detail)
		return
	}
	s.Log.Printf("ERROR %s %s: %v", r.Method, r.URL.Path, err)
	writeError(w, http.StatusInternalServerError, "Внутренняя ошибка сервера")
}

func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return newErr(http.StatusBadRequest, "Некорректный JSON: "+err.Error())
	}
	return nil
}

type plainHandler func(w http.ResponseWriter, r *http.Request) error
type authedHandler func(w http.ResponseWriter, r *http.Request, u *User) error

func (s *Server) plain(fn plainHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			s.handleErr(w, r, err)
		}
	}
}

func (s *Server) authed(roles []string, fn authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.currentUser(r)
		if err == nil && len(roles) > 0 && !contains(roles, u.Role) {
			err = newErr(http.StatusForbidden, "Недостаточно прав")
		}
		if err == nil {
			err = fn(w, r, u)
		}
		if err != nil {
			s.handleErr(w, r, err)
		}
	}
}

func (s *Server) anyUser(fn authedHandler) http.HandlerFunc { return s.authed(nil, fn) }
func (s *Server) student(fn authedHandler) http.HandlerFunc { return s.authed([]string{roleStudent}, fn) }
func (s *Server) staff(fn authedHandler) http.HandlerFunc {
	return s.authed([]string{roleAdmin, roleOrganizer}, fn)
}
func (s *Server) admin(fn authedHandler) http.HandlerFunc { return s.authed([]string{roleAdmin}, fn) }

func (s *Server) currentUser(r *http.Request) (*User, error) {
	parts := strings.SplitN(r.Header.Get("Authorization"), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return nil, newErr(http.StatusUnauthorized, "Требуется авторизация")
	}
	claims, err := s.Sec.DecodeToken(strings.TrimSpace(parts[1]))
	if err != nil {
		return nil, newErr(http.StatusUnauthorized, "Токен недействителен или просрочен")
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return nil, newErr(http.StatusUnauthorized, "Токен недействителен или просрочен")
	}
	u, err := s.getUserByID(r.Context(), id)
	if err != nil {
		return nil, newErr(http.StatusUnauthorized, "Пользователь не найден")
	}
	return u, nil
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	p := "/api/v1"

	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(docs.SwaggerHTML))
	})
	mux.HandleFunc("GET /redoc", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(docs.RedocHTML))
	})
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(docs.OpenAPI)
	})

	// Задача 2: авторизация
	mux.HandleFunc("POST "+p+"/auth/register", s.plain(s.register))
	mux.HandleFunc("POST "+p+"/auth/login", s.plain(s.login))
	mux.HandleFunc("GET "+p+"/auth/me", s.anyUser(s.me))
	mux.HandleFunc("PATCH "+p+"/auth/me", s.anyUser(s.patchMe))

	// Задача 3: мероприятия и запись
	mux.HandleFunc("GET "+p+"/events", s.anyUser(s.listEvents))
	mux.HandleFunc("GET "+p+"/events/my", s.student(s.myRegistrations))
	mux.HandleFunc("GET "+p+"/events/{id}", s.anyUser(s.getEvent))
	mux.HandleFunc("POST "+p+"/events/{id}/register", s.student(s.registerHandler))
	mux.HandleFunc("DELETE "+p+"/events/{id}/register", s.student(s.unregisterHandler))

	// Задача 4: админка
	mux.HandleFunc("POST "+p+"/admin/events", s.staff(s.createEvent))
	mux.HandleFunc("PATCH "+p+"/admin/events/{id}", s.staff(s.patchEvent))
	mux.HandleFunc("DELETE "+p+"/admin/events/{id}", s.staff(s.deleteEvent))
	mux.HandleFunc("GET "+p+"/admin/events/{id}/registrations", s.staff(s.listRegistrations))
	mux.HandleFunc("PUT "+p+"/admin/events/{id}/attendance", s.staff(s.putAttendance))
	mux.HandleFunc("GET "+p+"/admin/users", s.admin(s.listUsers))
	mux.HandleFunc("PATCH "+p+"/admin/users/{id}/role", s.admin(s.patchUserRole))

	// Задача 5: календарь
	mux.HandleFunc("GET "+p+"/calendar/month", s.student(s.calendarMonth))
	mux.HandleFunc("GET "+p+"/calendar/day", s.student(s.calendarDay))
	mux.HandleFunc("GET "+p+"/calendar/week", s.student(s.calendarWeek))
	mux.HandleFunc("POST "+p+"/calendar/plans", s.student(s.createPlan))
	mux.HandleFunc("PATCH "+p+"/calendar/plans/{id}", s.student(s.patchPlan))
	mux.HandleFunc("DELETE "+p+"/calendar/plans/{id}", s.student(s.deletePlan))
	mux.HandleFunc("GET "+p+"/calendar/export.ics", s.student(s.exportICS))

	// Задача 7: документы
	mux.HandleFunc("POST "+p+"/documents/generate", s.staff(s.generateDocument))
	mux.HandleFunc("POST "+p+"/documents/generate-bulk", s.staff(s.generateBulk))
	mux.HandleFunc("GET "+p+"/documents/my", s.student(s.myDocuments))
	mux.HandleFunc("GET "+p+"/documents/{id}/download", s.anyUser(s.downloadDocument))
	mux.HandleFunc("GET "+p+"/documents", s.staff(s.listDocuments))
	mux.HandleFunc("GET "+p+"/documents/{$}", s.staff(s.listDocuments))
	mux.HandleFunc("DELETE "+p+"/documents/{id}", s.admin(s.deleteDocument))

	// Задача 8: справочники
	mux.HandleFunc("GET "+p+"/references/categories", s.anyUser(s.listCategories))
	mux.HandleFunc("POST "+p+"/references/categories", s.admin(s.createCategory))
	mux.HandleFunc("PATCH "+p+"/references/categories/{id}", s.admin(s.patchCategory))
	mux.HandleFunc("DELETE "+p+"/references/categories/{id}", s.admin(s.deleteCategory))
	mux.HandleFunc("GET "+p+"/references/groups", s.anyUser(s.listGroups))
	mux.HandleFunc("GET "+p+"/references/document-kinds", s.anyUser(s.listDocumentKinds))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Не найдено")
	})

	return s.recoverMW(s.corsMW(mux))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.DB.Ping(ctx); err != nil {
		s.Log.Printf("health: БД недоступна: %v", err)
		writeError(w, http.StatusServiceUnavailable, "База данных недоступна")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) corsMW(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	allowAll := false
	for _, o := range s.Cfg.CORSOrigins {
		if o == "*" {
			allowAll = true
		}
		allowed[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (allowAll || allowed[origin]) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Expose-Headers", "Content-Disposition")
			h.Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions && origin != "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				s.Log.Printf("PANIC %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
				writeError(w, http.StatusInternalServerError, "Внутренняя ошибка сервера")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, newErr(http.StatusNotFound, "Не найдено")
	}
	return id, nil
}

func parseLimitOffset(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return 0, 0, newErr(http.StatusBadRequest, "limit должен быть числом от 1 до 200")
		}
		limit = n
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, 0, newErr(http.StatusBadRequest, "offset должен быть неотрицательным числом")
		}
		offset = n
	}
	return limit, offset, nil
}

func parseTimeParam(s string) (time.Time, bool, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), false, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.UTC(), true, nil
	}
	return time.Time{}, false, newErr(http.StatusBadRequest, "Неверный формат даты: "+s+" (нужен YYYY-MM-DD или ISO 8601)")
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

type qb struct {
	conds []string
	args  []any
}

func (q *qb) add(cond string, arg any) {
	q.args = append(q.args, arg)
	q.conds = append(q.conds, strings.Replace(cond, "?", "$"+strconv.Itoa(len(q.args)), 1))
}

func (q *qb) raw(cond string) { q.conds = append(q.conds, cond) }

func (q *qb) where() string {
	if len(q.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(q.conds, " AND ")
}

func (q *qb) next(arg any) string {
	q.args = append(q.args, arg)
	return "$" + strconv.Itoa(len(q.args))
}
