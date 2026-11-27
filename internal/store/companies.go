package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const companySelect = `
SELECT co.id, co.name, COALESCE(co.inn,''), COALESCE(co.industry,''), COALESCE(co.website,''),
       COALESCE(co.country,''), COALESCE(co.city,''), COALESCE(co.address,''), COALESCE(co.phone,''),
       COALESCE(co.description,''), co.created_at, co.updated_at, COALESCE(co.archived_at,''),
       (SELECT COUNT(*) FROM contacts c WHERE c.company_id=co.id AND c.archived_at IS NULL)
FROM companies co`

func scanCompany(scanner interface{ Scan(...any) error }) (Company, error) {
	var co Company
	err := scanner.Scan(&co.ID, &co.Name, &co.INN, &co.Industry, &co.Website, &co.Country, &co.City,
		&co.Address, &co.Phone, &co.Description, &co.CreatedAt, &co.UpdatedAt, &co.ArchivedAt, &co.ContactCount)
	co.Tags = []Tag{}
	co.CustomFields = map[string]string{}
	return co, err
}

func (s *Store) Companies(ctx context.Context, f CompanyFilter) (Page[Company], error) {
	page, size := normalizePage(f.Page, f.PageSize)
	var where []string
	var args []any
	if f.Archived == "only" {
		where = append(where, "co.archived_at IS NOT NULL")
	} else if f.Archived != "all" {
		where = append(where, "co.archived_at IS NULL")
	}
	if f.TagID > 0 {
		where = append(where, "EXISTS(SELECT 1 FROM company_tags ct WHERE ct.company_id=co.id AND ct.tag_id=?)")
		args = append(args, f.TagID)
	}
	if strings.TrimSpace(f.Query) != "" {
		where = append(where, "(co.name LIKE ? OR co.inn LIKE ? OR co.industry LIKE ? OR co.city LIKE ?)")
		like := "%" + strings.TrimSpace(f.Query) + "%"
		args = append(args, like, like, like, like)
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM companies co`+clause, args...).Scan(&total); err != nil {
		return Page[Company]{}, err
	}
	sortExpr := "co.name"
	switch f.Sort {
	case "created_at":
		sortExpr = "co.created_at"
	case "updated_at":
		sortExpr = "co.updated_at"
	case "contacts":
		sortExpr = "ContactCount"
	}
	order := "ASC"
	if strings.EqualFold(f.Order, "desc") {
		order = "DESC"
	}
	query := companySelect + clause + " ORDER BY " + sortExpr + " " + order + ", co.id LIMIT ? OFFSET ?"
	rows, err := s.DB.QueryContext(ctx, query, append(args, size, (page-1)*size)...)
	if err != nil {
		return Page[Company]{}, err
	}
	defer rows.Close()
	items := make([]Company, 0, size)
	for rows.Next() {
		co, err := scanCompany(rows)
		if err != nil {
			return Page[Company]{}, err
		}
		items = append(items, co)
	}
	if err := rows.Err(); err != nil {
		return Page[Company]{}, err
	}
	if err := s.loadCompanyRelations(ctx, items); err != nil {
		return Page[Company]{}, err
	}
	return Page[Company]{Items: items, Total: total, Page: page, PageSize: size}, nil
}

func (s *Store) loadCompanyRelations(ctx context.Context, items []Company) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]any, 0, len(items))
	index := map[int64]int{}
	for i := range items {
		ids = append(ids, items[i].ID)
		index[items[i].ID] = i
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := s.DB.QueryContext(ctx, `SELECT ct.company_id,t.id,t.name,t.color FROM company_tags ct
		JOIN tags t ON t.id=ct.tag_id WHERE ct.company_id IN (`+ph+`) ORDER BY t.name`, ids...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var t Tag
		if err := rows.Scan(&id, &t.ID, &t.Name, &t.Color); err != nil {
			rows.Close()
			return err
		}
		if i, ok := index[id]; ok {
			items[i].Tags = append(items[i].Tags, t)
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT v.entity_id,f.key,v.value FROM custom_field_values v
		JOIN custom_fields f ON f.id=v.field_id WHERE v.entity_type='company' AND v.entity_id IN (`+ph+`)`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var key string
		var value sql.NullString
		if err := rows.Scan(&id, &key, &value); err != nil {
			return err
		}
		if i, ok := index[id]; ok && value.Valid {
			items[i].CustomFields[key] = value.String
		}
	}
	return rows.Err()
}

