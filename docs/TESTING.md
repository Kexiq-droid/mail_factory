# Testing

## Commands

```powershell
# Backend
$env:Path = (Resolve-Path '.tools\go\bin').Path + ';' + $env:Path
go test ./...
go vet ./...

# Frontend unit
cd frontend
& 'D:\Programs\npm.cmd' run test
& 'D:\Programs\npm.cmd' run lint

# E2E (starts a fresh app process and uses Edge)
powershell -ExecutionPolicy Bypass -File scripts\run-e2e.ps1

# Builds
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.1.0-dev
```

## What is automated

### Go tests

| Area | Test | Evidence |
|---|---|---|
| Email normalization | `internal/store/validation_test.go` | dots/plus preserved; display names and malformed addresses rejected |
| Template variables/defaults | same | missing variable reporting, default syntax |
| HTML sanitization | same | script/javascript/onclick removed |
| Workflow validation | same | valid graph, cycle, missing edge |
| SMTP/MIME | `internal/mailer/smtp_test.go` | MIME headers/attachments; real TLS SMTP handshake/send against in-process server |
| Import | `internal/importer/parse_test.go`, `service_test.go` | XLSX/CP1251 CSV, header detection, invalid rows, duplicate update mode, permission not granted |
| Campaign engine | `internal/engine/engine_test.go` | persistent enqueue, fake sender, accepted state, one message, completed campaign, reply-safe state |
| API security | `internal/api/server_test.go` | one-time launch, session, CSRF, bad Origin, bad Host, contact create |
| AI client | `internal/ai/ai_test.go` | OpenAI-compatible request/response, prompt rendering |
| Google OAuth | `internal/oauth/oauth_test.go`, `internal/store/oauth_test.go`, `internal/api/server_test.go` | PKCE/state, token exchange/refresh/userinfo, encrypted refresh, one-time state, full start→callback→account creation flow against a local fake provider |
| IMAP TLS | `internal/imapsync/client_test.go`, `client_fetch_test.go` | TLS connect, LOGIN, SELECT/UIDVALIDITY, LIST, UID SEARCH + BODY[] fetch against a local TLS IMAP fake |
| Backup | `internal/backup/service_test.go`, `restore_test.go` | zip archive, DB snapshot, secret removal, attachment replacement |
| Demo seed | `internal/demo/seed_test.go` | idempotent synthetic dataset; contacts have no consent |
| A/B split | `internal/engine/variant_test.go` | deterministic variant, 50/50 bounds, split clamping |
| AI draft | `internal/engine/ai_test.go` | generation, manual approval, approved-draft send, used state |
| Unsubscribe | `internal/api/server_test.go`, `internal/engine/engine_test.go` | public token page, suppression, List-Unsubscribe headers |
| Rate limiter | internal/security/ratelimit_test.go | fixed window and reset |
| Tracking | `internal/api/server_test.go`, `internal/engine/engine_test.go` | pixel, click redirect, event rows, HTML injection, opt-in |
| Load import | `internal/importer/load_test.go` | opt-in 10k contacts / 500 companies; parse/import/list/FTS timings |
| Load events | `internal/store/load_events_test.go` | opt-in 100k outbound messages + 100k delivery events; insert/count timings |
| Analytics load | `internal/api/analytics_load_test.go` | opt-in 100k messages + 100k tracking events; analytics duration/heap |
| Template attachments | `internal/api/server_test.go`, `internal/store/attachments_test.go`, `internal/engine/engine_test.go` | upload/list/delete, blocked executable, version snapshot, MIME delivery; ad-hoc compose upload/delete |
| Mail parsing | `internal/mailservice/service_test.go` | MIME text/attachment, sanitization, unsubscribe class, not-interested class |

### Frontend

- Vitest: formatting, initials, date handling, class merge, spreadsheet-injection helper.
- TypeScript strict: `tsc --noEmit`.
- Playwright smoke: one-time launch, full onboarding incl. company creation, dashboard, contact creation, command palette, theme switch, Google OAuth dialog, navigation across all sections, no browser errors.
- Playwright runs on Microsoft Edge with a freshly built executable and a temporary data directory.

### Actual results in this environment

- `go test ./...` — pass (see `PROGRESS.md` for timestamp).
- `go vet ./...` — pass.
- `npm run lint` — pass.
- `npm run test` — 6 tests pass.
- `scripts/run-e2e.ps1` — 1 end-to-end test passes.
- Windows GUI build — produced successfully with icon/manifest.
- `scripts/build.ps1` — verified later in release pass.
- macOS build — **not executed** on Windows; CI configuration prepared.

## Load test (opt-in)

```powershell
$env:MAILPILOT_LOAD_TEST='1'
go test ./internal/importer -run TestLoadImport10k -v -count=1
```

Measured on this Windows host after the transactional-audit fix:

```
rows=10000 parse=28ms import=2.958s list_first_100=6ms fts_search=1ms total=1
```

The test creates 10,000 contacts and 500 companies in a temporary database. It is skipped in the default suite because it is a measurement, not a fast regression test. A 100,000-message/100,000-event dataset is measured separately (see below); analytics-query and long-running memory profiling are still pending.

### 100k event measurement

```powershell
$env:MAILPILOT_LOAD_TEST='1'
go test ./internal/store -run TestLoad100kEvents -v -count=1
```

Measured on this Windows host:

```
messages=100000 events=100000 insert=3.366s counts=136ms
```

This exercises SQLite inserts/foreign keys/indexes. The analytics query and heap are measured separately below.

### Analytics 100k measurement

```powershell
$env:MAILPILOT_LOAD_TEST='1'
go test ./internal/api -run TestLoadAnalytics100k -v -count=1
```

Measured:

```
messages=100000 events=100000 analytics=425ms sent=100000 opens=50000 clicks=50000 heap_alloc_mb=1.6 sys_mb=19.1
```

With `MAILPILOT_SOAK=1` the same test runs 30 analytics queries: 22.4s, heap 1.6 MB before and after GC. This is a short soak, not a multi-hour run.

## What is intentionally not tested

- Live Google OAuth, Yandex/Mail.ru SMTP/IMAP with real credentials (policy: no real commercial email or paid external calls).
- Live Telegram bot or paid AI provider.
- Long-running soak memory ceilings; analytics query/heap and raw 100k inserts are measured below.
- macOS execution, signing and notarization; Darwin cross-compilation is checked, but not run.
- Windows Authenticode signing.
- External HTTPS tracking service.

## Test data rules

- No real commercial email is sent.
- SMTP tests use an in-process TLS server and a generated certificate.
- Import tests use synthetic contacts.
- Playwright creates a synthetic contact with a timestamped address.
- The test data directory is removed on each E2E run and is outside the user's real data directory.

## Standalone artifact smoke

`scripts/smoke-release.ps1` extracts the portable ZIP, starts the embedded exe with `--demo`, verifies `/api/health`, demo seeding and migrations, and cleans up.

## Cross-compiled macOS check

`scripts/build-macos-cross.ps1` builds Darwin arm64/amd64 binaries and unsigned app ZIPs from Windows. Both builds succeed; neither is executed on macOS.

## Release gate

Do not claim `RELEASE_READY` until:

1. Live provider smoke tests are performed with user-approved credentials.
2. IMAP sync is exercised against a live account; local TLS/UID fetch is already covered by tests.
3. 10k import, 100k raw insert and 100k analytics query are recorded; a long-running soak remains.
4. macOS builds and signing are verified.
5. The known critical gaps in `KNOWN_ISSUES.md` are closed.
