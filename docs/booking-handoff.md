# Optional booking handoff

Calnode can publish one private JSON snapshot per booking for a separate meeting assistant. The default is off. A second, independent switch enables an optional individual choice for operators who process recordings on their own systems. There is no network sender, recording, additional email or change to the built-in transcription settings. This feature never grants permission to record.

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

The HTTP server rejects invalid enabled settings and demo mode. Check event IDs against the intended account. Only new free Google Meet bookings of the selected IDs qualify. Paid events, telephone substitutions, other providers and bookings made before activation are excluded. There is no history scan. Removing an ID or changing its kind while enabled retires its outstanding snapshots on the next pass. Retiring a snapshot does not cancel the underlying appointment.

The hosted booking form and confirmation show a video-call notice. Enrolled bookings include the notice in attendee confirmation and reschedule emails, calendar links, iCalendar attachments and provider event descriptions. Existing mail and invite preferences still apply. The German locale uses the German notice and URL. Other locales use English for this notice. Headless clients and third-party embeds should provide equivalent pre-booking information. Avoid adding another consent prompt or relying on a booking question.

## Optional local processing disclosure

Keep this second switch off unless the exact published wording, including processing on the operator's own systems without an additional external recording or AI provider, is accurate and approved. Archive the approved wording and configuration by version. Change the version whenever the text, operator, scope or terms change. Configure all four HTTPS privacy links, including the two above.

```dotenv
BOOKING_HANDOFF_LOCAL_CONSENT=false
BOOKING_HANDOFF_OPERATOR=Example
BOOKING_HANDOFF_CONSENT_VERSION=example-v1
BOOKING_HANDOFF_PRIVACY_ES=https://example.invalid/es/privacy/#meeting-recording
BOOKING_HANDOFF_PRIVACY_ZH=https://example.invalid/zh/privacy/#meeting-recording
```

The hosted booking page and inline and popup widgets show one initially unchecked, optional checkbox. Changing email or selecting a telephone appointment clears it. An unchecked choice never authorizes capture. The choice is personal and specific to the described tool. It cannot cover another attendee, a different recording provider or marketing.

Headless clients should request `GET /v1/event-types/{slug}/public?lang=de` with the desired language. For eligible event types the optional `booking_consent` object contains `notice_version`, `lang`, `label`, `details`, `privacy_url` and `privacy_label`. Supported choice languages are en, de, es and zh. Explicit zh selects the Chinese disclosure even when the surrounding calendar uses its normal fallback. Require a valid offer, `location_type: "google_meet"`, a zero price and no phone substitution. Render the complete offer as text and a trusted link before submission. Never show it on fallback forms or infer its availability from the event type.

Only after an explicit check, include this additional field in the ordinary `POST /v1/bookings` body, using the exact returned version and language. Omit it otherwise. Reuse the same body and idempotency key on retry.

```json
{"booking_consent":{"accepted":true,"notice_version":"example-v1","lang":"de"}}
```

Unknown proof fields, unsupported languages, stale versions and disabled offers do not produce a choice. Booking remains available. The response and intake answers never include it. A qualifying choice is bound to the booking and revision 1 in the booking transaction, using the existing creation timestamp and organizer address. A changed schedule, cancellation, reassignment, changed published snapshot or superseded version invalidates it. The initial provisioning of a missing Meet link is expected.

## Reader contract

The enrolment row commits with the booking. Every 15 seconds the publisher reconciles enrolled IDs with current booking data, including delayed calendar links and changes made while it was offline. Only canonical HTTPS Meet join links are eligible. A missing initial link waits for calendar provisioning. Monitor missing links and publisher errors. A bad roster or link after publication retires the handoff. Check the underlying booking before arranging a new handoff.

Each file is named `<id>.json` and contains one UTF-8 JSON object with a trailing newline. The publisher syncs a private 0600 temporary file before renaming it over the previous version. Never import temporary files.

- `id` is the lowercase Calnode booking UUID v4, unchanged across reschedules.
- `revision` is a positive integer increasing per ID as published state changes. Intermediate changes can coalesce. A retry or restart reproduces the same revision for the same state. Accept gaps and ignore older or identical revisions. Reject conflicting data at the same revision.
- `start` and `end` are UTC RFC 3339 strings ending in Z, optionally with fractional seconds. `url` is the attendee join URL. `kind` is `intro` or `technical`.
- `attendees` includes the booking organizer followed by all assigned hosts, deduplicated by email without regard to case. Entries contain only `email` and `lang`. German bookers use `de`, otherwise `en`. Hosts default to `en` because Calnode has no host language preference.
- Optional `booking_consent` appears only for an affirmative choice on the original revision. It contains the organizer's `email`, server UTC `at`, `notice_version`, disclosure `lang` and `verified: false`. Public booking cannot establish email ownership. The authenticated consumer must verify the matching address separately, check the exact event, revision and approved version, and obtain individual confirmation before relying on it. Do not send duplicate requests or repeatedly prompt anyone who declines. A missing choice never counts as agreement.
- A cancellation contains only `id`, `revision` and `cancelled: true`. Honor it even if the earlier snapshot was never received. Discard superseded plans and consent when the revision changes.

Synthetic examples cover [creation](../internal/handoff/testdata/booked.json), [an alternative with a personal choice](../internal/handoff/testdata/choice.json), [rescheduling](../internal/handoff/testdata/rescheduled.json) and [cancellation](../internal/handoff/testdata/cancelled.json). Use isolated test mode with no mail or conferencing access.

## Pull and expiry

For remote reads, use a dedicated restricted SSH key, pin the host key independently and force a fixed exporter with read-only access to just this directory. Disable shell access, forwarding and PTY. Ignore caller-supplied paths and commands. Expose only regular, private UUID-named JSON files. Never expose the database, keys, logs or directory over HTTP.

The publisher removes `.ready` before each pass and writes a UTC RFC 3339 timestamp there only after success. Check that the timestamp is recent (for example within 60 seconds) and unchanged before and after reading. Retry a partial pass. Stop on stale, failed or inconsistent reads. Recheck before acting, including immediately before each meeting. A file alone cannot prove current attendance or consent. The consumer must require separate documented opt-in from each actual attendee before capture, stop on withdrawal or an unverified arrival and always offer the same call without recording.

Active files and tracking rows expire 24 hours after the meeting ends. A cancellation replaces personal details on the next successful pass. Its minimal record remains through the later of the previous expiry or seven days after cancellation is observed. Expiry runs only while the publisher is enabled and healthy. Source bookings follow their own policy. Stop readers before disabling the publisher, moving directories or restoring a database. Reconcile cancellations, expiry and revision high-water marks before resuming. Use a fresh empty outbox after restore. Securely dispose of obsolete copies under the operator's retention policy. Never use a missing file as evidence of consent.
