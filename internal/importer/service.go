package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

type CommitRequest struct {
	Batch              *store.ImportBatch
	Filename           string
	Data               *FileData
	Sheet              string
	HeaderRow          int
	Mapping            map[string]string
	DuplicateMode      string
	CreateCustomFields bool
}

type Report struct {
	BatchID      int64               `json:"batch_id"`
	Total        int                 `json:"total"`
	Imported     int                 `json:"imported"`
	Updated      int                 `json:"updated"`
	Skipped      int                 `json:"skipped"`
	Errors       int                 `json:"errors"`
	Status       string              `json:"status"`
	ErrorDetails []store.ImportError `json:"error_details"`
	Suppressed   int                 `json:"suppressed"`
}

func Commit(ctx context.Context, st *store.Store, req CommitRequest) (*Report, error) {
	if req.Batch == nil {
		return nil, errors.New("import batch is required")
	}
	if req.HeaderRow < 0 {
		return nil, errors.New("header row is invalid")
	}
	if req.Sheet == "" {
		req.Sheet = req.Batch.Sheet
	}
	var sheet *Sheet
	for i := range req.Data.Sheets {
		if req.Data.Sheets[i].Name == req.Sheet {
			sheet = &req.Data.Sheets[i]
			break
		}
	}
	if sheet == nil {
		return nil, fmt.Errorf("sheet %q not found", req.Sheet)
	}
	if req.Mapping == nil {
		req.Mapping = map[string]string{}
	}
	if _, ok := req.Mapping["email"]; !ok {
		return nil, errors.New("email column must be mapped")
	}
	if req.DuplicateMode != "skip" && req.DuplicateMode != "update" && req.DuplicateMode != "fill_missing" {
		req.DuplicateMode = "skip"
	}
	report := &Report{BatchID: req.Batch.ID, Status: "completed", ErrorDetails: []store.ImportError{}}
	pending := make([]store.ContactBatchInput, 0)
	records, _ := BuildRecords(*sheet, req.HeaderRow, req.Mapping)
	if len(records) > 10000 {
		return nil, errors.New("за один импорт можно загрузить не более 10 000 строк")
	}
	customFields := map[string]string{} // field key -> display name
	if req.CreateCustomFields {
		for field, column := range req.Mapping {
			if !strings.HasPrefix(field, "custom:") {
				continue
			}
			name := strings.TrimSpace(column)
			if name == "" {
				name = strings.TrimSpace(strings.TrimPrefix(field, "custom:"))
			}
			key := customFieldKey(name)
			customFields[key] = name
			_ = ensureCustomField(ctx, st, key, name)
		}
	}
	seenEmails := map[string]bool{}
	var emailList []string
	for _, record := range records {
		if email, err := store.NormalizeEmail(record["email"]); err == nil {
			emailList = append(emailList, email)
		}
	}
	suppressed, _ := st.BatchSuppressed(ctx, emailList)

	for rowIndex, record := range records {
		rowNumber := req.HeaderRow + rowIndex + 2
		email, err := store.NormalizeEmail(record["email"])
		if err != nil {
			report.Errors++
			report.ErrorDetails = append(report.ErrorDetails, store.ImportError{Row: rowNumber, Email: record["email"], Code: "invalid_email", Message: "Некорректный email"})
			_ = st.RecordImportError(ctx, req.Batch.ID, rowNumber, record["email"], "invalid_email", "Некорректный email", record["email"])
			continue
		}
		if seenEmails[email] {
			report.Skipped++
			continue
		}
		seenEmails[email] = true
		if suppressed[email] {
			report.Suppressed++
		}
		var companyID *int64
		if name := strings.TrimSpace(record["company_name"]); name != "" {
			company, err := ensureCompany(ctx, st, record)
			if err != nil {
				report.Errors++
				report.ErrorDetails = append(report.ErrorDetails, store.ImportError{Row: rowNumber, Email: email, Code: "company_error", Message: err.Error()})
				_ = st.RecordImportError(ctx, req.Batch.ID, rowNumber, email, "company_error", err.Error(), "")
				continue
			}
			companyID = &company.ID
		}
		tags := splitTags(record["tags"])
		customValues := map[string]string{}
		for field, value := range record {
			if strings.HasPrefix(field, "custom:") {
				name := strings.TrimSpace(strings.TrimPrefix(field, "custom:"))
				key := customFieldKey(name)
				customValues[key] = value
			}
		}
		input := store.ContactInput{
			FirstName: record["first_name"], LastName: record["last_name"], MiddleName: record["middle_name"],
			Position: record["position"], CompanyID: companyID, Email: email, Phone: record["phone"],
			Website: record["website"], Source: record["source"], PermissionStatus: "unknown",
			PermissionBasis: "", Notes: record["notes"], Tags: tags, CustomFields: customValues,
		}
		existing, err := st.ContactByEmail(ctx, email)
		if err == nil && existing != nil {
			if req.DuplicateMode == "skip" {
				report.Skipped++
				continue
			}
			merged := mergeContact(existing, input, req.DuplicateMode)
			if _, err := st.UpdateContact(ctx, existing.ID, merged); err != nil {
				report.Errors++
				report.ErrorDetails = append(report.ErrorDetails, store.ImportError{Row: rowNumber, Email: email, Code: "update_failed", Message: err.Error()})
				_ = st.RecordImportError(ctx, req.Batch.ID, rowNumber, email, "update_failed", err.Error(), "")
				continue
			}
			report.Updated++
			continue
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			report.Errors++
			report.ErrorDetails = append(report.ErrorDetails, store.ImportError{Row: rowNumber, Email: email, Code: "lookup_failed", Message: err.Error()})
			continue
		}
		pending = append(pending, store.ContactBatchInput{Row: rowNumber, Input: input})
	}
	if len(pending) > 0 {
		_, failures, batchErr := st.CreateContactsBatch(ctx, pending)
		if batchErr != nil {
			return nil, fmt.Errorf("create imported contacts: %w", batchErr)
		}
		failedByRow := map[int]error{}
		for _, failure := range failures {
			failedByRow[failure.Row] = failure.Err
		}
		for _, item := range pending {
			if failure, failed := failedByRow[item.Row]; failed {
				report.Errors++
				code := "create_failed"
				if errors.Is(failure, store.ErrConflict) {
					code = "duplicate"
				}
				if len(report.ErrorDetails) < 200 {
					report.ErrorDetails = append(report.ErrorDetails, store.ImportError{Row: item.Row, Email: item.Input.Email, Code: code, Message: failure.Error()})
				}
				_ = st.RecordImportError(ctx, req.Batch.ID, item.Row, item.Input.Email, code, failure.Error(), "")
				continue
			}
			report.Imported++
		}
	}
	report.Total = len(records)
	if report.Errors > 0 && report.Imported == 0 && report.Updated == 0 {
		report.Status = "failed"
	}
	if len(report.ErrorDetails) > 200 {
		report.ErrorDetails = report.ErrorDetails[:200]
	}
	_ = st.UpdateImportBatch(ctx, req.Batch.ID, report.Total, report.Imported, report.Skipped, report.Updated, report.Errors, report.Status, mustJSON(req.Mapping))
	st.Audit(ctx, "contacts.imported", "import_batch", req.Batch.ID, fmt.Sprintf(`{"imported":%d,"updated":%d,"errors":%d}`, report.Imported, report.Updated, report.Errors))
	return report, nil
}

