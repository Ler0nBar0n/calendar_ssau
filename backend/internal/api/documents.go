package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"calendar-backend/internal/services/documents"
	"calendar-backend/internal/services/storage"
)

type Document struct {
	ID        int64             `json:"id"`
	Kind      string            `json:"kind"`
	UserID    int64             `json:"user_id"`
	EventID   *int64            `json:"event_id"`
	CreatedBy int64             `json:"created_by"`
	CreatedAt time.Time         `json:"created_at"`
	Links     map[string]string `json:"links"`
	DocxPath  string            `json:"-"`
	PdfPath   string            `json:"-"`
}

const docCols = "id, kind, user_id, event_id, docx_path, pdf_path, created_by, created_at"

func scanDocument(row scanner) (*Document, error) {
	var d Document
	if err := row.Scan(&d.ID, &d.Kind, &d.UserID, &d.EventID, &d.DocxPath, &d.PdfPath, &d.CreatedBy, &d.CreatedAt); err != nil {
		return nil, err
	}
	d.CreatedAt = d.CreatedAt.UTC()
	base := fmt.Sprintf("/api/v1/documents/%d/download", d.ID)
	d.Links = map[string]string{"pdf": base + "?format=pdf", "docx": base + "?format=docx"}
	return &d, nil
}

func (s *Server) loadDocument(ctx context.Context, id int64) (*Document, error) {
	d, err := scanDocument(s.DB.QueryRow(ctx, `SELECT `+docCols+` FROM documents WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, newErr(http.StatusNotFound, "Документ не найден")
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

type docExtra struct {
	Role          string `json:"role"`
	Subject       string `json:"subject"`
	Body          string `json:"body"`
	DateFrom      string `json:"date_from"`
	DateTo        string `json:"date_to"`
	RecipientName string `json:"recipient_name"`
}

func formatDateOr(s string, def time.Time) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return documents.FormatRuDate(def)
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return documents.FormatRuDate(t)
	}
	return s
}

// docContext собирает данные для подстановки в шаблон
func (s *Server) docContext(kind string, student *User, ev *Event, author *User, ex docExtra) (map[string]string, error) {
	data := map[string]string{
		"issue_date":  documents.FormatRuDate(time.Now()),
		"signer_name": s.Cfg.SignerName,
	}
	switch kind {
	case "exemption":
		data["student_name"] = student.FullName
		data["group_name"] = student.GroupName
		data["event_title"] = ev.Title
		data["event_date"] = documents.FormatRuDate(ev.StartsAt)
		data["event_place"] = ev.Location
		data["date_from"] = formatDateOr(ex.DateFrom, ev.StartsAt)
		data["date_to"] = formatDateOr(ex.DateTo, ev.EndsAt)
	case "thanks":
		role := strings.TrimSpace(ex.Role)
		if role == "" {
			role = "участник"
		}
		data["student_name"] = student.FullName
		data["event_title"] = ev.Title
		data["event_date"] = documents.FormatRuDate(ev.StartsAt)
		data["role"] = role
	case "memo":
		subject := strings.TrimSpace(ex.Subject)
		body := strings.TrimSpace(ex.Body)
		if subject == "" && ev != nil {
			subject = "Об организации мероприятия «" + ev.Title + "»"
		}
		if subject == "" || body == "" {
			return nil, newErr(http.StatusBadRequest, "Для служебной записки нужны extra.subject и extra.body")
		}
		recipient := strings.TrimSpace(ex.RecipientName)
		if recipient == "" {
			recipient = "Ректору"
		}
		data["author_name"] = author.FullName
		data["recipient_name"] = recipient
		data["subject"] = subject
		data["body"] = body
	default:
		return nil, newErr(http.StatusBadRequest, "Неизвестный тип документа")
	}
	return data, nil
}

func (s *Server) templatePath(ctx context.Context, kind string) (string, error) {
	var fp string
	err := s.DB.QueryRow(ctx,
		`SELECT file_path FROM document_templates WHERE kind = $1 AND is_active ORDER BY id LIMIT 1`, kind).Scan(&fp)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", newErr(http.StatusConflict, "Нет активного шаблона для документа этого типа")
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(s.Cfg.TemplatesDir, filepath.Base(fp)), nil
}

// createDocument рендерит docx, конвертирует в PDF, сохраняет файлы и запись в БД
func (s *Server) createDocument(ctx context.Context, kind string, userID int64, eventID *int64, createdBy int64, data map[string]string) (*Document, error) {
	tpl, err := s.templatePath(ctx, kind)
	if err != nil {
		return nil, err
	}
	docx, pdf, err := s.Docs.GenerateFile(tpl, kind, data)
	if err != nil {
		return nil, err
	}
	docxPath, err := s.Store.SaveFile(docx, "documents", storage.NewFilename(".docx"))
	if err != nil {
		return nil, err
	}
	pdfPath, err := s.Store.SaveFile(pdf, "documents", storage.NewFilename(".pdf"))
	if err != nil {
		_ = s.Store.DeleteFile(docxPath)
		return nil, err
	}
	d, err := scanDocument(s.DB.QueryRow(ctx,
		`INSERT INTO documents (kind, user_id, event_id, docx_path, pdf_path, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+docCols,
		kind, userID, eventID, docxPath, pdfPath, createdBy))
	if err != nil {
		_ = s.Store.DeleteFile(docxPath)
		_ = s.Store.DeleteFile(pdfPath)
		return nil, err
	}
	return d, nil
}

// POST /documents/generate
func (s *Server) generateDocument(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Kind    string   `json:"kind"`
		UserID  *int64   `json:"user_id"`
		EventID *int64   `json:"event_id"`
		Extra   docExtra `json:"extra"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if !documents.ValidKind(in.Kind) {
		return newErr(http.StatusBadRequest, "Неизвестный тип документа")
	}
	needsPerson := in.Kind == "exemption" || in.Kind == "thanks"
	if needsPerson && (in.UserID == nil || in.EventID == nil) {
		return newErr(http.StatusBadRequest, "Для этого документа нужны user_id и event_id")
	}

	var student *User
	var ev *Event
	var err error
	if in.UserID != nil {
		student, err = s.getUserByID(r.Context(), *in.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return newErr(http.StatusNotFound, "Пользователь не найден")
		}
		if err != nil {
			return err
		}
	}
	if in.EventID != nil {
		ev, err = s.loadEvent(r.Context(), *in.EventID)
		if err != nil {
			return err
		}
	}
	if in.Kind == "exemption" {
		var ok bool
		if err := s.DB.QueryRow(r.Context(),
			`SELECT EXISTS (SELECT 1 FROM registrations WHERE event_id = $1 AND user_id = $2 AND status = 'registered')`,
			ev.ID, student.ID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return newErr(http.StatusBadRequest, "Студент не записан на это мероприятие")
		}
	}

	data, err := s.docContext(in.Kind, student, ev, u, in.Extra)
	if err != nil {
		return err
	}
	ownerID := u.ID
	if student != nil {
		ownerID = student.ID
	}
	doc, err := s.createDocument(r.Context(), in.Kind, ownerID, in.EventID, u.ID, data)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, doc)
	return nil
}

// POST /documents/generate-bulk документы для всех записанных (или только пришедших)
func (s *Server) generateBulk(w http.ResponseWriter, r *http.Request, u *User) error {
	var in struct {
		Kind         string `json:"kind"`
		EventID      int64  `json:"event_id"`
		OnlyAttended bool   `json:"only_attended"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Kind != "exemption" && in.Kind != "thanks" {
		return newErr(http.StatusBadRequest, "Массовая генерация доступна для exemption и thanks")
	}
	ev, err := s.loadEvent(r.Context(), in.EventID)
	if err != nil {
		return err
	}
	query := `SELECT us.id, us.email, us.full_name, us.role, us.group_name, us.created_at, us.password_hash
		FROM registrations r JOIN users us ON us.id = r.user_id
		WHERE r.event_id = $1 AND r.status = 'registered'`
	if in.OnlyAttended {
		query += ` AND r.attended IS TRUE`
	}
	query += ` ORDER BY us.full_name, us.id`
	rows, err := s.DB.Query(r.Context(), query, ev.ID)
	if err != nil {
		return err
	}
	var students []*User
	for rows.Next() {
		st, err := scanUser(rows)
		if err != nil {
			rows.Close()
			return err
		}
		students = append(students, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	ids := make([]int64, 0, len(students))
	for _, st := range students {
		data, err := s.docContext(in.Kind, st, ev, u, docExtra{})
		if err != nil {
			return err
		}
		doc, err := s.createDocument(r.Context(), in.Kind, st.ID, &ev.ID, u.ID, data)
		if err != nil {
			return fmt.Errorf("документ для %s: %w", st.FullName, err)
		}
		ids = append(ids, doc.ID)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"created": len(ids), "ids": ids})
	return nil
}

func (s *Server) queryDocuments(ctx context.Context, b *qb) ([]*Document, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+docCols+` FROM documents`+b.where()+` ORDER BY id DESC LIMIT 1000`, b.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]*Document, 0)
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

// GET /documents/my
func (s *Server) myDocuments(w http.ResponseWriter, r *http.Request, u *User) error {
	var b qb
	b.add("user_id = ?", u.ID)
	items, err := s.queryDocuments(r.Context(), &b)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// GET /documents — список с фильтрами kind, event_id, user_id
func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request, u *User) error {
	q := r.URL.Query()
	var b qb
	if v := q.Get("kind"); v != "" {
		if !documents.ValidKind(v) {
			return newErr(http.StatusBadRequest, "Неизвестный тип документа")
		}
		b.add("kind = ?", v)
	}
	for _, f := range []struct{ param, col string }{{"event_id", "event_id"}, {"user_id", "user_id"}} {
		if v := q.Get(f.param); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return newErr(http.StatusBadRequest, f.param+" должен быть числом")
			}
			b.add(f.col+" = ?", n)
		}
	}
	items, err := s.queryDocuments(r.Context(), &b)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// GET /documents/{id}/download?format=pdf|docx владелец или сотрудник чужой документ даёт 404
