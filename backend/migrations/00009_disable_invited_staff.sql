-- Invited staff accounts have no password yet; organizers must still be able
-- to disable (revoke) a pending invitation before it is accepted.

-- +goose Up
ALTER TABLE staff DROP CONSTRAINT staff_check;
ALTER TABLE staff ADD CONSTRAINT staff_check CHECK (status <> 'active' OR password_hash IS NOT NULL);

-- +goose Down
DELETE FROM staff WHERE status = 'disabled' AND password_hash IS NULL;
ALTER TABLE staff DROP CONSTRAINT staff_check;
ALTER TABLE staff ADD CONSTRAINT staff_check CHECK (status = 'invited' OR password_hash IS NOT NULL);
