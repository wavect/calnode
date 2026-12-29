-- +goose Up
-- One server-issued offer can enrol only one booking. No raw tokens or addresses.
ALTER TABLE booking_handoff ADD COLUMN presentation_hash BLOB;
CREATE UNIQUE INDEX handoff_presentation ON booking_handoff(presentation_hash);

DROP TRIGGER handoff_booking_change;
-- +goose StatementBegin
CREATE TRIGGER handoff_booking_change AFTER UPDATE OF start_at,end_at,status,host_id,location_value ON bookings
WHEN OLD.start_at IS NOT NEW.start_at OR OLD.end_at IS NOT NEW.end_at
  OR OLD.status IS NOT NEW.status OR OLD.host_id IS NOT NEW.host_id
  OR (COALESCE(OLD.location_value,'') <> '' AND OLD.location_value IS NOT NEW.location_value)
BEGIN
    -- Only legacy affirmative choices expire on reschedule. New choices
    -- are bound to the booking and people, not a particular time or link.
    UPDATE booking_handoff SET consent_version='', consent_lang='', consent_revision=0, consent_accepted=NULL
    WHERE booking_id=OLD.id AND consent_revision<>0
      AND ((presentation_hash IS NULL AND consent_accepted=1) OR NEW.status<>'confirmed'
        OR OLD.host_id IS NOT NEW.host_id);
END;
-- +goose StatementEnd

-- A different purpose or host cannot inherit a v3 answer.
-- +goose StatementBegin
CREATE TRIGGER handoff_purpose_change AFTER UPDATE OF event_type_id ON bookings
WHEN OLD.event_type_id IS NOT NEW.event_type_id
BEGIN
 UPDATE booking_handoff SET consent_version='', consent_lang='', consent_revision=0, fingerprint=NULL
 WHERE booking_id=OLD.id AND presentation_hash IS NOT NULL AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_primary_contact_change AFTER UPDATE OF email ON users
WHEN OLD.email IS NOT NEW.email
BEGIN
 UPDATE booking_handoff SET consent_version='', consent_lang='', consent_revision=0, fingerprint=NULL
 WHERE booking_id IN (SELECT booking_id FROM booking_hosts WHERE user_id=OLD.id)
 AND presentation_hash IS NOT NULL AND retired=0;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER handoff_primary_contact_change;
DROP TRIGGER handoff_purpose_change;
DROP TRIGGER handoff_booking_change;
-- +goose StatementBegin
CREATE TRIGGER handoff_booking_change AFTER UPDATE OF start_at,end_at,status,host_id,location_value ON bookings
WHEN OLD.start_at IS NOT NEW.start_at OR OLD.end_at IS NOT NEW.end_at
  OR OLD.status IS NOT NEW.status OR OLD.host_id IS NOT NEW.host_id
  OR (COALESCE(OLD.location_value,'') <> '' AND OLD.location_value IS NOT NEW.location_value)
BEGIN
    -- A decline still suppresses requests after rescheduling. A yes cannot
    -- move to a new slot, even if it changes before the first outbox pass.
    UPDATE booking_handoff SET consent_version='', consent_lang='', consent_revision=0, consent_accepted=NULL
    WHERE booking_id=OLD.id AND consent_revision<>0
      AND (consent_accepted=1 OR NEW.status<>'confirmed');
END;
-- +goose StatementEnd

-- Keep prior answers out of the legacy publisher on downgrade.
UPDATE booking_handoff SET retired=1, consent_revision=0, consent_version='', consent_lang='', fingerprint=NULL
 WHERE presentation_hash IS NOT NULL;
DROP INDEX handoff_presentation;
ALTER TABLE booking_handoff DROP COLUMN presentation_hash;
