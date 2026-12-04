package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"calendar-backend/internal/config"
	"calendar-backend/internal/services/documents"
)

func main() {
	cfg := config.Load()
	svc := documents.New(cfg.TemplatesDir, cfg.SofficePath)
	outDir := "docgen_out"
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	now := documents.FormatRuDate(time.Now())
	event := documents.FormatRuDate(time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC))

	samples := []struct {
		Kind string
		Data map[string]string
	}{
		{"exemption", map[string]string{
			"student_name": "Иванова Анна Сергеевна", "group_name": "ИВТ-101",
			"event_title": "Научная конференция студентов", "event_date": event,
			"event_place": "Главный корпус, ауд. 101", "date_from": event, "date_to": event,
			"issue_date": now, "signer_name": cfg.SignerName,
		}},
		{"thanks", map[string]string{
			"student_name": "Петров Пётр Игоревич", "event_title": "Хакатон «Код кампуса»",
			"event_date": event, "role": "участник", "issue_date": now, "signer_name": cfg.SignerName,
		}},
		{"memo", map[string]string{
			"author_name": "Организатор Олег Петрович", "recipient_name": "Проректору по воспитательной работе",
			"subject": "О проведении мероприятия", "body": "Прошу разрешить проведение мероприятия.\nСписок участников прилагается.",
			"issue_date": now,
		}},
	}
	for _, s := range samples {
		docx, pdf, err := svc.Generate(s.Kind, s.Data)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", s.Kind, err)
			os.Exit(1)
		}
		for ext, data := range map[string][]byte{".docx": docx, ".pdf": pdf} {
			p := filepath.Join(outDir, s.Kind+ext)
			if err := os.WriteFile(p, data, 0o644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println("создан", p)
		}
	}
}
