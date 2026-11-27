package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type AIProvider struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	BaseURL        string   `json:"base_url"`
	Model          string   `json:"model"`
	Temperature    float64  `json:"temperature"`
	MaxTokens      int      `json:"max_tokens"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	MaxConcurrency int      `json:"max_concurrency"`
	DailyLimit     int      `json:"daily_limit"`
	MonthlyBudget  *float64 `json:"monthly_budget_usd"`
	RatesJSON      string   `json:"rates_json"`
	Enabled        bool     `json:"enabled"`
	LastCheckedAt  string   `json:"last_checked_at"`
	LastError      string   `json:"last_error"`
	HasKey         bool     `json:"has_key"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
}

type AIProviderInput struct {
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	BaseURL        string   `json:"base_url"`
	Model          string   `json:"model"`
	APIKey         string   `json:"api_key"`
	Temperature    float64  `json:"temperature"`
	MaxTokens      int      `json:"max_tokens"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	MaxConcurrency int      `json:"max_concurrency"`
	DailyLimit     int      `json:"daily_limit"`
	MonthlyBudget  *float64 `json:"monthly_budget_usd"`
	RatesJSON      string   `json:"rates_json"`
	Enabled        bool     `json:"enabled"`
}

const aiProviderSelect = `SELECT id,name,kind,base_url,model,temperature,max_tokens,timeout_seconds,max_concurrency,
	daily_limit,monthly_budget_usd,rates_json,enabled,COALESCE(last_checked_at,''),COALESCE(last_error,''),
	CASE WHEN api_key_ref IS NULL OR api_key_ref='' THEN 0 ELSE 1 END,created_at,updated_at FROM ai_providers`

func scanProvider(scanner interface{ Scan(...any) error }) (AIProvider, error) {
	var p AIProvider
	var budget sql.NullFloat64
	err := scanner.Scan(&p.ID, &p.Name, &p.Kind, &p.BaseURL, &p.Model, &p.Temperature, &p.MaxTokens, &p.TimeoutSeconds,
		&p.MaxConcurrency, &p.DailyLimit, &budget, &p.RatesJSON, &p.Enabled, &p.LastCheckedAt, &p.LastError, &p.HasKey, &p.CreatedAt, &p.UpdatedAt)
	if budget.Valid {
		v := budget.Float64
		p.MonthlyBudget = &v
	}
	return p, err
}

func (s *Store) AIProviders(ctx context.Context) ([]AIProvider, error) {
	rows, err := s.DB.QueryContext(ctx, aiProviderSelect+` ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIProvider{}
	for rows.Next() {
		p, err := scanProvider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) AIProvider(ctx context.Context, id int64) (*AIProvider, error) {
	p, err := scanProvider(s.DB.QueryRowContext(ctx, aiProviderSelect+` WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) CreateAIProvider(ctx context.Context, in AIProviderInput) (*AIProvider, error) {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.BaseURL) == "" || strings.TrimSpace(in.Model) == "" {
		return nil, fmt.Errorf("%w: name, base_url and model are required", ErrInvalid)
	}
	if in.Kind == "" {
		in.Kind = "openai_compatible"
	}
	if in.Temperature <= 0 {
		in.Temperature = 0.4
	}
	if in.MaxTokens <= 0 {
		in.MaxTokens = 1200
	}
	if in.TimeoutSeconds <= 0 {
		in.TimeoutSeconds = 60
	}
	if in.MaxConcurrency <= 0 {
		in.MaxConcurrency = 2
	}
	if in.DailyLimit <= 0 {
		in.DailyLimit = 100
	}
	if in.RatesJSON == "" {
		in.RatesJSON = "{}"
	}
	var keyRef any
	if in.APIKey != "" {
		enc, err := s.Vault.Encrypt(in.APIKey)
		if err != nil {
			return nil, err
		}
		keyRef = enc
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO ai_providers(name,kind,base_url,model,api_key_ref,temperature,max_tokens,
		timeout_seconds,max_concurrency,daily_limit,monthly_budget_usd,rates_json,enabled)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, in.Name, in.Kind, strings.TrimRight(in.BaseURL, "/"), in.Model, keyRef,
		in.Temperature, in.MaxTokens, in.TimeoutSeconds, in.MaxConcurrency, in.DailyLimit, in.MonthlyBudget, in.RatesJSON, in.Enabled)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.AIProvider(ctx, id)
}

func (s *Store) UpdateAIProvider(ctx context.Context, id int64, in AIProviderInput) (*AIProvider, error) {
	current, err := s.AIProvider(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Name == "" {
		in.Name = current.Name
	}
	if in.BaseURL == "" {
		in.BaseURL = current.BaseURL
	}
	if in.Model == "" {
		in.Model = current.Model
	}
	if in.Kind == "" {
		in.Kind = current.Kind
	}
	if in.Temperature <= 0 {
		in.Temperature = current.Temperature
	}
	if in.MaxTokens <= 0 {
		in.MaxTokens = current.MaxTokens
	}
	if in.TimeoutSeconds <= 0 {
		in.TimeoutSeconds = current.TimeoutSeconds
	}
	if in.MaxConcurrency <= 0 {
		in.MaxConcurrency = current.MaxConcurrency
	}
	if in.DailyLimit <= 0 {
		in.DailyLimit = current.DailyLimit
	}
	if in.RatesJSON == "" {
		in.RatesJSON = current.RatesJSON
	}
	var keyRef any
	if in.APIKey != "" {
		enc, err := s.Vault.Encrypt(in.APIKey)
		if err != nil {
			return nil, err
		}
		keyRef = enc
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE ai_providers SET name=?,kind=?,base_url=?,model=?,api_key_ref=COALESCE(?,api_key_ref),
		temperature=?,max_tokens=?,timeout_seconds=?,max_concurrency=?,daily_limit=?,monthly_budget_usd=?,rates_json=?,enabled=?,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`,
		in.Name, in.Kind, strings.TrimRight(in.BaseURL, "/"), in.Model, keyRef, in.Temperature, in.MaxTokens, in.TimeoutSeconds,
		in.MaxConcurrency, in.DailyLimit, in.MonthlyBudget, in.RatesJSON, in.Enabled, id)
	if err != nil {
		return nil, err
	}
	return s.AIProvider(ctx, id)
}

func (s *Store) DeleteAIProvider(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM ai_providers WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AIProviderKey(ctx context.Context, id int64) (string, error) {
	var ref sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT api_key_ref FROM ai_providers WHERE id=?`, id).Scan(&ref); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if !ref.Valid || ref.String == "" {
		return "", fmt.Errorf("%w: API key is not configured", ErrInvalid)
	}
	return s.Vault.Decrypt(ref.String)
}

func (s *Store) UpdateAIProviderTest(ctx context.Context, id int64, ok bool, message string) {
	_, _ = s.DB.ExecContext(ctx, `UPDATE ai_providers SET last_checked_at=?,last_error=? WHERE id=?`, NowUTC(), message, id)
}

type AIPrompt struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	SystemPrompt   string `json:"system_prompt"`
	UserPrompt     string `json:"user_prompt"`
	VariablesJSON  string `json:"variables_json"`
	ProviderID     *int64 `json:"provider_id"`
	CurrentVersion int    `json:"current_version"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

type AIPromptInput struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	SystemPrompt  string `json:"system_prompt"`
	UserPrompt    string `json:"user_prompt"`
	VariablesJSON string `json:"variables_json"`
	ProviderID    *int64 `json:"provider_id"`
}

func (s *Store) AIPrompts(ctx context.Context) ([]AIPrompt, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name,kind,system_prompt,user_prompt,variables_json,provider_id,current_version,created_at,updated_at
		FROM ai_prompts ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIPrompt{}
	for rows.Next() {
		var p AIPrompt
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &p.SystemPrompt, &p.UserPrompt, &p.VariablesJSON, &p.ProviderID, &p.CurrentVersion, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) AIPrompt(ctx context.Context, id int64) (*AIPrompt, error) {
	var p AIPrompt
	err := s.DB.QueryRowContext(ctx, `SELECT id,name,kind,system_prompt,user_prompt,variables_json,provider_id,current_version,created_at,updated_at
		FROM ai_prompts WHERE id=?`, id).Scan(&p.ID, &p.Name, &p.Kind, &p.SystemPrompt, &p.UserPrompt, &p.VariablesJSON, &p.ProviderID, &p.CurrentVersion, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &p, err
}

func (s *Store) CreateAIPrompt(ctx context.Context, in AIPromptInput) (*AIPrompt, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("%w: prompt name is required", ErrInvalid)
	}
	if in.VariablesJSON == "" {
		in.VariablesJSON = "[]"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO ai_prompts(name,kind,system_prompt,user_prompt,variables_json,provider_id,current_version)
		VALUES(?,?,?,?,?,?,1)`, in.Name, in.Kind, in.SystemPrompt, in.UserPrompt, in.VariablesJSON, in.ProviderID)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `INSERT INTO ai_prompt_versions(prompt_id,version,system_prompt,user_prompt,variables_json)
		VALUES(?,1,?,?,?)`, id, in.SystemPrompt, in.UserPrompt, in.VariablesJSON); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.AIPrompt(ctx, id)
}

func (s *Store) UpdateAIPrompt(ctx context.Context, id int64, in AIPromptInput) (*AIPrompt, error) {
	current, err := s.AIPrompt(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Name == "" {
		in.Name = current.Name
	}
	if in.Kind == "" {
		in.Kind = current.Kind
	}
	if in.VariablesJSON == "" {
		in.VariablesJSON = current.VariablesJSON
	}
	next := current.CurrentVersion + 1
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE ai_prompts SET name=?,kind=?,system_prompt=?,user_prompt=?,variables_json=?,provider_id=?,
		current_version=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`,
		in.Name, in.Kind, in.SystemPrompt, in.UserPrompt, in.VariablesJSON, in.ProviderID, next, id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO ai_prompt_versions(prompt_id,version,system_prompt,user_prompt,variables_json)
		VALUES(?,?,?,?,?)`, id, next, in.SystemPrompt, in.UserPrompt, in.VariablesJSON); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.AIPrompt(ctx, id)
}

func (s *Store) DeleteAIPrompt(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM ai_prompts WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type KnowledgeItem struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Content   string `json:"content"`
	TagsJSON  string `json:"tags_json"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func (s *Store) KnowledgeBase(ctx context.Context, q string) ([]KnowledgeItem, error) {
	query := `SELECT id,title,COALESCE(category,''),content,tags_json,created_at,updated_at FROM knowledge_base`
	args := []any{}
	if strings.TrimSpace(q) != "" {
		query += ` WHERE title LIKE ? OR content LIKE ?`
		like := "%" + q + "%"
		args = append(args, like, like)
	}
	query += ` ORDER BY updated_at DESC LIMIT 200`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []KnowledgeItem{}
	for rows.Next() {
		var k KnowledgeItem
		if err := rows.Scan(&k.ID, &k.Title, &k.Category, &k.Content, &k.TagsJSON, &k.CreatedAt, &k.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) CreateKnowledge(ctx context.Context, item KnowledgeItem) (*KnowledgeItem, error) {
	if strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Content) == "" {
		return nil, fmt.Errorf("%w: title and content are required", ErrInvalid)
	}
	if item.TagsJSON == "" {
		item.TagsJSON = "[]"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO knowledge_base(title,category,content,tags_json) VALUES(?,?,?,?)`,
		item.Title, item.Category, item.Content, item.TagsJSON)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	items, _ := s.KnowledgeBase(ctx, "")
	for _, k := range items {
		if k.ID == id {
			return &k, nil
		}
	}
	return nil, ErrNotFound
}

func (s *Store) UpdateKnowledge(ctx context.Context, id int64, item KnowledgeItem) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE knowledge_base SET title=?,category=?,content=?,tags_json=?,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, item.Title, item.Category, item.Content, item.TagsJSON, id)
	return err
}

func (s *Store) DeleteKnowledge(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM knowledge_base WHERE id=?`, id)
	return err
}

func (s *Store) AIUsageToday(ctx context.Context, providerID int64) (int, float64, error) {
	var count int
	var cost float64
	day := time.Now().UTC().Format("2006-01-02")
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(cost_usd),0) FROM ai_usage WHERE provider_id=? AND created_at>=?`,
		providerID, day).Scan(&count, &cost)
	return count, cost, err
}

func (s *Store) AIMonthlyCost(ctx context.Context, providerID int64) (float64, error) {
	var cost float64
	month := time.Now().UTC().Format("2006-01") + "-01"
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(cost_usd),0) FROM ai_usage WHERE provider_id=? AND created_at>=?`, providerID, month).Scan(&cost)
	return cost, err
}

func (s *Store) AIContextSettings(ctx context.Context) map[string]string {
	settings, _ := s.DB.Settings(ctx)
	out := map[string]string{}
	for _, key := range []string{"profile.name", "profile.sender_name", "profile.company", "profile.email", "profile.position", "profile.website"} {
		out[key] = settings[key]
	}
	return out
}
