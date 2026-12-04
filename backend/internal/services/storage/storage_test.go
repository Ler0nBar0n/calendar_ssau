package storage

import (
	"errors"
	"regexp"
	"testing"
)

func TestStorage(t *testing.T) {
	s := New(t.TempDir())

	name := NewFilename(".pdf")
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\.pdf$`).MatchString(name) {
		t.Fatalf("плохое имя: %s", name)
	}
	rel, err := s.SaveFile([]byte("data"), "documents", name)
	if err != nil || rel != "documents/"+name {
		t.Fatalf("SaveFile: %q, %v", rel, err)
	}
	got, err := s.ReadFile(rel)
	if err != nil || string(got) != "data" {
		t.Fatalf("ReadFile: %q, %v", got, err)
	}

	for _, bad := range [][2]string{{"documents", "../evil.pdf"}, {"..", "a.pdf"}, {"documents", "a/b.pdf"}, {"documents", ".hidden"}, {"a/b", "c.pdf"}} {
		if _, err := s.SaveFile([]byte("x"), bad[0], bad[1]); err == nil {
			t.Errorf("SaveFile(%q, %q) должен вернуть ошибку", bad[0], bad[1])
		}
	}
	if _, err := s.ReadFile("../../etc/passwd"); err == nil {
		t.Error("выход за пределы хранилища должен быть запрещён")
	}
	if _, err := s.ReadFile("documents/missing.pdf"); !errors.Is(err, ErrNotFound) {
		t.Errorf("ожидался ErrNotFound, получено %v", err)
	}
	if err := s.DeleteFile(rel); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFile(rel); err != nil {
		t.Fatalf("повторное удаление не должно падать: %v", err)
	}
}
