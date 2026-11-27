# Known Issues

This file is deliberately blunt. Items are not hidden behind “future enhancement” language.

## Critical / release-blocking

1. **Gmail OAuth is implemented but not live-verified.** The PKCE loopback flow, token refresh, account creation and callback are covered by mock tests. No Google credentials or verified OAuth client were available; Google app verification for the `https://mail.google.com/` scope is still required for public distribution. Gmail API/minimal-scope adapter is not implemented.
2. **No live provider verification.** Gmail, Yandex and Mail.ru were not tested with real accounts in development. Generic SMTP and IMAP sync are tested against local TLS fakes (including UID search/fetch), but not against a real provider.
3. **100k-event performance proof is incomplete.** A 10k-contact import is now measured at 2.96s with list/FTS at a few milliseconds, but a 100k-event queue/analytics load test and long-running memory measurement have not been run.
4. **macOS build untested.** Scripts and CI config exist; no macOS host was available. Signing/notarization not performed.
5. **Windows build is unsigned.** SmartScreen warning is expected.
6. **Outbound attachments are implemented for campaign templates only.** Compose/reply attachment picking is still pending, and uploads are not antivirus-scanned.
7. **A/B testing is not implemented.**
8. **AI campaign node is a manual-review placeholder.** It does not auto-generate/send inside a running campaign.
9. **Public unsubscribe link service is absent.** Campaigns legally requiring a working unsubscribe URL must not be launched. Opt-out by reply is supported.
10. **Tracking module is absent.** No open/click data is fabricated; schema only.

## High

11. **macOS Keychain not implemented**; non-Windows uses a file key with restricted permissions.
12. **Attachment storage has no retention/cleanup job** beyond delete and backup; orphan files can remain if a version row is deleted outside the API.
13. **IMAP sync folder scope is INBOX only.** Sent/drafts/archive/spam flags are local only. A basic UID fetch is integration-tested against a TLS fake; UIDVALIDITY reset and live folders are not.
14. **DeliveryUnknown reconciliation with Sent folder/provider confirmation is not implemented.** A manual accept/retry/cancel decision is available.
15. **Campaign pause/resume nuance:** pending scheduled messages are rescheduled and preserved, but a message already in `sending` at pause time can still complete. The engine cannot recall an SMTP transaction.
16. **Import is synchronous** and now uses a single transaction (~3s for 10k on the development host), but it has no cancellation and 100k-event analytics is untested.
17. **Custom-field editing for companies is partial**; contact custom fields are supported in the form, company custom fields only through data/API.
18. **Saved views are API-only**; no management UI yet.
19. **No campaign test send in wizard**; test email exists on the account page.
20. **AI prompt generation does not enforce structured output** across all prompt types; drafts are free text.
21. **Telegram channel was not tested with a live bot.** Token validation, event filtering, retry attempts and test endpoint are implemented.

## Medium

22. Bundle is ~2 MB JS (600 KB gzip); code splitting is pending.
23. React Flow canvas fit-to-view makes a long horizontal sequence small on laptop screens.
24. Some form labels are visual rather than programmatically associated (`htmlFor`); screen-reader audit pending.
25. Campaign wizard contact selection beyond first 200 requires “all available”; advanced segment builder missing.
26. Analytics average response time query may include approximate campaign/contact joins for template performance.
27. Scheduler uses browser-local date arithmetic for the grid plus the selected account timezone for item placement; DST edge cases need tests.
28. Backup restore leaves old attachment files in place; it copies restored files but does not delete extras. No silent data loss, but stale files can remain.
29. Auto-backup timer starts after app launch; first automatic backup may be delayed by 30 minutes.
30. OAuth support is limited to Google; Yandex/Mail.ru OAuth and Gmail API are not implemented. The Google scope is full mail access because XOAUTH2 is used.
31. Email HTML preview allows inline styles but the sanitizer strips `style` attributes; some real emails may look simpler than the original.
32. No mbox/EML export for a single message; raw `.eml` is stored internally.
33. No keyboard shortcut customization.

## Low

34. App icon assets are generated; Windows icon embedding is committed as `.syso`. macOS `.icns` is generated but bundle build uses `iconutil` when available.
35. Demo mode only isolates the data directory; it does not seed mock campaigns or mock sending.
36. Frontend uses a few native `confirm` dialogs; visual design is inconsistent there.
37. No auto-update mechanism.
38. No crash reporting/telemetry (intentional).

## Fixed in this build

- DPAPI returned a freed-memory slice; fixed by copying before `LocalFree`.
- Campaign due query omitted `waiting_send`, causing sequences to stall.
- AI provider SQL referenced a non-existent `monthly_budget` column.
- Analytics returned `null` model arrays causing a frontend crash.
- Scheduler date keys were off by one in positive UTC offsets.
- Gmail OAuth network error redirect pointed back to the callback path; corrected to the accounts page.
- Session cookie changed from SameSite=Strict to Lax to allow the top-level OAuth callback; CSRF remains mandatory for mutations.
