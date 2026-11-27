# Backlog

Priority ordering is by user safety and release readiness, not by UI polish.

## P0 — release blockers

1. **Live Google OAuth verification** with a real OAuth client; verify refresh/revocation and decide on Gmail API minimal scopes vs IMAP XOAUTH2 for public distribution.
2. **Live IMAP/SMTP provider smoke test** with user approval; local TLS IMAP/SMTP integration tests exist.
3. **Analytics-query latency and long-running memory test** on the 100k dataset; raw 100k insert/count is 3.37s/136ms and 10k import is ~3s.
4. **macOS build execution**, app bundle validation, signing/notarization on a Mac.
5. **Windows Authenticode signing** and installer.
6. **Arbitrary compose/reply uploads** and optional antivirus/attachment-retention policy; template-library picking is implemented.
7. **A/B experiment guardrails** (minimum sample, automatic winner warning, per-campaign variant detail); basic deterministic A/B is implemented.
8. **AI draft batch approval and auto-approval policy**; single-contact generation/approval is implemented.
9. **Hosted HTTPS unsubscribe/tracking service and abuse/rate-limit controls**; capability tokens and headers exist, but the user must provide the tunnel.

## P1 — important completeness

10. True macOS Keychain secret storage.
11. IMAP folder flags, IDLE, sent-folder reconciliation after DeliveryUnknown.
12. Scheduled health recompute and automatic warmup stage progression with clear override.
13. Telegram grouping/rate limits/temporary backoff; tested live bot.
14. Daily/weekly email summary scheduler.
15. Analytics: per-step workflow effectiveness, A/B significance, template segment breakdown.
16. Segment builder and saved-view management UI.
17. Company custom-field editor and richer company history.
18. Campaign wizard test-send, start/end scheduling, custom exceptions/holidays.
19. Demo mode now has an isolated seeded DB; optional mocked sender for delivery rehearsal remains.
20. Public API/auth design for commercialization (not now).

## P2 — UX/architecture

21. Code-split frontend routes and reduce bundle from ~2 MB.
22. Virtualize the 10k contact table instead of server page only.
23. Drag-and-drop status changes in Kanban with optimistic updates.
24. Keyboard navigation tests and screen-reader audit.
25. i18n resource extraction (Russian default, English later).
26. Scheduled backup UI history filters and restore dry-run.
27. Playwright coverage for import, template preview, campaign wizard, mail reply.
28. CI security scan (govulncheck, npm audit) and dependency pinning policy.
29. Encrypted portable secrets export for machine migration.
30. Better startup recovery: reconcile OAuth/IMAP state before resuming campaigns.

## P3 — future product

31. Licensing/trial architecture.
32. Cloud sync/multi-device.
33. Multi-user/team roles.
34. CRM integrations.
35. Additional sending providers/adapters.
36. Optional tracking service with privacy controls.

## Done recently

- Local launch/auth/CSRF/host protection.
- CRM + import + suppression.
- SMTP/IMAP adapters, secrets, mailbox.
- Campaign engine + queue + workflow editor.
- Deliverability scores, AI manager, notifications, analytics, backups.
- Tests and Windows build.
