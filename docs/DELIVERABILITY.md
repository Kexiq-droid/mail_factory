# Deliverability

MailPilot provides an internal, explainable health score and DNS diagnostics. It does **not** measure the mailbox provider's actual reputation and cannot guarantee inbox placement.

## Account Health Score

0–100, or `—` / `insufficient` when there is not enough data.

Factors currently used:

| Signal | Effect | Notes |
|---|---|---|
| SMTP/IMAP status connected | +20 | from last connection check |
| Last check error | −10 | explicit error text |
| Inbox sync within 1 hour | +15 | freshness |
| Sync within 24 hours | +8 | |
| Sync older than 24 hours | −10 | |
| No sync yet | −5 | |
| Sending errors last 7 days | up to −30 | failed + delivery_unknown |
| Bounces last 7 days | up to −35 | |
| Accepted messages last 7 days | +10 | evidence of activity |
| SPF found / missing | +8 / −6 | domain may not be under user's control |
| DMARC found / missing | +8 / −6 | |
| DKIM known selector found | +8 | unknown selector = 0, not a penalty |
| Insufficient data | score null | unverified account with no sync/accepted mail |

The factor list is returned by the API and rendered in the UI. The disclaimer is part of the payload.

## DNS checks

- MX: `LookupMX`.
- SPF: TXT at the domain starting with `v=spf1`.
- DMARC: TXT at `_dmarc.<domain>` starting with `v=DMARC1`.
- DKIM: TXT at `<selector>._domainkey.<domain>` for selectors: default, google, selector1/2, k1, s1/s2, mail, dkim.
- No selector found → `unknown`, explicitly **not** "missing".
- DKIM public keys are masked in the UI; private keys are never requested.
- Absence of a record for a domain the user does not control is shown as an explanation, not a moral failing.

## Warmup

- Toggle per account.
- Conservative caps by stage: 20, 40, 80, 140, 220, 300/day; hourly cap roughly a quarter of daily with a minimum of 5.
- Actual sending also respects account and global limits and provider errors.
- On repeated failures, the engine reschedules and surfaces notifications; account sync failure stops automatic sends.
- No artificial mailboxes, fake replies, fake opens, spam-folder manipulation or provider-limit evasion.

## Reply/opt-out handling

- Unsubscribe/complaint from a human reply creates a global suppression.
- Sequence pending messages for that campaign contact are cancelled.
- Import does not grant permission; withdrawal persists even if the contact is archived/deleted.
- Public one-click unsubscribe links require a public HTTPS service. None is deployed in this build. Campaigns that legally require such a link must not be launched; the product does not fabricate a localhost link.

## What this module does not do

- No seed-network reputation management.
- No inbox placement testing.
- No feedback-loop (FBL) integration.
- No DMARC aggregate report ingestion.
- No blocklist monitoring.
- No automated provider-limit bypass.

Those require external services or provider integrations and are future work.
