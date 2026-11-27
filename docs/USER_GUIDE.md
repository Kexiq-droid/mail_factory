# User Guide

## First run

The first launch opens a seven-step local tutorial: welcome and navigation map, profile, company, first mailbox, base import, first campaign and a completion summary. Company and mailbox can be created without leaving the tutorial; import and campaign buttons open the real wizards. The tutorial does not send email and can be skipped. To repeat it later, open **Settings → About → Пройти заново**.

## Demo mode

Run `MailPilot.exe --demo` (or `./MailPilot.app/Contents/MacOS/MailPilot --demo`) to use a separate **MailPilot Demo** data directory and seed a small synthetic dataset: three contacts, one company, one template, one workflow and one draft campaign. Demo contacts have no consent and no email account is connected, so nothing can be sent. Existing demo data is not overwritten. The top bar shows a **демо** badge. Never use demo addresses for real outreach.

## First launch

1. Double-click `MailPilot.exe` (Windows) or `MailPilot.app` (macOS).
2. The app starts a local server and opens your browser automatically.
3. Complete or skip onboarding. Optional steps can be done later.

Data is stored in:

- Windows: `%LOCALAPPDATA%\MailPilot\`
- macOS: `~/Library/Application Support/MailPilot/`

The browser URL contains a one-time launch token. If the session expires, close the tab and launch MailPilot again.

## Theme

Open the theme menu in the top right: light, dark or system. The choice is remembered. Settings also expose the same choice.

## Connect a mail account

1. Go to **Аккаунты → Подключить аккаунт**.
2. Choose Gmail, Yandex, Mail.ru or generic SMTP/IMAP.
3. For most providers use an app password, not your normal password.
4. TLS is mandatory. Do not disable certificate checks.
5. Click **Проверить**. This tests SMTP and IMAP without sending mail.
6. Only after a successful check use **Тест** to send a real test message to an address you control. This requires explicit confirmation and counts toward limits.

### Google OAuth

1. In Google Cloud Console create an OAuth client of type **Desktop app**.
2. Open **Аккаунты → Google OAuth**.
3. Paste Client ID and Client Secret. The dialog shows the exact loopback redirect URI to register.
4. Enter the Gmail address and start the flow. Google returns to MailPilot.
5. The account is created as unverified; run **Проверить** before using it.
6. Token refresh is automatic. If the refresh token is revoked, reconnect through the same dialog.

Google may require app verification for the `https://mail.google.com/` scope. This build uses IMAP/SMTP XOAUTH2, not the Gmail API. Live Google verification was not possible in the development environment; if the flow fails, use an app password only where Google permits it.

## Import contacts

1. Open **Контакты → Импорт Excel**.
2. Choose XLSX, XLS or CSV (up to 25 MB).
3. Select the sheet and confirm the detected header row.
4. Map columns to fields. Unknown columns can become custom fields.
5. Choose duplicate behavior: skip, update or fill missing.
6. Review the result and errors.

Imported contacts have permission status **«Не подтверждено»**. They will not be used in campaigns until you record a lawful basis in the contact card or via bulk **Подтвердить разрешение**.

## Contacts and companies

- Table view: search, status/permission filters, pagination, bulk actions, CSV export.
- Kanban view: grouped by status.
- A contact card contains permission basis, tags, custom fields, history and company.
- Suppression is global. Deleting/archiving a contact does not remove a suppression.

## Templates

1. **Шаблоны → Новый шаблон**.
2. Write a subject and HTML body.
3. Insert variables such as `{{first_name}}`, `{{company_name}}`, `{{industry}}`.
4. Use a default with `{{city|ваш город}}` if needed.
5. Save a new version, then preview on a real contact.
6. Missing variables block sending until fixed or defaulted.

The template editor stores every save as a new version. A running campaign freezes the template version and its attachments when it starts.

### Template attachments

In the template editor, use **Вложения → Прикрепить файл**. Limits: 25 MB per file, 40 MB per version, 10 files. Executable/script and macro-enabled Office files are rejected. Files are copied into the new template version on save; a queued campaign keeps the frozen version. Deleting an attachment is blocked while a queued message uses it.

## Campaigns

1. **Кампании → Новая кампания**.
2. Name the campaign.
3. Choose an existing workflow or create a simple sequence with a template and optional follow-up.
4. Audience: all currently available contacts or a manual selection.
5. Choose one or more connected accounts.
6. Review and create; optionally start immediately.

Before starting, the app checks contacts, accounts, workflow validity and freezes versions. If accounts are unverified/paused, the campaign is created but paused.

Controls: start, pause, resume, cancel, duplicate, archive. Pausing preserves pending queue entries; cancel and reply stop them.

### AI draft node

Add an **ИИ-черновик** node before a send node, select a prompt, and switch the send node to **Использовать согласованный ИИ-черновик**. The engine generates a draft for each contact and pauses the contact for approval. Open the campaign, review the subject/body in **ИИ-черновики**, then approve or reject individually or use **Согласовать все**. Only an approved draft is queued. There is no auto-approval; generated text can be wrong and must be reviewed.

