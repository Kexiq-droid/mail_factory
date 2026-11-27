# API

Base URL: `http://127.0.0.1:<ephemeral>/api`.

## Authentication

1. Application opens `/launch?token=<one-time-token>`.
2. Server consumes the token and sets an HttpOnly `mp_session` cookie (`SameSite=Lax`, no `Secure` because this is loopback HTTP).
3. `GET /api/bootstrap` returns `csrf_token` and settings.
4. Every state-changing request must send `X-CSRF-Token`.
5. All API requests validate loopback peer, exact Host (with same-port localhost alias), and Origin when present.
6. There is no CORS opt-in; cross-origin browser requests are rejected.

Sessions are in memory and expire after 12 hours of inactivity or when the process exits.

## Common responses

- JSON errors: `{"error":"...","code":"..."}`
- Lists: `{"items":[...],"total":...,"page":...,"page_size":...}`
- `401` missing/expired session; `403` host/origin/CSRF; `404` missing entity; `409` invariant conflict; `400` validation.

## Endpoints

### Session/system

| Method | Path | Purpose |
|---|---|---|
| GET | `/health` | unauthenticated liveness |
| GET | `/bootstrap` | CSRF, version, settings, capabilities |
| POST | `/presence/heartbeat` | last-seen per browser tab |
| GET | `/events` | SSE event stream |
| GET | `/system/info` | data dir, version, presence, queue |
| POST | `/system/shutdown` | graceful stop |
| POST | `/sending/resume` | resume queue after presence pause |
| POST | `/sending/pause` | pause queue |
| POST | `/onboarding/complete` | mark onboarding complete |
| POST | `/onboarding/reset` | reopen the first-run tutorial without deleting data |
| GET/PUT | `/settings` | allow-listed settings prefixes only |
| GET | `/audit` | paginated audit log |
| GET | `/options` | statuses/tags/fields/accounts/templates for forms |

### CRM

| Method | Path | Purpose |
|---|---|---|
| GET/POST | `/contacts` | list/create |
| GET/PUT/DELETE | `/contacts/{id}` | detail/update (archive unless `hard=true`) |
| POST | `/contacts/{id}/archive` | archive/unarchive |
| GET | `/contacts/{id}/timeline` | outbound, inbound and audit events |
| POST | `/contacts/bulk` | status/tag/permission/archive operations |
| GET | `/contacts/export` | CSV with formula-injection protection |
| GET/POST | `/companies` | list/create |
| GET/PUT/DELETE | `/companies/{id}` | detail/update/archive/delete |
| POST | `/companies/{id}/archive` | archive toggle |
| GET/POST | `/meta/statuses` | contact statuses |
| PUT/DELETE | `/meta/statuses/{id}` | edit/delete custom status |
| GET/POST | `/meta/tags` | tags |
| DELETE | `/meta/tags/{id}` | delete tag |
| GET/POST | `/meta/custom-fields` | custom fields |
| PUT/DELETE | `/meta/custom-fields/{id}` | edit/delete |
| GET/POST | `/meta/views` | saved table views |
| DELETE | `/meta/views/{id}` | delete view |
| GET/POST | `/suppression` | list/add suppression |
| DELETE | `/suppression/{id}` | remove with documented reason |

### Import

| Method | Path | Purpose |
|---|---|---|
| POST | `/imports` | multipart `file`; returns batch ID, sheets, sample rows, mapping |
| GET | `/imports/{id}` | batch + error rows |
| POST | `/imports/{id}/commit` | sheet, header row, mapping, duplicate mode, custom field option |

### Accounts and mail

| Method | Path | Purpose |
|---|---|---|
| GET/POST | `/accounts` | list/create |
| GET/PUT/DELETE | `/accounts/{id}` | detail/update/delete |
| POST | `/accounts/{id}/test` | SMTP + IMAP check, no email sent |
| POST | `/accounts/{id}/pause` | pause/unpause |
| POST | `/accounts/{id}/test-message` | explicit-confirmation test email |
| POST | `/mail/sync` | sync one or all accounts |
| GET | `/mail/inbox` | folder/account/search/pagination |
| GET | `/mail/messages/{id}` | full message, classification, attachments |
| POST | `/mail/messages/{id}/read` | read flag |
| POST | `/mail/messages/{id}/archive` | archive flag |
| POST | `/mail/messages/{id}/delete` | soft delete |
| POST | `/mail/messages/{id}/classify` | manual classification; can suppress |
| GET | `/mail/attachments/{id}` | safe attachment download |
| POST | `/mail/attachments` | upload an ad-hoc compose/reply attachment (multipart `file`) |
| DELETE | `/mail/attachments/{attachmentID}` | delete an unused ad-hoc upload |
| POST | `/mail/reply` | send reply in thread; optional `attachment_ids` (library) and `upload_ids` |
| POST | `/mail/compose` | send one-off email; optional `attachment_ids` (library) and `upload_ids` |

### Google OAuth

| Method | Path | Purpose |
|---|---|---|
| GET | `/oauth/google/config` | client ID/has-secret/redirect URI for this listener |
| PUT | `/oauth/google/config` | save encrypted client secret; client ID is not secret |
| POST | `/oauth/google/start` | create one-time state, PKCE verifier, return Google auth URL |
| GET | `/oauth/google/callback` | unauthenticated-by-CSRF top-level redirect; requires session + state, exchanges code, stores encrypted token bundle, creates/updates Gmail account |

