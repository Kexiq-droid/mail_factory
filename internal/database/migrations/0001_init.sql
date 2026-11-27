-- MailPilot initial schema. All timestamps are UTC ISO-8601 strings.
PRAGMA foreign_keys = ON;

CREATE TABLE app_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE app_state (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE contact_statuses (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    color TEXT NOT NULL DEFAULT '#64748b',
    kind TEXT NOT NULL DEFAULT 'neutral',
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_system INTEGER NOT NULL DEFAULT 0 CHECK (is_system IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE companies (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    inn TEXT,
    industry TEXT,
    website TEXT,
    country TEXT,
    city TEXT,
    address TEXT,
    phone TEXT,
    description TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    archived_at TEXT
);
CREATE INDEX idx_companies_name ON companies(name COLLATE NOCASE);
CREATE UNIQUE INDEX uq_companies_inn ON companies(inn) WHERE inn IS NOT NULL AND inn <> '';

CREATE TABLE contacts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    first_name TEXT,
    last_name TEXT,
    middle_name TEXT,
    position TEXT,
    company_id INTEGER REFERENCES companies(id) ON DELETE SET NULL,
    email TEXT NOT NULL COLLATE NOCASE,
    phone TEXT,
    website TEXT,
    source TEXT,
    status_id INTEGER NOT NULL REFERENCES contact_statuses(id),
    permission_status TEXT NOT NULL DEFAULT 'unknown'
        CHECK (permission_status IN ('granted','unknown','withdrawn','expired')),
    permission_basis TEXT,
    permission_at TEXT,
    notes TEXT,
    first_interaction_at TEXT,
    last_interaction_at TEXT,
    next_contact_at TEXT,
    archived_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE UNIQUE INDEX uq_contacts_email ON contacts(email COLLATE NOCASE);
CREATE INDEX idx_contacts_company ON contacts(company_id);
CREATE INDEX idx_contacts_status ON contacts(status_id);
CREATE INDEX idx_contacts_permission ON contacts(permission_status);
CREATE INDEX idx_contacts_updated ON contacts(updated_at DESC);
CREATE INDEX idx_contacts_next_contact ON contacts(next_contact_at);

CREATE TABLE contact_emails (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    contact_id INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    email TEXT NOT NULL COLLATE NOCASE,
    is_primary INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0,1)),
    label TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (contact_id, email)
);
CREATE UNIQUE INDEX uq_contact_emails_address ON contact_emails(email COLLATE NOCASE);

CREATE TABLE contact_permissions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    contact_id INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    email TEXT NOT NULL COLLATE NOCASE,
    status TEXT NOT NULL CHECK (status IN ('granted','unknown','withdrawn','expired')),
    basis TEXT,
    source TEXT,
    evidence TEXT,
    valid_from TEXT,
    valid_until TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (contact_id, email)
);

CREATE TABLE custom_fields (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('contact','company')),
    key TEXT NOT NULL,
    name TEXT NOT NULL,
    field_type TEXT NOT NULL DEFAULT 'text'
        CHECK (field_type IN ('text','number','date','boolean','select','url')),
    options_json TEXT NOT NULL DEFAULT '[]',
    is_required INTEGER NOT NULL DEFAULT 0 CHECK (is_required IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (entity_type, key)
);

CREATE TABLE custom_field_values (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    field_id INTEGER NOT NULL REFERENCES custom_fields(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('contact','company')),
    entity_id INTEGER NOT NULL,
    value TEXT,
    UNIQUE (field_id, entity_id)
);
CREATE INDEX idx_cfv_entity ON custom_field_values(entity_type, entity_id);

