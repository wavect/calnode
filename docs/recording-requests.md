# Recording requests

This optional module collects a decision for a meeting. It does not start a
recorder or establish permission on behalf of another participant.

Use a single HTTP instance with the optional v4 booking handoff, an HTTPS
public origin and one Google destination calendar with conflict checks.
Set `RECORDING_REQUEST_ACCOUNT` to that calendar owner's primary address.
Use a dedicated organization domain. Its addresses and subdomains are excluded.
Leave `RECORDING_REQUEST_MODE` unset to disable the feature.

* `preview` reconciles bookings and calendar events every 30 seconds. It never
  issues a new link or sends an email.
* `send` reserves at most one private message per external recipient. For a
  confirmed Calnode booking with an unanswered option, the first eligible
  refresh is one hour after creation, even for calls scheduled weeks ahead.
  The original booking time and contact limit survive a reschedule.
  A recorded yes or no suppresses the request.
* Calendar-only events keep the five-hour lookup and four-hour send window.
  Both sources skip requests with one minute or less until the start.
  A transport failure may leave a message undelivered. Reservations are
  deliberately never retried.
* Incoming invitations must be accepted. Owner events and incoming invitations
  use the same Meet, Zoom and Teams link validation. Calnode bookings take
  priority over overlapping calendar entries. An ambiguous room is skipped.

A yes sets a meeting-level signal. A missing reply stays unanswered. An
explicit no overrides every yes, including after a reschedule. A changed
participant scope closes the request. The reader must check the exact event,
room, start, end and freshness (90 seconds) before acting and stop on a veto.
Use a separate check for the applicable recording permissions.

Serve `/recording-choice` over HTTPS without caching, third-party scripts or
request-body logs. A GET never changes a choice. The fragment carries a bearer
token. Recipients should not forward the link. Hashed identifiers and replies
are removed on refresh seven days after the meeting ends. Existing backups
follow their own retention schedule. Switching off the feature also suspends
refresh, cleanup and access to previous links. Stop dependent processes first.
