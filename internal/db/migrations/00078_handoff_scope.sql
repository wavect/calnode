-- +goose Up
-- Do not infer the contents of a past notice from its version label.
ALTER TABLE booking_handoff ADD COLUMN offer_hash BLOB;
UPDATE booking_handoff SET consent_revision=0,consent_version='',consent_lang='',fingerprint=NULL
 WHERE presentation_hash IS NOT NULL AND retired=0;

-- A temporary change of scope must not disappear between publisher passes.
-- +goose StatementBegin
CREATE TRIGGER handoff_booking_scope AFTER UPDATE OF payment_status,location_type ON bookings
WHEN OLD.payment_status IS NOT NEW.payment_status OR OLD.location_type IS NOT NEW.location_type
BEGIN
 UPDATE booking_handoff SET consent_revision=0,consent_version='',consent_lang='',fingerprint=NULL
 WHERE booking_id=NEW.id AND presentation_hash IS NOT NULL AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_event_scope AFTER UPDATE OF location_type,price_cents,archived_at ON event_types
WHEN OLD.price_cents IS NOT NEW.price_cents OR OLD.location_type IS NOT NEW.location_type OR OLD.archived_at IS NOT NEW.archived_at
BEGIN
 UPDATE booking_handoff SET consent_revision=0,consent_version='',consent_lang='',fingerprint=NULL
 WHERE booking_id IN (SELECT id FROM bookings WHERE event_type_id=NEW.id)
 AND presentation_hash IS NOT NULL AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_host_archive AFTER UPDATE OF archived_at ON users
WHEN OLD.archived_at IS NOT NEW.archived_at
BEGIN
 UPDATE booking_handoff SET consent_revision=0,consent_version='',consent_lang='',fingerprint=NULL
 WHERE booking_id IN (SELECT booking_id FROM booking_hosts WHERE user_id=NEW.id)
 AND presentation_hash IS NOT NULL AND retired=0;
END;
-- +goose StatementEnd

-- Locale and zone affect dispatch. A change must block the cached feed
-- immediately, even though a time zone correction needs no new consent.
-- +goose StatementBegin
CREATE TRIGGER handoff_booker_locale AFTER UPDATE OF locale,iana_timezone ON booking_attendees
WHEN OLD.locale IS NOT NEW.locale OR OLD.iana_timezone IS NOT NEW.iana_timezone
BEGIN
 UPDATE booking_handoff SET fingerprint=NULL
 WHERE booking_id=NEW.booking_id AND presentation_hash IS NOT NULL AND retired=0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER handoff_host_zone AFTER UPDATE OF iana_timezone ON users
WHEN OLD.iana_timezone IS NOT NEW.iana_timezone
BEGIN
 UPDATE booking_handoff SET fingerprint=NULL
 WHERE booking_id IN (SELECT booking_id FROM booking_hosts WHERE user_id=NEW.id)
 AND presentation_hash IS NOT NULL AND retired=0;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER handoff_host_zone;
DROP TRIGGER handoff_booker_locale;
DROP TRIGGER handoff_host_archive;
DROP TRIGGER handoff_event_scope;
DROP TRIGGER handoff_booking_scope;
UPDATE booking_handoff SET consent_revision=0,consent_version='',consent_lang='',fingerprint=NULL
 WHERE presentation_hash IS NOT NULL AND retired=0;
ALTER TABLE booking_handoff DROP COLUMN offer_hash;
