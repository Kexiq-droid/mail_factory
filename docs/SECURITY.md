# MailPilot — Security

> Status: local core. Gmail OAuth is implemented and mock-tested, but not live-verified with Google credentials. See `KNOWN_ISSUES.md`.

## Threat model

MailPilot runs on a single-user workstation. The main threats are:

1. Another local process or browser origin trying to reach the loopback API.
2. Malicious HTML or attachments in inbound email.
3. Leakage of mail passwords, OAuth tokens or AI keys into SQLite, logs, backups or AI prompts.
4. Accidental or malicious mass sending, duplicate sends, or sends after user shutdown.
5. Prompt injection via inbound mail, imports or websites.
6. Credential theft from a copied data directory or backup.
7. DNS rebinding and CSRF against the local server.

A compromised OS account is outside the achievable boundary: any same-user malware can read process memory and the user's DPAPI secrets. The app documents this rather than claiming protection against an administrator-level attacker.

## Launch and local API

- HTTP binds only `127.0.0.1` (IPv4) and an ephemeral port by default.
- Remote address must be loopback.
- Host must equal the actual listener host/port; `localhost` with the same port is accepted for developer convenience. Other hostnames are rejected (DNS rebinding).
- Origin must match the request host when present.
- One-time launch token is random, valid for 10 minutes and consumed on first use.
- Session cookie is HttpOnly, SameSite=Lax, path=/, 12-hour sliding expiry. Lax is required so the OAuth callback can arrive as a top-level cross-site redirect; all mutating `/api` requests still require the CSRF header. It is not `Secure` because loopback HTTP is used.
- Every mutating request requires a constant-time comparison of `X-CSRF-Token`.
- The OAuth callback is a GET navigation validated by a one-time, short-lived `state` and PKCE; it does not bypass the session requirement.
- No CORS headers are emitted. There is no `Access-Control-Allow-Origin: *`.
- CSP: `default-src 'self'`, scripts self only, styles self + inline, images self/data/blob, fonts self/data, connect self, frames self/blob, object none, base-uri none, frame-ancestors none.
- Additional headers: `X-Content-Type-Options`, `Referrer-Policy`, `X-Frame-Options: DENY`, COOP, CORP, restrictive Permissions-Policy.
- Static assets are public within the loopback origin; `/` requires a session and otherwise shows a launch-required page rather than transparently issuing a token.

## Secrets

- Windows: random 32-byte installation key protected with DPAPI (`CryptProtectData`) for the current user; secrets are AES-256-GCM encrypted with per-secret nonces.
- macOS/Linux: random key stored in a mode-0600 key file under the app data directory. **macOS Keychain is not implemented yet.** This is a known gap and is listed in `KNOWN_ISSUES.md`.
- No hard-coded keys, default passwords or fallback plaintext.
- Mail account passwords and AI API keys are write-only through the API; list endpoints expose only a `has_secret` flag.
- Google OAuth tokens are stored as an encrypted JSON bundle. The access token is refreshed automatically before expiry; the refresh token never leaves the vault except to the Google token endpoint.
- The Google OAuth client secret is encrypted in `oauth_clients.client_secret_ref`.
- Secrets are excluded from logs. Error messages from providers are truncated and can include provider text; users should avoid placing secrets in prompts.

## Google OAuth

- Desktop OAuth flow: loopback redirect, PKCE S256, one-time state, access_type=offline, prompt=consent.
- Scope: `openid email https://mail.google.com/` because this build uses IMAP/SMTP XOAUTH2 rather than Gmail API. A public product must complete Google verification and/or implement a Gmail API adapter with minimal scopes.
- Token endpoint: HTTPS only, client secret included only if configured.
- Refresh is guarded by a process-wide mutex and persisted encrypted.
- The callback requires an existing loopback session; the state is consumed once and expires after 10 minutes.
- The UI shows the exact redirect URI and requires an explicit user action to start the Google flow.
- No Google credentials are bundled. Without a user-configured OAuth client the flow is disabled.
- Live Google verification is **not** performed in this development environment.

## Backups

- `VACUUM INTO` creates a consistent SQLite snapshot.
- Before zipping, account secrets, AI keys, notification secrets, Google OAuth token bundles and OAuth verifiers are nulled in the snapshot.
- Restore requires restart; restored data forces `sending.enabled=false`, `sending.resume_required=true`.
- Restore archive paths are validated against traversal, uncompressed size is capped and the DB is `quick_check`ed.
- Restoring an old copy cannot itself re-send already sent messages because sending is disabled; the user must compare mail state before enabling.

