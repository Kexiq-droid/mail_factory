package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const contactSelect = `
SELECT c.id, COALESCE(c.first_name,''), COALESCE(c.last_name,''), COALESCE(c.middle_name,''),
       COALESCE(c.position,''), c.company_id, COALESCE(co.name,''), c.email,
       COALESCE(c.phone,''), COALESCE(c.website,''), COALESCE(c.source,''),
       c.status_id, st.slug, st.name, st.color, st.kind, st.sort_order, st.is_system,
       c.permission_status, COALESCE(c.permission_basis,''), COALESCE(c.permission_at,''),
       COALESCE(c.notes,''), COALESCE(c.first_interaction_at,''), COALESCE(c.last_interaction_at,''),
       COALESCE(c.next_contact_at,''), c.created_at, c.updated_at, COALESCE(c.archived_at,''),
       EXISTS(SELECT 1 FROM suppression_list sl WHERE (sl.kind='email' AND sl.value=c.email)
              OR (sl.kind='domain' AND sl.value=substr(c.email, instr(c.email,'@')+1))),
       COALESCE((SELECT MAX(o.actual_at) FROM outbound_messages o WHERE o.contact_id=c.id AND o.status='accepted'),''),
       COALESCE((SELECT MAX(i.received_at) FROM inbound_messages i WHERE i.contact_id=c.id),''),
       (SELECT COUNT(DISTINCT cc.campaign_id) FROM campaign_contacts cc WHERE cc.contact_id=c.id)
FROM contacts c
JOIN contact_statuses st ON st.id=c.status_id
LEFT JOIN companies co ON co.id=c.company_id`

func scanContact(scanner interface{ Scan(...any) error }) (Contact, error) {
	var c Contact
	var companyID sql.NullInt64
	err := scanner.Scan(
		&c.ID, &c.FirstName, &c.LastName, &c.MiddleName, &c.Position,
		&companyID, new(string), &c.Email, &c.Phone, &c.Website, &c.Source,
		&c.StatusID, new(string), new(string), new(string), new(string), new(int), new(bool),
		&c.PermissionStatus, &c.PermissionBasis, &c.PermissionAt,
		&c.Notes, &c.FirstInteraction, &c.LastInteraction, &c.NextContactAt,
		&c.CreatedAt, &c.UpdatedAt, &c.ArchivedAt, &c.IsSuppressed,
		&c.LastOutboundAt, &c.LastInboundAt, &c.CampaignCount,
	)
	if err != nil {
		return c, err
	}
	if companyID.Valid {
		v := companyID.Int64
		c.CompanyID = &v
	}
	c.FullName = strings.TrimSpace(strings.Join(nonEmpty(c.LastName, c.FirstName, c.MiddleName), " "))
	c.Tags = []Tag{}
	c.AdditionalEmails = []string{}
	c.CustomFields = map[string]string{}
	return c, nil
}

// scanContactWithStatus keeps the status columns in a second scan target set.
// It exists because the select is deliberately explicit and shared.
func (s *Store) scanContactRow(scanner interface{ Scan(...any) error }) (Contact, error) {
	var c Contact
	var companyID sql.NullInt64
	var companyName string
	var status Status
	err := scanner.Scan(
		&c.ID, &c.FirstName, &c.LastName, &c.MiddleName, &c.Position,
		&companyID, &companyName, &c.Email, &c.Phone, &c.Website, &c.Source,
		&c.StatusID, &status.Slug, &status.Name, &status.Color, &status.Kind, &status.SortOrder, &status.IsSystem,
		&c.PermissionStatus, &c.PermissionBasis, &c.PermissionAt,
		&c.Notes, &c.FirstInteraction, &c.LastInteraction, &c.NextContactAt,
		&c.CreatedAt, &c.UpdatedAt, &c.ArchivedAt, &c.IsSuppressed,
		&c.LastOutboundAt, &c.LastInboundAt, &c.CampaignCount,
	)
	if err != nil {
		return c, err
	}
	status.ID = c.StatusID
	c.Status = &status
	if companyID.Valid {
		v := companyID.Int64
		c.CompanyID = &v
		c.Company = &CompanyRef{ID: v, Name: companyName}
	}
	c.FullName = strings.TrimSpace(strings.Join(nonEmpty(c.LastName, c.FirstName, c.MiddleName), " "))
	c.Tags = []Tag{}
	c.AdditionalEmails = []string{}
	c.CustomFields = map[string]string{}
	return c, nil
}

