# Email Providers

## Compatibility matrix

| Provider | SMTP | IMAP | Auth implemented | Verification |
|---|---|---|---|---|
| Generic SMTP/IMAP | user-set | user-set | app password | SMTP TLS covered by local integration test; IMAP parser unit-tested |
| Gmail | smtp.gmail.com:587 STARTTLS / 465 TLS | imap.gmail.com:993 TLS | OAuth desktop PKCE + app password | OAuth flow is mock-tested; not live-verified |
| Yandex | smtp.yandex.ru:465 TLS | imap.yandex.ru:993 TLS | app password | not verified live |
| Mail.ru | smtp.mail.ru:465 TLS | imap.mail.ru:993 TLS | app password | not verified live |
| Gmail API | — | — | OAuth | not implemented; IMAP/SMTP XOAUTH2 is used instead |
| Specialized bulk providers | — | — | — | not implemented; generic adapter only |

The application **does not claim provider support** beyond what has been exercised. Generic SMTP was tested with an in-process TLS SMTP server. No real account was used in development by design.

## TLS policy

- SMTP 465 uses implicit TLS.
- SMTP 587 requires STARTTLS; the adapter refuses if the server does not advertise it.
- IMAP 993 uses implicit TLS.
- TLS 1.2 minimum.
- Certificate validation cannot be disabled in production. A test-only TLS config injection exists in Go tests.
- No plaintext authentication fallback.

## Gmail

### Implemented paths

- **App password** where Google permits it. The provider preset fills SMTP 587 STARTTLS and IMAP 993 TLS.
- **Desktop OAuth 2.0**: PKCE S256, loopback redirect, offline consent, encrypted refresh token, automatic access-token refresh. SMTP and IMAP use XOAUTH2.
- Scope: `openid email https://mail.google.com/`. Full mail scope is required by IMAP/SMTP XOAUTH2; it is not a minimal Gmail API scope.
- Configure a Google Cloud OAuth client of type **Desktop app** and paste its Client ID/Secret into **Аккаунты → Google OAuth**. The exact redirect URI is shown in the dialog.
- The OAuth callback is protected by a one-time state and requires the existing local session. Session cookies use `SameSite=Lax` so the top-level Google redirect can return to loopback.

### Not implemented

- Gmail API adapter with minimal scopes.
- Packaged Google OAuth client. Each user must provide their own client.
- Google app verification. A public distribution likely requires verification for the mail scope.
- Live Google account testing in this environment.

### Required for a full public product

- Decide between IMAP XOAUTH2 (current) and Gmail API minimal scopes.
- Prepare a Google Cloud project and verification materials.
- If Gmail API is used, comply with Google API Services User Data Policy and gate AI transfers.
- Test token refresh, revocation, and re-consent with a real account.

## Yandex and Mail.ru

- Use an app password from account security settings.
- Enable IMAP access in the provider settings.
- Presets are provided; user can override host/port.
- OAuth is provider-specific and not implemented.

## Connection testing

`POST /api/accounts/{id}/test` performs:

1. SMTP TCP/TLS connection.
2. SMTP auth.
3. SMTP NOOP.
4. IMAP TLS connection.
5. IMAP auth.
6. INBOX select.
7. Folder list (if supported).

No email is sent. Results are stored with timestamp/error. A test message is a separate endpoint requiring `confirm: true` and an explicit recipient.

## Inbound sync

- INBOX only.
- First sync fetches at most the latest 200 messages.
- Subsequent sync uses UID cursor and UIDVALIDITY. A UIDVALIDITY change resets the cursor and re-fetches a bounded window.
- Deduplication by Message-ID.
- Automatic reply/out-of-office/bounce detection from headers and subject patterns.
- Reply matching is primarily Message-ID/References, not subject.

## Operational caveats

- Provider rate limits and daily caps always override local limits.
- The app does not rotate to another mailbox to bypass a provider block.
- SMTP acceptance is not delivery. Bounces are processed from inbound DSNs and errors.
- App passwords can be revoked at any time; the account then becomes `error` and automatic sending stops.