The callback is a browser navigation, so it does not carry the CSRF header. It is protected by the existing HttpOnly session (SameSite=Lax), a one-time 10-minute `state`, and PKCE S256. The OAuth client secret and token bundle are encrypted at rest. Tokens are refreshed automatically before SMTP/IMAP use.

### Campaigns/workflows

| Method | Path | Purpose |
|---|---|---|
| GET/POST | `/workflows` | list/create graph |
| GET/PUT/DELETE | `/workflows/{id}` | detail/version/archive |
| GET/POST | `/campaigns` | list/create |
| GET/PUT | `/campaigns/{id}` | detail/update draft or paused |
| POST | `/campaigns/{id}/start` | validate, snapshot versions, start |
| POST | `/campaigns/{id}/pause` | pause |
| POST | `/campaigns/{id}/resume` | revalidate and resume |
| POST | `/campaigns/{id}/cancel` | cancel queue and stop contacts |
| POST | `/campaigns/{id}/duplicate` | copy |
| DELETE | `/campaigns/{id}` | archive |
| GET | `/campaigns/{id}/ai-drafts` | list AI drafts awaiting review |
| POST | `/campaigns/{id}/ai-drafts/approve-all` | approve all pending drafts |
| POST | `/campaigns/{id}/ai-drafts/reject-all` | reject all pending drafts |
| POST | `/campaigns/{id}/ai-drafts/{draftID}/approve` | approve draft and resume contact |
| POST | `/campaigns/{id}/ai-drafts/{draftID}/reject` | reject draft and stop contact |
| GET | `/outbound` | queue/admin list |
| POST | `/outbound/{id}/resolve` | manual delivery-unknown decision: accept/retry/cancel |
| GET | `/queue/state` | counters |
| GET | `/scheduler` | outbound + manual tasks by date |
| POST/PUT/DELETE | `/tasks` | manual tasks |

### Deliverability

| Method | Path | Purpose |
|---|---|---|
| GET | `/deliverability` | per-account health (cached or refresh) |
| POST | `/accounts/{id}/health` | recalculate; `?dns=true` includes SPF/DKIM/DMARC/MX |
| GET | `/deliverability/domain?domain=` | domain DNS report |

### AI

| Method | Path | Purpose |
|---|---|---|
| GET/POST | `/ai/providers` | provider list/create (keys write-only) |
| PUT/DELETE | `/ai/providers/{id}` | update/delete |
| POST | `/ai/providers/{id}/test` | `/models` probe |
| GET/POST | `/ai/prompts` | prompt library |
| PUT/DELETE | `/ai/prompts/{id}` | version/delete |
| GET/POST | `/ai/knowledge` | knowledge base |
| PUT/DELETE | `/ai/knowledge/{id}` | edit/delete |
| POST | `/ai/generate` | generate draft with prompt/contact/knowledge |

### Notifications, analytics, backup

| Method | Path | Purpose |
|---|---|---|
| GET | `/notifications` | in-app center |
| POST | `/notifications/read` | mark IDs/all |
| GET | `/notification-channels` | channels |
| POST | `/notification-channels/telegram` | validate and store token/chat/events |
| POST | `/notification-channels/email` | configure email channel |
| POST | `/notification-channels/{id}/test` | send test |
| DELETE | `/notification-channels/{id}` | remove |
| GET | `/analytics` | campaign/account/template/AI aggregates |
| GET | `/analytics/export?format=csv|xlsx` | export |
| GET/POST | `/backups` | list/create |
| POST | `/backups/{id}/restore` | stage restore (restart required) |
| DELETE | `/backups/{id}` | delete |
| GET | `/backups/{id}/download` | download zip |

## Public unsubscribe

| Method | Path | Purpose |
|---|---|---|
| GET | `/u/{token}` | public confirmation page (no session) |
| POST | `/u/{token}` | apply opt-out, add global suppression, stop pending campaign messages |

The endpoint is a 32-byte capability URL and is exempt from the session/Host check only for `/u/` and `/t/`. It must be exposed through an HTTPS reverse proxy/tunnel. `List-Unsubscribe` headers point to it when `unsubscribe.public_base_url` is configured.

## Tracking

| Method | Path | Purpose |
|---|---|---|
| GET | `/t/o/{token}` | 1x1 GIF open pixel; records an event |
| GET | `/t/c/{token}` | records a click and redirects to the stored http/https target |

Tracking is disabled by default. It requires `tracking.enabled=true` and `tracking.public_base_url`; campaign HTML gets a pixel and rewritten links. Bot user agents are flagged, not silently filtered.

## SSE events

Event names: `contacts`, `companies`, `accounts`, `templates`, `campaigns`, `queue`, `notifications`, `presence`, `meta`, `suppression`, `settings`, `mail`, `backup`. Data is a small JSON payload; clients invalidate queries rather than relying on the payload for state.

## Security note

The API is intentionally not a public API. The future public API would require separate authentication, rate limits and versioning.