func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

func (s *Store) Contact(ctx context.Context, id int64) (*Contact, error) {
	row := s.DB.QueryRowContext(ctx, contactSelect+` WHERE c.id=?`, id)
	c, err := s.scanContactRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	list := []Contact{c}
	if err := s.loadContactRelations(ctx, list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (s *Store) Contacts(ctx context.Context, f ContactFilter) (Page[Contact], error) {
	page, size := normalizePage(f.Page, f.PageSize)
	var where []string
	var args []any
	if f.Archived == "only" {
		where = append(where, "c.archived_at IS NOT NULL")
	} else if f.Archived != "all" {
		where = append(where, "c.archived_at IS NULL")
	}
	if f.StatusID > 0 {
		where = append(where, "c.status_id=?")
		args = append(args, f.StatusID)
	}
	if f.StatusSlug != "" {
		where = append(where, "st.slug=?")
		args = append(args, f.StatusSlug)
	}
	if f.Permission != "" {
		where = append(where, "c.permission_status=?")
		args = append(args, f.Permission)
	}
	if f.CompanyID > 0 {
		where = append(where, "c.company_id=?")
		args = append(args, f.CompanyID)
	}
	if f.TagID > 0 {
		where = append(where, "EXISTS(SELECT 1 FROM contact_tags ct WHERE ct.contact_id=c.id AND ct.tag_id=?)")
		args = append(args, f.TagID)
	}
	if f.Suppressed {
		where = append(where, `EXISTS(SELECT 1 FROM suppression_list sl WHERE (sl.kind='email' AND sl.value=c.email) OR (sl.kind='domain' AND sl.value=substr(c.email,instr(c.email,'@')+1)))`)
	}
	if strings.TrimSpace(f.Query) != "" {
		q := ftsQuery(f.Query)
		if q != "" {
			where = append(where, "c.id IN (SELECT rowid FROM contacts_fts WHERE contacts_fts MATCH ?)")
			args = append(args, q)
		}
	}
	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM contacts c JOIN contact_statuses st ON st.id=c.status_id`+clause, args...).Scan(&total); err != nil {
		return Page[Contact]{}, err
	}
	sortExpr := "c.updated_at"
	switch f.Sort {
	case "name":
		sortExpr = "COALESCE(c.last_name,'') || ' ' || COALESCE(c.first_name,'')"
	case "email":
		sortExpr = "c.email"
	case "company":
		sortExpr = "COALESCE(co.name,'')"
	case "created_at":
		sortExpr = "c.created_at"
	case "last_interaction":
		sortExpr = "COALESCE(c.last_interaction_at,'')"
	}
	order := "DESC"
	if strings.EqualFold(f.Order, "asc") {
		order = "ASC"
	}
	query := contactSelect + clause + " ORDER BY " + sortExpr + " " + order + ", c.id DESC LIMIT ? OFFSET ?"
	qargs := append(append([]any{}, args...), size, (page-1)*size)
	rows, err := s.DB.QueryContext(ctx, query, qargs...)
	if err != nil {
		return Page[Contact]{}, err
	}
	defer rows.Close()
	items := make([]Contact, 0, size)
	for rows.Next() {
		c, err := s.scanContactRow(rows)
		if err != nil {
			return Page[Contact]{}, err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return Page[Contact]{}, err
	}
	if err := s.loadContactRelations(ctx, items); err != nil {
		return Page[Contact]{}, err
	}
	return Page[Contact]{Items: items, Total: total, Page: page, PageSize: size}, nil
}

func (s *Store) loadContactRelations(ctx context.Context, items []Contact) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]any, 0, len(items))
	index := map[int64]int{}
	for i := range items {
		ids = append(ids, items[i].ID)
		index[items[i].ID] = i
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	tagRows, err := s.DB.QueryContext(ctx, `SELECT ct.contact_id,t.id,t.name,t.color
		FROM contact_tags ct JOIN tags t ON t.id=ct.tag_id WHERE ct.contact_id IN (`+placeholders+`) ORDER BY t.name`, ids...)
	if err != nil {
		return err
	}
	for tagRows.Next() {
		var contactID int64
		var t Tag
		if err := tagRows.Scan(&contactID, &t.ID, &t.Name, &t.Color); err != nil {
			tagRows.Close()
			return err
		}
		if i, ok := index[contactID]; ok {
			items[i].Tags = append(items[i].Tags, t)
		}
	}
	if err := tagRows.Close(); err != nil {
		return err
	}
	emailRows, err := s.DB.QueryContext(ctx, `SELECT contact_id,email FROM contact_emails
		WHERE is_primary=0 AND contact_id IN (`+placeholders+`) ORDER BY email`, ids...)
	if err != nil {
		return err
	}
	for emailRows.Next() {
		var contactID int64
		var email string
		if err := emailRows.Scan(&contactID, &email); err != nil {
			emailRows.Close()
			return err
		}
		if i, ok := index[contactID]; ok {
			items[i].AdditionalEmails = append(items[i].AdditionalEmails, email)
		}
	}
	if err := emailRows.Close(); err != nil {
		return err
	}
	cfRows, err := s.DB.QueryContext(ctx, `SELECT v.entity_id,f.key,v.value
		FROM custom_field_values v JOIN custom_fields f ON f.id=v.field_id
		WHERE v.entity_type='contact' AND v.entity_id IN (`+placeholders+`)`, ids...)
	if err != nil {
		return err
	}
	for cfRows.Next() {
		var contactID int64
		var key string
		var value sql.NullString
		if err := cfRows.Scan(&contactID, &key, &value); err != nil {
			cfRows.Close()
			return err
		}
		if i, ok := index[contactID]; ok && value.Valid {
			items[i].CustomFields[key] = value.String
		}
	}
	return cfRows.Close()
}

func (s *Store) CreateContact(ctx context.Context, input ContactInput) (*Contact, error) {
	email, err := NormalizeEmail(input.Email)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	permission := input.PermissionStatus
	if permission == "" {
		permission = "unknown"
	}
	if permission != "granted" && permission != "unknown" && permission != "withdrawn" && permission != "expired" {
		return nil, fmt.Errorf("%w: invalid permission status", ErrInvalid)
	}
	if permission == "granted" && strings.TrimSpace(input.PermissionBasis) == "" {
		return nil, fmt.Errorf("%w: permission basis is required for granted communication", ErrInvalid)
	}
	statusID, err := s.resolveStatus(ctx, input.StatusID, "new")
	if err != nil {
		return nil, err
	}
	if input.CompanyID != nil {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM companies WHERE id=?`, *input.CompanyID).Scan(&n); err != nil || n == 0 {
			return nil, fmt.Errorf("%w: company not found", ErrInvalid)
		}
	}
	permAt := input.PermissionAt
	if permission == "granted" && permAt == "" {
		permAt = NowUTC()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := s.insertContactTx(ctx, tx, input, email, statusID, permission, permAt)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Contact(ctx, id)
}

// insertContactTx performs the write half of contact creation. It is also used
// by the bounded bulk-import path so large imports do not pay one fsync per
// contact.
func (s *Store) insertContactTx(ctx context.Context, tx *sql.Tx, input ContactInput, email string, statusID int64, permission, permAt string) (int64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO contacts
		(first_name,last_name,middle_name,position,company_id,email,phone,website,source,status_id,
		 permission_status,permission_basis,permission_at,notes,next_contact_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		CleanString(input.FirstName, 120), CleanString(input.LastName, 120), CleanString(input.MiddleName, 120),
		CleanString(input.Position, 160), input.CompanyID, email, CleanString(input.Phone, 60),
		CleanString(input.Website, 300), CleanString(input.Source, 120), statusID, permission,
		CleanString(input.PermissionBasis, 500), permAt, CleanString(input.Notes, 10000), input.NextContactAt)
	if err != nil {
		if isUniqueErr(err) {
			return 0, fmt.Errorf("%w: contact with this email already exists", ErrConflict)
		}
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO contact_emails(contact_id,email,is_primary) VALUES(?,?,1)`, id, email); err != nil {
		return 0, err
	}
	for _, extra := range input.AdditionalEmails {
		normalized, err := NormalizeEmail(extra)
		if err != nil {
			return 0, fmt.Errorf("%w: additional email %q is invalid", ErrInvalid, extra)
		}
		if normalized == email {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO contact_emails(contact_id,email,is_primary) VALUES(?,?,0)`, id, normalized); err != nil {
			if isUniqueErr(err) {
				return 0, fmt.Errorf("%w: additional email %s is already used", ErrConflict, normalized)
			}
			return 0, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO contact_permissions(contact_id,email,status,basis,source,valid_from)
		VALUES(?,?,?,?,?,?)`, id, email, permission, CleanString(input.PermissionBasis, 500), "manual", permAt)
	if err != nil {
		return 0, err
	}
	if err := s.replaceTagsTx(ctx, tx, id, input.Tags); err != nil {
		return 0, err
	}
	if err := s.upsertCustomFieldsTx(ctx, tx, "contact", id, input.CustomFields); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(action,entity_type,entity_id,details_json)
		VALUES('contact.created','contact',?,json_object('email',?))`, id, email); err != nil {
		return 0, err
	}
	return id, nil
}

type ContactBatchInput struct {
	Row   int
	Input ContactInput
}

type ContactBatchFailure struct {
	Row int
	Err error
}

// CreateContactsBatch inserts up to 10,000 contacts in a single SQLite
// transaction. Each row is wrapped in a savepoint so a bad row cannot leave a
// partially inserted contact. It is used by the spreadsheet importer; regular
// single-contact creation keeps its own transaction.
func (s *Store) CreateContactsBatch(ctx context.Context, rows []ContactBatchInput) ([]int64, []ContactBatchFailure, error) {
	if len(rows) == 0 {
		return nil, nil, nil
	}
	if len(rows) > 10000 {
		return nil, nil, fmt.Errorf("%w: too many contacts in one batch", ErrInvalid)
	}
	statusCache := map[int64]int64{}
	for i := range rows {
		sid := rows[i].Input.StatusID
		if _, ok := statusCache[sid]; ok {
			continue
		}
		resolved, err := s.resolveStatus(ctx, sid, "new")
		if err != nil {
			return nil, nil, err
		}
		statusCache[sid] = resolved
	}
	if err := s.validateCompaniesForBatch(ctx, rows); err != nil {
		return nil, nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	ids := make([]int64, len(rows))
	failures := make([]ContactBatchFailure, 0)
	for i := range rows {
		input := rows[i].Input
		email, err := NormalizeEmail(input.Email)
		if err != nil {
			failures = append(failures, ContactBatchFailure{Row: rows[i].Row, Err: fmt.Errorf("%w: %v", ErrInvalid, err)})
			continue
		}
		permission := input.PermissionStatus
		if permission == "" {
			permission = "unknown"
		}
		if permission != "granted" && permission != "unknown" && permission != "withdrawn" && permission != "expired" {
			failures = append(failures, ContactBatchFailure{Row: rows[i].Row, Err: fmt.Errorf("%w: invalid permission status", ErrInvalid)})
			continue
		}
		if permission == "granted" && strings.TrimSpace(input.PermissionBasis) == "" {
			failures = append(failures, ContactBatchFailure{Row: rows[i].Row, Err: fmt.Errorf("%w: permission basis is required", ErrInvalid)})
			continue
		}
		rowStatus := statusCache[input.StatusID]
		permAt := input.PermissionAt
		if permission == "granted" && permAt == "" {
			permAt = NowUTC()
		}
		savepoint := fmt.Sprintf("contact_import_%d", i)
		if _, err := tx.ExecContext(ctx, "SAVEPOINT "+savepoint); err != nil {
			return nil, nil, err
		}
		id, err := s.insertContactTx(ctx, tx, input, email, rowStatus, permission, permAt)
		if err != nil {
			_, _ = tx.ExecContext(ctx, "ROLLBACK TO "+savepoint)
			_, _ = tx.ExecContext(ctx, "RELEASE "+savepoint)
			failures = append(failures, ContactBatchFailure{Row: rows[i].Row, Err: err})
			continue
		}
		if _, err := tx.ExecContext(ctx, "RELEASE "+savepoint); err != nil {
			return nil, nil, err
		}
		ids[i] = id
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	return ids, failures, nil
}

func (s *Store) validateCompaniesForBatch(ctx context.Context, rows []ContactBatchInput) error {
	seen := map[int64]bool{}
	ids := make([]any, 0)
	for i := range rows {
		id := rows[i].Input.CompanyID
		if id == nil || seen[*id] {
			continue
		}
		seen[*id] = true
		ids = append(ids, *id)
	}
	if len(ids) == 0 {
		return nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	found := map[int64]bool{}
	result, err := s.DB.QueryContext(ctx, `SELECT id FROM companies WHERE id IN (`+placeholders+`)`, ids...)
	if err != nil {
		return err
	}
	defer result.Close()
	for result.Next() {
		var id int64
		if err := result.Scan(&id); err != nil {
			return err
		}
		found[id] = true
	}
	if err := result.Err(); err != nil {
		return err
	}
	for id := range seen {
		if !found[id] {
			return fmt.Errorf("%w: company %d not found", ErrInvalid, id)
		}
	}
	return nil
}

func (s *Store) UpdateContact(ctx context.Context, id int64, input ContactInput) (*Contact, error) {
	existing, err := s.Contact(ctx, id)
	if err != nil {
		return nil, err
	}
	email := existing.Email
	if strings.TrimSpace(input.Email) != "" {
		email, err = NormalizeEmail(input.Email)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	permission := input.PermissionStatus
	if permission == "" {
		permission = existing.PermissionStatus
	}
	if permission == "granted" && strings.TrimSpace(input.PermissionBasis) == "" && existing.PermissionBasis == "" {
		return nil, fmt.Errorf("%w: permission basis is required for granted communication", ErrInvalid)
	}
	statusID := input.StatusID
	if statusID == 0 {
		statusID = existing.StatusID
	}
	if _, err := s.StatusByID(ctx, statusID); err != nil {
		return nil, fmt.Errorf("%w: status not found", ErrInvalid)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if email != existing.Email {
		if _, err := tx.ExecContext(ctx, `UPDATE contact_emails SET email=? WHERE contact_id=? AND is_primary=1`, email, id); err != nil {
			if isUniqueErr(err) {
				return nil, fmt.Errorf("%w: contact with this email already exists", ErrConflict)
			}
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contacts SET
		first_name=?,last_name=?,middle_name=?,position=?,company_id=?,email=?,phone=?,website=?,source=?,
		status_id=?,permission_status=?,permission_basis=?,permission_at=?,notes=?,next_contact_at=?,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`,
		CleanString(input.FirstName, 120), CleanString(input.LastName, 120), CleanString(input.MiddleName, 120),
		CleanString(input.Position, 160), input.CompanyID, email, CleanString(input.Phone, 60),
		CleanString(input.Website, 300), CleanString(input.Source, 120), statusID, permission,
		CleanString(input.PermissionBasis, 500), input.PermissionAt, CleanString(input.Notes, 10000),
		input.NextContactAt, id); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO contact_permissions(contact_id,email,status,basis,source,valid_from)
		VALUES(?,?,?,?,?,?) ON CONFLICT(contact_id,email) DO UPDATE SET status=excluded.status,
		basis=excluded.basis, source=excluded.source, valid_from=excluded.valid_from`,
		id, email, permission, CleanString(input.PermissionBasis, 500), "manual", NowUTC())
	if err != nil {
		return nil, err
	}
	if permission == "withdrawn" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO suppression_list(kind,value,reason,source,note)
			VALUES('email',?,'permission_withdrawn','contact','Автоматически: контакт отозвал разрешение')
			ON CONFLICT(kind,value) DO NOTHING`, email); err != nil {
			return nil, err
		}
	}
	if permission == "granted" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM suppression_list
			WHERE kind='email' AND value=? AND source='permission'`, email); err != nil {
			return nil, err
		}
	}
	if input.AdditionalEmails != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM contact_emails WHERE contact_id=? AND is_primary=0`, id); err != nil {
			return nil, err
		}
		for _, extra := range input.AdditionalEmails {
			normalized, err := NormalizeEmail(extra)
			if err != nil {
				return nil, fmt.Errorf("%w: additional email %q is invalid", ErrInvalid, extra)
			}
			if normalized == email {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO contact_emails(contact_id,email,is_primary) VALUES(?,?,0)`, id, normalized); err != nil {
				if isUniqueErr(err) {
					return nil, fmt.Errorf("%w: additional email %s is already used", ErrConflict, normalized)
				}
				return nil, err
			}
		}
	}
	if err := s.replaceTagsTx(ctx, tx, id, input.Tags); err != nil {
		return nil, err
	}
	if err := s.upsertCustomFieldsTx(ctx, tx, "contact", id, input.CustomFields); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(action,entity_type,entity_id,details_json)
		VALUES('contact.updated','contact',?,json_object('email',?))`, id, email); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Contact(ctx, id)
}

func (s *Store) ArchiveContact(ctx context.Context, id int64, archived bool) error {
	var value any
	if archived {
		value = NowUTC()
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE contacts SET archived_at=?, updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, value, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	s.Audit(ctx, "contact.archived", "contact", id, "{}")
	return nil
}

func (s *Store) DeleteContact(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Suppression is intentionally independent and survives contact deletion.
	if _, err := tx.ExecContext(ctx, `DELETE FROM contacts WHERE id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(action,entity_type,entity_id,details_json)
		VALUES('contact.deleted','contact',?,'{}')`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) resolveStatus(ctx context.Context, id int64, fallbackSlug string) (int64, error) {
	if id > 0 {
		var exists int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM contact_statuses WHERE id=?`, id).Scan(&exists); err != nil {
			return 0, err
		}
		if exists == 0 {
			return 0, fmt.Errorf("%w: status not found", ErrInvalid)
		}
		return id, nil
	}
	var resolved int64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM contact_statuses WHERE slug=?`, fallbackSlug).Scan(&resolved); err != nil {
		return 0, err
	}
	return resolved, nil
}

func (s *Store) replaceTagsTx(ctx context.Context, tx *sql.Tx, contactID int64, names []string) error {
	if names == nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM contact_tags WHERE contact_id=?`, contactID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, name := range names {
		normalized, err := NormalizeTag(name)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if seen[strings.ToLower(normalized)] {
			continue
		}
		seen[strings.ToLower(normalized)] = true
		tagID, err := ensureTagTx(ctx, tx, normalized)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO contact_tags(contact_id,tag_id) VALUES(?,?)`, contactID, tagID); err != nil {
			return err
		}
	}
	return nil
}

func ensureTagTx(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE name=? COLLATE NOCASE`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO tags(name) VALUES(?)`, name)
	if err != nil {
		// Concurrent upsert: resolve the winner.
		if scanErr := tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE name=? COLLATE NOCASE`, name).Scan(&id); scanErr == nil {
			return id, nil
		}
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) upsertCustomFieldsTx(ctx context.Context, tx *sql.Tx, entity string, entityID int64, values map[string]string) error {
	if values == nil {
		return nil
	}
	for key, value := range values {
		var fieldID int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM custom_fields WHERE entity_type=? AND key=?`, entity, key).Scan(&fieldID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO custom_field_values(field_id,entity_type,entity_id,value)
			VALUES(?,?,?,?) ON CONFLICT(field_id,entity_id) DO UPDATE SET value=excluded.value`,
			fieldID, entity, entityID, value); err != nil {
			return err
		}
	}
	return nil
}

func isUniqueErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") || strings.Contains(msg, "constraint failed")
}

type BulkContactAction struct {
	Action   string  `json:"action"`
	IDs      []int64 `json:"ids"`
	StatusID int64   `json:"status_id"`
	Tag      string  `json:"tag"`
	Basis    string  `json:"basis"`
	Archived bool    `json:"archived"`
}

func (s *Store) BulkContacts(ctx context.Context, req BulkContactAction) (int, error) {
	if len(req.IDs) == 0 {
		return 0, fmt.Errorf("%w: no contacts selected", ErrInvalid)
	}
	if len(req.IDs) > 10000 {
		return 0, fmt.Errorf("%w: too many contacts selected", ErrInvalid)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	affected := 0
	for _, id := range req.IDs {
		switch req.Action {
		case "set_status":
			res, err := tx.ExecContext(ctx, `UPDATE contacts SET status_id=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, req.StatusID, id)
			if err != nil {
				return 0, err
			}
			n, _ := res.RowsAffected()
			affected += int(n)
		case "archive":
			res, err := tx.ExecContext(ctx, `UPDATE contacts SET archived_at=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, NowUTC(), id)
			if err != nil {
				return 0, err
			}
			n, _ := res.RowsAffected()
			affected += int(n)
		case "add_tag":
			tagID, err := ensureTagTx(ctx, tx, req.Tag)
			if err != nil {
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO contact_tags(contact_id,tag_id) VALUES(?,?)`, id, tagID); err != nil {
				return 0, err
			}
			affected++
		case "remove_tag":
			_, err := tx.ExecContext(ctx, `DELETE FROM contact_tags WHERE contact_id=? AND tag_id=(SELECT id FROM tags WHERE name=? COLLATE NOCASE)`, id, req.Tag)
			if err != nil {
				return 0, err
			}
			affected++
		case "grant_permission":
			if strings.TrimSpace(req.Basis) == "" {
				return 0, fmt.Errorf("%w: permission basis is required", ErrInvalid)
			}
			var email string
			if err := tx.QueryRowContext(ctx, `SELECT email FROM contacts WHERE id=?`, id).Scan(&email); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE contacts SET permission_status='granted',permission_basis=?,permission_at=?,
				updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, req.Basis, NowUTC(), id); err != nil {
				return 0, err
			}
			_, _ = tx.ExecContext(ctx, `INSERT INTO contact_permissions(contact_id,email,status,basis,source,valid_from)
				VALUES(?,?,'granted',?,'bulk',?) ON CONFLICT(contact_id,email) DO UPDATE SET status='granted',basis=excluded.basis,valid_from=excluded.valid_from`, id, email, req.Basis, NowUTC())
			affected++
		case "withdraw_permission":
			var email string
			if err := tx.QueryRowContext(ctx, `SELECT email FROM contacts WHERE id=?`, id).Scan(&email); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE contacts SET permission_status='withdrawn',permission_basis='',
				updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, id); err != nil {
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO suppression_list(kind,value,reason,source,note)
				VALUES('email',?,'permission_withdrawn','bulk','Массовый отзыв разрешения') ON CONFLICT(kind,value) DO NOTHING`, email); err != nil {
				return 0, err
			}
			affected++
		default:
			return 0, fmt.Errorf("%w: unsupported bulk action", ErrInvalid)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(action,entity_type,entity_id,details_json)
		VALUES(?, 'contact', 0, json_object('count',?,'ids',?))`, "contact.bulk."+req.Action, affected, fmt.Sprint(req.IDs)); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return affected, nil
}

func (s *Store) ContactTimeline(ctx context.Context, id int64, limit int) ([]TimelineEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT 'outbound' AS kind, o.id, COALESCE(o.subject,''), o.status,
		       COALESCE(o.actual_at,o.scheduled_at,o.created_at) AS at, o.campaign_id
		FROM outbound_messages o WHERE o.contact_id=?
		UNION ALL
		SELECT 'inbound', i.id, COALESCE(i.subject,''), COALESCE(rc.category,'unknown'),
		       i.received_at, i.campaign_id
		FROM inbound_messages i LEFT JOIN reply_classifications rc ON rc.inbound_message_id=i.id
		WHERE i.contact_id=?
		UNION ALL
		SELECT 'audit', a.id, a.action, '', a.created_at, NULL
		FROM audit_log a WHERE a.entity_type='contact' AND a.entity_id=?
		ORDER BY at DESC LIMIT ?`, id, id, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TimelineEvent, 0)
	for rows.Next() {
		var e TimelineEvent
		var campaign sql.NullInt64
		var at string
		if err := rows.Scan(&e.Type, &e.ID, &e.Title, &e.Detail, &at, &campaign); err != nil {
			return nil, err
		}
		e.At = at
		if campaign.Valid {
			v := campaign.Int64
			e.CampaignID = &v
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateContactFromImport(ctx context.Context, input ContactInput, batchID int64) (*Contact, error) {
	c, err := s.CreateContact(ctx, input)
	if err != nil {
		return nil, err
	}
	s.Audit(ctx, "contact.imported", "contact", c.ID, fmt.Sprintf(`{"batch_id":%d}`, batchID))
	return c, nil
}

func (s *Store) ExportContacts(ctx context.Context, f ContactFilter) ([]Contact, error) {
	f.Page = 1
	f.PageSize = 200
	var all []Contact
	for {
		page, err := s.Contacts(ctx, f)
		if err != nil {
			return nil, err
		}
		all = append(all, page.Items...)
		if len(page.Items) < f.PageSize || len(all) >= 10000 {
			break
		}
		f.Page++
		if f.Page > 50 {
			break
		}
	}
	return all, nil
}

func ensureSecureJSON(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "{}"
	}
	return raw
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func parseJSONMap(raw string) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal([]byte(ensureSecureJSON(raw)), &out)
	return out
}
