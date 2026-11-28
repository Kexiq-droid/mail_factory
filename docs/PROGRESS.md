# Progress

Last updated: 2026-11-27 (Asia/Bangkok)
Release status: **LOCAL_RC_READY** — not `RELEASE_READY`; see `KNOWN_ISSUES.md`.

## Local RC scope

**Included and verified on Windows:**

- portable one-file GUI build, demo seed, migrations, CRM, import, templates, attachments, campaigns, queue, A/B, AI drafts with approval, mail client, deliverability, analytics, tracking, unsubscribe, notifications and backups;
- Go/API/unit tests, frontend Vitest/lint, Playwright E2E and standalone ZIP smoke.

**Not verified in this environment (external constraints):**

- live Gmail OAuth, SMTP/IMAP providers and Telegram;
- macOS runtime, signing/notarization;
- antivirus scanning;
- a multi-hour memory soak;
- a hosted public unsubscribe/tracking endpoint.

This is a local RC for evaluation, not a production release.

## Current stage

Phase 8 (release preparation) is complete for a Windows local RC. Foundation, CRM, email core (including Google desktop OAuth), campaign engine, deliverability, AI, analytics, scheduler, notifications and backup are implemented. The remaining work is external verification, platform signing, performance proof and a small set of completeness items.

## Completed

### Foundation

- Portable Go 1.27.4 toolchain installed under `.tools/` (not required by end users).
- Go module, package layout, embedded SPA, Vite production build.
- SQLite WAL with foreign keys, busy timeout, versioned migrations, quick integrity check, `VACUUM INTO` snapshots.
- Data directories for Windows/macOS/Linux, restrictive permissions.
- Loopback-only ephemeral HTTP server, single-instance lock, automatic browser launch.
- One-time launch token, HttpOnly SameSite=Lax session, CSRF header, Host/Origin validation, DNS-rebinding rejection, CSP/security headers.
- Structured rotating logs, audit trail, graceful shutdown, shutdown API/UI.
- SSE events, browser presence heartbeat, automatic safe pause after all tabs close, explicit resume.
- Windows resource icon/manifest, hidden-console production build.

### Demo

- `--demo` uses a separate data directory and seeds three contacts, one company, one template, one workflow and a draft campaign. Contacts have no consent and no account is connected; seeding is idempotent.

### CRM

- Contact/company CRUD, statuses, tags, custom fields, permissions, saved views API.
- Excel/XLS/CSV import, RU/EN header detection, mapping, duplicate modes, custom fields, error report.
- Import always sets permission unknown.
- Suppression list with audited manual removal.
- Contact table (TanStack), Kanban, detail drawer, timeline, bulk actions, CSV export.
- FTS5 contact search with triggers.

### Email

- SMTP TLS and STARTTLS adapter, stable Message-ID, MIME alternative/attachments builder.
- Gmail/Yandex/Mail.ru presets and custom SMTP/IMAP.
- DPAPI secret vault on Windows; keyfile fallback elsewhere.
- Account CRUD, limits, work schedule, test connection, explicit test email.
- Google desktop OAuth with PKCE S256, loopback redirect, one-time state, encrypted token bundle and automatic refresh; SMTP/IMAP XOAUTH2.
- IMAP fetch with UIDVALIDITY reset and bounded first sync.
- MIME parser, sanitization, inbound attachment storage, reply matching, auto-reply/bounce detection, deterministic classification.
- Three-pane inbox, reply/compose, read/archive/delete, manual classification, attachment download.

### Campaigns

- Templates with variable validation, defaults, versions, Tiptap editor and real-contact preview.
- Per-version template attachments (25 MB/file, 40 MB/version, 10 files) with blocked executable types, version copy, API/UI, campaign delivery, compose/reply library selection and ad-hoc uploads (24h cleanup).
- Campaign CRUD, audience/account selection, start/pause/resume/cancel/duplicate/archive.
- Campaign version snapshot and frozen template versions.
- React Flow workflow builder with validation: one start, end required, no cycles, no unreachable/dead-end nodes.
- A/B testing on send nodes: deterministic per-contact split, two frozen template versions, configurable 1–99% share, variant-level analytics.
- Persistent outbound queue with unique idempotency key, lease, attempts, stable Message-ID, work windows, min interval, global/account limits, warmup caps.
- DeliveryUnknown manual resolution (accept/retry/cancel).
- Reply cancels pending messages and stops sequence.
- Engine test verifies accepted send, single message, completed campaign.

### Deliverability/AI/analytics

