package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"calendar-backend/internal/config"
	"calendar-backend/internal/db"
	"calendar-backend/internal/services/storage"
)

const testPassword = "Passw0rd123"

type env struct {
	t   *testing.T
	s   *Server
	url string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL не задан — интеграционные тесты пропущены")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool, "down"); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool, "up"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	cfg.DatabaseURL = url
	cfg.SecretKey = "test-secret-key"
	cfg.SeedAdminPassword = testPassword
	cfg.StorageDir = t.TempDir()
	cfg.TemplatesDir = "../../templates"
	if err := db.Seed(ctx, pool, cfg); err != nil {
		t.Fatal(err)
	}
	s := NewServer(pool, cfg, log.New(io.Discard, "", 0))
	srv := httptest.NewServer(s.Routes())
	t.Cleanup(srv.Close)
	return &env{t: t, s: s, url: srv.URL}
}

func (e *env) do(method, path, token string, body any) (int, []byte) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.url+path, rd)
	if err != nil {
		e.t.Errorf("запрос: %v", err)
		return 0, nil
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Errorf("запрос %s %s: %v", method, path, err)
		return 0, nil
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func (e *env) expect(want int, method, path, token string, body any) []byte {
	e.t.Helper()
	code, data := e.do(method, path, token, body)
	if code != want {
		e.t.Fatalf("%s %s: получен %d, ожидался %d: %s", method, path, code, want, data)
	}
	return data
}

func (e *env) login(email string) string {
	e.t.Helper()
	data := e.expect(200, "POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": testPassword})
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(data, &out); err != nil || out.AccessToken == "" {
		e.t.Fatalf("нет токена: %s", data)
	}
	return out.AccessToken
}

