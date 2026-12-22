# Wallet transfers

Apply the SQL migrations in `db/migrations` in numeric order before starting the API.
For an existing database at version 1, stop transfer writers and apply
`000002_create-idempotency-keys.up.sql`. It locks `transactions` during backfill,
moves the keys into `idempotency_keys`, and drops the old column. The backfill uses
the receiver's current email. If that email changed, an old request may return a
conflict rather than replay. Only UUID keys can be submitted through the new API.
The down migration aborts if the data no longer fits the old globally unique key constraint.

```http
POST /api/v1/transactions/transfer
Authorization: Bearer <access-token>
Content-Type: application/json
Idempotency-Key: 550e8400-e29b-41d4-a716-446655440000

{"receiver_email":"bob@example.com","amount":10.10,"description":"Lunch"}
```

Generate one non-zero UUID per intended transfer. **Retry with the same key and
payload**, including after a timeout or lost response. A new key means a new transfer.
Amounts are positive JSON numbers with at most two decimal places, without exponents.

- `201`: The initial response has `Idempotency-Replayed: false`. Replays return
  the same transaction with `Idempotency-Replayed: true`.
- `409 IDEMPOTENCY_KEY_REUSED`: The sender already used the key with a different
  amount, receiver email (case insensitive), or description.
- `409 CONCURRENCY_CONFLICT` or `503 TRANSFER_BUSY`: Retry with the same key.
  Honor `Retry-After` when present.

Completed keys are retained permanently per sender and operation. Failed, rolled-back
transfers release the key. Concurrent requests wait for the owner to commit or
roll back, subject to the 10-second transfer deadline.

## Tests

From `monolith`, set `TEST_DATABASE_URL` to a PostgreSQL test database where
the role can create schemas, then run `go test ./...` or `go test -race ./...`.
Each integration test creates and drops its own schema. Without this variable,
the PostgreSQL tests are skipped.
