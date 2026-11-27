package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

func (s *Store) Statuses(ctx context.Context) ([]Status, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,slug,name,color,kind,sort_order,is_system
		FROM contact_statuses ORDER BY sort_order,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Status, 0)
	for rows.Next() {
		var st Status
		if err := rows.Scan(&st.ID, &st.Slug, &st.Name, &st.Color, &st.Kind, &st.SortOrder, &st.IsSystem); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) StatusByID(ctx context.Context, id int64) (*Status, error) {
	var st Status
	err := s.DB.QueryRowContext(ctx, `SELECT id,slug,name,color,kind,sort_order,is_system
		FROM contact_statuses WHERE id=?`, id).Scan(&st.ID, &st.Slug, &st.Name, &st.Color, &st.Kind, &st.SortOrder, &st.IsSystem)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &st, err
}

type StatusInput struct {
	Name      string `json:"name"`
	Color     string `json:"color"`
	Kind      string `json:"kind"`
	SortOrder int    `json:"sort_order"`
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func (s *Store) CreateStatus(ctx context.Context, in StatusInput) (*Status, error) {
	name := CleanString(in.Name, 60)
	if name == "" {
		return nil, fmt.Errorf("%w: status name is required", ErrInvalid)
	}
	slug := slugRe.ReplaceAllString(strings.ToLower(slugifyRU(name)), "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "status"
	}
	var count int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM contact_statuses WHERE slug=?`, slug).Scan(&count)
	if count > 0 {
		slug = fmt.Sprintf("%s-%d", slug, nowUnixNano()%100000)
	}
	if in.Kind == "" {
		in.Kind = "neutral"
	}
	if in.Color == "" {
		in.Color = "#64748b"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO contact_statuses(slug,name,color,kind,sort_order,is_system)
		VALUES(?,?,?,?,?,0)`, slug, name, in.Color, in.Kind, in.SortOrder)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.Audit(ctx, "status.created", "status", id, `{}`)
	return s.StatusByID(ctx, id)
}

