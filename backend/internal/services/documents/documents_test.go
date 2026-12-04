package documents

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const tplDir = "../../../templates"

func exemptionData() map[string]string {
	return map[string]string{
		"student_name": "Иванова Анна Сергеевна", "group_name": "ИВТ-101", "event_title": "Наука & «Техника»",
		"event_date": "26 ноября 2026 г.", "event_place": "ауд. 101", "date_from": "26 ноября 2026 г.",
		"date_to": "26 ноября 2026 г.", "issue_date": "2 декабря 2026 г.", "signer_name": "Иванов И.И.",
	}
}

func documentXML(t *testing.T, docx []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			defer rc.Close()
			b, _ := io.ReadAll(rc)
			return string(b)
		}
	}
	t.Fatal("в docx нет word/document.xml")
	return ""
}

func TestFormatRuDate(t *testing.T) {
	if got := FormatRuDate(time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)); got != "26 ноября 2026 г." {
		t.Fatalf("получено %q", got)
	}
	if got := FormatRuDate(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)); got != "1 марта 2026 г." {
		t.Fatalf("получено %q", got)
	}
}

func TestCheckContext(t *testing.T) {
	if err := CheckContext("unknown", nil); !errors.Is(err, ErrUnknownKind) {
		t.Fatalf("ожидался ErrUnknownKind: %v", err)
	}
	err := CheckContext("exemption", map[string]string{"student_name": "x"})
	var mk *MissingKeysError
	if !errors.As(err, &mk) || len(mk.Keys) != 8 {
		t.Fatalf("ожидался MissingKeysError с 8 ключами: %v", err)
	}
	if err := CheckContext("exemption", exemptionData()); err != nil {
		t.Fatal(err)
	}
}

func TestRenderDocx(t *testing.T) {
	svc := New(tplDir, "")
	out, err := svc.RenderDocx("exemption", exemptionData())
	if err != nil {
		t.Fatal(err)
	}
	xml := documentXML(t, out)
	if strings.Contains(xml, "{{") {
		t.Error("в документе остались теги")
	}
	for _, want := range []string{"Иванова Анна Сергеевна", "ИВТ-101", "Наука &amp; «Техника»"} {
		if !strings.Contains(xml, want) {
			t.Errorf("в документе нет %q", want)
		}
	}
	if _, err := svc.RenderDocx("exemption", map[string]string{}); err == nil {
		t.Error("без обязательных ключей должна быть ошибка")
	}
}

func TestSubstituteSplitTag(t *testing.T) {
	xml := `<w:p><w:r><w:t>Привет, {{ na</w:t></w:r><w:r><w:t xml:space="preserve">me }} и {{x}}!</w:t></w:r></w:p>`
	got := substituteXML(xml, map[string]string{"name": "Мир & Ко", "x": "строка1\nстрока2"})
	if strings.Contains(got, "{{") || !strings.Contains(got, "Привет, Мир &amp; Ко и строка1") || !strings.Contains(got, "<w:br/>") {
		t.Fatalf("неверная подстановка: %s", got)
	}
}

func TestConvertToPDF(t *testing.T) {
	if _, err := exec.LookPath("soffice"); err != nil {
		t.Skip("LibreOffice (soffice) не найден")
	}
	svc := New(tplDir, "")
	_, pdf, err := svc.Generate("exemption", exemptionData())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatal("результат не PDF")
	}
}