- SPF/DMARC/MX/DKIM-known-selector checks.
- Explainable Account Health Score and snapshots.
- AI providers (OpenAI-compatible), prompts, knowledge base, generation, usage/cost, limits, encrypted keys, prompt-injection guard.
- AI campaign node: per-contact draft generation, single and batch approval, campaign detail review UI, approved-draft send path.
- Public unsubscribe: capability tokens, `/u/{token}` confirmation page, global suppression, pending cancellation and List-Unsubscribe headers (requires HTTPS tunnel).
- Optional tracking: opt-in pixel/click tokens, rewritten links, human/bot-separated analytics totals (disabled by default).
- Dashboard and analytics endpoints from real data; CSV/XLSX export.
- Scheduler month view and manual tasks.
- In-app notifications, Telegram/email channels, dispatcher.
- Manual/automatic backup, secret stripping, staged restore, retention.

### Release

- Windows portable build script and verified artifact: `dist/MailPilot-0.2.0-rc.1-windows-x64-portable.zip`.
- macOS build script + iconset + CI matrix prepared.
- Go/API/unit/backup tests, frontend Vitest, Playwright E2E.
- Documentation suite and screenshots.

## Verification actually performed

| Check | Result |
|---|---|
| `go test ./...` | pass (all packages) |
| `go vet ./...` | pass |
| `go fmt ./...` | applied, no remaining formatting changes |
| `npm run lint` (tsc strict) | pass |
| `npm run test` (Vitest) | 6 tests pass |
| Playwright E2E | 1 smoke test passes: full onboarding incl. company creation, contact creation, palette, theme, all routes, no browser errors |
| Windows frontend + Go build | pass |
| Windows GUI build with icon/manifest | pass |
| Windows portable zip | pass (`dist/MailPilot-0.2.0-rc.1-windows-x64-portable.zip`) |
| Production exe smoke | started from `dist`, `/api/health` returned `status=ok`, version `0.2.0-rc.1` |
| Standalone ZIP smoke | pass: extracted, `status=ok`, demo seed ready, migrations applied |
| Backup sanitization test | pass |
| Local TLS SMTP send test | pass |
| Google OAuth mock flow | pass (PKCE/state, exchange, refresh, callback, account creation) |
| IMAP TLS integration | pass (TLS connect, LOGIN, SELECT, LIST, UID SEARCH + BODY[] fetch) |
| Demo seeding | pass: three contacts/one company/one template/one campaign; second seed is idempotent |
| Restore attachments | pass: old files replaced, recovery copy isolated |
| DPAPI recovery | pass: unreadable key preserved, new key generated |
| Template attachments | pass: upload/list/delete, blocked executable, version snapshot, fake-sender MIME delivery |
| A/B split | pass: deterministic distribution test (1000 contacts, 50/50 within bounds) |
| AI draft flow | pass: generation → manual approval → queued send → used |
| Unsubscribe | pass: public page, one-time token, suppression, List-Unsubscribe headers |
| Tracking | pass: pixel, 302 redirect, event rows, HTML injection; human/bot metrics; disabled by default |
| Rate limiter | pass: fixed window and reset; public endpoints keyed by token |
| Real SMTP/IMAP provider test | not performed (no credentials; policy) |
| macOS build | cross-compiled arm64/amd64 only; not executed or signed |
| Code signing/notarization | not performed (no certificates) |
| 10k-contact load test | pass: 10,000 rows imported in 2.958s; list 6ms; FTS 1ms (opt-in test) |
| 100k-event load test | pass: 100,000 messages + 100,000 events inserted in 3.366s; counts 136ms |
| 100k analytics | pass: 425–714ms; heap 1.6 MB, sys 19.1 MB after GC |
| Analytics soak | pass: 30 queries / 22.4s; heap 1.6→1.6 MB |

Final Windows artifacts at verification time:

```
portable zip : 66c334fddd6186422d62b566a00dc7fda841e4a7818e2e2c99e22d1692d46aca
MailPilot.exe: 0742d717fdf47e6c3c8ab93f3af95a9bda7ff6eac08e9d150fedda09fa9ae62b
```

Hashes change whenever the frontend bundle or Go code changes; always use the current `dist/*.sha256` file, not this snapshot, for distribution.


## Current known limitations

See `docs/KNOWN_ISSUES.md`. Gmail OAuth is implemented and mock-tested but not live-verified; Google app verification/Gmail API minimal scopes, live providers/IMAP, hosted unsubscribe/tracking tunnel, macOS signing and long-running soak memory proof remain.

## Next concrete action

1. Perform user-approved live Google OAuth verification and test token refresh/revocation (P0).
2. Decide on Gmail API minimal-scope adapter vs IMAP XOAUTH2 for public distribution (P0).
3. Run user-approved live SMTP/IMAP smoke tests (P0); local TLS integration tests exist.
4. Run a long-running soak memory test at 100k (P0); analytics query is measured at 425ms.
5. Execute macOS build on a Mac runner; sign/notarize if credentials are available.
6. Evaluate a hosted unsubscribe/tracking service and add an AI auto-approval policy.
