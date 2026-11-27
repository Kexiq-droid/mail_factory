export type ID = number

export interface Status {
  id: ID
  slug: string
  name: string
  color: string
  kind: 'neutral' | 'positive' | 'negative' | 'progress' | string
  sort_order: number
  is_system: boolean
}

export interface Tag {
  id: ID
  name: string
  color: string
}

export interface CustomField {
  id: ID
  entity_type: 'contact' | 'company'
  key: string
  name: string
  field_type: 'text' | 'number' | 'date' | 'boolean' | 'select' | 'url'
  options: string[]
  required: boolean
}

export interface CompanyRef {
  id: ID
  name: string
}

export interface Company {
  id: ID
  name: string
  inn: string
  industry: string
  website: string
  country: string
  city: string
  address: string
  phone: string
  description: string
  tags: Tag[]
  custom_fields: Record<string, string>
  contact_count: number
  created_at: string
  updated_at: string
  archived_at?: string
}

export interface Contact {
  id: ID
  first_name: string
  last_name: string
  middle_name: string
  full_name: string
  position: string
  company_id: ID | null
  company?: CompanyRef
  email: string
  additional_emails: string[]
  phone: string
  website: string
  source: string
  status_id: ID
  status?: Status
  permission_status: 'granted' | 'unknown' | 'withdrawn' | 'expired'
  permission_basis: string
  permission_at: string
  notes: string
  tags: Tag[]
  custom_fields: Record<string, string>
  first_interaction_at: string
  last_interaction_at: string
  next_contact_at: string
  created_at: string
  updated_at: string
  archived_at?: string
  campaign_count: number
  is_suppressed: boolean
  last_outbound_at?: string
  last_inbound_at?: string
}

export interface ContactInput {
  first_name: string
  last_name: string
  middle_name: string
  position: string
  company_id: ID | null
  email: string
  additional_emails: string[]
  phone: string
  website: string
  source: string
  status_id: ID
  permission_status: string
  permission_basis: string
  permission_at: string
  notes: string
  tags: string[]
  custom_fields: Record<string, string>
  next_contact_at: string
}

export interface Page<T> {
  items: T[]
  total: number
  page: number
  page_size: number
}

export interface TimelineEvent {
  id: ID
  type: 'outbound' | 'inbound' | 'audit' | string
  title: string
  detail: string
  campaign_id?: ID
  message_id?: ID
  at: string
}

export interface DashboardData {
  period: string
  from: string
  to: string
  kpi: Record<string, number>
  kpi_detail: Record<string, string>
  series: Record<string, { date: string; value: number }[]>
  funnel: { label: string; value: number }[]
  campaigns: { id: ID; name: string; sent: number; replies: number; positive: number; bounced: number }[]
  recent_replies: InboxSummary[]
  attention: AccountHealth[]
  upcoming: UpcomingSend[]
  events: AuditEntry[]
  queue: { pending: number; scheduled: number; sending: number; deferred: number; failed: number; unknown: number }
  ai_cost: { requests: number; tokens: number; cost_usd: number; cost_kind: string }
}

export interface AuditEntry {
  id: ID
  action: string
  entity_type: string
  entity_id: ID
  details_json: string
  created_at: string
}

export interface InboxSummary {
  id: ID
  from_name: string
  from_email: string
  subject: string
  snippet: string
  received_at: string
  is_read: boolean
  category: string
  account_id: ID
  contact_id: ID | null
  campaign_id: ID | null
  thread_id: ID | null
}

export interface AccountHealth {
  account_id: ID
  email: string
  status: string
  score: number | null
  data_state: string
  reason: string
}

export interface UpcomingSend {
  id: ID
  subject: string
  to_email: string
  scheduled_at: string
  campaign: string
  status: string
}

export interface EmailAccount {
  id: ID
  email: string
  display_name: string
  signature: string
  provider: 'gmail' | 'yandex' | 'mailru' | 'smtp' | 'other'
  auth_type: 'password' | 'oauth_google'
  username: string
  smtp_host: string
  smtp_port: number
  smtp_security: 'starttls' | 'tls' | 'none'
  imap_host: string
  imap_port: number
  imap_security: 'tls' | 'starttls' | 'none'
  daily_limit: number
  hourly_limit: number
  work_days: number[]
  work_start: string
  work_end: string
  timezone: string
  status: 'unverified' | 'connected' | 'error' | 'paused'
  paused_reason: string
  enabled: boolean
  warmup_enabled: boolean
  warmup_stage: number
  warmup_started_at: string
  last_sync_at: string
  last_error: string
  last_checked_at: string
  created_at: string
  updated_at: string
  has_secret: boolean
  health_score: number | null
  health_state: string
  health_factors: string
  sent_today: number
  sent_this_hour: number
  inbound_today: number
}

