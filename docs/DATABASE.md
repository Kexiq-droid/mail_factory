# Database

SQLite 3 (WAL) via `modernc.org/sqlite` (no CGO). The schema is embedded and applied in order from `internal/database/migrations/`.

## Conventions

- Integer primary keys; UTC ISO-8601 text timestamps with milliseconds.
- `ON DELETE` behavior is explicit: messages/attachments cascade from parents; contacts preserve suppression entries because suppression is keyed by address, not contact ID.
- All writes use parameterized SQL.
- Unique constraints protect email identity, idempotency keys, Message-ID, account thread keys, UID sync state and suppression entries.
- FTS5 tables use external-content shadow tables and triggers, so search indexes stay in sync.
- Migration runner records `schema_migrations` and refuses to open a database newer than the binary.

## Main entity groups

| Group | Tables |
|---|---|
| Settings/state | `app_settings`, `app_state`, `saved_views`, `audit_log`, `backup_history` |
| CRM | `companies`, `contacts`, `contact_emails`, `contact_permissions`, `contact_statuses`, `tags`, `contact_tags`, `company_tags`, `custom_fields`, `custom_field_values`, `contact_segments` |
| Import | `import_batches`, `import_errors` |
| Mail accounts | `email_accounts`, `email_account_policies`, `account_health_snapshots`, `account_usage_counters`, `global_usage_counters` |
| Templates | `templates`, `template_versions`, `template_attachments` (per-version frozen files) |
| Campaigns/workflows | `campaigns`, `campaign_versions`, `campaign_contacts`, `campaign_accounts`, `campaign_ai_drafts`, `workflows`, `workflow_versions`, `workflow_nodes`, `workflow_edges`, `workflow_executions`, `workflow_step_executions` |
| Queue | `scheduled_jobs`, `outbound_messages`, `delivery_attempts`, `delivery_events` |
| Inbox | `mail_threads`, `mail_folders`, `inbound_messages`, `mail_attachments`, `imap_sync_state`, `reply_classifications` |
| Safety | `suppression_list` |
| AI | `ai_providers`, `ai_prompts`, `ai_prompt_versions`, `ai_generations`, `ai_usage`, `knowledge_base` |
| Other | `notification_channels`, `notifications`, `notification_attempts`, `user_tasks`, `oauth_clients`, `oauth_states`, `tracking_events` |

## Key invariants

- `contacts.email` unique, case-insensitive. Dots and plus tags are preserved; only case is normalized.
- `contact_permissions` records evidence; granting requires a non-empty basis in the application layer.
- `outbound_messages.idempotency_key` unique. The same campaign/contact/node/version cannot enqueue twice.
- `outbound_messages.message_id` unique and stable across attempts.
- `suppression_list(kind, value)` unique; import and contact deletion never remove suppressions.
- `inbound_messages(account_id, message_id)` unique; `mail_threads(account_id, thread_key)` unique.
- `imap_sync_state(account_id, folder)` stores UIDVALIDITY and last UID.
- `contacts_search` + `contacts_fts` and `mail_search` + `mail_fts` are maintained by triggers.

## Important indexes

- Contacts: email, company, status, permission, updated, next contact.
- Outreach: outbound due `(status, scheduled_at)`, campaign + status, contact history, account actual date.
- Inbox: account + received, thread + received, contact + received, campaign, UID lookup.
- Queue/campaign: campaign contacts `(campaign_id, state, next_run_at)`, jobs `(status, run_at)`, notifications unread.
- Analytics uses account/contact/campaign/date indexes plus aggregate subqueries.

## Migrations

- `0001_init.sql` — full initial schema, seed statuses/settings, FTS triggers.
- `0002_oauth.sql` — `oauth_clients` (encrypted Google client secret) and `oauth_states.payload_json` for the desktop OAuth flow.
- `0003_attachments.sql` — `template_attachments.template_version_id` and `sha256`; attachment rows are copied when a new template version is created.
- `0004_ab.sql` — `outbound_messages.variant` and an index for A/B analytics.
- `0005_ai_drafts.sql` — per-contact AI drafts with approval status and generation reference.
- `0006_unsubscribe.sql` — capability tokens for public one-click unsubscribe.
- `0007_tracking.sql` — capability tokens for optional open pixel/click redirects.
- `0008_compose_attachments.sql` — ad-hoc compose/reply uploads with 24h cleanup.
- To evolve: add `000N_description.sql`, update the schema version constant and `docs/DATABASE.md`, run `go test ./...` and start once against a copy of a real data directory.

## Backup and restore

Backups use `VACUUM INTO` for a consistent snapshot, then copy the snapshot into a zip together with attachments and `manifest.json`. Before zipping, the snapshot has all credential references and OAuth verifiers cleared. Restore validates archive paths and `PRAGMA quick_check`, stages data, and applies it before the next database open. Sending is forced off and presence pause is set after restore.

## Performance notes

- UI lists use server pagination (max 200/page).
- Dashboard aggregates use indexed queries and bounded scans; analytics uses date filters.
- Import runs inside the current request and processes rows one by one through store methods; 10,000-row import performance has **not** been load-tested. The importer caps one import at 10,000 rows and 20,000 sheet rows.
- FTS search avoids leading-wildcard scans for contact search.
- No N+1 relation loading: tags, additional emails and custom fields are batch-loaded by ID set.
