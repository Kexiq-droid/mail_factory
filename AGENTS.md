# MailPilot — agent guide

This repository is a local-first, single-user email outreach application. It is **not** a hosted SaaS.

## Source of truth

Before work, read:

1. `docs/PROGRESS.md` — current state and next action.
2. `docs/ARCHITECTURE.md` — boundaries and runtime model.
3. `docs/DECISIONS.md` — accepted trade-offs.
4. `docs/DATABASE.md` — schema rules.
5. `docs/KNOWN_ISSUES.md` — do not repeat known blockers.

Current status: **LOCAL_RC_READY** (Windows local RC; macOS cross-compiled only). Do not claim `RELEASE_READY` until Gmail OAuth/live provider verification, macOS runtime/signing, hosted unsubscribe/tracking and the release checklist are complete.

Update `docs/PROGRESS.md` after every meaningful slice. Record tests actually run; never claim an unexecuted check.

## Runtime

- Go backend, React/TypeScript SPA.
- Production SPA is embedded with Go `embed`; no CDN at runtime.
- SQLite (WAL), migrations embedded, local media under the OS application-data directory.
- Server binds only to `127.0.0.1` on an ephemeral port.
- The user opens the app through a one-time launch token; the SPA gets an HttpOnly session cookie and a CSRF token.
- No real email or paid API calls in tests. Use local fakes/mocks only.
- No external infrastructure may be deployed without explicit user permission.

## Non-negotiables

- Never send a message without re-checking: suppression, contact permission, campaign state, account state, reply state, and limits.
- Never auto-retry a `DeliveryUnknown` send.
- Never treat import as marketing consent.
- Never remove hard suppression entries as a side effect of contact deletion.
- Never claim provider support or deliverability that was not tested. Provider adapters are labelled by verification status.
- Never put passwords/tokens in SQLite plaintext, logs, analytics, or AI prompts.
- Never add fake UI actions or demo values in working mode.
- Keep one accent color; design is restrained, dense, keyboard-first, Linear-like.

## Commands

The machine may not have Go on `PATH`. Use the portable toolchain if present:

```powershell
$env:Path = (Resolve-Path '.tools\go\bin').Path + ';' + $env:Path
go test ./...
```

Frontend:

```powershell
cd frontend
& 'D:\Programs\npm.cmd' install
& 'D:\Programs\npm.cmd' run build
```

Full local build:

```powershell
.\scripts\build.ps1
```

## Git

Small logical commits. Do not rewrite history. Do not push without permission.
