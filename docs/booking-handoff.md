# Optional booking handoff

Calnode can publish one private JSON snapshot per booking for a separate meeting assistant. The default is off. A second, independent switch enables an optional recording choice for operators who process recordings on their own systems in Austria. There is no network sender, recording, additional email or change to the built-in transcription settings. This feature never grants permission to record.

## Setup

Use a single HTTP server process as publisher. Give it a new dedicated directory on protected persistent storage outside any web root. The directory must already exist, be private to the service account (0700), have trusted parent directories and support same-directory atomic renames. Never share a directory between databases or writers. Keep it out of backups and source control.

Only the literal value `true` enables the handoff. These settings illustrate the format with synthetic values. Replace the event type UUIDs, name and public policy links before enabling. Use the same settings for any separate stdio booking process. The HTTP process alone writes files.

```dotenv
BOOKING_HANDOFF_ENABLED=false
BOOKING_HANDOFF_DIR=/srv/example/booking-outbox
BOOKING_HANDOFF_EVENTS=5fe426ac-3db7-4115-8029-77720ccc0a3f=intro,b29bf790-2b44-42c0-9fe5-d138efc72863=technical
BOOKING_HANDOFF_TOOL="Example Notes"
BOOKING_HANDOFF_PRIVACY_EN=https://example.invalid/privacy/#meeting-recording
BOOKING_HANDOFF_PRIVACY_DE=https://example.invalid/de/privacy/#meeting-recording
```

The HTTP server rejects unsafe outbox settings and demo mode. A missing or invalid disclosure version disables the question and leaves ordinary booking available. Check event IDs against the intended account. Only new free Google Meet bookings of the selected IDs qualify. Paid events, telephone substitutions, other providers and bookings made before activation are excluded. There is no history scan. Removing an ID or changing its kind while enabled retires its outstanding snapshots on the next pass. Retiring a snapshot does not cancel the underlying appointment.

The hosted booking form and confirmation show a video-call notice. Enrolled bookings include the notice in attendee confirmation and reschedule emails, calendar links, iCalendar attachments and provider event descriptions. Existing mail and invite preferences still apply. German and English use their corresponding notices. Spanish and Chinese use localized notices when their policy links are configured, with English as fallback. Headless clients and third-party embeds should provide equivalent pre-booking information. Avoid adding another consent prompt or relying on a booking question.

## Optional recording choice (v4 draft)

This is a distinct, disabled policy for a single booking. Use a new version such as `example-v4` with the same configuration below, a matching consumer and an approved, localized notice. Never upgrade v2 or v3 approvals. Switching policies retires previous active handoffs. Do not mix versions on a rollout or roll back to stale snapshots.

The hosted page, inline and popup widgets render just one initially unchecked, optional checkbox labelled with `label` immediately before submit, plus a separate link using `privacy_label` and `privacy_url`. Keep the remaining signed fields intact as metadata. Do not render the radio options or a second step. A displayed checked box sends `accepted:true`, an untouched or manually unticked box sends explicit `accepted:null`. An explicit false from a compatible client remains false. Missing, disabled, stale, unsupported or hidden offers must be omitted. The same proof, eligibility, retry and single follow-up rules below apply. The linked page must describe the entire scope, later guests, objection, withdrawal, the one possible follow-up and limits on sharing.

A positive decision enables only this meeting, including moves, devices and later arrivals. It does not show that anyone else consented. Before activation, document a separate lawful basis for anyone else recorded, provide advance notice to each participant including later arrivals, and ensure objections can stop recording immediately. Keep disabled where those safeguards or reliable provider evidence are unavailable. A reliably detected new human without a mapped identity alone does not interrupt this profile or require a further question. Refusal, objection, withdrawal, cancellation, lost room or ambiguous safety evidence always stop it. Require two distinct people to start, excluding bots. Allow at most five continuous minutes with one person after start. End immediately on an empty room or meeting end. No approval on rejoining. Release only the AI summary after separate recipient verification, at most seven days from release or until earlier withdrawal or expiry. Keep the manual review requirement for earlier bookings by checking the stored offer hash before automation. Attendance grants no access. Never share recordings or transcripts.

