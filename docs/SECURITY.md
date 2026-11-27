# Security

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
- Session cookie is HttpOnly, SameSite=Strict, path=/, 12-hour sliding expiry. It is not `Secure` because loopback HTTP is used; the browser is instructed not to expose it to other origins.
- Every mutating request requires a constant-time comparison of `X-CSRF-Token`.
- No CORS headers are emitted. There is no `Access-Control-Allow-Origin: *`.
- CSP: `default-src 'self'`, scripts self only, styles self + inline, images self/data/blob, fonts self/data, connect self, frames self/blob, object none, base-uri none, frame-ancestors none.
- Additional headers: `X-Content-Type-Options`, `Referrer-Policy`, `X-Frame-Options: DENY`, COOP, CORP, restrictive Permissions-Policy.
- Static assets are public within the loopback origin; `/` requires a session and otherwise shows a launch-required page rather than transparently issuing a token.

## Secrets

- Windows: random 32-byte installation key protected with DPAPI (`CryptProtectData`) for the current user; secrets are AES-256-GCM encrypted with per-secret nonces.
- macOS/Linux: random key stored in a mode-0600 key file under the app data directory. **macOS Keychain is not implemented yet.** This is a known gap and is listed in `KNOWN_ISSUES.md`.
- No hard-coded keys, default passwords or fallback plaintext.
- Mail account passwords and AI API keys are write-only through the API; list endpoints expose only a `has_secret` flag.
- OAuth access/refresh token support is scaffolded but the desktop OAuth flow is not complete. The UI refuses the OAuth path rather than pretending to support it.
- Secrets are excluded from logs. Error messages from providers are truncated and can include provider text; users should avoid placing secrets in prompts.

## Backups

- `VACUUM INTO` creates a consistent SQLite snapshot.
- Before zipping, account secrets, AI keys, notification secrets and OAuth verifiers are nulled in the snapshot.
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

## CSV/Excel and formula injection

- Import reads values, never executes formulas.
- CSV export prefixes cells starting with `= + - @`, tab or carriage return with an apostrophe.
- XLSX export uses string cell writes, not formulas.
- Uploaded file size is capped (25 MB); XLSX is parsed, not executed; sheet count is bounded.

## SSRF

- The website-analysis module is not implemented, so there is no user-controlled outbound URL fetcher in this build.
- DNS checks use the OS resolver for domain names only, not arbitrary URLs.
- AI base URLs are user-configured provider endpoints; they are not proxied through an app server and no request is made unless the user explicitly tests/generates.

## AI and privacy

- The provider receives only the selected contact fields, company fields, selected knowledge items and sender profile.
- The app never sends account passwords, OAuth tokens, API keys, full contact database dumps or unrelated mail.
- System prompt includes an explicit prompt-injection rule; email/imported/knowledge text is wrapped and labelled as DATA.
- Generated text is stored as a draft (`reviewed=0`); no API path sends AI output automatically.
- Usage/cost is tracked per provider; daily/monthly limits are checked before calls.
- Gmail API data policy: because Gmail OAuth/Gmail API is not implemented, no Gmail data is sent to AI in this build. The future adapter must gate this.

## Logging

- Structured JSON logs rotated at 10 MB with two previous files.
- No request bodies or secrets are logged.
- Audit log records actions and identifiers, not message bodies or credentials.
- Error pages do not echo arbitrary HTML.

## Remaining security work

- macOS Keychain integration and notarized secret handling.
- OAuth 2.0 PKCE loopback flow and token refresh.
- Signed public unsubscribe links (requires external HTTPS service, explicitly not deployed).
- IMAP folder flag synchronization and IDLE.
- Full CSP nonce-based style policy (currently inline styles are required by the email preview and design system).
- Security review of third-party dependency versions in CI.
