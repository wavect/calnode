-- +goose Up
-- NULL means no answer. Never upgrade an old checkbox into either v2 answer.
ALTER TABLE booking_handoff ADD COLUMN consent_accepted INTEGER CHECK (consent_accepted IN (0,1));
UPDATE booking_handoff SET consent_version='', consent_lang='', consent_revision=0 WHERE consent_revision<>0;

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

-- The existing booker-change trigger clears consent_revision on a change
-- of identity. Never transfer either answer to another email address.
-- +goose StatementBegin
CREATE TRIGGER handoff_clear_answer AFTER UPDATE OF consent_revision ON booking_handoff
WHEN NEW.consent_revision=0 AND NEW.consent_accepted IS NOT NULL
BEGIN
    UPDATE booking_handoff SET consent_accepted=NULL WHERE booking_id=NEW.booking_id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER handoff_clear_answer;
DROP TRIGGER handoff_booking_change;
-- A downgrade must never reinterpret a v2 decline as a v1 affirmative.
UPDATE booking_handoff SET consent_version='', consent_lang='', consent_revision=0 WHERE consent_revision<>0;
ALTER TABLE booking_handoff DROP COLUMN consent_accepted;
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
