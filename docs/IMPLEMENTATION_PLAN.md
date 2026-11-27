# Implementation Plan

Status legend: ✅ done and verified, 🟡 implemented but not fully verified, ⬜ not implemented.

## Phase 0 — Discovery

- ✅ Environment audit (Windows, portable Go 1.27.4, Node 24, Edge, Python, no system Go/Docker).
- ✅ Empty repository, Git initialized.
- ✅ Architecture, data model, security model, design system, backlog.
- ✅ Acceptance criteria and risk register.

## Phase 1 — Foundation

- ✅ Go module, package layout, embedded frontend.
- ✅ SQLite WAL, schema migration runner, quick check.
- ✅ Data directory resolution for Windows/macOS.
- ✅ Single instance, ephemeral loopback listener, browser launch.
- ✅ One-time launch token, session cookie, CSRF, Host/Origin, CSP.
- ✅ Structured rotated logging, audit log.
- ✅ SSE event bus, heartbeat/presence, safe pause.
- ✅ React shell/sidebar/topbar/command palette/themes.
- ✅ Windows GUI build with icon/manifest.

## Phase 2 — CRM

- ✅ Contacts, companies, tags, statuses, custom fields, saved views.
- ✅ Permissions and evidence basis; import defaults to unknown.
- ✅ Global suppression list, opt-out handling.
- ✅ Excel/XLS/CSV parser, header detection, import wizard.
- ✅ Duplicate modes, custom fields, error report.
- ✅ Server pagination, table/kanban, bulk actions, export.
- ✅ 10k import/list/FTS measured; 🟡 saved-view UI and 100k events.
- ⬜ Company custom-field editor, advanced segment builder.

## Phase 3 — Email core

- ✅ SMTP adapter with TLS/STARTTLS, MIME builder, local TLS integration test.
- ✅ Gmail/Yandex/Mail.ru presets.
- ✅ Account CRUD, limits, schedule, test connection.
- ✅ Secrets encrypted (DPAPI Windows; keyfile fallback elsewhere).
- ✅ Google desktop OAuth with PKCE, encrypted refresh and XOAUTH2 SMTP/IMAP (mock-tested, not live-verified).
- ✅ IMAP client, UIDVALIDITY cursor, bounded first sync, MIME parser.
- ✅ Inbound attachments, HTML sanitization, threading/classification.
- ✅ Three-pane mailbox, reply/compose, read/archive/delete.
- 🟡 IMAP sync against a real TLS server (not executed).
- 🟡 Live Google verification and Gmail API/minimal-scope adapter.
- ✅ Campaign template attachments and compose/reply selection from the template library. Folder flags/IDLE pending.
- ⬜ macOS Keychain.

## Phase 4 — Campaign engine

- ✅ Templates with versioning/variables/preview.
- ✅ Per-version template attachments with size/type limits and campaign delivery.
- ✅ Campaign CRUD/start/pause/resume/cancel/duplicate/archive.
- ✅ Persistent outbound queue, idempotency, leases, stable Message-ID.
- ✅ Work hours, global/account/hour limits, min interval, warmup caps.
- ✅ Rechecks for permission/suppression/reply/campaign/account.
- ✅ DeliveryUnknown manual resolution.
- ✅ Reply stops sequence.
- ✅ React Flow workflow builder + server graph validation.
- ✅ A/B template selection on send nodes with deterministic split and variant analytics.
- ✅ Campaign version and template version snapshot.
- 🟡 Campaign wizard test-send/segment builder; A/B guardrails.
- ✅ AI draft node with approval gate; ⬜ batch approval and advanced conditions.
- ✅ Token-based unsubscribe endpoint and headers; ⬜ hosted HTTPS service.

## Phase 5 — Deliverability

- ✅ SPF/DMARC/MX/DKIM-known-selector checks.
- ✅ Transparent Account Health Score and snapshots.
- ✅ Warmup toggle and caps.
- 🟡 Automated staged warmup ramp and scheduled health recompute.
- ⬜ Provider FBL/blocklist integrations.

## Phase 6 — AI

- ✅ OpenAI-compatible provider manager, encrypted keys.
- ✅ Prompt library with versions, variables, knowledge base.
- ✅ Generation API with limits, concurrency, token/cost usage.
- ✅ Prompt-injection guard, field allow-list, no secrets.
- ✅ UI for providers/prompts/knowledge/playground.
- 🟡 AI reply classification endpoint and bulk draft approval.
- ⬜ Gmail API data-policy gate (because Gmail API itself is not implemented).

## Phase 7 — Analytics/Notifications/Backup

- ✅ Dashboard from real data.
- ✅ Campaign/account/template/AI analytics + CSV/XLSX export.
- ✅ In-app notifications, Telegram/email channels, dispatcher.
- ✅ Scheduler calendar and manual tasks.
- ✅ Backup with sanitized DB + attachments, retention, staged restore.
- ⬜ A/B testing.
- ⬜ Optional external tracking module.
- ⬜ Daily/weekly summary scheduler and Telegram grouping/rate-limit tuning.

## Phase 8 — Release

- ✅ Security/API/unit/backup tests, frontend tests, Playwright smoke.
- ✅ Windows GUI portable build.
- ✅ macOS build scripts + CI matrix configuration.
- 🟡 Performance measurements at target scale.
- ⬜ macOS build execution, code signing, notarization.
- ⬜ Windows Authenticode.
- 🟡 User guide/docs complete.
- **Release status: CORE_READY**
