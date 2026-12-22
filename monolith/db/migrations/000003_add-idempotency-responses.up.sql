BEGIN;

ALTER TABLE idempotency_keys
    ADD COLUMN response_status smallint,
    ADD COLUMN response_body bytea,
    ADD COLUMN expires_at timestamptz;

-- Existing transfers can still be replayed from their transaction until expiry.
UPDATE idempotency_keys
SET expires_at = completed_at + interval '24 hours'
WHERE status = 'completed';

ALTER TABLE idempotency_keys ADD CONSTRAINT idempotency_response_check CHECK (
    (status = 'completed') = (expires_at IS NOT NULL)
    AND (
        (response_status IS NULL AND response_body IS NULL)
        OR (status = 'completed' AND response_status IS NOT NULL
            AND response_status BETWEEN 200 AND 299 AND response_body IS NOT NULL)
    )
);

CREATE INDEX idempotency_keys_expires_at_idx ON idempotency_keys (expires_at)
    WHERE status = 'completed';

COMMIT;
