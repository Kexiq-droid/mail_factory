package store

import "time"

type Status struct {
	ID        int64  `json:"id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Kind      string `json:"kind"`
	SortOrder int    `json:"sort_order"`
	IsSystem  bool   `json:"is_system"`
}

type Tag struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type CustomField struct {
	ID         int64    `json:"id"`
	EntityType string   `json:"entity_type"`
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	FieldType  string   `json:"field_type"`
	Options    []string `json:"options"`
	Required   bool     `json:"required"`
}

type CompanyRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Company struct {
	ID           int64             `json:"id"`
	Name         string            `json:"name"`
	INN          string            `json:"inn"`
	Industry     string            `json:"industry"`
	Website      string            `json:"website"`
	Country      string            `json:"country"`
	City         string            `json:"city"`
	Address      string            `json:"address"`
	Phone        string            `json:"phone"`
	Description  string            `json:"description"`
	Tags         []Tag             `json:"tags"`
	CustomFields map[string]string `json:"custom_fields"`
	ContactCount int               `json:"contact_count"`
	CreatedAt    string            `json:"created_at"`
	UpdatedAt    string            `json:"updated_at"`
	ArchivedAt   string            `json:"archived_at,omitempty"`
}

type Contact struct {
	ID               int64             `json:"id"`
	FirstName        string            `json:"first_name"`
	LastName         string            `json:"last_name"`
	MiddleName       string            `json:"middle_name"`
	FullName         string            `json:"full_name"`
	Position         string            `json:"position"`
	CompanyID        *int64            `json:"company_id"`
	Company          *CompanyRef       `json:"company,omitempty"`
	Email            string            `json:"email"`
	AdditionalEmails []string          `json:"additional_emails"`
	Phone            string            `json:"phone"`
	Website          string            `json:"website"`
	Source           string            `json:"source"`
	StatusID         int64             `json:"status_id"`
	Status           *Status           `json:"status,omitempty"`
	PermissionStatus string            `json:"permission_status"`
	PermissionBasis  string            `json:"permission_basis"`
	PermissionAt     string            `json:"permission_at"`
	Notes            string            `json:"notes"`
	Tags             []Tag             `json:"tags"`
	CustomFields     map[string]string `json:"custom_fields"`
	FirstInteraction string            `json:"first_interaction_at"`
	LastInteraction  string            `json:"last_interaction_at"`
	NextContactAt    string            `json:"next_contact_at"`
	CreatedAt        string            `json:"created_at"`
	UpdatedAt        string            `json:"updated_at"`
	ArchivedAt       string            `json:"archived_at,omitempty"`
	CampaignCount    int               `json:"campaign_count"`
	IsSuppressed     bool              `json:"is_suppressed"`
	LastOutboundAt   string            `json:"last_outbound_at,omitempty"`
	LastInboundAt    string            `json:"last_inbound_at,omitempty"`
}

type ContactInput struct {
	FirstName        string            `json:"first_name"`
	LastName         string            `json:"last_name"`
	MiddleName       string            `json:"middle_name"`
	Position         string            `json:"position"`
	CompanyID        *int64            `json:"company_id"`
	Email            string            `json:"email"`
	AdditionalEmails []string          `json:"additional_emails"`
	Phone            string            `json:"phone"`
	Website          string            `json:"website"`
	Source           string            `json:"source"`
	StatusID         int64             `json:"status_id"`
	PermissionStatus string            `json:"permission_status"`
	PermissionBasis  string            `json:"permission_basis"`
	PermissionAt     string            `json:"permission_at"`
	Notes            string            `json:"notes"`
	Tags             []string          `json:"tags"`
	CustomFields     map[string]string `json:"custom_fields"`
	NextContactAt    string            `json:"next_contact_at"`
}

type ContactFilter struct {
	Query      string
	StatusID   int64
	StatusSlug string
	Permission string
	TagID      int64
	CompanyID  int64
	Archived   string // "", "only", "all"
	Suppressed bool
	Page       int
	PageSize   int
	Sort       string
	Order      string
}

type Page[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

type CompanyInput struct {
	Name         string            `json:"name"`
	INN          string            `json:"inn"`
	Industry     string            `json:"industry"`
	Website      string            `json:"website"`
	Country      string            `json:"country"`
	City         string            `json:"city"`
	Address      string            `json:"address"`
	Phone        string            `json:"phone"`
	Description  string            `json:"description"`
	Tags         []string          `json:"tags"`
	CustomFields map[string]string `json:"custom_fields"`
}

type CompanyFilter struct {
	Query    string
	TagID    int64
	Archived string
	Page     int
	PageSize int
	Sort     string
	Order    string
}

type SuppressionEntry struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Value     string `json:"value"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
	Note      string `json:"note"`
	CreatedAt string `json:"created_at"`
}

