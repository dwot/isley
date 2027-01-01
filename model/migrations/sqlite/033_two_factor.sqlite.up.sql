-- Two-factor authentication for the admin login (#320). One row, id 1: none
-- means off, enabled = 0 means set up but not yet confirmed with a code.
-- last_step is the time step of the last accepted code, so a code works once.
--
-- Backup archives leave these tables out on purpose, and a restore doesn't
-- touch them: the secret stays with the instance.
CREATE TABLE two_factor (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    secret TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 0,
    last_step BIGINT NOT NULL DEFAULT 0
);

-- SHA-256 of each unused recovery code. Using a code deletes its row.
CREATE TABLE two_factor_recovery_code (
    code_hash TEXT PRIMARY KEY
);
