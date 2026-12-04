package ics

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type Event struct {
	ID          int64
	Title       string
	Description string
	Location    string
	StartsAt    time.Time
	EndsAt      time.Time
}

type Plan struct {
	ID       int64
	Title    string
	Note     string
	StartsAt time.Time
	EndsAt   time.Time
}

const defaultName = "Календарь мероприятий"

func Build(events []Event, plans []Plan, calendarName string) []byte {
	if calendarName == "" {
		calendarName = defaultName
	}
	stamp := formatTime(time.Now())

	var lines []string
	lines = append(lines,
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Student events calendar//RU",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"X-WR-CALNAME:"+escapeText(calendarName),
	)
	for _, e := range events {
		lines = append(lines, vevent(fmt.Sprintf("event-%d@calendar.local", e.ID), stamp, e.StartsAt, e.EndsAt, e.Title, e.Location, e.Description)...)
	}
	for _, p := range plans {
		lines = append(lines, vevent(fmt.Sprintf("plan-%d@calendar.local", p.ID), stamp, p.StartsAt, p.EndsAt, p.Title, "", p.Note)...)
	}
	lines = append(lines, "END:VCALENDAR")

	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(fold(l))
		sb.WriteString("\r\n")
	}
	return []byte(sb.String())
}

func vevent(uid, stamp string, start, end time.Time, summary, location, description string) []string {
	out := []string{
		"BEGIN:VEVENT",
		"UID:" + uid,
		"DTSTAMP:" + stamp,
		"DTSTART:" + formatTime(start),
		"DTEND:" + formatTime(end),
		"SUMMARY:" + escapeText(summary),
	}
	if location != "" {
		out = append(out, "LOCATION:"+escapeText(location))
	}
	if description != "" {
		out = append(out, "DESCRIPTION:"+escapeText(description))
	}
	return append(out, "END:VEVENT")
}

func formatTime(t time.Time) string {
	return t.UTC().Format("20060102T150405Z")
}

func escapeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, ";", `\;`)
	s = strings.ReplaceAll(s, ",", `\,`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}

func fold(line string) string {
	const limit = 75
	if len(line) <= limit {
		return line
	}
	var sb strings.Builder
	cur := 0
	for _, r := range line {
		n := utf8.RuneLen(r)
		if n < 0 {
			n = 3
		}
		if cur+n > limit {
			sb.WriteString("\r\n ")
			cur = 1
		}
		sb.WriteRune(r)
		cur += n
	}
	return sb.String()
}
