-- +goose Up
-- Enrolment is atomic with booking creation. No FK by design: if a booking
-- disappears we still owe the reader a cancellation. No copied contact data.
CREATE TABLE booking_handoff (
    booking_id TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('intro', 'technical')),
    revision INTEGER NOT NULL DEFAULT 0,
    fingerprint BLOB,
    expires_at INTEGER NOT NULL,
    retired INTEGER NOT NULL DEFAULT 0
);

-- +goose Down
DROP TABLE booking_handoff;
