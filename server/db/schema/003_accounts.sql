CREATE TABLE account_state (
 user_id INTEGER PRIMARY KEY REFERENCES users(id),
 banned INTEGER NOT NULL DEFAULT 0 CHECK(banned IN (0,1)),
 deleted INTEGER NOT NULL DEFAULT 0 CHECK(deleted IN (0,1)),
 system INTEGER NOT NULL DEFAULT 0 CHECK(system IN (0,1))
) STRICT;
CREATE TABLE photo_transfers (
 photo_id INTEGER PRIMARY KEY REFERENCES photos(id),
 user_id INTEGER NOT NULL REFERENCES users(id)
) STRICT;
CREATE TABLE audit_log (
 id INTEGER PRIMARY KEY,
 actor_id INTEGER NOT NULL REFERENCES users(id),
 target_id INTEGER NOT NULL,
 action TEXT NOT NULL,
 created_at INTEGER NOT NULL DEFAULT(unixepoch())
) STRICT;
PRAGMA user_version=3;
CREATE TABLE administrator_identity (
 id INTEGER PRIMARY KEY CHECK(id=1),
 user_id INTEGER NOT NULL UNIQUE REFERENCES users(id)
) STRICT;
