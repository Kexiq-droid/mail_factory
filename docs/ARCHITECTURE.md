# Architecture

## Runtime shape

```
┌──────────────────────────── Windows/macOS host ────────────────────────────┐
│                                                                            │
│  MailPilot.exe / MailPilot.app                                             │
│  ├─ portable Go runtime (no Node/Go needed by end user)                    │
│  ├─ embedded React SPA (Go embed)                                          │
│  ├─ loopback HTTP server 127.0.0.1:<ephemeral>                              │
│  ├─ SQLite (WAL) + migrations                                              │
│  ├─ engine: campaign progression, persistent outbound queue, limits        │
│  ├─ mail sync: IMAP INBOX, MIME parser, reply matcher                      │
│  ├─ notifier: in-app, Telegram, email channel                              │
│  ├─ backup: SQLite snapshot + attachments zip                              │
│  └─ local files: attachments, cache, logs, backups, tmp                    │
│                                                                            │
│  Browser ── session cookie + CSRF ── HTTP/SSE ── 127.0.0.1 only            │
└────────────────────────────────────────────────────────────────────────────┘
```

No external server is required. The application never listens on a LAN interface. Internet access is used only for mail servers, DNS checks, Telegram and user-configured AI providers.

## Startup sequence

1. Parse flags/data directory (`%LOCALAPPDATA%\MailPilot` or `~/Library/Application Support/MailPilot`).
2. Create directories with restrictive permissions.
3. Acquire single-instance file lock.
4. Initialize the platform secret vault.
5. Apply a staged restore, if present (before opening the database).
6. Open SQLite, enable WAL/foreign keys/busy timeout, run migration runner, quick integrity check.
7. Bind `127.0.0.1:0` or a requested development port.
8. Start API server, engine, mail sync and notification dispatcher.
9. Open the browser with a one-time launch URL.
10. On exit: pause engine, cancel background contexts, close HTTP server, close SQLite, remove runtime metadata.

## Backend packages

| Package | Responsibility |
|---|---|
| `cmd/mailpilot` | flags, lifecycle, single instance, browser launch, wiring |
| `internal/config` | platform directories, version, path safety |
| `internal/logging` | bounded rotating structured logs |
| `internal/database` | SQLite connection, migrations, VACUUM INTO snapshot |
| `internal/security` | DPAPI/keyfile vault, sessions, CSRF, presence, headers |
| `internal/store` | typed domain data access and invariants |
| `internal/importer` | XLSX/XLS/CSV parsing, header detection, import commit |
| `internal/mailer` | MIME builder and TLS SMTP client |
| `internal/imapsync` | IMAP connection, incremental fetch |
| `internal/mailservice` | MIME parsing, threading, reply detection, classification |
| `internal/engine` | campaign runner, queue sender, limits, work windows |
| `internal/deliverability` | DNS checks and health scoring |
| `internal/ai` | OpenAI-compatible client, context builder, budget/usage |
| `internal/notify` | Telegram/email dispatch |
| `internal/backup` | backup/restore staging and secret stripping |
| `internal/api` | REST/SSE, security middleware, static SPA |
| `internal/web` | embedded frontend assets |

## Campaign execution

Campaign contact state machine:

```
active ──▶ waiting_send ──▶ active ──▶ waiting ──▶ ... ──▶ completed
   │            │                         │
   │            └── failed/unknown ───────┘
   └── replied/stopped/manual_review
```

1. `StartCampaign` validates the workflow, snapshots nodes/edges/template versions and creates `campaign_versions`.
2. The engine periodically selects due `campaign_contacts` and executes the current node.
3. A send node renders a frozen template version for the contact, chooses an eligible account, and inserts a unique `outbound_messages` row. Content is stored before sending.
4. The queue worker claims messages with a lease (`status=sending`, `lease_until`). Idempotency key prevents duplicate rows; stable `Message-ID` is stored.
5. Before SMTP, the sender re-checks suppression, permission, account/campaign state, reply state, work window, global/account limits and minimum interval.
6. SMTP result maps to `accepted`, `deferred`, `failed` or `delivery_unknown`. Unknown is never auto-retried.
7. Accepted messages advance the campaign on the next tick. A reply stops pending messages and marks the contact replied.

Graph validation rejects cycles, unreachable nodes, multiple starts, missing ends, missing outgoing edges and unsupported node types.

## Mail synchronization

- INBOX only in the current build; folder records and local folder filters are supported.
- State: `(account_id, folder, uid_validity, last_uid)`.
- UIDVALIDITY change resets the UID cursor and re-fetches a bounded first-sync window.
- Message-ID is unique per account; duplicates are skipped.
- MIME parts are parsed with `go-message`; HTML is sanitized; attachments are size-capped and stored under the data directory.
- Reply matching uses In-Reply-To, References, outbound Message-ID, sender address and campaign/contact identifiers. Subject matching alone is not used.
- Auto-replies, out-of-office and DSN/bounces are distinguished from human replies.
- Classification is deterministic rules first; AI classification is optional and never required for unsubscribe handling.
- Unsubscribe/complaint creates a suppression and stops pending messages.

## Frontend

- React Router with a persistent shell: sidebar, topbar, command palette, theme menu, notifications, queue/presence banner.
- TanStack Query with SSE invalidation and a 20-second heartbeat.
- Server-side pagination for contacts; TanStack Table for selection/sorting hooks.
- All HTML from email is rendered in a sandboxed iframe with a restrictive `srcDoc` CSP. External images are opt-in.
- No CDN dependencies; fonts are bundled via Fontsource.
- Current bundle is intentionally a single large JS chunk. Code splitting is a backlog item.

## Data and secrets

- Secrets are encrypted before persistence with OS user protection. The database stores ciphertext only.
- Ordinary backups null out `email_accounts.secret_ref`, `ai_providers.api_key_ref`, notification channel secrets and OAuth verifiers. Restore therefore requires reauthorization.
- API keys/passwords are never returned by list/detail endpoints.
- AI context is assembled field-by-field; it never includes mail passwords, OAuth tokens or the full contact database.

## Concurrency

- SQLite WAL with 4 pooled connections and busy timeout.
- Queue claim is a single `UPDATE ... RETURNING` transaction.
- Scheduled work is persisted in SQLite; in-memory state is only an optimization.
- Engine is the only writer of campaign progression; mail sync can update reply states independently.
- Single-user assumptions keep the write model simple; multi-user/cloud sync is explicitly out of scope.

## Failure model

- App crash: queue rows keep statuses/leases; expired leases are retried for safe states. `DeliveryUnknown` stays manual.
- Browser closed: presence timer pauses sending after a grace period; reopening requires explicit resume.
- No internet: SMTP errors become deferred; IMAP failures mark the account error and stop automatic sends until a successful sync.
- Restore: staged copy applied on next start; sending stays disabled until verified.
- macOS/Windows secret vault: Windows DPAPI implemented; non-Windows uses restricted key file pending Keychain adapter.
