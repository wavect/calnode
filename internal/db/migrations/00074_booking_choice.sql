-- +goose Up
-- Optional, personal, unverified expression of interest. The original booker
-- address and server timestamp are already stored on the booking.
ALTER TABLE booking_handoff ADD COLUMN consent_version TEXT NOT NULL DEFAULT '';
ALTER TABLE booking_handoff ADD COLUMN consent_lang TEXT NOT NULL DEFAULT '';
ALTER TABLE booking_handoff ADD COLUMN consent_revision INTEGER NOT NULL DEFAULT 0;

-- A reschedule can precede even the first outbox pass. Invalidate in the
-- mutation transaction. Initial calendar link provisioning is expected.
-- +goose StatementBegin
CREATE TRIGGER handoff_booking_change AFTER UPDATE OF start_at,end_at,status,host_id,location_value ON bookings
WHEN OLD.start_at IS NOT NEW.start_at OR OLD.end_at IS NOT NEW.end_at
  OR OLD.status IS NOT NEW.status OR OLD.host_id IS NOT NEW.host_id
  OR (COALESCE(OLD.location_value,'') <> '' AND OLD.location_value IS NOT NEW.location_value)
BEGIN
    UPDATE booking_handoff SET consent_version='', consent_lang='', consent_revision=0
    WHERE booking_id=OLD.id AND consent_revision<>0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_booker_change AFTER UPDATE OF email,is_organizer ON booking_attendees
WHEN OLD.email IS NOT NEW.email OR OLD.is_organizer IS NOT NEW.is_organizer
BEGIN
    UPDATE booking_handoff SET consent_version='', consent_lang='', consent_revision=0
    WHERE booking_id=OLD.booking_id AND consent_revision<>0;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER handoff_booker_change;
DROP TRIGGER handoff_booking_change;
ALTER TABLE booking_handoff DROP COLUMN consent_revision;
ALTER TABLE booking_handoff DROP COLUMN consent_lang;
ALTER TABLE booking_handoff DROP COLUMN consent_version;
