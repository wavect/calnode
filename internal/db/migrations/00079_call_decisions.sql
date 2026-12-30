-- +goose Up
-- Do not duplicate addresses, conference URLs, event descriptions or bearer links.
CREATE TABLE call_decisions (
 call_key TEXT PRIMARY KEY, scope TEXT NOT NULL, room TEXT NOT NULL,
 starts INTEGER NOT NULL, ends INTEGER NOT NULL, checked INTEGER NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('pending','yes','no','closed')),
 changed INTEGER NOT NULL, sent INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE call_responses (
 token_hash TEXT PRIMARY KEY, call_key TEXT NOT NULL REFERENCES call_decisions(call_key) ON DELETE CASCADE,
 recipient_hash TEXT NOT NULL, lang TEXT NOT NULL, answer TEXT CHECK(answer IN ('yes','no')),
 UNIQUE(call_key,recipient_hash)
);
-- +goose Down
DROP TABLE call_responses;
DROP TABLE call_decisions;