## Optional choice for one booking (v3)

All switches default to off. This profile requires a free Google Meet event with one host and one distinct booker. Enable it only after the actual service, withdrawal handling, admission checks and approved disclosure are ready. Keep the operator, four policy URLs, directory and event mappings above. Enable the two switches only for those event types. Use a new version ending in `-v3` for approved wording. Never reinterpret an older notice.

```dotenv
BOOKING_HANDOFF_ENABLED=false
BOOKING_HANDOFF_LOCAL_CONSENT=false
BOOKING_HANDOFF_OPERATOR=Example
BOOKING_HANDOFF_CONSENT_VERSION=example-v3
BOOKING_HANDOFF_PRIVACY_ES=https://example.invalid/es/privacy/#meeting-recording
BOOKING_HANDOFF_PRIVACY_ZH=https://example.invalid/zh/privacy/#meeting-recording
```

Hosted pages and both widgets offer two optional unselected radios. Users can also submit without choosing. They get the same appointment either way. The disclosure explains the one optional follow-up in advance. No selection, recording or email permission is inferred from booking. Neither the answer nor the presentation token belongs in calendar metadata, analytics, custom questions or reminders.

Headless clients request `GET /v1/event-types/{slug}/public?lang=de`. Check the free Meet eligibility, exact approved version, language and policy URL. Render the question, both labels, details and policy link as supplied before submission. Only when this offer was actually displayed, include the following field in `POST /v1/bookings`.

```json
{"booking_consent":{"notice_version":"example-v3","lang":"de","presentation_token":"<verbatim token from the offer>","accepted":null}}
```

| Presented answer | JSON accepted | Separate question to the booker |
| --- | --- | --- |
| Yes | true | Never, including after a move |
| No | false | One optional question if still eligible, no recording without a later affirmative action |
| Left blank | null | Same one-question limit, no recording without an affirmative action |

Omit the whole object for hidden, legacy, fallback and phone flows. Missing, invalid, stale or reused evidence creates an ordinary booking with no personal handoff. A random single-use token binds the server-issued notice, language, event type and time. It expires after one hour or server restart. Issuance alone cannot prove a human saw the form or owns an address. Refresh before submission and compare all material fields, ignoring token rotation. On a changed offer discard the decision. An uncertain retry must reuse the **same request bytes and idempotency key**. Only the token digest and the digest of the exact localized notice are stored alongside the decision. Any change to that notice or policy URL invalidates outstanding evidence. Use a new version for material policy changes, even when the linked page URL stays the same. A fresh booking requires a new presentation. Never log tokens or booking bodies.

The schedule contains a stable booking ID, increasing revision, UTC times, kind, current canonical Meet URL, then booker and host in `attendees`. `booking_consent` has the original server UTC `at`, `email`, `lang`, `notice_version`, `verified: false`, and explicit `accepted` as shown above. A move of the same booking preserves that evidence and advances the revision. Replace the old slot and room. Missing people, ambiguous roles, changed identities, changed event type or notice, or cancellation produce a minimal terminal record with only `id`, higher `revision` and `cancelled: true`. Never grant permission to a different person or a new appointment.

The consumer alone owns any follow-up. Persist the one-attempt limit by stable booking and booker, including across restart, retry and moves. Move only unsent work. Prefer four hours before, with a three-hour fallback. Respect short-notice cutoffs, prior yes, any later answer, objection, withdrawal and cancellation. Do not retry an uncertain delivery. A link preview or GET must never change a choice. For v3, verify current identity and all actual participants independently before any capture. Under that policy stop on withdrawal, cancellation, stale state or an unverified arrival. Keep this workflow independent of the two ordinary appointment emails. Never ask again after a yes.

Enable v3 only with a consumer that starts capture with two or more identified and consenting people. Bots do not count. After start, one authorized person can remain alone for at most five continuous minutes. End immediately on an empty room or meeting end. A verified return before timeout does not require a second consent. Never apply this interval to an identity or consent failure. Any release requires separate verification of the intended recipient and manual review of the summary text. Release only this text, for at most seven days from release or until earlier withdrawal or expiry. No raw media or transcript access is granted.