type SuppressionInput struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
	Source string `json:"source"`
	Note   string `json:"note"`
}

type TimelineEvent struct {
	ID         int64  `json:"id"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	CampaignID *int64 `json:"campaign_id,omitempty"`
	MessageID  *int64 `json:"message_id,omitempty"`
	At         string `json:"at"`
}

type SavedView struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Entity    string `json:"entity"`
	Config    string `json:"config_json"`
	CreatedAt string `json:"created_at"`
}

type MetricPoint struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

type DashboardData struct {
	Period        string                   `json:"period"`
	From          string                   `json:"from"`
	To            string                   `json:"to"`
	KPI           map[string]float64       `json:"kpi"`
	KPIDetail     map[string]string        `json:"kpi_detail"`
	Series        map[string][]MetricPoint `json:"series"`
	Funnel        []FunnelStep             `json:"funnel"`
	Campaigns     []CampaignComparison     `json:"campaigns"`
	RecentReplies []InboxSummary           `json:"recent_replies"`
	Attention     []AccountHealth          `json:"attention"`
	Upcoming      []UpcomingSend           `json:"upcoming"`
	Events        []AuditEntry             `json:"events"`
	Queue         QueueSummary             `json:"queue"`
	AICost        AICostSummary            `json:"ai_cost"`
}

type FunnelStep struct {
	Label string `json:"label"`
	Value int    `json:"value"`
}

type CampaignComparison struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Sent     int    `json:"sent"`
	Replies  int    `json:"replies"`
	Positive int    `json:"positive"`
	Bounced  int    `json:"bounced"`
}

type AccountHealth struct {
	AccountID int64  `json:"account_id"`
	Email     string `json:"email"`
	Status    string `json:"status"`
	Score     *int   `json:"score"`
	State     string `json:"data_state"`
	Reason    string `json:"reason"`
}

type UpcomingSend struct {
	ID          int64  `json:"id"`
	Subject     string `json:"subject"`
	ToEmail     string `json:"to_email"`
	ScheduledAt string `json:"scheduled_at"`
	Campaign    string `json:"campaign"`
	Status      string `json:"status"`
}

type AICostSummary struct {
	Requests int     `json:"requests"`
	Tokens   int     `json:"tokens"`
	CostUSD  float64 `json:"cost_usd"`
	CostKind string  `json:"cost_kind"`
}

type WorkflowNode struct {
	ID         int64   `json:"id"`
	Key        string  `json:"node_key"`
	Type       string  `json:"node_type"`
	ConfigJSON string  `json:"config_json"`
	X          float64 `json:"position_x"`
	Y          float64 `json:"position_y"`
}

type WorkflowEdge struct {
	ID            int64  `json:"id"`
	Key           string `json:"edge_key"`
	Source        string `json:"source_key"`
	Target        string `json:"target_key"`
	ConditionJSON string `json:"condition_json"`
}

type Workflow struct {
	ID             int64          `json:"id"`
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	Status         string         `json:"status"`
	CurrentVersion int            `json:"current_version"`
	Nodes          []WorkflowNode `json:"nodes"`
	Edges          []WorkflowEdge `json:"edges"`
	CreatedAt      string         `json:"created_at"`
	UpdatedAt      string         `json:"updated_at"`
}

type Campaign struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Status         string `json:"status"`
	WorkflowID     *int64 `json:"workflow_id"`
	TemplateID     *int64 `json:"template_id"`
	SegmentJSON    string `json:"segment_json"`
	SettingsJSON   string `json:"settings_json"`
	Timezone       string `json:"timezone"`
	StartAt        string `json:"start_at"`
	EndAt          string `json:"end_at"`
	PausedReason   string `json:"paused_reason"`
	CurrentVersion int    `json:"current_version"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	CompletedAt    string `json:"completed_at"`
	ContactCount   int    `json:"contact_count"`
	AccountCount   int    `json:"account_count"`
	SentCount      int    `json:"sent_count"`
	ReplyCount     int    `json:"reply_count"`
}