func ensureCustomField(ctx context.Context, st *store.Store, key, name string) error {
	_, err := st.CreateCustomField(ctx, store.CustomFieldInput{
		EntityType: "contact", Key: key, Name: name, FieldType: "text",
	})
	if err != nil && !errors.Is(err, store.ErrConflict) {
		return err
	}
	return nil
}

func ensureCompany(ctx context.Context, st *store.Store, record map[string]string) (*store.Company, error) {
	name := strings.TrimSpace(record["company_name"])
	company, err := st.CompanyByName(ctx, name)
	if err == nil {
		return company, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	return st.CreateCompany(ctx, store.CompanyInput{
		Name: name, INN: record["company_inn"], Industry: record["industry"],
		Website: record["website"], Country: record["country"], City: record["city"],
	})
}

func mergeContact(existing *store.Contact, input store.ContactInput, mode string) store.ContactInput {
	out := store.ContactInput{
		FirstName: existing.FirstName, LastName: existing.LastName, MiddleName: existing.MiddleName,
		Position: existing.Position, CompanyID: existing.CompanyID, Email: existing.Email,
		AdditionalEmails: existing.AdditionalEmails, Phone: existing.Phone, Website: existing.Website,
		Source: existing.Source, StatusID: existing.StatusID, PermissionStatus: existing.PermissionStatus,
		PermissionBasis: existing.PermissionBasis, PermissionAt: existing.PermissionAt, Notes: existing.Notes,
		Tags:         make([]string, 0, len(existing.Tags)+len(input.Tags)),
		CustomFields: map[string]string{},
	}
	for _, tag := range existing.Tags {
		out.Tags = append(out.Tags, tag.Name)
	}
	for k, v := range existing.CustomFields {
		out.CustomFields[k] = v
	}
	fill := func(dst *string, value string) {
		if mode == "fill_missing" && strings.TrimSpace(*dst) != "" {
			return
		}
		if strings.TrimSpace(value) != "" {
			*dst = value
		}
	}
	fill(&out.FirstName, input.FirstName)
	fill(&out.LastName, input.LastName)
	fill(&out.MiddleName, input.MiddleName)
	fill(&out.Position, input.Position)
	fill(&out.Phone, input.Phone)
	fill(&out.Website, input.Website)
	if mode != "fill_missing" || strings.TrimSpace(out.Source) == "" {
		if input.Source != "" {
			out.Source = input.Source
		}
	}
	if out.CompanyID == nil && input.CompanyID != nil {
		out.CompanyID = input.CompanyID
	}
	if mode != "fill_missing" {
		out.Notes = input.Notes
	} else if strings.TrimSpace(out.Notes) == "" {
		out.Notes = input.Notes
	}
	tagSet := map[string]bool{}
	for _, tag := range out.Tags {
		tagSet[strings.ToLower(tag)] = true
	}
	for _, tag := range input.Tags {
		if !tagSet[strings.ToLower(tag)] {
			out.Tags = append(out.Tags, tag)
			tagSet[strings.ToLower(tag)] = true
		}
	}
	for key, value := range input.CustomFields {
		if mode == "fill_missing" && strings.TrimSpace(out.CustomFields[key]) != "" {
			continue
		}
		out.CustomFields[key] = value
	}
	return out
}

func splitTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == '|' })
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func customFieldKey(name string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(name))))
	return fmt.Sprintf("import_%08x", h.Sum32())
}

func mustJSON(value any) string {
	b, err := jsonMarshal(value)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func jsonMarshal(value any) ([]byte, error) {
	return json.Marshal(value)
}
