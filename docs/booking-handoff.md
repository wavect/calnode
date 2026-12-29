# Optional booking handoff

Calnode can publish one private JSON snapshot per booking for a separate meeting assistant. The default is off. A second, independent switch enables a yes/no question for operators who process recordings on their own systems in Austria. There is no network sender, recording, additional email or change to the built-in transcription settings. This feature never grants permission to record.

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

The hosted booking form and confirmation show a video-call notice. Enrolled bookings include the notice in attendee confirmation and reschedule emails, calendar links, iCalendar attachments and provider event descriptions. Existing mail and invite preferences still apply. The German locale uses the German notice and URL. Other locales use English for this notice. Headless clients and third-party embeds should provide equivalent pre-booking information. Avoid adding another consent prompt or relying on a booking question.

## Active choice for a free meeting summary

Keep this second switch off until the exact wording is approved and the promised services are ready. Recording, storage, transcription and AI summaries must run on the operator's own systems in Austria without an additional external recording or AI provider. The meeting platform still processes the call. Offer the free summary only after successful capture and human review, through protected, expiring personal access. Include the expiry in the access invitation. No recording means no recording-based summary.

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

The offer contains `notice_version`, `lang`, the question in `label`, `yes_label`, `no_label`, `details`, `privacy_url` and `privacy_label`. Render all strings as text and the trusted URL as a link before submission. Explicit zh selects the Chinese disclosure even when the surrounding calendar falls back to another language. The other choice languages are en, de and es.

For an explicit answer, include this field in the ordinary `POST /v1/bookings` body. Use the exact version and language returned. Set `accepted` to the JSON boolean `true` for yes or `false` for no. Reuse the same body and idempotency key on retry.

```json
{"booking_consent":{"accepted":false,"notice_version":"example-v2","lang":"de"}}
```

Legacy API callers may omit the field. Omission, null, unsupported languages, stale versions, extra proof fields and ineligible requests leave the answer absent. They do not block an appointment. The response and intake answers never include it. A qualifying answer is bound to the initial booking revision, existing server creation timestamp and organizer address in the booking transaction. The database migration discards old checkbox decisions rather than translating them into v2 answers.

## Reader contract

The enrolment row commits with the booking. Every 15 seconds the publisher reconciles enrolled IDs with current booking data, including delayed calendar links and changes made while it was offline. Only canonical HTTPS Meet join links are eligible. A missing initial link waits for calendar provisioning. Monitor missing links and publisher errors. A bad roster or link after publication retires the handoff. Check the underlying booking before arranging a new handoff.

Each file is named `<id>.json` and contains one UTF-8 JSON object with a trailing newline. The publisher syncs a private 0600 temporary file before renaming it over the previous version. Never import temporary files.

- `id` is the lowercase Calnode booking UUID v4, unchanged across reschedules.
- `revision` is a positive integer increasing per ID as published state changes. Intermediate changes can coalesce. A retry or restart reproduces the same revision for the same state. Accept gaps and ignore older or identical revisions. Reject conflicting data at the same revision.
- `start` and `end` are UTC RFC 3339 strings ending in Z, optionally with fractional seconds. `url` is the attendee join URL. `kind` is `intro` or `technical`.
- `attendees` includes the booking organizer followed by all assigned hosts, deduplicated by email without regard to case. Entries contain only `email` and `lang`. German bookers use `de`, otherwise `en`. Hosts default to `en` because Calnode has no host language preference.
- An explicit v2 answer adds `booking_consent` with the organizer's `email`, server UTC `at`, `notice_version`, disclosure `lang`, `verified: false` and boolean `accepted`. Public booking cannot establish email ownership. Verify the matching address separately and check the event, revision and approved version before relying on any confirmation.
- A yes is valid only for the initial revision. A reschedule, reassignment, changed published snapshot, cancellation or superseded disclosure invalidates it. The initial provisioning of a missing Meet link is expected. A no suppresses further requests and carries forward with its original timestamp when the same booker reschedules. Neither answer transfers to a replacement address.
- A cancellation contains only `id`, `revision` and `cancelled: true`. Honor it even if the earlier snapshot was never received. Discard superseded plans and any positive consent when the revision changes.

### Consumer responsibilities

Calnode sends no reminder or summary for this handoff. The authenticated consumer may send at most one neutral, nonmarketing reminder per eligible participant and booking, normally four hours before the start with a three-hour fallback, if personal confirmation is outstanding. Keep it separate from [ordinary appointment reminders](appointment-reminders.md) at 24 hours and one hour. Skip the optional reminder if neither window leaves enough space. Examples include an unverified yes needing confirmation or an eligible added invitee. Deduplicate across retries and reschedules and recheck current state immediately before sending. Never ask again after a no, withdrawal, completed confirmation or cancellation. Never solicit a legacy booker with a missing, invalid or old choice. An absent choice is neither an agreement nor an explicit refusal. Require individual agreement from everyone present and stop if anyone withdraws or an unverified participant joins.

Choose only one synthetic sequence per isolated test. Each uses the same ID. Disable mail, joining and recording.

- [Unanswered](../internal/handoff/testdata/booked.json) or [unverified yes](../internal/handoff/testdata/choice.json), then [reschedule without inherited yes](../internal/handoff/testdata/rescheduled.json).
- [No](../internal/handoff/testdata/declined.json), then [reschedule retaining no](../internal/handoff/testdata/declined-rescheduled.json).
- Finish either sequence with [cancellation](../internal/handoff/testdata/cancelled.json).

## Pull and expiry

For remote reads, use a dedicated restricted SSH key, pin the host key independently and force a fixed exporter with read-only access to just this directory. Disable shell access, forwarding and PTY. Ignore caller-supplied paths and commands. Expose only regular, private UUID-named JSON files. Never expose the database, keys, logs or directory over HTTP.

The publisher removes `.ready` before each pass and writes a UTC RFC 3339 timestamp there only after success. Check that the timestamp is recent (for example within 60 seconds) and unchanged before and after reading. Retry a partial pass. Stop on stale, failed or inconsistent reads. Recheck before acting, including immediately before each meeting. A file alone cannot prove current attendance or consent. The consumer must require separate documented opt-in from each actual attendee before capture, stop on withdrawal or an unverified arrival and always offer the same call without recording.

Active files and tracking rows expire 24 hours after the meeting ends. A cancellation replaces personal details on the next successful pass. Its minimal record remains through the later of the previous expiry or seven days after cancellation is observed. Expiry runs only while the publisher is enabled and healthy. Source bookings follow their own policy. Stop readers before disabling the publisher, moving directories or restoring a database. Reconcile cancellations, expiry and revision high-water marks before resuming. Use a fresh empty outbox after restore. Securely dispose of obsolete copies under the operator's retention policy. Never use a missing file as evidence of consent.