func (e *env) userID(email string) int64 {
	e.t.Helper()
	var id int64
	if err := e.s.DB.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, email).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) categoryID() int64 {
	var id int64
	if err := e.s.DB.QueryRow(context.Background(), `SELECT id FROM categories ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) createEvent(token string, start time.Time, dur time.Duration, capacity *int, status string) int64 {
	e.t.Helper()
	data := e.expect(201, "POST", "/api/v1/admin/events", token, map[string]any{
		"title":       fmt.Sprintf("Тестовое мероприятие %d", time.Now().UnixNano()),
		"category_id": e.categoryID(),
		"starts_at":   start.UTC().Format(time.RFC3339),
		"ends_at":     start.Add(dur).UTC().Format(time.RFC3339),
		"capacity":    capacity,
		"status":      status,
	})
	var ev Event
	if err := json.Unmarshal(data, &ev); err != nil {
		e.t.Fatal(err)
	}
	return ev.ID
}

func (e *env) newStudent(n int) (string, string) {
	e.t.Helper()
	email := fmt.Sprintf("student-extra-%d@test.local", n)
	e.expect(201, "POST", "/api/v1/auth/register", "", map[string]string{
		"email": email, "password": testPassword, "full_name": fmt.Sprintf("Студент Тестов %d", n), "group_name": "ТСТ-1",
	})
	return email, e.login(email)
}

func future(hours int) time.Time { return time.Now().UTC().Add(time.Duration(hours) * time.Hour) }
func intp(i int) *int            { return &i }

func TestAuthFlow(t *testing.T) {
	e := newEnv(t)

	body := e.expect(201, "POST", "/api/v1/auth/register", "", map[string]string{
		"email": "New.User@Test.local", "password": "longpassword", "full_name": "Новый Пользователь", "group_name": "ИВТ-101",
	})
	if !strings.Contains(string(body), `"role":"student"`) || strings.Contains(string(body), "password") {
		t.Fatalf("неожиданный ответ регистрации: %s", body)
	}
	e.expect(409, "POST", "/api/v1/auth/register", "", map[string]string{"email": "new.user@test.local", "password": "longpassword", "full_name": "X"})
	e.expect(400, "POST", "/api/v1/auth/register", "", map[string]string{"email": "short@test.local", "password": "123", "full_name": "X"})
	// роль нельзя выбрать при регистрации
	e.expect(201, "POST", "/api/v1/auth/register", "", map[string]string{"email": "sneaky@test.local", "password": "longpassword", "full_name": "X", "role": "admin"})
	var role string
	_ = e.s.DB.QueryRow(context.Background(), `SELECT role FROM users WHERE email = 'sneaky@test.local'`).Scan(&role)
	if role != "student" {
		t.Fatalf("роль при регистрации: %s", role)
	}

	e.expect(401, "POST", "/api/v1/auth/login", "", map[string]string{"email": "student1@calendar.local", "password": "wrong-password"})
	token := e.login("student1@calendar.local")

	e.expect(401, "GET", "/api/v1/auth/me", "", nil)
	e.expect(401, "GET", "/api/v1/auth/me", "garbage.token.value", nil)
	expired, err := e.s.Sec.CreateAccessToken(e.userID("student1@calendar.local"), "student", -time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	e.expect(401, "GET", "/api/v1/auth/me", expired, nil)

	me := e.expect(200, "GET", "/api/v1/auth/me", token, nil)
	if strings.Contains(string(me), "password") {
		t.Fatalf("в ответе /me есть пароль: %s", me)
	}
	patched := e.expect(200, "PATCH", "/api/v1/auth/me", token, map[string]string{"group_name": "ПМИ-301"})
	if !strings.Contains(string(patched), "ПМИ-301") {
		t.Fatalf("группа не изменилась: %s", patched)
	}
}

func TestRBAC(t *testing.T) {
	e := newEnv(t)
	student := e.login("student1@calendar.local")
	organizer := e.login("organizer@calendar.local")
	admin := e.login("admin@calendar.local")

	e.expect(403, "GET", "/api/v1/admin/users", student, nil)
	e.expect(403, "GET", "/api/v1/admin/users", organizer, nil)
	e.expect(403, "POST", "/api/v1/admin/events", student, map[string]any{"title": "x"})
	e.expect(403, "GET", "/api/v1/documents", student, nil)
	e.expect(403, "POST", "/api/v1/documents/generate", student, map[string]any{"kind": "memo"})
	e.expect(403, "GET", "/api/v1/calendar/day?date=2026-11-26", admin, nil)
	e.expect(200, "GET", "/api/v1/admin/users", admin, nil)

	// организатор правит только свои мероприятия
	adminEvent := e.createEvent(admin, future(48), time.Hour, nil, "published")
	e.expect(403, "PATCH", fmt.Sprintf("/api/v1/admin/events/%d", adminEvent), organizer, map[string]string{"title": "Чужое"})
	own := e.createEvent(organizer, future(72), time.Hour, nil, "draft")
	e.expect(200, "PATCH", fmt.Sprintf("/api/v1/admin/events/%d", own), organizer, map[string]string{"title": "Моё новое название"})
	e.expect(400, "PATCH", fmt.Sprintf("/api/v1/admin/events/%d", own), organizer, map[string]any{"capacity": 0})

	// админ не может снять роль admin у самого себя
	e.expect(400, "PATCH", fmt.Sprintf("/api/v1/admin/users/%d/role", e.userID("admin@calendar.local")), admin, map[string]string{"role": "student"})
	e.expect(200, "PATCH", fmt.Sprintf("/api/v1/admin/users/%d/role", e.userID("student3@calendar.local")), admin, map[string]string{"role": "organizer"})
}

func TestEventRegistration(t *testing.T) {
	e := newEnv(t)
	s1 := e.login("student1@calendar.local")
	s2 := e.login("student2@calendar.local")
	organizer := e.login("organizer@calendar.local")

	id := e.createEvent(organizer, future(24), 2*time.Hour, intp(1), "published")
	reg := fmt.Sprintf("/api/v1/events/%d/register", id)

	e.expect(201, "POST", reg, s1, nil)
	e.expect(409, "POST", reg, s1, nil) // уже записан
	e.expect(409, "POST", reg, s2, nil) // мест нет
	card := e.expect(200, "GET", fmt.Sprintf("/api/v1/events/%d", id), s1, nil)
	if !strings.Contains(string(card), `"registered_count":1`) || !strings.Contains(string(card), `"is_registered":true`) {
		t.Fatalf("карточка: %s", card)
	}
	e.expect(204, "DELETE", reg, s1, nil)
	e.expect(404, "DELETE", reg, s1, nil) // записи уже нет
	e.expect(201, "POST", reg, s2, nil)   // место освободилось
	e.expect(409, "POST", reg, s1, nil) // место снова занято
}

func TestDraftAndEndedEvents(t *testing.T) {
	e := newEnv(t)
	student := e.login("student1@calendar.local")
	admin := e.login("admin@calendar.local")

	draft := e.createEvent(admin, future(24), time.Hour, nil, "draft")
	e.expect(404, "GET", fmt.Sprintf("/api/v1/events/%d", draft), student, nil)
	e.expect(404, "POST", fmt.Sprintf("/api/v1/events/%d/register", draft), student, nil)
	e.expect(200, "GET", fmt.Sprintf("/api/v1/events/%d", draft), admin, nil)

	ended := e.createEvent(admin, future(-48), time.Hour, nil, "published")
	e.expect(400, "POST", fmt.Sprintf("/api/v1/events/%d/register", ended), student, nil)

	// список студента не содержит черновик
	list := e.expect(200, "GET", "/api/v1/events?limit=200", student, nil)
	if strings.Contains(string(list), fmt.Sprintf(`"id":%d,`, draft)) {
		t.Fatal("черновик попал в список студента")
	}
	// фильтры диапазон дат и поиск
	nov := e.expect(200, "GET", "/api/v1/events?date_from=2026-11-01&date_to=2026-11-30&q=акатон", student, nil)
	if !strings.Contains(string(nov), "Хакатон") || strings.Contains(string(nov), "Ярмарка") {
		t.Fatalf("фильтр дат/поиска: %s", nov)
	}
}

func TestRegistrationRace(t *testing.T) {
	e := newEnv(t)
	organizer := e.login("organizer@calendar.local")
	id := e.createEvent(organizer, future(24), time.Hour, intp(1), "published")

	const n = 8
	tokens := make([]string, n)
	for i := 0; i < n; i++ {
		_, tokens[i] = e.newStudent(i)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(token string) {
			defer wg.Done()
			code, _ := e.do("POST", fmt.Sprintf("/api/v1/events/%d/register", id), token, nil)
			mu.Lock()
			codes[code]++
			mu.Unlock()
		}(tokens[i])
	}
	wg.Wait()
	if codes[201] != 1 || codes[409] != n-1 {
		t.Fatalf("гонка за последнее место: %v (ожидалось один 201 и %d × 409)", codes, n-1)
	}
}

func TestAttendance(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin@calendar.local")
	// мероприятие уже началось, но не закончилось
	start := future(-1)
	id := e.createEvent(admin, start, 3*time.Hour, nil, "published")
	s1 := e.login("student1@calendar.local")
	e.expect(201, "POST", fmt.Sprintf("/api/v1/events/%d/register", id), s1, nil)

	path := fmt.Sprintf("/api/v1/admin/events/%d/attendance", id)
	u1 := e.userID("student1@calendar.local")
	u2 := e.userID("student2@calendar.local")
	e.expect(400, "PUT", path, admin, map[string]any{"items": []map[string]any{{"user_id": u2, "attended": true}}}) // не записан
	out := e.expect(200, "PUT", path, admin, map[string]any{"items": []map[string]any{{"user_id": u1, "attended": true}}})
	if !strings.Contains(string(out), `"updated":1`) {
		t.Fatalf("attendance: %s", out)
	}
	// отметка до начала мероприятия запрещена
	later := e.createEvent(admin, future(24), time.Hour, nil, "published")
	e.expect(400, "PUT", fmt.Sprintf("/api/v1/admin/events/%d/attendance", later), admin, map[string]any{"items": []map[string]any{{"user_id": u1, "attended": true}}})

	// удаление мероприятия с записями превращается в отмену
	e.expect(204, "DELETE", fmt.Sprintf("/api/v1/admin/events/%d", id), admin, nil)
	card := e.expect(200, "GET", fmt.Sprintf("/api/v1/events/%d", id), admin, nil)
	if !strings.Contains(string(card), `"status":"cancelled"`) {
		t.Fatalf("ожидалась отмена: %s", card)
	}
}

func TestCalendar(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin@calendar.local")
	s1 := e.login("student1@calendar.local")
	s2 := e.login("student2@calendar.local")

	d := time.Now().UTC().AddDate(0, 0, 2)
	day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	for _, h := range []int{8, 10, 12} {
		id := e.createEvent(admin, day.Add(time.Duration(h)*time.Hour), time.Hour, nil, "published")
		e.expect(201, "POST", fmt.Sprintf("/api/v1/events/%d/register", id), s1, nil)
	}
	planBody := e.expect(201, "POST", "/api/v1/calendar/plans", s1, map[string]any{
		"title": "Библиотека", "starts_at": day.Add(14 * time.Hour).Format(time.RFC3339), "ends_at": day.Add(15 * time.Hour).Format(time.RFC3339),
	})
	var plan Plan
	_ = json.Unmarshal(planBody, &plan)
	e.expect(400, "POST", "/api/v1/calendar/plans", s1, map[string]any{
		"title": "Плохой", "starts_at": day.Add(15 * time.Hour).Format(time.RFC3339), "ends_at": day.Add(14 * time.Hour).Format(time.RFC3339),
	})

	var month struct {
		Days []struct {
			Date        string `json:"date"`
			EventsCount int    `json:"events_count"`
			PlansCount  int    `json:"plans_count"`
			Level       string `json:"level"`
		} `json:"days"`
	}
	raw := e.expect(200, "GET", fmt.Sprintf("/api/v1/calendar/month?year=%d&month=%d", day.Year(), int(day.Month())), s1, nil)
	if err := json.Unmarshal(raw, &month); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range month.Days {
		if x.Date == day.Format("2006-01-02") {
			found = true
			if x.EventsCount != 3 || x.PlansCount != 1 || x.Level != "orange" {
				t.Fatalf("день %s: %+v", x.Date, x)
			}
		}
	}
	if !found {
		t.Fatal("день не найден в месяце")
	}
	nov := e.expect(200, "GET", "/api/v1/calendar/month?year=2026&month=11", s1, nil)
	var novMonth struct {
		Days []json.RawMessage `json:"days"`
	}
	_ = json.Unmarshal(nov, &novMonth)
	if len(novMonth.Days) != 30 {
		t.Fatalf("в ноябре %d дней в ответе", len(novMonth.Days))
	}
	e.expect(400, "GET", "/api/v1/calendar/month?year=2026&month=13", s1, nil)

	dayResp := e.expect(200, "GET", "/api/v1/calendar/day?date="+day.Format("2006-01-02"), s1, nil)
	if strings.Count(string(dayResp), `"type":"event"`) != 3 || strings.Count(string(dayResp), `"type":"plan"`) != 1 {
		t.Fatalf("day: %s", dayResp)
	}
	week := e.expect(200, "GET", "/api/v1/calendar/week?date="+day.Format("2006-01-02"), s1, nil)
	var wk struct {
		Days []json.RawMessage `json:"days"`
	}
	_ = json.Unmarshal(week, &wk)
	if len(wk.Days) != 7 {
		t.Fatalf("в неделе %d дней", len(wk.Days))
	}

	// чужой календарь пуст, чужой план недоступен
	other := e.expect(200, "GET", "/api/v1/calendar/day?date="+day.Format("2006-01-02"), s2, nil)
	if strings.Contains(string(other), `"type"`) {
		t.Fatalf("у второго студента не должно быть занятий: %s", other)
	}
	e.expect(404, "PATCH", fmt.Sprintf("/api/v1/calendar/plans/%d", plan.ID), s2, map[string]string{"title": "взлом"})
	e.expect(404, "DELETE", fmt.Sprintf("/api/v1/calendar/plans/%d", plan.ID), s2, nil)

	ics := string(e.expect(200, "GET", "/api/v1/calendar/export.ics?date_from="+day.Format("2006-01-02")+"&date_to="+day.Format("2006-01-02"), s1, nil))
	if !strings.HasPrefix(ics, "BEGIN:VCALENDAR\r\n") || strings.Count(ics, "BEGIN:VEVENT") != 4 {
		t.Fatalf("ics: %s", ics)
	}
	e.expect(204, "DELETE", fmt.Sprintf("/api/v1/calendar/plans/%d", plan.ID), s1, nil)
}

func TestDocumentAccess(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	s1 := e.login("student1@calendar.local")
	s2 := e.login("student2@calendar.local")
	admin := e.login("admin@calendar.local")
	uid := e.userID("student1@calendar.local")

	// документ создаём напрямую, без LibreOffice
	pdfPath, err := e.s.Store.SaveFile([]byte("%PDF-test"), "documents", storage.NewFilename(".pdf"))
	if err != nil {
		t.Fatal(err)
	}
	docxPath, err := e.s.Store.SaveFile([]byte("docx-test"), "documents", storage.NewFilename(".docx"))
	if err != nil {
		t.Fatal(err)
	}
	var docID int64
	if err := e.s.DB.QueryRow(ctx,
		`INSERT INTO documents (kind, user_id, docx_path, pdf_path, created_by) VALUES ('memo', $1, $2, $3, $1) RETURNING id`,
		uid, docxPath, pdfPath).Scan(&docID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/documents/%d/download", docID)

	if got := string(e.expect(200, "GET", path, s1, nil)); got != "%PDF-test" {
		t.Fatalf("pdf: %q", got)
	}
	if got := string(e.expect(200, "GET", path+"?format=docx", s1, nil)); got != "docx-test" {
		t.Fatalf("docx: %q", got)
	}
	e.expect(400, "GET", path+"?format=exe", s1, nil)
	e.expect(404, "GET", path, s2, nil) // чужой документ
	e.expect(200, "GET", path, admin, nil)
	e.expect(401, "GET", path, "", nil)
	e.expect(403, "DELETE", fmt.Sprintf("/api/v1/documents/%d", docID), s1, nil)

	mine := e.expect(200, "GET", "/api/v1/documents/my", s1, nil)
	if !strings.Contains(string(mine), fmt.Sprintf(`"id":%d`, docID)) {
		t.Fatalf("my: %s", mine)
	}
	e.expect(204, "DELETE", fmt.Sprintf("/api/v1/documents/%d", docID), admin, nil)
	if _, err := e.s.Store.ReadFile(pdfPath); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("файл должен быть удалён: %v", err)
	}
}

func TestDocumentGenerationEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("soffice"); err != nil {
		t.Skip("LibreOffice (soffice) не найден")
	}
	e := newEnv(t)
	admin := e.login("admin@calendar.local")
	s1 := e.login("student1@calendar.local")
	id := e.createEvent(admin, future(24), time.Hour, nil, "published")
	uid := e.userID("student1@calendar.local")

	e.expect(400, "POST", "/api/v1/documents/generate", admin, map[string]any{"kind": "exemption", "user_id": uid, "event_id": id})
	e.expect(201, "POST", fmt.Sprintf("/api/v1/events/%d/register", id), s1, nil)
	e.expect(400, "POST", "/api/v1/documents/generate", admin, map[string]any{"kind": "exemption", "event_id": id}) // нет user_id
	body := e.expect(201, "POST", "/api/v1/documents/generate", admin, map[string]any{"kind": "exemption", "user_id": uid, "event_id": id})
	var doc Document
	_ = json.Unmarshal(body, &doc)
	pdf := e.expect(200, "GET", fmt.Sprintf("/api/v1/documents/%d/download?format=pdf", doc.ID), s1, nil)
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatal("скачанный файл не PDF")
	}
	e.expect(201, "POST", "/api/v1/documents/generate", admin, map[string]any{
		"kind": "memo", "extra": map[string]string{"subject": "Тема", "body": "Текст записки"},
	})
	e.expect(400, "POST", "/api/v1/documents/generate", admin, map[string]any{"kind": "memo"}) // нет темы и текста
	bulk := e.expect(201, "POST", "/api/v1/documents/generate-bulk", admin, map[string]any{"kind": "thanks", "event_id": id})
	if !strings.Contains(string(bulk), `"created":1`) {
		t.Fatalf("bulk: %s", bulk)
	}
}

func TestReferences(t *testing.T) {
	e := newEnv(t)
	admin := e.login("admin@calendar.local")
	student := e.login("student1@calendar.local")

	cats := e.expect(200, "GET", "/api/v1/references/categories", student, nil)
	if !strings.Contains(string(cats), "Наука") {
		t.Fatalf("категории: %s", cats)
	}
	e.expect(403, "POST", "/api/v1/references/categories", student, map[string]string{"name": "Новая"})
	e.expect(409, "POST", "/api/v1/references/categories", admin, map[string]string{"name": "Наука"})
	created := e.expect(201, "POST", "/api/v1/references/categories", admin, map[string]string{"name": "Новая категория"})
	var c Category
	_ = json.Unmarshal(created, &c)
	e.expect(200, "PATCH", fmt.Sprintf("/api/v1/references/categories/%d", c.ID), admin, map[string]string{"name": "Переименованная"})
	e.expect(204, "DELETE", fmt.Sprintf("/api/v1/references/categories/%d", c.ID), admin, nil)
	e.expect(409, "DELETE", fmt.Sprintf("/api/v1/references/categories/%d", e.categoryID()), admin, nil) // используется
	e.expect(404, "DELETE", fmt.Sprintf("/api/v1/references/categories/%d", c.ID), admin, nil)

	groups := e.expect(200, "GET", "/api/v1/references/groups", student, nil)
	if !strings.Contains(string(groups), "ИВТ-101") {
		t.Fatalf("группы: %s", groups)
	}
	kinds := e.expect(200, "GET", "/api/v1/references/document-kinds", student, nil)
	if strings.Count(string(kinds), `"kind"`) != 3 {
		t.Fatalf("типы документов: %s", kinds)
	}
}

func TestHealthAndErrors(t *testing.T) {
	e := newEnv(t)
	e.expect(200, "GET", "/health", "", nil)
	body := e.expect(404, "GET", "/api/v1/nope", "", nil)
	if !strings.Contains(string(body), `"detail"`) {
		t.Fatalf("404 должен быть в формате detail: %s", body)
	}
	bad := e.expect(400, "POST", "/api/v1/auth/login", "", nil) // пустое тело
	if !strings.Contains(string(bad), `"detail"`) {
		t.Fatalf("400 должен быть в формате detail: %s", bad)
	}
}