### Optional private schedule transport

A separate TLS 1.3 listener is disabled unless explicitly configured together with v3 or v4. It is never registered on the public web server. Use dedicated private addresses, a trusted network restricted to the single reader, and two dedicated certificate authorities. Leave the address unset until deployment. Never publish this listener on all interfaces, forward it through a public proxy or give the reader a user API key.

```dotenv
BOOKING_HANDOFF_LISTEN=
BOOKING_HANDOFF_SERVER_CERT=/run/private/schedule-server.pem
BOOKING_HANDOFF_SERVER_KEY=/run/private/schedule-server.key
BOOKING_HANDOFF_CLIENT_CA=/run/private/schedule-client-ca.pem
BOOKING_HANDOFF_CLIENT_CERT=/run/private/schedule-client.pem
```

Use absolute, trusted paths to dedicated PEM files. Keep the private server key owner-only. Generate the client key on the encrypted reader volume. Exchange only public certificates and verify fingerprints independently. The server requires the exact client leaf **and** a valid clientAuth chain to the dedicated client CA. On the reader, trust only the dedicated server CA, check the exact SHA-256 digest of the server leaf in DER format, and require the destination IP SAN. Keep both CA keys offline. Rotate and revoke by stopping the reader, replacing the appropriate trust material, restarting the publisher and checking with synthetic data before resuming.

Use a literal RFC 1918 IPv4 address and port for the listener, or loopback for tests. In containers, explicitly pin the internal bind address and any private host mapping. Test that the route is unreachable from public interfaces. The only supported request is `GET /v1/notetaker/schedule` without a query or body. Disable proxies, redirects, cookies and decompression. Expect 200, `application/x-ndjson`, `Cache-Control: no-store`, one compact JSON object per line, then `{"count":N}`, newline and EOF. Reject responses of 16 MiB or more or lines of 256 KiB or more. Check count, unique IDs, current revisions and schema before acting. Stop on any error or missing record.

The server returns only the in-memory results of a completed outbox pass. It withholds the feed when the matching marker is missing, changed or at least 45 seconds old, or the database signals an unprocessed change. The normal outbox expiry rules below still apply for post-call reconciliation. Use a fresh private directory and exclude it from backups. Protect and minimize access to the primary database and its backups.

Before upgrade back up the database consistently. Migrations 77 and 78 never turn existing rows into evidence. Migration 78 invalidates draft v3 answers that predate exact notice binding. A failed or unsupported local notice configuration must never silently enable a legacy export. To disable, stop readers first, remove the private listener mapping, switch off both flags, and restart without publishing. For rollback stop writers, reconcile cancellations and withdrawal state, and run the migration down with the new build before using the older binary. The downgrade retires v3 entries. Never restore an old snapshot as current permission.

## Legacy v2 choice for a free meeting summary

The following required-choice behavior is for existing v2 deployments only. It does not apply to v3 or v4.

Keep this second switch off until the exact wording is approved and the promised services are ready. Recording, storage, transcription and AI summaries must run on the operator's own systems in Austria without an additional external recording or AI provider. The meeting platform still processes the call. Offer the free summary only after successful capture and human review, through protected personal access for at most seven days. Include the expiry in the access invitation. No recording means no recording-based summary.

Archive the approved wording and configuration by version. Use a unique operator identifier ending in `-v2` and rotate its prefix when the text, scope, operator or terms change. Configure all four public HTTPS policy URLs, including the two above.

```dotenv
BOOKING_HANDOFF_LOCAL_CONSENT=false
BOOKING_HANDOFF_OPERATOR=Example
BOOKING_HANDOFF_CONSENT_VERSION=example-v2
BOOKING_HANDOFF_PRIVACY_ES=https://example.invalid/es/privacy/#meeting-recording
BOOKING_HANDOFF_PRIVACY_ZH=https://example.invalid/zh/privacy/#meeting-recording
```

The hosted form, inline widget and popup require an explicit answer when a valid offer is present. Neither radio is preselected. Both answers book the same appointment. Email and slot changes reset the choice. A phone selection clears and hides it. Recording is voluntary, revocable and specific to the individual and provider. Never use these answers for marketing or analytics.