func (s *Store) UpdateStatus(ctx context.Context, id int64, in StatusInput) (*Status, error) {
	current, err := s.StatusByID(ctx, id)
	if err != nil {
		return nil, err
	}
	name := CleanString(in.Name, 60)
	if name == "" {
		name = current.Name
	}
	if in.Kind == "" {
		in.Kind = current.Kind
	}
	if in.Color == "" {
		in.Color = current.Color
	}
	if in.SortOrder == 0 {
		in.SortOrder = current.SortOrder
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE contact_statuses SET name=?,color=?,kind=?,sort_order=? WHERE id=?`,
		name, in.Color, in.Kind, in.SortOrder, id)
	if err != nil {
		return nil, err
	}
	return s.StatusByID(ctx, id)
}

func (s *Store) DeleteStatus(ctx context.Context, id int64) error {
	st, err := s.StatusByID(ctx, id)
	if err != nil {
		return err
	}
	if st.IsSystem {
		return fmt.Errorf("%w: system status cannot be deleted", ErrInvalid)
	}
	var used int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM contacts WHERE status_id=?`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("%w: status is used by %d contacts", ErrConflict, used)
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM contact_statuses WHERE id=?`, id)
	s.Audit(ctx, "status.deleted", "status", id, `{}`)
	return err
}

func (s *Store) Tags(ctx context.Context) ([]Tag, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name,color FROM tags ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Tag, 0)
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Color); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateTag(ctx context.Context, name, color string) (*Tag, error) {
	n, err := NormalizeTag(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if color == "" {
		color = "#64748b"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO tags(name,color) VALUES(?,?)`, n, color)
	if err != nil {
		if isUniqueErr(err) {
			return nil, fmt.Errorf("%w: tag already exists", ErrConflict)
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Tag{ID: id, Name: n, Color: color}, nil
}

func (s *Store) DeleteTag(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM tags WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CustomFields(ctx context.Context, entity string) ([]CustomField, error) {
	query := `SELECT id,entity_type,key,name,field_type,options_json,is_required FROM custom_fields`
	args := []any{}
	if entity != "" {
		query += ` WHERE entity_type=?`
		args = append(args, entity)
	}
	query += ` ORDER BY entity_type,id`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CustomField, 0)
	for rows.Next() {
		var f CustomField
		var options string
		if err := rows.Scan(&f.ID, &f.EntityType, &f.Key, &f.Name, &f.FieldType, &options, &f.Required); err != nil {
			return nil, err
		}
		f.Options = []string{}
		_ = json.Unmarshal([]byte(options), &f.Options)
		out = append(out, f)
	}
	return out, rows.Err()
}

type CustomFieldInput struct {
	EntityType string   `json:"entity_type"`
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	FieldType  string   `json:"field_type"`
	Options    []string `json:"options"`
	Required   bool     `json:"required"`
}

func (s *Store) CreateCustomField(ctx context.Context, in CustomFieldInput) (*CustomField, error) {
	if in.EntityType != "contact" && in.EntityType != "company" {
		return nil, fmt.Errorf("%w: invalid entity type", ErrInvalid)
	}
	name := CleanString(in.Name, 80)
	if name == "" {
		return nil, fmt.Errorf("%w: field name is required", ErrInvalid)
	}
	key := normalizeFieldKey(in.Key)
	if key == "" {
		key = normalizeFieldKey(slugifyRU(name))
		if key == "" {
			key = "field"
		}
	}
	if in.FieldType == "" {
		in.FieldType = "text"
	}
	switch in.FieldType {
	case "text", "number", "date", "boolean", "select", "url":
	default:
		return nil, fmt.Errorf("%w: unsupported field type", ErrInvalid)
	}
	options, _ := json.Marshal(in.Options)
	res, err := s.DB.ExecContext(ctx, `INSERT INTO custom_fields(entity_type,key,name,field_type,options_json,is_required)
		VALUES(?,?,?,?,?,?)`, in.EntityType, key, name, in.FieldType, string(options), in.Required)
	if err != nil {
		if isUniqueErr(err) {
			return nil, fmt.Errorf("%w: custom field key already exists", ErrConflict)
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	fields, err := s.CustomFields(ctx, in.EntityType)
	if err != nil {
		return nil, err
	}
	for _, f := range fields {
		if f.ID == id {
			return &f, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) UpdateCustomField(ctx context.Context, id int64, in CustomFieldInput) (*CustomField, error) {
	name := CleanString(in.Name, 80)
	if name == "" {
		return nil, fmt.Errorf("%w: field name is required", ErrInvalid)
	}
	options, _ := json.Marshal(in.Options)
	if _, err := s.DB.ExecContext(ctx, `UPDATE custom_fields SET name=?,field_type=?,options_json=?,is_required=? WHERE id=?`,
		name, in.FieldType, string(options), in.Required, id); err != nil {
		return nil, err
	}
	fields, err := s.CustomFields(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, f := range fields {
		if f.ID == id {
			return &f, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) DeleteCustomField(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM custom_fields WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SavedViews(ctx context.Context, entity string) ([]SavedView, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name,entity,config_json,created_at FROM saved_views
		WHERE entity=? ORDER BY name`, entity)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SavedView, 0)
	for rows.Next() {
		var v SavedView
		if err := rows.Scan(&v.ID, &v.Name, &v.Entity, &v.Config, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) CreateSavedView(ctx context.Context, entity, name, config string) (*SavedView, error) {
	name = CleanString(name, 80)
	if name == "" {
		return nil, fmt.Errorf("%w: view name is required", ErrInvalid)
	}
	if config == "" {
		config = "{}"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO saved_views(entity,name,config_json) VALUES(?,?,?)
		ON CONFLICT(entity,name) DO UPDATE SET config_json=excluded.config_json,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now')`,
		entity, name, config)
	if err != nil {
		return nil, err
	}
	_ = res
	var id int64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM saved_views WHERE entity=? AND name=?`, entity, name).Scan(&id); err != nil {
		return nil, err
	}
	return &SavedView{ID: id, Entity: entity, Name: name, Config: config, CreatedAt: NowUTC()}, nil
}

func (s *Store) DeleteSavedView(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM saved_views WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func normalizeFieldKey(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if r < 128 {
				b.WriteRune(r)
			}
		} else if r == '_' || r == '-' {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

var translit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z",
	'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r",
	'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

func slugifyRU(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if t, ok := translit[r]; ok {
			b.WriteString(t)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *Store) ContactOptions(ctx context.Context) (map[string]any, error) {
	statuses, err := s.Statuses(ctx)
	if err != nil {
		return nil, err
	}
	tags, err := s.Tags(ctx)
	if err != nil {
		return nil, err
	}
	fields, err := s.CustomFields(ctx, "contact")
	if err != nil {
		return nil, err
	}
	views, err := s.SavedViews(ctx, "contacts")
	if err != nil {
		return nil, err
	}
	return map[string]any{"statuses": statuses, "tags": tags, "custom_fields": fields, "saved_views": views}, nil
}

func (s *Store) CompanyOptions(ctx context.Context) (map[string]any, error) {
	tags, err := s.Tags(ctx)
	if err != nil {
		return nil, err
	}
	fields, err := s.CustomFields(ctx, "company")
	if err != nil {
		return nil, err
	}
	return map[string]any{"tags": tags, "custom_fields": fields}, nil
}

func nowUnixNano() int64 {
	return timeNow().UnixNano()
}