type CampaignContact struct {
	ContactID     int64  `json:"contact_id"`
	FullName      string `json:"full_name"`
	Email         string `json:"email"`
	Company       string `json:"company"`
	State         string `json:"state"`
	CurrentNode   string `json:"current_node_key"`
	NextRunAt     string `json:"next_run_at"`
	LastMessageID string `json:"last_message_id"`
	Variant       string `json:"variant"`
}

type OutboundMessage struct {
	ID                int64  `json:"id"`
	IdempotencyKey    string `json:"idempotency_key"`
	CampaignID        *int64 `json:"campaign_id"`
	ContactID         *int64 `json:"contact_id"`
	AccountID         int64  `json:"account_id"`
	WorkflowStepID    *int64 `json:"workflow_step_id"`
	TemplateVersionID *int64 `json:"template_version_id"`
	ThreadID          *int64 `json:"thread_id"`
	Kind              string `json:"kind"`
	ToEmail           string `json:"to_email"`
	FromEmail         string `json:"from_email"`
	Subject           string `json:"subject"`
	BodyHTML          string `json:"body_html"`
	BodyText          string `json:"body_text"`
	AttachmentsJSON   string `json:"attachments_json"`
	HeadersJSON       string `json:"headers_json"`
	MessageID         string `json:"message_id"`
	InReplyTo         string `json:"in_reply_to"`
	ReferencesJSON    string `json:"references_json"`
	Status            string `json:"status"`
	ScheduledAt       string `json:"scheduled_at"`
	ActualAt          string `json:"actual_at"`
	Attempts          int    `json:"attempts"`
	LastError         string `json:"last_error"`
	SMTPCode          int    `json:"smtp_code"`
	LeaseUntil        string `json:"lease_until"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

type QueueSummary struct {
	Pending        int  `json:"pending"`
	Scheduled      int  `json:"scheduled"`
	Sending        int  `json:"sending"`
	Deferred       int  `json:"deferred"`
	Failed         int  `json:"failed"`
	Unknown        int  `json:"unknown"`
	Paused         bool `json:"paused"`
	ResumeRequired bool `json:"resume_required"`
}

type AuditEntry struct {
	ID        int64  `json:"id"`
	Action    string `json:"action"`
	Entity    string `json:"entity_type"`
	EntityID  int64  `json:"entity_id"`
	Details   string `json:"details_json"`
	CreatedAt string `json:"created_at"`
}

type InboxSummary struct {
	ID         int64  `json:"id"`
	FromName   string `json:"from_name"`
	FromEmail  string `json:"from_email"`
	Subject    string `json:"subject"`
	Snippet    string `json:"snippet"`
	ReceivedAt string `json:"received_at"`
	IsRead     bool   `json:"is_read"`
	Category   string `json:"category"`
	AccountID  int64  `json:"account_id"`
	ContactID  *int64 `json:"contact_id"`
	CampaignID *int64 `json:"campaign_id"`
	ThreadID   *int64 `json:"thread_id"`
}

func NowUTC() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
