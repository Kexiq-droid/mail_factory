# MailPilot — Product Requirements and Scope

This document is the maintained implementation contract. It condenses the original master brief and records what is actually delivered.

## Product

MailPilot is a single-user, local-first desktop-class web application for B2B email outreach. It runs as one Go executable, opens the system browser, stores data in SQLite and local files, and requires no external server, Docker, PostgreSQL, Redis, Electron, or Node.js at runtime.

The working name is not part of the architecture. User-visible branding is isolated in the frontend and configuration constants.

## Supported target environment

| Area | Target |
|---|---|
| OS | Windows 10/11 x64; macOS Intel and Apple Silicon |
| Users | One local user |
| Mail accounts | Up to 20 SMTP/IMAP accounts |
| Contacts | Up to 10,000 active contacts |
| Inbound | At least 500 messages/day |
| Outbound | Configurable global cap, initial default 500/day, always limited by provider/account rules |
| Storage | Local only; no mandatory cloud |
| UI language | Russian; i18n-ready resource architecture |
| Themes | Light, dark, system |

## Delivered vertical slices

### Foundation

- Go 1.27, `net/http`, `embed`, SQLite WAL, versioned migrations, structured logs.
- Loopback-only HTTP server on an ephemeral port.
- Single-instance lock, one-time launch token, HttpOnly session cookie, CSRF token, Host/Origin checks, CSP, no CORS.
- Manual shutdown API and UI.
- Background engine, presence monitoring, SSE event stream.
- React 19 + TypeScript strict + Vite + Tailwind + Radix/shadcn-style primitives + TanStack Query/Table + React Flow + Recharts + Tiptap.
- Automatic browser opening on launch.

### CRM

- Contacts, companies, tags, statuses, custom fields, permissions, suppression list, timeline, saved views API.
- Excel/CSV import wizard with header detection, mapping, duplicate modes, validation report.
- Import never grants marketing consent.
- Export with formula-injection protection.
- Kanban and table views; server pagination; bulk operations.

### Email core

- Provider presets for Gmail, Yandex, Mail.ru and generic SMTP/IMAP.
- TLS-only SMTP (465 implicit TLS, 587 STARTTLS), TLS-only IMAP.
- Secrets encrypted with Windows DPAPI or a restricted per-installation key fallback on other platforms.
- SMTP connection test and explicit-confirmation test message.
- IMAP incremental sync, UIDVALIDITY handling, message MIME parsing, attachments, HTML sanitization, reply matching, deterministic classification.
- Built-in three-pane mail client, reply/compose, local read/archive/delete flags, attachment download.
- Gmail OAuth desktop flow with PKCE S256, loopback redirect and encrypted token refresh is implemented and mock-tested; live Google credentials/verification were not available. Gmail app-password and IMAP XOAUTH2 paths exist; the Gmail API adapter is not implemented.
- SMTP/IMAP providers are unverified against live Yandex/Mail.ru/Gmail accounts.

### Campaign engine

- Templates with HTML/text, variables, versions, preview on real contacts.
- Template attachments up to 25 MB each / 40 MB per version / 10 files, frozen per template version; dangerous executable/Office-macro extensions blocked.
- Campaigns, audiences, account selection, draft/start/pause/resume/cancel/archive, version freeze.
- Visual workflow editor (React Flow) with validation, cycle rejection, start/end requirements.
- Persistent outbound queue in SQLite with idempotency keys, leases, attempts, backoff, SMTP result states.
- Work hours, daily/hourly limits, minimum interval, warmup caps.
- Re-check of suppression, permission, reply state, campaign and account state before every send.
- DeliveryUnknown is never automatically retried; a manual resolve action exists.
- Reply stops pending sequence messages.

### Deliverability

- SPF/DMARC/MX checks; DKIM only for known selectors and explicitly labelled unknown otherwise.
- Transparent Account Health Score with factor list and "insufficient data" state.
- Health snapshots and DNS check API.
- Warmup toggle and conservative caps; no fake warmup networks or engagement manipulation.

