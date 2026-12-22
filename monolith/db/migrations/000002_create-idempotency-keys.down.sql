BEGIN;

ALTER TABLE transactions ADD COLUMN idempotency_key varchar(100);

UPDATE transactions t
SET idempotency_key = k.idempotency_key
FROM idempotency_keys k
WHERE k.transaction_id = t.id;

-- Abort the downgrade rather than discard keys that the old global index cannot represent.
ALTER TABLE transactions ALTER COLUMN idempotency_key SET NOT NULL;
ALTER TABLE transactions ADD UNIQUE (idempotency_key);
DROP TABLE idempotency_keys;

COMMIT;
