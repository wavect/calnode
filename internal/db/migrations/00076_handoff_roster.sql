-- +goose Up
-- Invalidate the published revision even when two changes between polls
-- restore the original state. Do not disturb a terminal cancellation.
-- Construct the initial roster before enrolment in the booking transaction.
-- Clear both answers on booker replacement. Retain declines on host changes.
-- +goose StatementBegin
CREATE TRIGGER handoff_slot_revision AFTER UPDATE OF start_at,end_at,status,host_id,location_value ON bookings
WHEN OLD.start_at IS NOT NEW.start_at OR OLD.end_at IS NOT NEW.end_at
  OR OLD.status IS NOT NEW.status OR OLD.host_id IS NOT NEW.host_id
  OR (COALESCE(OLD.location_value,'') <> '' AND OLD.location_value IS NOT NEW.location_value)
BEGIN
    UPDATE booking_handoff SET fingerprint=NULL
    WHERE booking_id=OLD.id AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_attendee_insert AFTER INSERT ON booking_attendees
BEGIN
    UPDATE booking_handoff SET fingerprint=NULL, consent_revision=0, consent_version='', consent_lang=''
    WHERE booking_id=NEW.booking_id AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_attendee_delete AFTER DELETE ON booking_attendees
BEGIN
    UPDATE booking_handoff SET fingerprint=NULL, consent_revision=0, consent_version='', consent_lang=''
    WHERE booking_id=OLD.booking_id AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_attendee_revision AFTER UPDATE OF booking_id,email,is_organizer ON booking_attendees
WHEN OLD.email IS NOT NEW.email OR OLD.is_organizer IS NOT NEW.is_organizer OR OLD.booking_id IS NOT NEW.booking_id
BEGIN
    UPDATE booking_handoff SET fingerprint=NULL, consent_revision=0, consent_version='', consent_lang=''
    WHERE booking_id IN (OLD.booking_id, NEW.booking_id) AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_host_insert AFTER INSERT ON booking_hosts
BEGIN
    UPDATE booking_handoff SET fingerprint=NULL,
        consent_revision=CASE WHEN consent_accepted=1 THEN 0 ELSE consent_revision END,
        consent_version=CASE WHEN consent_accepted=1 THEN '' ELSE consent_version END,
        consent_lang=CASE WHEN consent_accepted=1 THEN '' ELSE consent_lang END
    WHERE booking_id=NEW.booking_id AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_host_delete AFTER DELETE ON booking_hosts
BEGIN
    UPDATE booking_handoff SET fingerprint=NULL,
        consent_revision=CASE WHEN consent_accepted=1 THEN 0 ELSE consent_revision END,
        consent_version=CASE WHEN consent_accepted=1 THEN '' ELSE consent_version END,
        consent_lang=CASE WHEN consent_accepted=1 THEN '' ELSE consent_lang END
    WHERE booking_id=OLD.booking_id AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_host_revision AFTER UPDATE OF user_id,is_primary,booking_id ON booking_hosts
WHEN OLD.user_id IS NOT NEW.user_id OR OLD.is_primary IS NOT NEW.is_primary OR OLD.booking_id IS NOT NEW.booking_id
BEGIN
    UPDATE booking_handoff SET fingerprint=NULL,
        consent_revision=CASE WHEN consent_accepted=1 THEN 0 ELSE consent_revision END,
        consent_version=CASE WHEN consent_accepted=1 THEN '' ELSE consent_version END,
        consent_lang=CASE WHEN consent_accepted=1 THEN '' ELSE consent_lang END
    WHERE booking_id IN (OLD.booking_id,NEW.booking_id) AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_host_identity AFTER UPDATE OF email ON users
WHEN OLD.email IS NOT NEW.email
BEGIN
    UPDATE booking_handoff SET fingerprint=NULL,
        consent_revision=CASE WHEN consent_accepted=1 THEN 0 ELSE consent_revision END,
        consent_version=CASE WHEN consent_accepted=1 THEN '' ELSE consent_version END,
        consent_lang=CASE WHEN consent_accepted=1 THEN '' ELSE consent_lang END
    WHERE booking_id IN (SELECT booking_id FROM booking_hosts WHERE user_id=OLD.id) AND retired=0;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER handoff_host_identity;
DROP TRIGGER handoff_host_revision;
DROP TRIGGER handoff_host_delete;
DROP TRIGGER handoff_host_insert;
DROP TRIGGER handoff_attendee_revision;
DROP TRIGGER handoff_attendee_delete;
DROP TRIGGER handoff_attendee_insert;
DROP TRIGGER handoff_slot_revision;
