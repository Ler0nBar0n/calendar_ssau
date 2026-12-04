package documents

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type KindInfo struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
}

var Kinds = []KindInfo{
	{"exemption", "Освобождение от учёбы"},
	{"thanks", "Благодарственное письмо"},
	{"memo", "Служебная записка"},
}

var requiredKeys = map[string][]string{
	"exemption": {"student_name", "group_name", "event_title", "event_date", "event_place", "date_from", "date_to", "issue_date", "signer_name"},
	"thanks":    {"student_name", "event_title", "event_date", "role", "issue_date", "signer_name"},
	"memo":      {"author_name", "recipient_name", "subject", "body", "issue_date"},
}

var ErrUnknownKind = errors.New("неизвестный тип документа")

type MissingKeysError struct {
	Kind string
	Keys []string
}

func (e *MissingKeysError) Error() string {
	return fmt.Sprintf("для документа %q не хватает полей: %s", e.Kind, strings.Join(e.Keys, ", "))
}

func ValidKind(kind string) bool {
	_, ok := requiredKeys[kind]
	return ok
}

func CheckContext(kind string, data map[string]string) error {
	req, ok := requiredKeys[kind]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownKind, kind)
	}
	var missing []string
	for _, k := range req {
		if _, ok := data[k]; !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return &MissingKeysError{Kind: kind, Keys: missing}
	}
	return nil
}

var ruMonths = [...]string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}

func FormatRuDate(t time.Time) string {
	t = t.UTC()
	return fmt.Sprintf("%d %s %d г.", t.Day(), ruMonths[t.Month()-1], t.Year())
}

type Service struct {
	TemplatesDir string
	SofficePath  string
	Timeout      time.Duration
}

func New(templatesDir, sofficePath string) *Service {
	if sofficePath == "" {
		sofficePath = "soffice"
	}
	return &Service{TemplatesDir: templatesDir, SofficePath: sofficePath, Timeout: 60 * time.Second}
}

func (s *Service) TemplatePath(kind string) string {
	return filepath.Join(s.TemplatesDir, kind+".docx")
}

func (s *Service) RenderDocx(kind string, data map[string]string) ([]byte, error) {
	if err := CheckContext(kind, data); err != nil {
		return nil, err
	}
	return s.RenderDocxFile(s.TemplatePath(kind), kind, data)
}

func (s *Service) RenderDocxFile(path, kind string, data map[string]string) ([]byte, error) {
	if err := CheckContext(kind, data); err != nil {
		return nil, err
	}
	tpl, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("шаблон недоступен: %w", err)
	}
	return fillDocx(tpl, data)
}

func (s *Service) Generate(kind string, data map[string]string) ([]byte, []byte, error) {
	return s.GenerateFile(s.TemplatePath(kind), kind, data)
}

func (s *Service) GenerateFile(path, kind string, data map[string]string) ([]byte, []byte, error) {
	docx, err := s.RenderDocxFile(path, kind, data)
	if err != nil {
		return nil, nil, err
	}
	pdf, err := s.ConvertToPDF(docx)
	if err != nil {
		return nil, nil, err
	}
	return docx, pdf, nil
}

func (s *Service) ConvertToPDF(docx []byte) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "docx2pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	in := filepath.Join(tmp, "document.docx")
	if err := os.WriteFile(in, docx, 0o600); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.SofficePath,
		"--headless", "--norestore", "--nolockcheck",
		"-env:UserInstallation="+fileURL(filepath.Join(tmp, "profile")),
		"--convert-to", "pdf", "--outdir", tmp, in)
	cmd.Env = append(os.Environ(), "HOME="+tmp)
	cmd.WaitDelay = 5 * time.Second
	output, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("конвертация в PDF: превышено время ожидания %s", s.Timeout)
		}
		return nil, fmt.Errorf("конвертация в PDF не удалась: %w (%s)", err, strings.TrimSpace(string(output)))
	}
	pdf, err := os.ReadFile(filepath.Join(tmp, "document.pdf"))
	if err != nil {
		return nil, fmt.Errorf("конвертация в PDF: результат не найден: %w", err)
	}
	return pdf, nil
}

func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p
}

var (
	paraRe = regexp.MustCompile(`(?s)<w:p[ >].*?</w:p>`)
	runRe  = regexp.MustCompile(`(?s)<w:t(?: [^>/]*)?>(.*?)</w:t>`)
	tagRe  = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)
)

func fillDocx(tpl []byte, data map[string]string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(tpl), int64(len(tpl)))
	if err != nil {
		return nil, fmt.Errorf("шаблон не является .docx: %w", err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		if isTextPart(f.Name) {
			body = []byte(substituteXML(string(body), data))
		}
		method := zip.Deflate
		if strings.HasSuffix(f.Name, "/") {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: method, Modified: f.Modified})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(body); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func isTextPart(name string) bool {
	if name == "word/document.xml" {
		return true
	}
	return (strings.HasPrefix(name, "word/header") || strings.HasPrefix(name, "word/footer")) && strings.HasSuffix(name, ".xml")
}

func substituteXML(xml string, data map[string]string) string {
	return paraRe.ReplaceAllStringFunc(xml, func(p string) string {
		runs := runRe.FindAllStringSubmatch(p, -1)
		if len(runs) == 0 {
			return p
		}
		var sb strings.Builder
		for _, m := range runs {
			sb.WriteString(html.UnescapeString(m[1]))
		}
		text := sb.String()
		if !strings.Contains(text, "{{") {
			return p
		}
		text = tagRe.ReplaceAllStringFunc(text, func(tag string) string {
			return data[tagRe.FindStringSubmatch(tag)[1]]
		})
		escaped := escapeXML(text)
		escaped = strings.ReplaceAll(escaped, "\r\n", "\n")
		escaped = strings.ReplaceAll(escaped, "\n", `</w:t><w:br/><w:t xml:space="preserve">`)

		first := true
		return runRe.ReplaceAllStringFunc(p, func(string) string {
			if first {
				first = false
				return `<w:t xml:space="preserve">` + escaped + `</w:t>`
			}
			return `<w:t></w:t>`
		})
	})
}

func escapeXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