## Inbound mail

- Treated as untrusted data.
- HTML sanitized with a strict allow-list server-side.
- Rendered in an iframe with `sandbox` (no scripts/forms/popups) and a `srcDoc` CSP.
- External images blocked unless explicitly enabled.
- Links are not opened inside the message frame.
- Attachments are stored outside the DB, path-checked under the data root, size-limited (25 MB each, 40 MB total per message), served as downloads with `nosniff` and safe content disposition.
- No automatic execution of attachments. No file open API exists.
- Raw `.eml` stored under `attachments/inbound` with restrictive permissions.
- Header/message parsing rejects oversized messages (50 MB cap in IMAP fetch).

## Outbound template attachments

- Upload is limited to 25 MB per file, 40 MB per template version and 10 files.
- Filenames are reduced to a safe basename; storage paths are generated under the data directory and checked with `SafeJoin`.
- Executable/script and macro-enabled Office extensions are blocked. SVG/HTML uploads are stored as `application/octet-stream`.
- Ad-hoc compose/reply uploads use the same 25 MB/blocked-extension rules and are cleaned after 24h. Files are not antivirus-scanned; operators remain responsible.
- Deleting an attachment is refused while an outbound message using it is pending/scheduled/deferred/sending.
- Files are referenced by template version, so a running campaign keeps the attachments frozen at launch.

## Public unsubscribe

- Each campaign message gets a 32-byte random capability token; no email address is exposed in the URL.
- `/u/{token}` is the only path exempt from the loopback Host check; it has no session and no API access. Tokens are one-time and idempotent; public /u/ and /t/ endpoints use a 120-request/minute in-memory limiter keyed by capability token (IP for invalid tokens) plus token entropy.
- POST applies a global suppression, withdraws contact permission and cancels pending campaign messages.
- Header injection is prevented; the URL uses only the configured HTTPS base.
- The app does not expose itself publicly. A user-provided HTTPS reverse proxy/tunnel is required; without one, no header is added.
- No tracking pixels or click redirects are added.

## Tracking

- Disabled by default; requires explicit `tracking.enabled=true` and a public HTTPS URL.
- Open/click tokens are 24-byte capability values; click targets are restricted to http/https and stored server-side.
- No open/click records are created when tracking is disabled.
- Bot user agents are stored with `is_probably_bot`; they are not silently discarded.
- Tracking is privacy-sensitive; enable it only with a lawful basis and clear notice.

## CSV/Excel and formula injection

- Import reads values, never executes formulas.
- CSV export prefixes cells starting with `= + - @`, tab or carriage return with an apostrophe.
- XLSX export uses string cell writes, not formulas.
- Uploaded file size is capped (25 MB); XLSX is parsed, not executed; sheet count is bounded.

## SSRF

- The website-analysis module is not implemented, so there is no user-controlled outbound URL fetcher in this build.
- DNS checks use the OS resolver for domain names only, not arbitrary URLs.
- AI base URLs and the Google OAuth token endpoint are fixed/configured provider endpoints; no arbitrary URL is proxied through an app server.
- OAuth endpoints are constants in code; tests can inject loopback endpoints only in-process.

## AI and privacy

- The provider receives only the selected contact fields, company fields, selected knowledge items and sender profile.
- The app never sends account passwords, OAuth tokens, API keys, full contact database dumps or unrelated mail.
- System prompt includes an explicit prompt-injection rule; email/imported/knowledge text is wrapped and labelled as DATA.
- Generated text is stored as a draft (`reviewed=0`); no API path sends AI output automatically.
- Usage/cost is tracked per provider; daily/monthly limits are checked before calls.
- Gmail API data policy: this build uses IMAP/SMTP XOAUTH2, not Gmail API. A future Gmail API adapter must gate AI transfers separately.

## Logging

- Structured JSON logs rotated at 10 MB with two previous files.
- No request bodies or secrets are logged.
- Audit log records actions and identifiers, not message bodies or credentials.
- Error pages do not echo arbitrary HTML.

## Remaining security work

- macOS Keychain integration.
- Live Google OAuth verification and a Gmail API minimal-scope adapter.
- Signed public unsubscribe links (requires external HTTPS service, explicitly not deployed).
- IMAP folder flag synchronization and IDLE.
- Full CSP nonce-based style policy (inline styles are required by the email preview and design system).
- Security review of dependency versions in CI.