CREATE TABLE tags (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL COLLATE NOCASE UNIQUE,
    color TEXT NOT NULL DEFAULT '#64748b',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE contact_tags (
    contact_id INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (contact_id, tag_id)
);
CREATE INDEX idx_contact_tags_tag ON contact_tags(tag_id);

CREATE TABLE company_tags (
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (company_id, tag_id)
);

CREATE TABLE contact_segments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    definition_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE saved_views (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    entity TEXT NOT NULL,
    name TEXT NOT NULL,
    config_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (entity, name)
);

CREATE TABLE import_batches (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    filename TEXT NOT NULL,
    sheet TEXT,
    status TEXT NOT NULL DEFAULT 'preview',
    total_rows INTEGER NOT NULL DEFAULT 0,
    imported_rows INTEGER NOT NULL DEFAULT 0,
    skipped_rows INTEGER NOT NULL DEFAULT 0,
    updated_rows INTEGER NOT NULL DEFAULT 0,
    error_rows INTEGER NOT NULL DEFAULT 0,
    mapping_json TEXT NOT NULL DEFAULT '{}',
    options_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    completed_at TEXT
);

CREATE TABLE import_errors (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    batch_id INTEGER NOT NULL REFERENCES import_batches(id) ON DELETE CASCADE,
    row_number INTEGER,
    email TEXT,
    code TEXT NOT NULL,
    message TEXT NOT NULL,
    raw_json TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE email_accounts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email TEXT NOT NULL COLLATE NOCASE UNIQUE,
    display_name TEXT NOT NULL,
    signature TEXT,
    provider TEXT NOT NULL DEFAULT 'smtp'
        CHECK (provider IN ('gmail','yandex','mailru','smtp','other')),
    auth_type TEXT NOT NULL DEFAULT 'password'
        CHECK (auth_type IN ('password','oauth_google')),
    username TEXT,
    secret_ref TEXT,
    smtp_host TEXT,
    smtp_port INTEGER NOT NULL DEFAULT 587,
    smtp_security TEXT NOT NULL DEFAULT 'starttls' CHECK (smtp_security IN ('starttls','tls','none')),
    imap_host TEXT,
    imap_port INTEGER NOT NULL DEFAULT 993,
    imap_security TEXT NOT NULL DEFAULT 'tls' CHECK (imap_security IN ('tls','starttls','none')),
    daily_limit INTEGER NOT NULL DEFAULT 100,
    hourly_limit INTEGER NOT NULL DEFAULT 20,
    work_days_json TEXT NOT NULL DEFAULT '[1,2,3,4,5]',
    work_start TEXT NOT NULL DEFAULT '09:00',
    work_end TEXT NOT NULL DEFAULT '18:00',
    timezone TEXT NOT NULL DEFAULT 'Europe/Moscow',
    status TEXT NOT NULL DEFAULT 'unverified'
        CHECK (status IN ('unverified','connected','error','paused')),
    paused_reason TEXT,
    enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0,1)),
    warmup_enabled INTEGER NOT NULL DEFAULT 0 CHECK (warmup_enabled IN (0,1)),
    warmup_stage INTEGER NOT NULL DEFAULT 0,
    warmup_started_at TEXT,
    last_sync_at TEXT,
    last_error TEXT,
    last_checked_at TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE email_account_policies (
    account_id INTEGER PRIMARY KEY REFERENCES email_accounts(id) ON DELETE CASCADE,
    allowed_kinds_json TEXT NOT NULL DEFAULT '["campaign","notification","transactional"]',
    max_daily INTEGER NOT NULL DEFAULT 100,
    max_hourly INTEGER NOT NULL DEFAULT 20,
    min_interval_seconds INTEGER NOT NULL DEFAULT 30,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE account_health_snapshots (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL REFERENCES email_accounts(id) ON DELETE CASCADE,
    score INTEGER,
    data_state TEXT NOT NULL DEFAULT 'insufficient',
    factors_json TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_health_account_created ON account_health_snapshots(account_id, created_at DESC);

CREATE TABLE account_usage_counters (
    account_id INTEGER NOT NULL REFERENCES email_accounts(id) ON DELETE CASCADE,
    day TEXT NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('outbound','inbound','notification')),
    count INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (account_id, day, direction)
);

CREATE TABLE global_usage_counters (
    day TEXT PRIMARY KEY,
    sent INTEGER NOT NULL DEFAULT 0,
    received INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE templates (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    category TEXT,
    subject TEXT NOT NULL DEFAULT '',
    body_html TEXT NOT NULL DEFAULT '',
    body_text TEXT NOT NULL DEFAULT '',
    format TEXT NOT NULL DEFAULT 'html' CHECK (format IN ('text','html','multipart')),
    is_favorite INTEGER NOT NULL DEFAULT 0 CHECK (is_favorite IN (0,1)),
    current_version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_templates_category ON templates(category);

CREATE TABLE template_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    template_id INTEGER NOT NULL REFERENCES templates(id) ON DELETE CASCADE,
    version INTEGER NOT NULL,
    subject TEXT NOT NULL,
    body_html TEXT NOT NULL,
    body_text TEXT NOT NULL,
    format TEXT NOT NULL DEFAULT 'html',
    attachments_json TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (template_id, version)
);

CREATE TABLE template_attachments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    template_id INTEGER NOT NULL REFERENCES templates(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    size INTEGER NOT NULL DEFAULT 0,
    storage_path TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE workflows (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    description TEXT,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','active','archived')),
    current_version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE workflow_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workflow_id INTEGER NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    version INTEGER NOT NULL,
    snapshot_json TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (workflow_id, version)
);

CREATE TABLE workflow_nodes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workflow_id INTEGER NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    node_key TEXT NOT NULL,
    node_type TEXT NOT NULL,
    config_json TEXT NOT NULL DEFAULT '{}',
    position_x REAL NOT NULL DEFAULT 0,
    position_y REAL NOT NULL DEFAULT 0,
    UNIQUE (workflow_id, node_key)
);

CREATE TABLE workflow_edges (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    workflow_id INTEGER NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
    edge_key TEXT NOT NULL,
    source_key TEXT NOT NULL,
    target_key TEXT NOT NULL,
    condition_json TEXT NOT NULL DEFAULT '{}',
    UNIQUE (workflow_id, edge_key)
);
CREATE INDEX idx_workflow_edges_source ON workflow_edges(workflow_id, source_key);

CREATE TABLE campaigns (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft','scheduled','running','paused','waiting','completed','failed','cancelled','archived')),
    workflow_id INTEGER REFERENCES workflows(id) ON DELETE SET NULL,
    segment_json TEXT NOT NULL DEFAULT '{}',
    settings_json TEXT NOT NULL DEFAULT '{}',
    template_id INTEGER REFERENCES templates(id) ON DELETE SET NULL,
    timezone TEXT NOT NULL DEFAULT 'Europe/Moscow',
    start_at TEXT,
    end_at TEXT,
    paused_reason TEXT,
    current_version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    completed_at TEXT
);
CREATE INDEX idx_campaigns_status ON campaigns(status);

CREATE TABLE campaign_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    campaign_id INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    version INTEGER NOT NULL,
    snapshot_json TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (campaign_id, version)
);

CREATE TABLE campaign_contacts (
    campaign_id INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    contact_id INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    state TEXT NOT NULL DEFAULT 'active'
        CHECK (state IN ('active','waiting_send','waiting','replied','stopped','paused','manual_review','completed','failed')),
    current_node_key TEXT,
    next_run_at TEXT,
    last_outbound_id INTEGER,
    last_message_id TEXT,
    variant TEXT,
    added_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    PRIMARY KEY (campaign_id, contact_id)
);
CREATE INDEX idx_campaign_contacts_state ON campaign_contacts(campaign_id, state, next_run_at);
CREATE INDEX idx_campaign_contacts_contact ON campaign_contacts(contact_id);

CREATE TABLE campaign_accounts (
    campaign_id INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES email_accounts(id) ON DELETE CASCADE,
    PRIMARY KEY (campaign_id, account_id)
);

CREATE TABLE workflow_executions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    campaign_id INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    workflow_id INTEGER REFERENCES workflows(id) ON DELETE SET NULL,
    workflow_version INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'running',
    started_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    finished_at TEXT,
    error TEXT
);

