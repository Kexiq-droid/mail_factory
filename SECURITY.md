# Security Policy

MailPilot is a local-first application that can store email credentials and send mail on your behalf. Please report security issues privately.

**Contact:** hello@2alexs.ru

Do not open a public GitHub issue for a vulnerability, leaked credential, or a bypass of the sending, permission, suppression, CSRF, Host/Origin, or attachment checks.

Include:

- affected version and platform;
- a minimal reproduction;
- impact and required preconditions;
- whether a real mailbox or credential is involved (never send the credential itself).

## Scope

In scope:

- local HTTP API, launch-token/session/CSRF handling;
- secret vault and backup restore;
- SMTP/IMAP/TLS and OAuth handling;
- suppression, permission and queue safety;
- public unsubscribe/tracking capability tokens and rate limiting;
- attachment path traversal or content-type bypass.

Out of scope:

- findings that require physical access to an unlocked user session without a privilege boundary;
- provider-side deliverability or spam-filter decisions;
- unsupported macOS bundles or unsigned Windows builds;
- social engineering.

No telemetry is collected. Do not include real contact data in a report; use synthetic examples.