Headless clients request `GET /v1/event-types/{slug}/public?lang=de` with the desired language. Check the returned `booking_consent` against the approved version, language and exact public policy URL. Require `location_type: "google_meet"`, `price_cents: 0` and no phone substitution. Never show the question for a fallback, a missing or incomplete offer, or a previous checkbox version.

The offer contains `notice_version`, `lang`, the question in `label`, `yes_label`, `no_label`, `details`, `privacy_url` and `privacy_label`. Render all strings as text and the trusted URL as a link before submission. The Simplified Chinese calendar uses zh for the disclosure, receipt and booking request, including when a visitor selects zh-CN. The other choice languages are en, de and es.

For an explicit answer, include this field in the ordinary `POST /v1/bookings` body. Use the exact version and language returned. Set `accepted` to the JSON boolean `true` for yes or `false` for no. Reuse the same body and idempotency key on retry.

```json
{"booking_consent":{"accepted":false,"notice_version":"example-v2","lang":"de"}}
```

Legacy API callers may omit the field. Omission, null, unsupported languages, stale versions, extra proof fields and ineligible requests leave the answer absent. They do not block an appointment. The response and intake answers never include it. A qualifying answer is bound to the initial booking revision, existing server creation timestamp and organizer address in the booking transaction. The database migration discards old checkbox decisions rather than translating them into v2 answers.

## Reader contract

The general snapshot rules apply to both profiles. The initial-revision and decline rules below apply only to v2.

The enrolment row commits with the booking. Every 15 seconds the publisher reconciles enrolled IDs with current booking data, including delayed calendar links and changes made while it was offline. Only canonical HTTPS Meet join links are eligible. A missing initial link waits for calendar provisioning. Monitor missing links and publisher errors. An unsupported roster, invalid time interval or noncanonical link retires only that handoff with a minimal cancellation, even before first publication. Other cancellations continue to publish. The actual appointment remains unchanged. Check the underlying booking before arranging a new handoff.

Each file is named `<id>.json` and contains one UTF-8 JSON object with a trailing newline. The publisher syncs a private 0600 temporary file before renaming it over the previous version. Never import temporary files.

- `id` is the lowercase Calnode booking UUID v4, unchanged across reschedules.
- `revision` is a positive integer increasing per ID as published state changes. Intermediate changes can coalesce. Migration 76 invalidates the previous revision on slot and roster changes even when restored between polls. A retry or restart reproduces the same revision for the same state. Accept gaps and ignore older or identical revisions. Reject conflicting data at the same revision.
- `start` and `end` are UTC RFC 3339 strings ending in Z, optionally with fractional seconds. `url` is the attendee join URL. `kind` is `intro` or `technical`.
- `attendees` includes exactly one booking organizer followed by all assigned hosts. The primary host must match the booking. Every address must be valid and distinct without regard to case. A self-booking, an additional guest outside the supported organizer and host roles, duplicate roles or missing assignments retire the handoff. Never assume that the booking roster proves who actually attends. Each entry has `email` and `lang` (de, en, es or zh with English fallback). Hosts use `en` because Calnode has no host language preference. Optional `timezone` is the person’s own stored IANA time zone (including UTC). Unknown or invalid zone identifiers are omitted. The booking service itself defaults missing zones to UTC.
- An explicit v2 answer adds `booking_consent` with the organizer's `email`, server UTC `at`, `notice_version`, disclosure `lang`, `verified: false` and boolean `accepted`. Public booking cannot establish email ownership. Verify the matching address separately and check the event, revision and approved version before relying on any confirmation.
- In v2 a yes is valid only for the initial revision. A reschedule, reassignment, changed published snapshot, cancellation or superseded disclosure invalidates it. The initial provisioning of a missing Meet link is expected. A no suppresses further requests and carries forward with its original timestamp when the same booker reschedules. Neither answer transfers to a replacement address.
- A cancellation revokes the handoff and any prior approvals. It contains only `id`, `revision` and `cancelled: true`. Honor it even if the earlier snapshot was never received. Discard superseded plans and any positive consent when the revision changes.

### Compatibility and delivery