CREATE TABLE workflow_step_executions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    execution_id INTEGER NOT NULL REFERENCES workflow_executions(id) ON DELETE CASCADE,
    campaign_id INTEGER NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    contact_id INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    node_key TEXT NOT NULL,
    node_type TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'started',
    output_json TEXT NOT NULL DEFAULT '{}',
    started_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    finished_at TEXT,
    error TEXT
);
CREATE INDEX idx_wse_campaign_contact ON workflow_step_executions(campaign_id, contact_id, started_at DESC);

CREATE TABLE scheduled_jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL,
    ref_type TEXT,
    ref_id INTEGER,
    run_at TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending','running','done','failed','cancelled')),
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 5,
    last_error TEXT,
    lease_until TEXT,
    payload_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_jobs_due ON scheduled_jobs(status, run_at);

CREATE TABLE outbound_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    idempotency_key TEXT NOT NULL UNIQUE,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE SET NULL,
    contact_id INTEGER REFERENCES contacts(id) ON DELETE SET NULL,
    account_id INTEGER NOT NULL REFERENCES email_accounts(id) ON DELETE RESTRICT,
    workflow_step_id INTEGER REFERENCES workflow_nodes(id) ON DELETE SET NULL,
    template_version_id INTEGER REFERENCES template_versions(id) ON DELETE SET NULL,
    thread_id INTEGER,
    kind TEXT NOT NULL DEFAULT 'campaign' CHECK (kind IN ('campaign','notification','test','transactional')),
    to_email TEXT NOT NULL COLLATE NOCASE,
    from_email TEXT,
    subject TEXT NOT NULL,
    body_html TEXT NOT NULL DEFAULT '',
    body_text TEXT NOT NULL DEFAULT '',
    attachments_json TEXT NOT NULL DEFAULT '[]',
    headers_json TEXT NOT NULL DEFAULT '{}',
    message_id TEXT NOT NULL UNIQUE,
    in_reply_to TEXT,
    references_json TEXT NOT NULL DEFAULT '[]',
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending','scheduled','preparing','ready','sending','accepted','deferred','failed','delivery_unknown','bounced','cancelled','suppressed')),
    scheduled_at TEXT,
    actual_at TEXT,
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT,
    smtp_code INTEGER,
    lease_until TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_outbound_due ON outbound_messages(status, scheduled_at);
