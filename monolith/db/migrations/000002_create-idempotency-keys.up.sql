BEGIN;

-- Prevent old writers from inserting a transfer between the backfill and DROP COLUMN.
LOCK TABLE transactions IN ACCESS EXCLUSIVE MODE;

CREATE TABLE idempotency_keys (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users (id),
    operation varchar(50) NOT NULL,
    idempotency_key varchar(100) NOT NULL,
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    status varchar(20) NOT NULL DEFAULT 'processing',
    transaction_id uuid UNIQUE REFERENCES transactions (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    UNIQUE (user_id, operation, idempotency_key),
    CHECK (
        (status = 'processing' AND transaction_id IS NULL AND completed_at IS NULL)
        OR
        (status = 'completed' AND transaction_id IS NOT NULL AND completed_at IS NOT NULL)
    )
);


-- Match the transfer fingerprint: cents, normalized email, then verbatim description.
-- Senderless credits belong to the recipient and cannot be replayed as transfers.
INSERT INTO idempotency_keys
    (user_id, operation, idempotency_key, request_hash, status, transaction_id, created_at, completed_at)
SELECT coalesce(sender.user_id, receiver.user_id),
       CASE WHEN sender.id IS NULL THEN 'legacy_credit' ELSE 'transfer' END,
       CASE WHEN t.idempotency_key ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
            THEN lower(t.idempotency_key) ELSE t.idempotency_key END,
       sha256(convert_to((t.amount * 100)::bigint::text || E'\n' || lower(u.email) ||
                         E'\n' || coalesce(t.description, ''), 'UTF8')),
       'completed', t.id, t.created_at, t.created_at
FROM transactions t
LEFT JOIN wallets sender ON sender.id = t.sender_wallet_id
JOIN wallets receiver ON receiver.id = t.receiver_wallet_id
JOIN users u ON u.id = receiver.user_id;

ALTER TABLE transactions DROP COLUMN idempotency_key;

COMMIT;