func (s *Store) Company(ctx context.Context, id int64) (*Company, error) {
	row := s.DB.QueryRowContext(ctx, companySelect+` WHERE co.id=?`, id)
	co, err := scanCompany(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	list := []Company{co}
	if err := s.loadCompanyRelations(ctx, list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (s *Store) CreateCompany(ctx context.Context, input CompanyInput) (*Company, error) {
	name := CleanString(input.Name, 300)
	if name == "" {
		return nil, fmt.Errorf("%w: company name is required", ErrInvalid)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO companies(name,inn,industry,website,country,city,address,phone,description)
		VALUES(?,?,?,?,?,?,?,?,?)`, name, CleanString(input.INN, 20), CleanString(input.Industry, 160),
		CleanString(input.Website, 300), CleanString(input.Country, 120), CleanString(input.City, 120),
		CleanString(input.Address, 500), CleanString(input.Phone, 60), CleanString(input.Description, 10000))
	if err != nil {
		if isUniqueErr(err) {
			return nil, fmt.Errorf("%w: company with this INN already exists", ErrConflict)
		}
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := s.replaceCompanyTagsTx(ctx, tx, id, input.Tags); err != nil {
		return nil, err
	}
	if err := s.upsertCustomFieldsTx(ctx, tx, "company", id, input.CustomFields); err != nil {
		return nil, err
	}
	auditTx(ctx, tx, "company.created", "company", id, `{}`)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Company(ctx, id)
}

func (s *Store) UpdateCompany(ctx context.Context, id int64, input CompanyInput) (*Company, error) {
	name := CleanString(input.Name, 300)
	if name == "" {
		return nil, fmt.Errorf("%w: company name is required", ErrInvalid)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE companies SET name=?,inn=?,industry=?,website=?,country=?,city=?,
		address=?,phone=?,description=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`,
		name, CleanString(input.INN, 20), CleanString(input.Industry, 160), CleanString(input.Website, 300),
		CleanString(input.Country, 120), CleanString(input.City, 120), CleanString(input.Address, 500),
		CleanString(input.Phone, 60), CleanString(input.Description, 10000), id)
	if err != nil {
		if isUniqueErr(err) {
			return nil, fmt.Errorf("%w: company with this INN already exists", ErrConflict)
		}
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	if err := s.replaceCompanyTagsTx(ctx, tx, id, input.Tags); err != nil {
		return nil, err
	}
	if err := s.upsertCustomFieldsTx(ctx, tx, "company", id, input.CustomFields); err != nil {
		return nil, err
	}
	auditTx(ctx, tx, "company.updated", "company", id, `{}`)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Company(ctx, id)
}

func (s *Store) replaceCompanyTagsTx(ctx context.Context, tx *sql.Tx, companyID int64, names []string) error {
	if names == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM company_tags WHERE company_id=?`, companyID); err != nil {
		return err
	}
	for _, name := range names {
		normalized, err := NormalizeTag(name)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		tagID, err := ensureTagTx(ctx, tx, normalized)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO company_tags(company_id,tag_id) VALUES(?,?)`, companyID, tagID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ArchiveCompany(ctx context.Context, id int64, archived bool) error {
	var value any
	if archived {
		value = NowUTC()
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE companies SET archived_at=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, value, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.Audit(ctx, "company.archived", "company", id, `{}`)
	return nil
}

func (s *Store) DeleteCompany(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM companies WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.Audit(ctx, "company.deleted", "company", id, `{}`)
	return nil
}