### A/B testing

In a **send email** node choose **Шаблон A**, a different **A/B шаблон B**, and the share of A (1–99%). Both template versions are frozen when the campaign starts. Assignment is deterministic per campaign/contact/node, so a contact never flips variants. Analytics shows sent/replies/positive/reply-rate per variant. The app does not declare a winner automatically; treat small samples as inconclusive.

### Workflow builder

- Drag nodes onto the canvas, connect right handle to left handle.
- Supported nodes: start, send email, AI draft, wait, check reply, condition, change status, add tag, notify, manual approval, end.
- Invalid graphs are rejected: cycles, missing start/end, unreachable nodes, missing outgoing edges.
- Edges can carry a `branch` condition (`true`/`false`) for condition nodes via `condition_json`.
- AI nodes pause for manual review; they do not auto-send.

## Mail

- **Синхронизировать** fetches new INBOX messages for connected accounts.
- Three panes: accounts/folders, message list, message view.
- External images are blocked by default.
- Read, archive, delete (soft), classify, and reply from the message view.
- Replies are explicit: nothing is sent automatically.
- In reply/compose, select files from the template library or upload a file directly. Limits are 25 MB per file/40 MB total; executables/macros are blocked and ad-hoc files are cleaned after 24h.
- Incoming human replies stop the corresponding campaign sequence.
- Unsubscribe/not-spam language creates a suppression.

## Deliverability

- Each account gets an internal score with an explanation.
- **Проверить DNS** checks SPF, DMARC, MX and DKIM for known selectors.
- Unknown DKIM selector is shown as insufficient data, not as "missing".
- The score is not the provider's reputation and cannot guarantee inbox placement.

## AI assistant

1. Add a provider: DeepSeek, OpenAI, OpenRouter, custom OpenAI-compatible base URL or local endpoint.
2. Enter the API key (write-only, encrypted) and model.
3. Create a prompt with system/user instructions and variables.
4. Optionally add knowledge-base materials.
5. Use **Проверка** to generate a draft with a real contact.
6. Review facts and tone. AI-generated text is never sent automatically.

## Notifications

- In-app notifications are always available.
- Telegram: create a bot via BotFather, get a token and chat ID, choose events, test.
- Email channel: choose a sending account and recipient; attempts count toward the account limits.
- Only titles/short summaries are sent externally by the dispatcher, not full confidential bodies.
- Notifications are not sent while the app is closed; events are processed after restart/sync.

## Analytics and export

- Dashboard: KPIs, charts, funnel, replies, accounts needing attention, queue, upcoming sends, AI cost.
- Analytics: campaigns, accounts, templates, AI, reply rate, response time.
- Export CSV or XLSX.

## Unsubscribe link

1. Expose the local app through an HTTPS reverse proxy or tunnel (for example a Cloudflare Tunnel) at a stable hostname.
2. In **Настройки → Отправка** set **Публичный URL отписки**, e.g. `https://mail.company.ru`.
3. Campaign emails then include `List-Unsubscribe` and `List-Unsubscribe-Post`.
4. The recipient opens `/u/<token>` and confirms; the address is added to the global suppression list and pending campaign messages are cancelled.

Without the public URL no header is added; the campaign screen shows a warning. The app itself never listens on a public interface.

## Tracking

Tracking is off by default. To enable it, configure the same public HTTPS tunnel as for unsubscribe, set **Настройки → Отправка → Tracking** and a public URL. Campaign HTML then gets a 1×1 pixel and redirect links. Analytics shows human opens/clicks plus bot totals. Bot classification is heuristic, so human numbers are not guaranteed. If tracking is disabled, no pixel or redirect is added.

## Backup and restore

1. **Настройки → Резервные копии → Создать копию**.
2. Copies are stored in the backup directory; the zip contains a consistent DB snapshot + attachments.
3. Account passwords and API keys are stripped.
4. **Восстановить** stages the copy. Restart MailPilot to apply it.
5. After restore, sending remains disabled/paused until you verify data and reauthorize accounts.

## Shutdown

Use **Настройки → Диагностика → Завершить приложение** or close the browser. Closing the last tab triggers a safe pause after a grace period, but background sync may still run while the server process is alive. To guarantee no background activity, use the shutdown button or exit the process.

## Keyboard

- `Ctrl/Cmd + K` — command palette.
- `Esc` — close dialog/palette.
- `Tab` / `Shift+Tab` — focus navigation.

## Troubleshooting

- **"Требуется запуск через MailPilot"** — the session expired; launch the app again.
- **SMTP auth error** — use an app password, enable SMTP/IMAP in the provider, recheck TLS/port.
- **Nothing sends** — check the top pause banner, account status, limits, permission and suppression.
- **Campaign paused** — one or more accounts are unverified/erroring; fix and use resume.
- **Backup restore** — restart the app; sending stays off until verified.
