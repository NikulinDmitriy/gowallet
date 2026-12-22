BEGIN;

ALTER TABLE idempotency_keys
    DROP CONSTRAINT idempotency_response_check,
    DROP COLUMN response_status,
    DROP COLUMN response_body,
    DROP COLUMN expires_at;

COMMIT;
