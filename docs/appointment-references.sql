-- Dedicated, private permission database. Never run on the scheduling DB.
CREATE TABLE reference_grants (
  email TEXT PRIMARY KEY COLLATE NOCASE,
  purpose TEXT NOT NULL CHECK (purpose='appointment-references-v1'),
  decision TEXT NOT NULL CHECK (decision IN ('allow','deny','withdrawn')),
  verified INTEGER NOT NULL DEFAULT 0 CHECK (verified IN (0,1)),
  evidence TEXT NOT NULL,
  checked_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  confirmation INTEGER NOT NULL DEFAULT 0 CHECK (confirmation IN (0,1)),
  day_before INTEGER NOT NULL DEFAULT 0 CHECK (day_before IN (0,1)),
  hour_before INTEGER NOT NULL DEFAULT 0 CHECK (hour_before IN (0,1)),
  CHECK (email = lower(trim(email)) COLLATE BINARY)
) STRICT;

-- Never refresh this table from the permission feed. Suppression wins.
CREATE TABLE reference_links (
  email TEXT PRIMARY KEY COLLATE NOCASE,
  token TEXT NOT NULL UNIQUE,
  lang TEXT NOT NULL,
  stopped_at INTEGER
) STRICT;