### AI

- OpenAI-compatible provider manager: DeepSeek, OpenAI, OpenRouter, custom base URL, local compatible endpoints.
- Encrypted API keys, per-provider concurrency, daily request limit, monthly budget, token/cost accounting.
- Prompt library with versions, system/user prompts, variables, test generation.
- Knowledge base with local search and explicit selection.
- Prompt-injection guard: context is untrusted DATA and cannot issue instructions.
- AI does not send mail directly. The campaign AI node generates a per-contact draft, pauses for approval, and only an approved draft can be enqueued by a `use_ai_draft` send node.

### Notifications, analytics, scheduler, backup

- In-app notification center and SSE updates.
- Telegram channel with token validation, test message, event filtering, retry attempts.
- Email notification channel using a selected SMTP account.
- Dashboard and analytics from real data; CSV/XLSX export.
- Calendar of outbound messages and manual tasks.
- Manual and scheduled SQLite-aware backups; secret fields stripped; staged restore applied on next start with sending disabled.
- Health/usage counters, audit log.

## Deliberate non-goals for this build

- No cloud sync, licensing server, payments, multi-user mode or public API.
- No external infrastructure may be deployed by the agent.
- Outbound attachments are supported for campaign templates and compose/reply via the template library or a direct ad-hoc upload.
- Demo mode is isolated and seeded; no fake email provider support. Adapters that could not be tested are marked as unverified.
- Optional open/click tracking is implemented with explicit opt-in, public HTTPS base URL, capability tokens and no fake data when disabled.
- One-click unsubscribe uses 32-byte capability tokens and /u/{token}; it requires a user-provided HTTPS tunnel.
- A/B testing is available on campaign send nodes: deterministic hash split, two frozen template versions, 1–99% share, variant-level analytics.

## Acceptance criteria status

| Criterion | Status |
|---|---|
| Launch without dev environment | Windows GUI build verified locally; macOS not executed |
| Browser opens automatically | Implemented; verified in dev with local browser |
| Data survives restart | SQLite verified by tests and restart smoke checks |
| Excel import | Implemented and covered by parser/import tests |
| 10,000 contacts | 10k import 2.958s; 100k events insert 3.366s; 100k analytics 425ms |
| Up to 20 accounts | Schema supports; no scale test |
| Provider adapters | Generic SMTP/IMAP implemented; Gmail OAuth implemented + mock-tested; live providers unverified |
| Safe allowed sending | Engine checks and local TLS SMTP test |
| Inbound sync | Implemented; IMAP server integration not executed |
| Templates/variables | Implemented and tested |
| Template attachments | Implemented, version-frozen, API/engine tested; compose/reply supports library and ad-hoc uploads |
| A/B testing | Implemented for send nodes; deterministic split + variant analytics |
| Campaigns/workflows | Implemented and engine-tested |
| Queue survives shutdown | SQLite queue; restart recovery path implemented |
| DeliveryUnknown no auto-retry | Implemented and engine-tested behavior path |
| Reply stops sequence | Implemented in sync and engine |
| Global suppression | Implemented |
| Deliverability | Implemented, no provider reputation claims |
| AI provider/prompt | Implemented, external calls require user key |
| Notifications/Telegram | Implemented; Telegram not tested with live bot |
| Analytics/reports | Implemented |
| Backup/restore | Implemented and backup sanitization tested |
| Secrets protected | DPAPI verified on Windows; macOS Keychain not implemented (keyfile fallback) |
| Critical automated tests | Go/API/unit/backup tests pass; Playwright smoke passes |
| Platform builds | Windows verified; macOS arm64/amd64 cross-compiled unsigned, not executed |
| Release status | **LOCAL_RC_READY**, not RELEASE_READY |

## Delivery policy

- Only contacts with `permission_status = granted` can be used by the campaign sender.
- Suppression is checked immediately before sending.
- A bounce/unsubscribe/complaint creates or reinforces a suppression entry.
- Imported contacts start as `unknown`.
- Manual removal of a suppression requires a documented reason and is audited.
