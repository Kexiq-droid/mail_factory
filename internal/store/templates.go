package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

type Template struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Subject        string   `json:"subject"`
	BodyHTML       string   `json:"body_html"`
	BodyText       string   `json:"body_text"`
	Format         string   `json:"format"`
	IsFavorite     bool     `json:"is_favorite"`
	CurrentVersion int      `json:"current_version"`
	Variables      []string `json:"variables"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
}

type TemplateVersion struct {
	ID         int64  `json:"id"`
	TemplateID int64  `json:"template_id"`
	Version    int    `json:"version"`
	Subject    string `json:"subject"`
	BodyHTML   string `json:"body_html"`
	BodyText   string `json:"body_text"`
	Format     string `json:"format"`
	CreatedAt  string `json:"created_at"`
}

type TemplateInput struct {
	Name       string `json:"name"`
	Category   string `json:"category"`
	Subject    string `json:"subject"`
	BodyHTML   string `json:"body_html"`
	BodyText   string `json:"body_text"`
	Format     string `json:"format"`
	IsFavorite bool   `json:"is_favorite"`
}

var variableRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.-]+)(?:\s*\|\s*([^}]*))?\s*\}\}`)

func sanitizeEmailHTML(raw string) string {
	p := bluemonday.NewPolicy()
	p.AllowStandardURLs()
	p.AllowAttrs("href", "title").OnElements("a")
	p.AllowURLSchemes("http", "https", "mailto", "tel")
	p.AllowAttrs("src", "alt", "width", "height").OnElements("img")
	p.AllowAttrs("colspan", "rowspan").OnElements("td", "th")
	p.AllowAttrs("border", "cellpadding", "cellspacing", "width").OnElements("table")
	p.AllowElements("p", "br", "strong", "b", "em", "i", "u", "s", "ul", "ol", "li", "h1", "h2", "h3", "h4",
		"table", "thead", "tbody", "tfoot", "tr", "td", "th", "blockquote", "div", "span", "hr", "pre", "code", "a", "img")
	return strings.TrimSpace(p.Sanitize(raw))
}

func SanitizeEmailHTML(raw string) string { return sanitizeEmailHTML(raw) }

