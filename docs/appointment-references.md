# Optional inline branding and references

Local branding and references are both off by default. Plain text and HTML share localized appointment data. Only attendee confirmations, 24-hour and one-hour SMTP messages for the [appointment profile](appointment-reminders.md) can contain references. A reassignment, a preview, a host notification, a move, a cancellation or an account email never uses a reference grant. The renderer neither schedules messages nor changes the booking database.

## Brand only

Set `APPOINTMENT_MAIL_FILE` to an absolute path to a private local JSON file. Supply a base64-encoded PNG in `logo`. In branded SMTP messages the local logo replaces the remote header and banner, including for host and attendee appointment notices on selected event types, test sends and account mail. Plain-text alternatives and iCalendar attachments remain separate. Only SMTP embeds the image.

Optional `operator_language` selects English (`en`, default) or German (`de`) for host notifications, account mail and administrator previews independently of the attendee locale. Set `operator_name` for alternative text when the instance name is unavailable.

```json
{"logo":"BASE64_PNG","operator_name":"Example","operator_language":"en"}
```

Restart all processes with the same configuration. Leave `APPOINTMENT_REFERENCE_DB` unset for branding alone. Check an isolated SMTP capture before releasing changes. Verify the selected event IDs, actual booker locale, mobile layout, images blocked, plain text, management links, invitations and retries.

## Optional reference material

Review the rights, attribution, precise ranking category, source and date outside this repository. Only include approved assets and translations. A sample shape for one event and one delivery follows. Replace both image placeholders. Fields are plain text. No custom HTML, remote images or link targets are supported.

```json
{
  "logo": "BASE64_PNG",
  "marks": [{"name": "Example client", "png": "BASE64_PNG"}],
  "cards": {
    "intro": {
      "en": {
        "24h": {
          "label": "Example case study",
          "suffix": "with an Example case study",
          "title": "Project title",
          "body": "Approved case study text.",
          "bodyLang": "en",
          "attribution": "Example client",
          "clients": "Selected clients",
          "ranking": "Source, exact category, position, country and date"
        }
      }
    }
  }
}
```

Keys are exact event slug, language (`en` or `de`) and delivery (`confirmation`, `24h`, `1h`). Omit a key to withhold that card. There is no cross-language card fallback. The booking locale, which can resolve to English, must match the appointment copy. A complete card requires one to four local marks. The file limit is 512 KiB. Each PNG must be at most 1200 by 600 pixels and at most 128 KiB after re-encoding. Invalid files retain ordinary delivery. If a valid logo can be loaded independently of an invalid card, only branding is used.

## Permission feed and suppression

**Keep references disabled without an independent, verified permission source and a working unsubscribe route.** Nothing in this project collects marketing permission. Booking requests, recording answers, CRM membership and meeting attendance cannot authorize cards.

1. Provision a dedicated persistent SQLite file from [appointment-references.sql](appointment-references.sql) with a 0600 file mode inside a 0700 directory on a trusted local filesystem. Use a single host with SQLite locking and one authoritative copy for all sends and opt-outs. Protect the directory and backups as sensitive data. Never copy, replace or regenerate the live database from a permissions snapshot. Never run this schema against the booking database.
2. A trusted operator integration must authenticate its source, verify address ownership and explicit purpose-specific permission, resolve conflicting records to denial, and update **only** `reference_grants` in place. Use a bare lower-case ASCII email with no alias folding, purpose `appointment-references-v1`, decision `allow`, verified integer 1, a nonblank opaque evidence reference of at most 1,024 characters, and UTC Unix seconds for `checked_at` and `expires_at`. Only set the individually authorized `confirmation`, `day_before` and `hour_before` flags to 1. Refresh after authenticating the current decision and revocation state. Never refresh the timestamp of cached consent. Push revocations immediately with decision `withdrawn`, and invalidate missing or ambiguous rows. On feed failure, clear positive decisions immediately. Five minutes is the hard maximum age for a check, not a recommended polling interval.
3. Configure an HTTPS origin without a path using `PUBLIC_BASE_URL` or `BASE_URL`. Set `APPOINTMENT_REFERENCE_DB` to the absolute path of the dedicated database. Route GET and POST on `/references/stop/{token}` directly to Calnode, excluding caching, analytics, redirects, access logs and link rewriting. The relay must DKIM-sign both List-Unsubscribe headers for mailbox one-click support. Test this in the intended environment before enabling any positive grant.
4. After the relay accepts the envelope and requests the message body, each SMTP serialization checks the current row, message flag, freshness, expiry, suppression and artwork. On failure it sends the service message without references. A message already in delivery cannot be recalled. The link carries an opaque random bearer value with suppression-only authority. The database holds that value and its address mapping so earlier mail remains actionable. Protect both. A scanner GET shows a confirmation button. The button and one-click mail clients POST `List-Unsubscribe=One-Click` as form data. Repeated POSTs are harmless. The local suppression vetoes every later reference across these three deliveries even if an old grant reappears. It never cancels a meeting, changes reminders or touches recording preferences.
5. Check every anonymous route through the actual proxy and the authorized mail relay with synthetic data. Keep opt-outs available even if cards are disabled. Disable cards by removing them from the artwork, retaining the brand and database settings. Preserve suppression history and reconcile it before restoring from backups. Establish a retention and erasure policy for grants, evidence and suppression records. There is no automated re-enrolment or production feed included.