Upgrade readers first. They must accept historical entries without a time zone and support all four languages before activating this publisher. Zone and language changes affect the deterministic snapshot revision, including when upgrading an existing deployment. A new revision cannot inherit an earlier yes. The disclosure text is still under review. Before activation freeze it with its version across all clients.

The disclosure language must match the booking language (English for other supported calendar languages). Use the explicit `language` field independently of the answer. Ambiguous repeated fields or incompatible choices leave the booking unanswered. A successful appointment is never a signal to resubmit without the choice. Use the same idempotency key and exact request bytes on an uncertain retry within the native 24-hour window. A pending identical request can return 409. Distinguish it from a slot conflict. A changed body on a completed key returns 422.

A successful booking response precedes mail delivery. Its `invite_delivery` describes configuration. The default `calendar` uses connected host calendars with a Calnode attachment fallback when there is no destination. `calnode` uses guestless host events and a Calnode email attachment. `none` suppresses calendar invitations. None of these guarantees email delivery. Keep confirmation and reminder preferences, actual provider capability and mail transport separate. Never assume a missing response field means mail was sent.

Calendar URLs, provider descriptions and ICS attachments omit private management actions. Direct management links belong only in the individual attendee email. Management pages disable analytics and injected scripts because the URL contains private access. Hosted handoff pages also disable tracking. Operators of external embeds must exclude form inputs, meeting links and booking events from third-party tracking and session replay. Check this before enabling any offer.

### Legacy v2 consumer responsibilities

Calnode sends no reminder or summary for this handoff. The authenticated consumer may send at most one neutral, nonmarketing reminder per eligible participant and booking, normally four hours before the start with a three-hour fallback, if personal confirmation is outstanding. Keep it separate from [ordinary appointment reminders](appointment-reminders.md) at 24 hours and one hour. Skip the optional reminder if neither window leaves enough space. Examples include an unverified yes needing confirmation or an eligible added invitee. Deduplicate across retries and reschedules and recheck current state immediately before sending. Never ask again after a no, withdrawal, completed confirmation or cancellation. Never solicit a legacy booker with a missing, invalid or old choice. An absent choice is neither an agreement nor an explicit refusal. Require individual agreement from everyone present and stop if anyone withdraws or an unverified participant joins.

Choose only one synthetic sequence per isolated test. Each uses the same ID. Disable mail, joining and recording.

- [Unanswered](../internal/handoff/testdata/booked.json) or [unverified yes](../internal/handoff/testdata/choice.json), then [reschedule without inherited yes](../internal/handoff/testdata/rescheduled.json).
- [No](../internal/handoff/testdata/declined.json), then [reschedule retaining no](../internal/handoff/testdata/declined-rescheduled.json).
- Finish either sequence with [cancellation](../internal/handoff/testdata/cancelled.json).

## Pull and expiry

For remote reads, use a dedicated restricted SSH key, pin the host key independently and force a fixed exporter with read-only access to just this directory. Disable shell access, forwarding and PTY. Ignore caller-supplied paths and commands. Expose only regular, private UUID-named JSON files. Never expose the database, keys, logs or directory over HTTP.

The publisher removes `.ready` before each pass and writes a UTC RFC 3339 timestamp there only after success. Check that the timestamp is recent (for example within 60 seconds) and unchanged before and after reading. Retry a partial pass. Stop on stale, failed or inconsistent reads. Recheck before acting, including immediately before each meeting. A file alone cannot prove current attendance or consent. The consumer must require separate documented opt-in from each actual attendee before capture, stop on withdrawal or an unverified arrival and always offer the same call without recording.

Active files and tracking rows expire 24 hours after the meeting ends. A cancellation replaces personal details on the next successful pass. Its minimal record remains through the later of the previous expiry or seven days after cancellation is observed. Expiry runs only while the publisher is enabled and healthy. Source bookings follow their own policy. Stop readers before disabling the publisher, moving directories or restoring a database. Reconcile cancellations, expiry and revision high-water marks before resuming. Use a fresh empty outbox after restore. Securely dispose of obsolete copies under the operator's retention policy. Never use a missing file as evidence of consent.