func (s *Server) downloadDocument(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	d, err := s.loadDocument(r.Context(), id)
	if err != nil {
		return err
	}
	if u.Role == roleStudent && d.UserID != u.ID {
		return newErr(http.StatusNotFound, "Документ не найден")
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "pdf"
	}
	var path, mime string
	switch format {
	case "pdf":
		path, mime = d.PdfPath, "application/pdf"
	case "docx":
		path, mime = d.DocxPath, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	default:
		return newErr(http.StatusBadRequest, "format должен быть pdf или docx")
	}
	data, err := s.Store.ReadFile(path)
	if errors.Is(err, storage.ErrNotFound) {
		return newErr(http.StatusNotFound, "Файл документа не найден")
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%d.%s"`, d.Kind, d.ID, format))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// DELETE /documents/{id} (admin) удаляет запись и файлы
func (s *Server) deleteDocument(w http.ResponseWriter, r *http.Request, u *User) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	d, err := s.loadDocument(r.Context(), id)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), `DELETE FROM documents WHERE id = $1`, id); err != nil {
		return err
	}
	if err := s.Store.DeleteFile(d.DocxPath); err != nil {
		s.Log.Printf("не удалось удалить %s: %v", d.DocxPath, err)
	}
	if err := s.Store.DeleteFile(d.PdfPath); err != nil {
		s.Log.Printf("не удалось удалить %s: %v", d.PdfPath, err)
	}
	noContent(w)
	return nil
}
