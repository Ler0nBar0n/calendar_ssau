package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"calendar-backend/internal/config"
	"calendar-backend/internal/security"
)

type seedUser struct{ Email, Name, Role, Group string }

type seedEvent struct {
	Title, Desc, Loc, Cat string
	Day, Hour, Hours      int
	Capacity              *int
	Status                string
}

func intPtr(i int) *int { return &i }

func Seed(ctx context.Context, pool *pgxpool.Pool, cfg config.Config) error {
	hash, err := security.HashPassword(cfg.SeedAdminPassword)
	if err != nil {
		return err
	}

	users := []seedUser{
		{"admin@calendar.local", "Администратор Системы", "admin", ""},
		{"organizer@calendar.local", "Организатор Олег Петрович", "organizer", ""},
		{"student1@calendar.local", "Иванова Анна Сергеевна", "student", "ИВТ-101"},
		{"student2@calendar.local", "Петров Пётр Игоревич", "student", "ИВТ-101"},
		{"student3@calendar.local", "Сидорова Мария Алексеевна", "student", "ПМИ-201"},
	}
	for _, u := range users {
		_, err := pool.Exec(ctx, `INSERT INTO users (email, password_hash, full_name, role, group_name)
			VALUES ($1::text, $2::text, $3::text, $4::text, $5::text)
			ON CONFLICT (email) DO NOTHING`, u.Email, hash, u.Name, u.Role, u.Group)
		if err != nil {
			return fmt.Errorf("seed users: %w", err)
		}
	}

	for _, name := range []string{"Наука", "Волонтёрство", "Культура", "Спорт", "Карьера"} {
		if _, err := pool.Exec(ctx, `INSERT INTO categories (name) VALUES ($1::text) ON CONFLICT (name) DO NOTHING`, name); err != nil {
			return fmt.Errorf("seed categories: %w", err)
		}
	}

	events := []seedEvent{
		{"Научная конференция студентов", "Доклады студентов и аспирантов.", "Главный корпус, ауд. 101", "Наука", 3, 10, 3, intPtr(100), "published"},
		{"Волонтёрская акция «Чистый берег»", "Уборка набережной.", "Набережная, у входа", "Волонтёрство", 5, 11, 4, intPtr(50), "published"},
		{"Хакатон «Код кампуса»", "Командная разработка за один день.", "IT-парк, 2 этаж", "Карьера", 9, 9, 8, intPtr(40), "published"},
		{"Концерт ко Дню студента", "Выступления студенческих коллективов.", "Актовый зал", "Культура", 12, 18, 2, nil, "published"},
		{"Турнир по волейболу", "Командный турнир между факультетами.", "Спорткомплекс", "Спорт", 14, 12, 5, intPtr(24), "published"},
		{"Ярмарка вакансий", "Работодатели и стажировки.", "Холл главного корпуса", "Карьера", 17, 10, 6, nil, "published"},
		{"Лекция «ИИ в науке»", "Открытая лекция, мест мало.", "Ауд. 305", "Наука", 19, 15, 2, intPtr(1), "published"},
		{"Фестиваль студенческих клубов", "Знакомство с клубами и кружками.", "Площадь перед корпусом", "Культура", 23, 13, 4, intPtr(200), "published"},
		{"Мастер-класс по публичным выступлениям", "Практикум по ораторскому мастерству.", "Ауд. 210", "Карьера", 26, 16, 2, intPtr(30), "published"},
		{"Закрытая встреча организаторов", "Черновик: планирование на декабрь.", "Переговорная 1", "Культура", 30, 17, 1, intPtr(15), "draft"},
	}
	for _, e := range events {
		start := time.Date(2026, time.November, e.Day, e.Hour, 0, 0, 0, time.UTC)
		end := start.Add(time.Duration(e.Hours) * time.Hour)
		_, err := pool.Exec(ctx, `INSERT INTO events (title, description, location, category_id, starts_at, ends_at, capacity, status, created_by)
			SELECT $1::text, $2::text, $3::text,
			       (SELECT id FROM categories WHERE name = $4::text),
			       $5::timestamptz, $6::timestamptz, $7::int, $8::text,
			       (SELECT id FROM users WHERE email = 'organizer@calendar.local')
			WHERE NOT EXISTS (SELECT 1 FROM events WHERE title = $1::text AND starts_at = $5::timestamptz)`,
			e.Title, e.Desc, e.Loc, e.Cat, start, end, e.Capacity, e.Status)
		if err != nil {
			return fmt.Errorf("seed events: %w", err)
		}
	}

	t := true
	f := false
	regs := []struct {
		Email, Title string
		Attended     *bool
	}{
		{"student1@calendar.local", "Научная конференция студентов", &t},
		{"student1@calendar.local", "Волонтёрская акция «Чистый берег»", &t},
		{"student1@calendar.local", "Концерт ко Дню студента", nil},
		{"student2@calendar.local", "Научная конференция студентов", &t},
		{"student2@calendar.local", "Хакатон «Код кампуса»", &f},
		{"student3@calendar.local", "Научная конференция студентов", nil},
		{"student3@calendar.local", "Лекция «ИИ в науке»", nil},
	}
	for _, r := range regs {
		_, err := pool.Exec(ctx, `INSERT INTO registrations (event_id, user_id, status, attended)
			SELECT e.id, u.id, 'registered', $3::boolean
			FROM events e, users u
			WHERE e.title = $1::text AND u.email = $2::text
			ON CONFLICT (event_id, user_id) DO NOTHING`, r.Title, r.Email, r.Attended)
		if err != nil {
			return fmt.Errorf("seed registrations: %w", err)
		}
	}

	for _, kind := range []string{"exemption", "thanks", "memo"} {
		_, err := pool.Exec(ctx, `INSERT INTO document_templates (kind, file_path, is_active)
			SELECT $1::text, $2::text, true
			WHERE NOT EXISTS (SELECT 1 FROM document_templates WHERE kind = $1::text)`, kind, kind+".docx")
		if err != nil {
			return fmt.Errorf("seed templates: %w", err)
		}
	}
	return nil
}
