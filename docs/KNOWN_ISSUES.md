# Known Issues

This file is deliberately blunt. Items are not hidden behind “future enhancement” language.

## Critical / release-blocking

1. **Gmail OAuth is implemented but not live-verified.** The PKCE loopback flow, token refresh, account creation and callback are covered by mock tests. No Google credentials or verified OAuth client were available; Google app verification for the `https://mail.google.com/` scope is still required for public distribution. Gmail API/minimal-scope adapter is not implemented.
2. **No live provider verification.** Gmail, Yandex and Mail.ru were not tested with real accounts in development. Generic SMTP and IMAP sync are tested against local TLS fakes (including UID search/fetch), but not against a real provider.
3. **Long-running soak memory proof is incomplete.** A 10k import is 2.96s, 100k messages+events insert in 3.37s, and the 100k analytics query takes 425ms with a 1.6 MB heap after GC. A 30-query short soak shows stable heap; a multi-hour soak was not run.
4. **macOS build untested.** Darwin arm64/amd64 cross-compiles succeed from Windows, but the bundles were not executed on macOS; no universal binary, signing or notarization.
5. **Windows build is unsigned.** SmartScreen warning is expected.
6. **Ad-hoc compose/reply attachments are not antivirus-scanned.** Uploads are size/type-limited and cleaned after 24h, but there is no AV engine.
7. **AI campaign node requires manual approval.** It generates a per-contact draft; batch approve/reject is available, but there is no auto-approval mode.
8. **Public unsubscribe requires an external HTTPS tunnel.** The app implements capability links, /u/{token}, suppression and List-Unsubscribe headers, but does not host public HTTPS itself.
9. **Tracking is optional and needs a public HTTPS tunnel.** Open/click tokens are implemented, but disabled by default; no data is fabricated when disabled.

## High

10. **macOS Keychain not implemented**; non-Windows uses a file key with restricted permissions.
11. **Attachment storage has no retention/cleanup job** beyond delete and backup; orphan files can remain if a version row is deleted outside the API.
12. **IMAP sync folder scope is INBOX only.** Sent/drafts/archive/spam flags are local only. A basic UID fetch is integration-tested against a TLS fake; UIDVALIDITY reset and live folders are not.
13. **DeliveryUnknown reconciliation with Sent folder/provider confirmation is not implemented.** A manual accept/retry/cancel decision is available.
14. **Campaign pause/resume nuance:** pending scheduled messages are rescheduled and preserved, but a message already in `sending` at pause time can still complete. The engine cannot recall an SMTP transaction.
15. **Import is synchronous** and now uses a single transaction (~3s for 10k on the development host), but it has no cancellation.
16. **Custom-field editing for companies is partial**; contact custom fields are supported in the form, company custom fields only through data/API.
17. **Saved views are API-only**; no management UI yet.
18. **No campaign test send in wizard**; test email exists on the account page.
19. **AI prompt generation does not enforce structured output** across all prompt types; drafts are free text.
20. **Telegram channel was not tested with a live bot.** Token validation, event filtering, retry attempts and test endpoint are implemented.

## Medium

21. Bundle is ~2 MB JS (600 KB gzip); code splitting is pending.
22. React Flow canvas fit-to-view makes a long horizontal sequence small on laptop screens.
23. Some form labels are visual rather than programmatically associated (`htmlFor`); screen-reader audit pending.
24. Campaign wizard contact selection beyond first 200 requires “all available”; advanced segment builder missing.
25. Analytics average response time query may include approximate campaign/contact joins for template performance.
26. Scheduler uses browser-local date arithmetic for the grid plus the selected account timezone for item placement; DST edge cases need tests.
27. Backup restore leaves old attachment files in place; it copies restored files but does not delete extras. No silent data loss, but stale files can remain.
28. Auto-backup timer starts after app launch; first automatic backup may be delayed by 30 minutes.
29. OAuth support is limited to Google; Yandex/Mail.ru OAuth and Gmail API are not implemented. The Google scope is full mail access because XOAUTH2 is used.
30. Email HTML preview allows inline styles but the sanitizer strips `style` attributes; some real emails may look simpler than the original.
31. No mbox/EML export for a single message; raw `.eml` is stored internally.
32. No keyboard shortcut customization.

## Low

33. App icon assets are generated; Windows icon embedding is committed as `.syso`. macOS `.icns` is generated but bundle build uses `iconutil` when available.
34. Demo mode seeds a separate synthetic dataset and has no mocked sender; it is for UI evaluation, not delivery rehearsal.
35. Frontend uses a few native `confirm` dialogs; visual design is inconsistent there.
36. No auto-update mechanism.
37. No crash reporting/telemetry (intentional).

## Fixed in this build

- DPAPI returned a freed-memory slice; fixed by copying before `LocalFree`.
- Campaign due query omitted `waiting_send`, causing sequences to stall.
- AI provider SQL referenced a non-existent `monthly_budget` column.
- Analytics returned `null` model arrays causing a frontend crash.
- Scheduler date keys were off by one in positive UTC offsets.
- Gmail OAuth network error redirect pointed back to the callback path; corrected to the accounts page.
- Session cookie changed from SameSite=Strict to Lax to allow the top-level OAuth callback; CSRF remains mandatory for mutations.
