package ics

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestBuild(t *testing.T) {
	title := strings.Repeat("Очень длинное название мероприятия ", 5)
	out := string(Build(
		[]Event{{ID: 1, Title: title, Location: "Ауд. 1; корпус, 2", Description: "Строка1\nСтрока2",
			StartsAt: time.Date(2026, 11, 26, 8, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 11, 26, 9, 30, 0, 0, time.UTC)}},
		[]Plan{{ID: 7, Title: "Библиотека", StartsAt: time.Date(2026, 11, 26, 14, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 11, 26, 15, 0, 0, 0, time.UTC)}},
		""))

	if !utf8.ValidString(out) {
		t.Fatal("результат не UTF-8")
	}
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n", "VERSION:2.0\r\n", "UID:event-1@calendar.local", "UID:plan-7@calendar.local",
		"DTSTART:20261126T080000Z", "DTEND:20261126T093000Z", `LOCATION:Ауд. 1\; корпус\, 2`, `DESCRIPTION:Строка1\nСтрока2`,
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("нет %q в:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(out, "\r\n") {
		if len(line) > 75 {
			t.Errorf("строка длиннее 75 байт (%d): %q", len(line), line)
		}
	}
	unfolded := strings.ReplaceAll(out, "\r\n ", "")
	if !strings.Contains(unfolded, "SUMMARY:"+title) {
		t.Error("после разворачивания SUMMARY не совпадает с исходным")
	}
}
