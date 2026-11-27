# Decisions

## ADR-001 — Local-first single Go binary

**Decision:** Ship one Go executable with an embedded SPA and SQLite. No Electron, Docker, external DB or mandatory Node runtime.

**Why:** Meets the local-first constraint, minimizes install friction, keeps the attack surface small and makes portable distribution practical.

## ADR-002 — modernc SQLite (pure Go)

**Decision:** Use `modernc.org/sqlite`, WAL, 4 pooled connections, busy timeout, embedded versioned migrations.

**Why:** No CGO/GCC requirement on Windows/macOS. WAL is appropriate for one writer and concurrent reads. The queue is durable across crashes.

## ADR-003 — HTTP + SSE, not WebSocket

**Decision:** REST plus Server-Sent Events for state invalidation.

**Why:** SSE is one-way, reconnects automatically, works behind the same-origin cookie policy, and the app does not need bidirectional streaming. TanStack Query refetches after events.

## ADR-004 — One-time launch token + HttpOnly session + CSRF

**Decision:** Browser is opened with `/launch?token=...`; token is one-time and short-lived, then a session cookie + CSRF header is used.

**Why:** A loopback server with no auth would be reachable by any local process or hostile website via DNS rebinding. The combination blocks remote Host, cross-origin requests and CSRF. Static assets remain public but the SPA shell requires a session.

## ADR-005 — DPAPI on Windows, keyfile fallback elsewhere

**Decision:** Protect a random data-encryption key with Windows DPAPI; on non-Windows use a mode-0600 keyfile until a Keychain adapter is implemented.

**Why:** No hard-coded key and no plaintext secrets. The fallback is weaker than Keychain but still protects copied database/backup files. Documented as a gap, not claimed as Keychain.

## ADR-006 — Excel import does not imply consent

**Decision:** Imported contacts always start with `permission_status=unknown`; campaigns only send to `granted` contacts.

**Why:** Legal/ethical requirement. The UI requires a documented basis to grant permission. A spreadsheet row is not opt-in evidence.

## ADR-007 — Persistent queue with leases and stable Message-ID

**Decision:** Store every outbound message and its rendered content before sending; claim with `status=sending` + lease; use a unique idempotency key and stable Message-ID.

**Why:** SMTP has no transaction/idempotency. Persistence lets restart/recovery avoid duplicates, while unknown results are surfaced to the user instead of blind retries.

## ADR-008 — DeliveryUnknown is manual

**Decision:** If the connection fails after DATA may have been accepted, mark `delivery_unknown` and do not auto-retry. User can accept, retry deliberately, or cancel.

**Why:** Automated retry can double-send. Correctness/recipient trust outweighs automation convenience.

## ADR-009 — Campaign version snapshots

**Decision:** Starting a campaign freezes workflow nodes/edges and template version IDs in `campaign_versions`.

**Why:** Editing a template or workflow must not silently alter already prepared messages or a running sequence.

## ADR-010 — Graph workflow with validation, no loops

**Decision:** React Flow editor; server validates one start, at least one end, outgoing edges, reachability and acyclicity.

**Why:** Infinite automated outreach loops are dangerous. A DAG with wait/reply checks covers the required sequences and is understandable.

## ADR-011 — Deterministic reply classification first

**Decision:** Rules classify replies; AI is optional and cannot be the only path for unsubscribe handling. Unknown/ambiguous replies pause automation.

**Why:** Safety must not depend on a paid external service or model availability.

## ADR-012 — No fake tracking or warmup

**Decision:** Do not generate open/click statistics without a real external HTTPS tracker. Do not simulate warmup networks, replies or spam-folder manipulation.

**Why:** Fake data violates the product principles. Warmup only applies safe limits to real communication.

## ADR-013 — Gmail OAuth staged before completion

**Decision (historical):** Initially scaffold auth type and OAuth state storage and block the OAuth path until a real desktop PKCE flow and Google client configuration existed. It is now implemented per ADR-016; app-password SMTP/IMAP remains available where the provider allows it.

**Why:** Shipping a non-functional OAuth button would be worse than an explicit limitation.

## ADR-014 — Backup strips secrets

**Decision:** Ordinary backups have account secrets, AI keys, notification secrets and OAuth verifiers removed. Restore requires reauthorization.

**Why:** A zip of a working DB would otherwise become a credential exfiltration artifact. A dedicated encrypted secrets export can be designed later.

## ADR-015 — Restore is staged before startup

**Decision:** Restore writes a validated staging directory and marker; the next app start swaps it in before opening SQLite. Sending is forced off.

**Why:** Hot-swapping SQLite under running engine/sync services is unsafe. A restart is the simplest correct boundary.


## ADR-016 — Google OAuth uses loopback PKCE and IMAP/SMTP XOAUTH2

**Decision:** Implement a desktop OAuth 2.0 flow with PKCE S256, a 10-minute one-time state, loopback redirect, encrypted refresh token and automatic access-token refresh. Use the `https://mail.google.com/` scope and XOAUTH2 for the existing SMTP/IMAP adapters instead of adding a Gmail API client now.

**Why:** It closes the OAuth gap without introducing a second mail transport. The full mail scope is broader than ideal; a public product must complete Google verification and evaluate a minimal-scope Gmail API adapter. Session cookies use `SameSite=Lax` so the top-level Google callback can reach the session; CSRF headers still protect all mutations.