CREATE INDEX idx_outbound_campaign ON outbound_messages(campaign_id, status);
CREATE INDEX idx_outbound_contact ON outbound_messages(contact_id, created_at DESC);
CREATE INDEX idx_outbound_account ON outbound_messages(account_id, actual_at DESC);

CREATE TABLE delivery_attempts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id INTEGER NOT NULL REFERENCES outbound_messages(id) ON DELETE CASCADE,
    attempt_no INTEGER NOT NULL,
    started_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    finished_at TEXT,
    status TEXT NOT NULL DEFAULT 'running',
    smtp_code INTEGER,
    error TEXT
);
CREATE INDEX idx_attempts_message ON delivery_attempts(message_id, attempt_no);

CREATE TABLE delivery_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id INTEGER REFERENCES outbound_messages(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    payload_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_delivery_events_message ON delivery_events(message_id, created_at);

CREATE TABLE mail_threads (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL REFERENCES email_accounts(id) ON DELETE CASCADE,
    thread_key TEXT NOT NULL,
    provider_thread_id TEXT,
    subject TEXT,
    contact_id INTEGER REFERENCES contacts(id) ON DELETE SET NULL,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE SET NULL,
    last_message_at TEXT,
    unread_count INTEGER NOT NULL DEFAULT 0,
    is_archived INTEGER NOT NULL DEFAULT 0 CHECK (is_archived IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (account_id, thread_key)
);
CREATE INDEX idx_threads_account_last ON mail_threads(account_id, last_message_at DESC);

CREATE TABLE mail_folders (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL REFERENCES email_accounts(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    path TEXT NOT NULL,
    role TEXT,
    uid_validity INTEGER,
    last_synced_at TEXT,
    UNIQUE (account_id, path)
);

CREATE TABLE inbound_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id INTEGER NOT NULL REFERENCES email_accounts(id) ON DELETE CASCADE,
    thread_id INTEGER REFERENCES mail_threads(id) ON DELETE SET NULL,
    folder_id INTEGER REFERENCES mail_folders(id) ON DELETE SET NULL,
    message_id TEXT NOT NULL,
    in_reply_to TEXT,
    references_json TEXT NOT NULL DEFAULT '[]',
    from_email TEXT NOT NULL,
    from_name TEXT,
    to_json TEXT NOT NULL DEFAULT '[]',
    cc_json TEXT NOT NULL DEFAULT '[]',
    subject TEXT NOT NULL DEFAULT '',
    body_text TEXT NOT NULL DEFAULT '',
    body_html TEXT NOT NULL DEFAULT '',
    snippet TEXT,
    received_at TEXT NOT NULL,
    is_read INTEGER NOT NULL DEFAULT 0 CHECK (is_read IN (0,1)),
    is_archived INTEGER NOT NULL DEFAULT 0 CHECK (is_archived IN (0,1)),
    is_spam INTEGER NOT NULL DEFAULT 0 CHECK (is_spam IN (0,1)),
    is_deleted INTEGER NOT NULL DEFAULT 0 CHECK (is_deleted IN (0,1)),
    is_auto_reply INTEGER NOT NULL DEFAULT 0 CHECK (is_auto_reply IN (0,1)),
    is_bounce INTEGER NOT NULL DEFAULT 0 CHECK (is_bounce IN (0,1)),
    folder TEXT NOT NULL DEFAULT 'INBOX',
    uid INTEGER,
    uid_validity INTEGER,
    raw_path TEXT,
    contact_id INTEGER REFERENCES contacts(id) ON DELETE SET NULL,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (account_id, message_id)
);
CREATE INDEX idx_inbound_account_date ON inbound_messages(account_id, received_at DESC);
CREATE INDEX idx_inbound_thread ON inbound_messages(thread_id, received_at);
CREATE INDEX idx_inbound_contact ON inbound_messages(contact_id, received_at DESC);
CREATE INDEX idx_inbound_campaign ON inbound_messages(campaign_id);
CREATE INDEX idx_inbound_uid ON inbound_messages(account_id, folder, uid_validity, uid);

CREATE TABLE mail_attachments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    inbound_message_id INTEGER REFERENCES inbound_messages(id) ON DELETE CASCADE,
    outbound_message_id INTEGER REFERENCES outbound_messages(id) ON DELETE CASCADE,
    filename TEXT NOT NULL,
    content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    size INTEGER NOT NULL DEFAULT 0,
    storage_path TEXT NOT NULL,
    checksum TEXT,
    is_inline INTEGER NOT NULL DEFAULT 0 CHECK (is_inline IN (0,1)),
    content_id TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    CHECK (inbound_message_id IS NOT NULL OR outbound_message_id IS NOT NULL)
);
CREATE INDEX idx_mail_attachments_inbound ON mail_attachments(inbound_message_id);

CREATE TABLE imap_sync_state (
    account_id INTEGER NOT NULL REFERENCES email_accounts(id) ON DELETE CASCADE,
    folder TEXT NOT NULL,
    uid_validity INTEGER,
    last_uid INTEGER NOT NULL DEFAULT 0,
    last_synced_at TEXT,
    error TEXT,
    PRIMARY KEY (account_id, folder)
);

CREATE TABLE reply_classifications (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    inbound_message_id INTEGER NOT NULL REFERENCES inbound_messages(id) ON DELETE CASCADE,
    category TEXT NOT NULL,
    reason TEXT,
    confidence REAL,
    source TEXT NOT NULL DEFAULT 'rules' CHECK (source IN ('rules','ai','manual','hybrid')),
    model TEXT,
    prompt_version INTEGER,
    manual_override INTEGER NOT NULL DEFAULT 0 CHECK (manual_override IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (inbound_message_id)
);

CREATE TABLE suppression_list (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL DEFAULT 'email' CHECK (kind IN ('email','domain')),
    value TEXT NOT NULL COLLATE NOCASE,
    reason TEXT NOT NULL,
    source TEXT,
    note TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (kind, value)
);
CREATE INDEX idx_suppression_value ON suppression_list(value COLLATE NOCASE);

CREATE TABLE ai_providers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'openai_compatible'
        CHECK (kind IN ('deepseek','openai','openrouter','openai_compatible','local')),
    base_url TEXT NOT NULL,
    model TEXT NOT NULL,
    api_key_ref TEXT,
    temperature REAL NOT NULL DEFAULT 0.4,
    max_tokens INTEGER NOT NULL DEFAULT 1200,
    timeout_seconds INTEGER NOT NULL DEFAULT 60,
    max_concurrency INTEGER NOT NULL DEFAULT 2,
    daily_limit INTEGER NOT NULL DEFAULT 100,
    monthly_budget_usd REAL,
    rates_json TEXT NOT NULL DEFAULT '{}',
    enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0,1)),
    last_checked_at TEXT,
    last_error TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE ai_prompts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    kind TEXT NOT NULL,
    system_prompt TEXT NOT NULL DEFAULT '',
    user_prompt TEXT NOT NULL DEFAULT '',
    variables_json TEXT NOT NULL DEFAULT '[]',
    provider_id INTEGER REFERENCES ai_providers(id) ON DELETE SET NULL,
    current_version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE ai_prompt_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    prompt_id INTEGER NOT NULL REFERENCES ai_prompts(id) ON DELETE CASCADE,
    version INTEGER NOT NULL,
    system_prompt TEXT NOT NULL,
    user_prompt TEXT NOT NULL,
    variables_json TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    UNIQUE (prompt_id, version)
);

