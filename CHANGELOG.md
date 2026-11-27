# Changelog

All notable changes to this local build.

## [0.2.0-rc.1] — 2026-11-27

Local RC milestone.

### Added

- Personalized first-run tutorial with navigation map, inline company creation, first mailbox connection, import/campaign deep links and restart from Settings.
- Template and ad-hoc compose/reply attachments with size/type limits and cleanup.
- A/B campaign variants with frozen template versions and variant analytics.
- Per-contact AI campaign drafts with single/batch approval and approved-draft send.
- Token-based public unsubscribe, List-Unsubscribe headers and public tracking pixel/click endpoints.
- Human/bot-separated tracking, per-campaign opens/clicks and 120/min per-token public rate limiting.
- Isolated `--demo` workspace and Windows portable build smoke test.
- Windows portable build, cross-compiled unsigned macOS arm64/amd64 app bundles and CI matrix.

### Changed

- Staged restore now replaces the attachment tree with a recovery copy.
- Unreadable DPAPI key is preserved and replaced instead of silently aborting startup.
- 10k import/list and 100k analytics measurements recorded; analytics query ~425ms, heap ~1.6MB.
- Session cookie uses SameSite=Lax for OAuth callback; CSRF remains required for mutations.

### Known external blockers

- No live Gmail OAuth/SMTP/IMAP verification.
- macOS bundles were not executed/signed/notarized.
- Public unsubscribe/tracking requires a user-provided HTTPS tunnel.
- No antivirus scanning.

## [0.1.0-dev] — 2026-11-27

### Added

- Local-first Go + React application shell with embedded SPA.
- SQLite schema, migrations, WAL, FTS5 contact/mail search, backups.
- Secure loopback launch: one-time token, session cookie, CSRF, Host/Origin checks, CSP.
- CRM: contacts, companies, statuses, tags, custom fields, permissions, suppression, timeline, saved views.
- Excel/XLS/CSV import wizard with auto header mapping, duplicate modes and error reporting.
- SMTP TLS/STARTTLS adapter and MIME builder; local TLS SMTP integration test.
- Google desktop OAuth 2.0 (PKCE S256, loopback redirect, one-time state, encrypted tokens, refresh), XOAUTH2 SMTP/IMAP, and OAuth account wizard.
- Local TLS IMAP integration tests for LOGIN, SELECT, LIST, UID SEARCH and BODY[] fetch.
- Opt-in 100k message/event load measurement: 3.366s insert, 136ms counts, 425ms analytics, 1.6 MB heap after GC; 30-query soak stable at 1.6 MB.
- IMAP sync, MIME parsing, inbound attachments, threading, reply detection, deterministic classification.
- Three-pane mail client with reply/compose and manual classification.
- Template editor with variables, versions, preview and missing-variable blocking.
- Version-frozen template attachments with upload/list/delete UI, size/type limits, campaign MIME delivery and compose/reply library selection.
- Ad-hoc compose/reply attachment upload with the same 25 MB/type limits and 24h cleanup.
- Persistent campaign queue with idempotency, leases, limits, work windows and DeliveryUnknown handling.
- A/B testing on send nodes with deterministic split, frozen template versions and variant analytics.
- React Flow workflow editor with acyclic validation.
- Deliverability DNS checks and explainable Account Health Score.
- AI provider manager, prompt library, knowledge base, encrypted keys, usage/cost.
- AI campaign draft node with mandatory per-contact approval, batch approve/reject and approved-draft send.
- Token-based public unsubscribe page, global suppression and List-Unsubscribe headers.
- Optional opt-in open pixel/click tracking with bot separation, per-campaign human opens/clicks and public endpoint rate limiting.
- Dashboard, analytics, CSV/XLSX export.
- Scheduler with manual tasks.
- In-app, Telegram and email notification channels.
- Manual/scheduled backups with secret stripping and staged restore that replaces attachment trees.
- Windows GUI build, icon, manifest, portable zip; macOS build scripts and CI; unsigned Darwin arm64/amd64 cross-compile check.
- Isolated `--demo` mode with idempotent synthetic contacts/template/workflow/campaign seed.
- Documentation suite and Playwright smoke test.

### Performance/fixes during development

- Replaced per-contact import transactions with a single savepoint-based batch; 10k CSV import dropped from minutes to 2.96s.
- Fixed self-deadlocking audit writes inside company/campaign/template/workflow transactions (each audit waited for the write lock).


- DPAPI key material was returned from freed memory.
- `waiting_send` contacts were excluded from the engine due query.
- AI provider SQL used `monthly_budget` instead of `monthly_budget_usd`.
- Analytics returned null model arrays.
- Scheduler local date keys were off by one in UTC+ time zones.

### Known limitations

See `docs/KNOWN_ISSUES.md`: live Google/provider verification, Gmail API minimal scopes, outbound attachments, A/B testing, AI campaign execution, public unsubscribe service, tracking module, macOS signing and 100k-event load proof.
