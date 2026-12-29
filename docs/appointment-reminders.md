# Appointment reminders

This optional profile uses Calnode’s existing email worker and durable `reminder.send` jobs. It works independently of recording, the booking handoff and any personal confirmation. It does not send SMS, use tracking pixels for responses or ask anyone to confirm recording.

## Settings

Leave `APPOINTMENT_REMINDER_SLUGS` empty to keep the current event editor settings. Ordinarily, an event with no reminder list receives a single 24-hour reminder. For a selected event, the following profile replaces the list and free-form reminder subject and note at runtime. It does not edit the database settings or add a second schedule. The editor continues to display the stored values.

```dotenv
APPOINTMENT_REMINDER_SLUGS=intro,review
```

1. Substitute exact event slugs. Set the same list on all booking processes and workers that share a database. At startup, the server resolves each slug to an event ID. Check startup warnings for missing events, which retain normal behavior. Recheck the list after renaming or recreating an event. Demo mode ignores this option.
2. Check the assigned hosts’ attendee confirmation and reminder switches in notification settings, the sender and SMTP delivery, the instance branding, and the HTTPS booker-facing address (`PUBLIC_BASE_URL` or `BASE_URL`). Do not enable a parallel reminder campaign. Calendar apps can independently notify their own users.
3. Test new bookings, reschedules and cancellations with a mail capture service before activation. New bookings and reschedules use the profile across the hosted form, widgets and API. Existing jobs are not backfilled. Clearing the setting restores the editor configuration for new scheduling and suppresses unsent profile jobs. Restart all processes together when changing settings. Drain profile jobs before rolling back to a binary that does not understand them.

## Delivery rules

| When | Message |
| --- | --- |
| Booking confirmed | The ordinary confirmation and calendar invitation follow existing host and delivery preferences. Paid bookings wait for successful payment. |
| 24 hours before start | Clearly automated service email with local time, meeting details and a short preparation suggestion. |
| 1 hour before start | Short automated reminder with access details. |

Both reminders go only to the booking organizer, subject to the assigned host’s reminder preference. There is no automated morning follow-up. For a high-value appointment, the host may personally follow up that morning if there is a specific question worth discussing.

The worker uses elapsed UTC hours and shows the booker’s local date, time, zone and UTC offset. The booking client supplies `timezone` and `language`. This profile supports the booking catalogue languages, including German, English, Spanish and Chinese. Canadian French uses French copy and its own date and time formats. The hosted calendar, receipts, invitations and transactional mail share a Simplified Chinese catalogue. The hosted calendar accepts `?lang=zh` and `?lang=zh-CN`. Use `language: "zh"` for API bookings. Unsupported languages fall back to English. The profile suppresses the built-in English note on confirmations, reschedules and cancellations. Operator-written notes and subject overrides for those messages remain unchanged. Review those settings for all client languages.

A valid HTTPS location is linked. A telephone substitution explains that the host will call without repeating the submitted number. When access details are missing, the message directs the booker to check the invitation or contact the organizer. An HTTPS public base enables a separate native reschedule/cancel link for the booker. Only the token hash is stored. The original confirmation link stays valid until normal rotation.

Skip any offset less than two hours from scheduling, including missed offsets. At least 26 hours of lead time allows both emails, three to under 26 hours allows only the last, and under three hours allows neither. The worker skips jobs at or beyond ten minutes late, after start, after cancellation, without confirmed payment where required, or for another slot. The worker checks the latest booking timestamp again immediately before dispatch and bounds the SMTP deadline by the delivery window. A reschedule replaces pending jobs and binds replacements to the new start time. The native queue deduplicates live jobs, and a retained finished job also blocks a replay of that slot and offset. As with other SMTP mail, a crash after delivery but before acknowledgement can lead to a retry. A message already handed to the mail server cannot be recalled.

An independent [booking handoff](booking-handoff.md) consumer may send at most one neutral reminder for a still outstanding personal confirmation. Its normal time is four hours before the meeting, with three hours as a fallback. It must leave the required spacing from service messages and skip the reminder if neither window is suitable.

[Optional SMTP branding and references](appointment-references.md) have separate settings. No booking or recording choice authorizes reference material.