CREATE TABLE ai_generations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    prompt_id INTEGER REFERENCES ai_prompts(id) ON DELETE SET NULL,
    prompt_version INTEGER,
    provider_id INTEGER REFERENCES ai_providers(id) ON DELETE SET NULL,
    contact_id INTEGER REFERENCES contacts(id) ON DELETE SET NULL,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE SET NULL,
    type TEXT NOT NULL,
    input_json TEXT NOT NULL DEFAULT '{}',
    output_text TEXT,
    status TEXT NOT NULL DEFAULT 'pending',
    error TEXT,
    reviewed INTEGER NOT NULL DEFAULT 0 CHECK (reviewed IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    finished_at TEXT
);

CREATE TABLE ai_usage (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    provider_id INTEGER REFERENCES ai_providers(id) ON DELETE SET NULL,
    model TEXT NOT NULL,
    generation_id INTEGER REFERENCES ai_generations(id) ON DELETE SET NULL,
    prompt_tokens INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    cost_usd REAL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_ai_usage_date ON ai_usage(created_at);

CREATE TABLE knowledge_base (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    category TEXT,
    content TEXT NOT NULL,
    tags_json TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE notification_channels (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL CHECK (kind IN ('telegram','email')),
    name TEXT NOT NULL,
    config_json TEXT NOT NULL DEFAULT '{}',
    secret_ref TEXT,
    enabled INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0,1)),
    events_json TEXT NOT NULL DEFAULT '[]',
    last_checked_at TEXT,
    last_error TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE notifications (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    type TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT,
    entity_type TEXT,
    entity_id INTEGER,
    is_read INTEGER NOT NULL DEFAULT 0 CHECK (is_read IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_notifications_unread ON notifications(is_read, created_at DESC);

CREATE TABLE notification_attempts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    notification_id INTEGER REFERENCES notifications(id) ON DELETE CASCADE,
    channel_id INTEGER REFERENCES notification_channels(id) ON DELETE SET NULL,
    status TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    error TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE user_tasks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    notes TEXT,
    due_at TEXT,
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','done','cancelled')),
    contact_id INTEGER REFERENCES contacts(id) ON DELETE SET NULL,
    campaign_id INTEGER REFERENCES campaigns(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    completed_at TEXT
);
CREATE INDEX idx_tasks_due ON user_tasks(status, due_at);

CREATE TABLE audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    action TEXT NOT NULL,
    entity_type TEXT,
    entity_id INTEGER,
    details_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX idx_audit_created ON audit_log(created_at DESC);

CREATE TABLE backup_history (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    file_path TEXT NOT NULL,
    size INTEGER NOT NULL DEFAULT 0,
    checksum TEXT,
    status TEXT NOT NULL DEFAULT 'created',
    kind TEXT NOT NULL DEFAULT 'manual',
    error TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE oauth_states (
    state TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    code_verifier TEXT NOT NULL,
    redirect_uri TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    expires_at TEXT NOT NULL
);

CREATE TABLE tracking_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id INTEGER REFERENCES outbound_messages(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    url_hash TEXT,
    is_probably_bot INTEGER NOT NULL DEFAULT 0 CHECK (is_probably_bot IN (0,1)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);

CREATE TABLE contacts_search (
    id INTEGER PRIMARY KEY,
    first_name TEXT,
    last_name TEXT,
    email TEXT,
    company_name TEXT,
    notes TEXT
);

CREATE VIRTUAL TABLE contacts_fts USING fts5(
    first_name, last_name, email, company_name, notes,
    content='contacts_search', content_rowid='id',
    tokenize='unicode61 remove_diacritics 2'
);

CREATE TRIGGER contacts_search_ai AFTER INSERT ON contacts BEGIN
    INSERT INTO contacts_search(id, first_name, last_name, email, company_name, notes)
    VALUES (new.id, new.first_name, new.last_name, new.email,
            (SELECT name FROM companies WHERE id = new.company_id), new.notes);
    INSERT INTO contacts_fts(rowid, first_name, last_name, email, company_name, notes)
    VALUES (new.id, new.first_name, new.last_name, new.email,
            (SELECT name FROM companies WHERE id = new.company_id), new.notes);
END;

CREATE TRIGGER contacts_search_au AFTER UPDATE ON contacts BEGIN
    INSERT INTO contacts_fts(contacts_fts, rowid, first_name, last_name, email, company_name, notes)
    VALUES ('delete', old.id, old.first_name, old.last_name, old.email,
            (SELECT name FROM companies WHERE id = old.company_id), old.notes);
    UPDATE contacts_search SET first_name=new.first_name, last_name=new.last_name,
        email=new.email, company_name=(SELECT name FROM companies WHERE id=new.company_id),
        notes=new.notes WHERE id=new.id;
    INSERT INTO contacts_fts(rowid, first_name, last_name, email, company_name, notes)
    VALUES (new.id, new.first_name, new.last_name, new.email,
            (SELECT name FROM companies WHERE id=new.company_id), new.notes);
END;

CREATE TRIGGER contacts_search_ad AFTER DELETE ON contacts BEGIN
    INSERT INTO contacts_fts(contacts_fts, rowid, first_name, last_name, email, company_name, notes)
    VALUES ('delete', old.id, old.first_name, old.last_name, old.email,
            (SELECT name FROM companies WHERE id=old.company_id), old.notes);
    DELETE FROM contacts_search WHERE id=old.id;
END;

CREATE TRIGGER companies_search_au AFTER UPDATE OF name ON companies BEGIN
    UPDATE contacts_search SET company_name=new.name WHERE id IN (SELECT id FROM contacts WHERE company_id=new.id);
    INSERT INTO contacts_fts(contacts_fts) VALUES('rebuild');
END;

CREATE TABLE mail_search (
    id INTEGER PRIMARY KEY,
    subject TEXT,
    body_text TEXT,
    from_email TEXT,
    from_name TEXT
);

CREATE VIRTUAL TABLE mail_fts USING fts5(
    subject, body_text, from_email, from_name,
    content='mail_search', content_rowid='id',
    tokenize='unicode61 remove_diacritics 2'
);

CREATE TRIGGER mail_search_ai AFTER INSERT ON inbound_messages BEGIN
    INSERT INTO mail_search(id, subject, body_text, from_email, from_name)
    VALUES (new.id, new.subject, new.body_text, new.from_email, new.from_name);
    INSERT INTO mail_fts(rowid, subject, body_text, from_email, from_name)
    VALUES (new.id, new.subject, new.body_text, new.from_email, new.from_name);
END;

CREATE TRIGGER mail_search_au AFTER UPDATE OF subject, body_text, from_email, from_name ON inbound_messages BEGIN
    INSERT INTO mail_fts(mail_fts, rowid, subject, body_text, from_email, from_name)
    VALUES ('delete', old.id, old.subject, old.body_text, old.from_email, old.from_name);
    UPDATE mail_search SET subject=new.subject, body_text=new.body_text,
        from_email=new.from_email, from_name=new.from_name WHERE id=new.id;
    INSERT INTO mail_fts(rowid, subject, body_text, from_email, from_name)
    VALUES (new.id, new.subject, new.body_text, new.from_email, new.from_name);
END;

CREATE TRIGGER mail_search_ad AFTER DELETE ON inbound_messages BEGIN
    INSERT INTO mail_fts(mail_fts, rowid, subject, body_text, from_email, from_name)
    VALUES ('delete', old.id, old.subject, old.body_text, old.from_email, old.from_name);
    DELETE FROM mail_search WHERE id=old.id;
END;

INSERT INTO contact_statuses (slug, name, color, kind, sort_order, is_system) VALUES
    ('new', 'Новый', '#64748b', 'neutral', 10, 1),
    ('ready', 'Готов к коммуникации', '#2563eb', 'positive', 20, 1),
    ('in_campaign', 'В кампании', '#7c3aed', 'progress', 30, 1),
    ('sent', 'Письмо отправлено', '#0891b2', 'progress', 40, 1),
    ('awaiting_reply', 'Ожидается ответ', '#0d9488', 'progress', 50, 1),
    ('replied', 'Ответил', '#059669', 'positive', 60, 1),
    ('interested', 'Заинтересован', '#16a34a', 'positive', 70, 1),
    ('negotiating', 'Ведутся переговоры', '#ca8a04', 'positive', 80, 1),
    ('customer', 'Клиент', '#15803d', 'positive', 90, 1),
    ('not_interested', 'Не заинтересован', '#dc2626', 'negative', 100, 1),
    ('unsubscribed', 'Отказался от рассылки', '#b91c1c', 'negative', 110, 1),
    ('invalid', 'Некорректный адрес', '#991b1b', 'negative', 120, 1),
    ('blocked', 'В стоп-листе', '#7f1d1d', 'negative', 130, 1),
    ('archived', 'Архивный', '#475569', 'neutral', 140, 1);

INSERT INTO app_settings (key, value) VALUES
    ('profile.name', ''),
    ('profile.company', ''),
    ('profile.sender_name', ''),
    ('profile.email', ''),
    ('profile.position', ''),
    ('profile.phone', ''),
    ('profile.website', ''),
    ('profile.timezone', 'Europe/Moscow'),
    ('profile.language', 'ru'),
    ('ui.theme', 'system'),
    ('ui.sidebar_collapsed', 'false'),
    ('limits.global_daily', '500'),
    ('limits.global_hourly', '100'),
    ('limits.min_interval_seconds', '20'),
    ('sending.enabled', 'true'),
    ('sending.paused_by_presence', 'false'),
    ('sending.resume_required', 'false'),
    ('onboarding.completed', 'false'),
    ('onboarding.step', 'welcome'),
    ('backup.auto_enabled', 'true'),
    ('backup.interval_hours', '24'),
    ('backup.retention_days', '30'),
    ('backup.directory', ''),
    ('notifications.email_enabled', 'false'),
    ('notifications.telegram_enabled', 'false'),
    ('ai.enabled', 'false'),
    ('security.privacy_mode', 'false'),
    ('tracking.enabled', 'false');