export interface OAuthGoogleConfig {
  configured: boolean
  client_id?: string
  has_secret?: boolean
  redirect_uri: string
  updated_at?: string
}

export interface Template {
  id: ID
  name: string
  category: string
  subject: string
  body_html: string
  body_text: string
  format: 'text' | 'html' | 'multipart'
  is_favorite: boolean
  current_version: number
  variables: string[]
  created_at: string
  updated_at: string
}

export interface TemplateVersion {
  id: ID
  template_id: ID
  version: number
  subject: string
  body_html: string
  body_text: string
  format: string
  created_at: string
}

export interface TemplateAttachment {
  id: ID
  template_id: ID
  template_version_id: ID
  filename: string
  content_type: string
  size: number
  sha256: string
  created_at: string
}

export interface ComposeAttachment {
  id: ID
  filename: string
  content_type: string
  size: number
  sha256: string
  created_at: string
}

export interface AttachmentLibraryItem {
  id: ID
  template_id: ID
  template_version_id: ID
  template_name: string
  filename: string
  content_type: string
  size: number
  created_at: string
}

export interface RenderedTemplate {
  subject: string
  html: string
  text: string
  missing: string[]
  contact: string
}

export interface SuppressionEntry {
  id: ID
  kind: 'email' | 'domain'
  value: string
  reason: string
  source: string
  note: string
  created_at: string
}

export interface SavedView {
  id: ID
  name: string
  entity: string
  config_json: string
  created_at: string
}

export interface ImportSheetPreview {
  name: string
  columns: string[]
  rows: string[][]
  total: number
  header_row: number
  suggested_mapping: Record<string, string>
}

export interface ImportUpload {
  batch_id: ID
  filename: string
  file_type: string
  sheets: ImportSheetPreview[]
  preview: ImportSheetPreview
  custom_hints: string[]
}

export interface ImportReport {
  batch_id: ID
  total: number
  imported: number
  updated: number
  skipped: number
  errors: number
  status: string
  error_details: { row: number; email: string; code: string; message: string }[]
  suppressed: number
}

export interface ImportBatch {
  id: ID
  filename: string
  sheet: string
  status: string
  total_rows: number
  imported_rows: number
  skipped_rows: number
  updated_rows: number
  error_rows: number
  mapping_json: string
  options_json: string
  created_at: string
  completed_at: string
}

export interface WorkflowNode {
  id?: ID
  node_key: string
  node_type: string
  config_json: string
  position_x: number
  position_y: number
}

export interface WorkflowEdge {
  id?: ID
  edge_key: string
  source_key: string
  target_key: string
  condition_json: string
}

export interface Workflow {
  id: ID
  name: string
  description: string
  status: string
  current_version: number
  nodes: WorkflowNode[]
  edges: WorkflowEdge[]
  created_at: string
  updated_at: string
}

export interface Campaign {
  id: ID
  name: string
  status: string
  workflow_id: ID | null
  template_id: ID | null
  segment_json: string
  settings_json: string
  timezone: string
  start_at: string
  end_at: string
  paused_reason: string
  current_version: number
  created_at: string
  updated_at: string
  completed_at: string
  contact_count: number
  account_count: number
  sent_count: number
  reply_count: number
}

export interface CampaignContact {
  contact_id: ID
  full_name: string
  email: string
  company: string
  state: string
  current_node_key: string
  next_run_at: string
  last_message_id: string
  variant: string
}

export interface CampaignDetail extends Campaign {
  contacts: CampaignContact[]
  accounts: EmailAccount[]
}

export interface OutboundItem {
  id: ID
  campaign_id: ID | null
  contact_id: ID | null
  account_id: ID
  to_email: string
  subject: string
  status: string
  scheduled_at: string
  actual_at: string
  attempts: number
  last_error: string
  message_id: string
}

export interface MailAttachment {
  id: ID
  filename: string
  content_type: string
  size: number
  is_inline: boolean
  url: string
}