func templateVariables(subject, htmlBody, text string) []string {
	seen := map[string]bool{}
	for _, src := range []string{subject, htmlBody, text} {
		for _, m := range variableRe.FindAllStringSubmatch(src, -1) {
			seen[m[1]] = true
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Store) Templates(ctx context.Context) ([]Template, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name,COALESCE(category,''),subject,body_html,body_text,format,
		is_favorite,current_version,created_at,updated_at FROM templates ORDER BY is_favorite DESC, updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Template, 0)
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func scanTemplate(scanner interface{ Scan(...any) error }) (Template, error) {
	var t Template
	err := scanner.Scan(&t.ID, &t.Name, &t.Category, &t.Subject, &t.BodyHTML, &t.BodyText, &t.Format,
		&t.IsFavorite, &t.CurrentVersion, &t.CreatedAt, &t.UpdatedAt)
	t.Variables = templateVariables(t.Subject, t.BodyHTML, t.BodyText)
	return t, err
}

func (s *Store) Template(ctx context.Context, id int64) (*Template, error) {
	t, err := scanTemplate(s.DB.QueryRowContext(ctx, `SELECT id,name,COALESCE(category,''),subject,body_html,body_text,format,
		is_favorite,current_version,created_at,updated_at FROM templates WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) CreateTemplate(ctx context.Context, in TemplateInput) (*Template, error) {
	name := CleanString(in.Name, 160)
	if name == "" {
		return nil, fmt.Errorf("%w: template name is required", ErrInvalid)
	}
	if in.Format == "" {
		in.Format = "html"
	}
	if in.Format != "text" && in.Format != "html" && in.Format != "multipart" {
		return nil, fmt.Errorf("%w: invalid template format", ErrInvalid)
	}
	bodyHTML := sanitizeEmailHTML(in.BodyHTML)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO templates(name,category,subject,body_html,body_text,format,is_favorite,current_version)
		VALUES(?,?,?,?,?,?,?,1)`, name, CleanString(in.Category, 80), CleanString(in.Subject, 500), bodyHTML,
		in.BodyText, in.Format, in.IsFavorite)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `INSERT INTO template_versions(template_id,version,subject,body_html,body_text,format)
		VALUES(?,1,?,?,?,?)`, id, CleanString(in.Subject, 500), bodyHTML, in.BodyText, in.Format); err != nil {
		return nil, err
	}
	auditTx(ctx, tx, "template.created", "template", id, `{}`)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Template(ctx, id)
}

func (s *Store) UpdateTemplate(ctx context.Context, id int64, in TemplateInput) (*Template, error) {
	current, err := s.Template(ctx, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = current.Name
	}
	if in.Format == "" {
		in.Format = current.Format
	}
	if in.Format != "text" && in.Format != "html" && in.Format != "multipart" {
		return nil, fmt.Errorf("%w: invalid template format", ErrInvalid)
	}
	bodyHTML := sanitizeEmailHTML(in.BodyHTML)
	next := current.CurrentVersion + 1
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var oldVersionID int64
	_ = tx.QueryRowContext(ctx, `SELECT id FROM template_versions WHERE template_id=? AND version=?`, id, current.CurrentVersion).
		Scan(&oldVersionID)
	if _, err := tx.ExecContext(ctx, `UPDATE templates SET name=?,category=?,subject=?,body_html=?,body_text=?,format=?,
		is_favorite=?,current_version=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`,
		CleanString(in.Name, 160), CleanString(in.Category, 80), CleanString(in.Subject, 500), bodyHTML,
		in.BodyText, in.Format, in.IsFavorite, next, id); err != nil {
		return nil, err
	}
	versionRes, err := tx.ExecContext(ctx, `INSERT INTO template_versions(template_id,version,subject,body_html,body_text,format)
		VALUES(?,?,?,?,?,?)`, id, next, CleanString(in.Subject, 500), bodyHTML, in.BodyText, in.Format)
	if err != nil {
		return nil, err
	}
	newVersionID, _ := versionRes.LastInsertId()
	if err := copyTemplateAttachmentsTx(ctx, tx, id, oldVersionID, newVersionID); err != nil {
		return nil, err
	}
	auditTx(ctx, tx, "template.updated", "template", id, fmt.Sprintf(`{"version":%d}`, next))
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Template(ctx, id)
}

func (s *Store) DeleteTemplate(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM templates WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DuplicateTemplate(ctx context.Context, id int64) (*Template, error) {
	t, err := s.Template(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.CreateTemplate(ctx, TemplateInput{
		Name: t.Name + " (копия)", Category: t.Category, Subject: t.Subject, BodyHTML: t.BodyHTML,
		BodyText: t.BodyText, Format: t.Format,
	})
}

func (s *Store) TemplateVersions(ctx context.Context, id int64) ([]TemplateVersion, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,template_id,version,subject,body_html,body_text,format,created_at
		FROM template_versions WHERE template_id=? ORDER BY version DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TemplateVersion, 0)
	for rows.Next() {
		var v TemplateVersion
		if err := rows.Scan(&v.ID, &v.TemplateID, &v.Version, &v.Subject, &v.BodyHTML, &v.BodyText, &v.Format, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) TemplateVersion(ctx context.Context, versionID int64) (*TemplateVersion, error) {
	var v TemplateVersion
	err := s.DB.QueryRowContext(ctx, `SELECT id,template_id,version,subject,body_html,body_text,format,created_at
		FROM template_versions WHERE id=?`, versionID).Scan(&v.ID, &v.TemplateID, &v.Version, &v.Subject, &v.BodyHTML,
		&v.BodyText, &v.Format, &v.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &v, err
}

type RenderedTemplate struct {
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
	Text    string   `json:"text"`
	Missing []string `json:"missing"`
	Contact string   `json:"contact"`
}

func (s *Store) RenderTemplateFor(ctx context.Context, templateID int64, contactID int64) (*RenderedTemplate, error) {
	versions, err := s.TemplateVersions(ctx, templateID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("%w: template has no version", ErrInvalid)
	}
	current := versions[0]
	return s.RenderVersionFor(ctx, &current, contactID)
}

func (s *Store) RenderVersionFor(ctx context.Context, v *TemplateVersion, contactID int64) (*RenderedTemplate, error) {
	contact, err := s.Contact(ctx, contactID)
	if err != nil {
		return nil, err
	}
	settings, err := s.DB.Settings(ctx)
	if err != nil {
		return nil, err
	}
	values := templateValues(contact, settings)
	subject, missing := renderVariables(v.Subject, values, false)
	bodyHTML, missingHTML := renderVariables(v.BodyHTML, values, true)
	bodyText, missingText := renderVariables(v.BodyText, values, false)
	missing = append(missing, missingHTML...)
	missing = append(missing, missingText...)
	missing = uniqueStrings(missing)
	if len(missing) > 0 {
		return &RenderedTemplate{
			Subject: subject, HTML: sanitizeEmailHTML(bodyHTML), Text: bodyText, Missing: missing,
			Contact: contact.FullName + " <" + contact.Email + ">",
		}, fmt.Errorf("%w: unresolved template variables: %s", ErrInvalid, strings.Join(missing, ", "))
	}
	text := bodyText
	if strings.TrimSpace(text) == "" && bodyHTML != "" {
		text = stripTags(bodyHTML)
	}
	return &RenderedTemplate{
		Subject: strings.TrimSpace(subject), HTML: sanitizeEmailHTML(bodyHTML), Text: text,
		Missing: []string{}, Contact: contact.FullName + " <" + contact.Email + ">",
	}, nil
}

func (s *Store) PreviewTemplate(ctx context.Context, templateID int64, contactIDs []int64) ([]RenderedTemplate, error) {
	t, err := s.Template(ctx, templateID)
	if err != nil {
		return nil, err
	}
	_ = t
	versions, err := s.TemplateVersions(ctx, templateID)
	if err != nil {
		return nil, err
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("%w: template has no versions", ErrInvalid)
	}
	if len(contactIDs) == 0 {
		page, err := s.Contacts(ctx, ContactFilter{Page: 1, PageSize: 3, Sort: "updated_at"})
		if err != nil {
			return nil, err
		}
		for _, c := range page.Items {
			contactIDs = append(contactIDs, c.ID)
		}
	}
	out := make([]RenderedTemplate, 0, len(contactIDs))
	for _, id := range contactIDs {
		r, err := s.RenderVersionFor(ctx, &versions[0], id)
		if err != nil && r == nil {
			return nil, err
		}
		if r != nil {
			out = append(out, *r)
		}
	}
	return out, nil
}

func templateValues(c *Contact, settings map[string]string) map[string]string {
	v := map[string]string{
		"first_name": c.FirstName, "last_name": c.LastName, "middle_name": c.MiddleName,
		"full_name": c.FullName, "position": c.Position, "email": c.Email, "phone": c.Phone,
		"website": c.Website, "source": c.Source, "permission_basis": c.PermissionBasis,
		"sender_name": settings["profile.sender_name"], "sender_company": settings["profile.company"],
		"sender_email": settings["profile.email"], "sender_position": settings["profile.position"],
		"sender_phone": settings["profile.phone"], "sender_website": settings["profile.website"],
	}
	if v["sender_name"] == "" {
		v["sender_name"] = settings["profile.name"]
	}
	if c.Company != nil {
		v["company_name"] = c.Company.Name
		if company, err := (&Store{}).companyRefValues(c); err == nil {
			for k, val := range company {
				v[k] = val
			}
		}
	}
	for k, val := range c.CustomFields {
		v["custom."+k] = val
		v[k] = val
	}
	if c.Company != nil {
		v["company_name"] = c.Company.Name
	}
	return v
}

// companyRefValues is a small compatibility hook that keeps template rendering
// independent from an extra database round trip for basic sender fields.
func (s *Store) companyRefValues(c *Contact) (map[string]string, error) {
	return map[string]string{"company_name": c.Company.Name}, nil
}

func renderVariables(src string, values map[string]string, escapeHTML bool) (string, []string) {
	missing := []string{}
	out := variableRe.ReplaceAllStringFunc(src, func(match string) string {
		sub := variableRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		key := sub[1]
		fallback := ""
		if len(sub) > 2 {
			fallback = sub[2]
		}
		value, ok := values[key]
		if !ok || value == "" {
			if fallback != "" {
				value = fallback
				ok = true
			}
		}
		if !ok || value == "" {
			missing = append(missing, key)
			return ""
		}
		if escapeHTML {
			return html.EscapeString(value)
		}
		return value
	})
	return out, uniqueStrings(missing)
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func stripTags(raw string) string {
	re := regexp.MustCompile(`<[^>]+>`)
	text := re.ReplaceAllString(raw, " ")
	text = html.UnescapeString(text)
	return strings.Join(strings.Fields(text), " ")
}