export interface MailMessage {
  id: ID
  account_id: ID
  folder_id: ID
  message_id: string
  in_reply_to: string
  references: string
  from_email: string
  from_name: string
  to: string
  cc: string
  subject: string
  body_text: string
  body_html: string
  snippet: string
  received_at: string
  is_read: boolean
  is_archived: boolean
  is_spam: boolean
  is_deleted: boolean
  is_auto_reply: boolean
  is_bounce: boolean
  folder: string
  thread_id: number | null
  contact_id: number | null
  campaign_id: number | null
  contact: { id: number; name: string; email: string }
  campaign: string
  classification: { category: string; confidence: number; source: string; reason: string }
  attachments: MailAttachment[]
}

export interface HealthFactor {
  label: string
  delta: number
  detail: string
}

export interface DNSRecord {
  type: string
  name: string
  value: string
  status: string
  note: string
}

export interface DomainReport {
  domain: string
  mx: string[]
  spf: DNSRecord
  dmarc: DNSRecord
  dkim: DNSRecord
  checked_at: string
}

export interface AccountHealthDetail {
  account_id: ID
  email: string
  score: number | null
  data_state: string
  factors: HealthFactor[]
  domain: string
  dns?: DomainReport
  checked_at: string
  disclaimer: string
}

export interface AIProvider {
  id: ID
  name: string
  kind: string
  base_url: string
  model: string
  temperature: number
  max_tokens: number
  timeout_seconds: number
  max_concurrency: number
  daily_limit: number
  monthly_budget_usd: number | null
  rates_json: string
  enabled: boolean
  last_checked_at: string
  last_error: string
  has_key: boolean
  created_at: string
  updated_at: string
}

export interface AIPrompt {
  id: ID
  name: string
  kind: string
  system_prompt: string
  user_prompt: string
  variables_json: string
  provider_id: ID | null
  current_version: number
  created_at: string
  updated_at: string
}

export interface AIDraft {
  id: ID
  campaign_id: ID
  contact_id: ID
  node_key: string
  subject: string
  body_text: string
  body_html: string
  status: 'draft' | 'approved' | 'rejected' | 'used'
  provider: string
  model: string
  generation_id: ID
  created_at: string
  updated_at: string
}

export interface KnowledgeItem {
  id: ID
  title: string
  category: string
  content: string
  tags_json: string
  created_at: string
  updated_at: string
}

export interface AIGenerateResult {
  text: string
  provider: string
  model: string
  prompt_tokens: number
  completion_tokens: number
  cost_usd: number
  generation_id: ID
  reviewed: boolean
}

export interface BackupEntry {
  id: ID
  file_path: string
  size: number
  checksum: string
  status: string
  kind: string
  error: string
  created_at: string
  name: string
}

export interface NotificationChannel {
  id: ID
  kind: 'telegram' | 'email'
  name: string
  config_json: string
  enabled: boolean
  events_json: string
  last_checked_at: string
  last_error: string
  has_secret: boolean
}

export interface AnalyticsData {  period: string
  campaigns: {
    id: ID
    name: string
    recipients: number
    sent: number
    replies: number
    positive: number
    unsubscribes: number
    bounced: number
    opens: number
    clicks: number
    reply_rate: number
    avg_response_hours: number
  }[]
  accounts: { id: ID; email: string; sent: number; replies: number; bounced: number; errors: number; daily_limit: number; health: number | null }[]
  templates: { id: ID; name: string; used: number; replies: number; positive: number; unsubscribes: number }[]
  ab: { variant: string; sent: number; replies: number; positive: number; reply_rate: number }[]
  tracking: { opens: number; clicks: number; bot_opens: number; bot_clicks: number }
  ai: { requests: number; prompt_tokens: number; completion_tokens: number; cost_usd: number; models: string[] }
}

export interface NotificationItem {
  id: ID
  type: string
  title: string
  body: string
  entity_type: string
  entity_id: ID
  is_read: boolean
  created_at: string
}

export interface Bootstrap {
  csrf_token: string
  version: string
  commit: string
  demo: boolean
  settings: Record<string, string>
  platform: { os: string; arch: string }
  capabilities: Record<string, boolean>
}

export interface Options {
  statuses: Status[]
  tags: Tag[]
  custom_fields: CustomField[]
  saved_views: SavedView[]
  accounts: EmailAccount[]
  templates: Template[]
  settings: Record<string, string>
}

export interface AppInfo {
  version: string
  commit: string
  data_dir: string
  demo: boolean
  uptime_seconds: number
  tabs: number
  sse_clients: number
  os: string
  arch: string
  queue?: Record<string, unknown>
}
