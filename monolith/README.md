# Wallet transfers

Start PostgreSQL and Redis with `docker compose up -d --wait postgres redis`.
For a local API using Compose, set `REDIS_URL=redis://127.0.0.1:6379/0` in `.env`
(see `.env.example`). Leave `REDIS_URL` unset to use PostgreSQL alone.

Apply the `.up.sql` migrations in `db/migrations` in numeric order before starting the API.
For an existing database at version 1, stop transfer writers and apply
`000002_create-idempotency-keys.up.sql`. It locks `transactions` during backfill,
moves the keys into `idempotency_keys`, and drops the old column. The backfill uses
the receiver's current email. If that email changed, an old request may return a
conflict rather than replay. Only UUID keys can be submitted through the new API.
The down migration aborts if the data no longer fits the old globally unique key constraint.

Stop old transfer writers before applying `000003_add-idempotency-responses.up.sql`.
Existing keys expire 24 hours after their original completion time. Older keys
are immediately eligible for reuse and cleanup. Unexpired keys from earlier versions
replay from their transaction records. Downgrading cannot restore purged keys.

## Transfer requests

```http
POST /api/v1/transactions/transfer
Authorization: Bearer <access-token>
Content-Type: application/json
Idempotency-Key: 550e8400-e29b-41d4-a716-446655440000

{"receiver_email":"bob@example.com","amount":10.10,"description":"Lunch"}
```

Generate one non-zero UUID per intended transfer. **Retry with the same key and
payload within 24 hours**, including after a timeout or lost response. A new key
means a new transfer. After 24 hours, even the same key can initiate another
transfer; check the original payment outcome before retrying.
Amounts are positive JSON numbers with at most two decimal places, without exponents.

- `201`: The initial response has `Idempotency-Replayed: false`. Replays return
  the same transaction with `Idempotency-Replayed: true`.
- `409 IDEMPOTENCY_KEY_REUSED`: The sender already used the key with a different
  amount, receiver email (case insensitive), or description.
- `409 CONCURRENCY_CONFLICT` or `503 TRANSFER_BUSY`: Retry with the same key.
  Honor `Retry-After` when present.

PostgreSQL saves the successful HTTP status and JSON bytes in the same transaction
as the balances and ledger entries. The key is scoped to the sender and operation.
Rolled-back transfers release the key. Concurrent requests wait for the owner to
commit or roll back, subject to the 10-second transfer deadline.

Redis caches committed responses for up to one hour, capped by the remaining
24-hour window. Cache hits do not extend either deadline. On a miss or Redis
failure, PostgreSQL handles the request. Expiry is enforced on every request.
The cleanup worker removes expired keys in batches at startup and every 15
minutes, preserving the transactions and ledger entries.

## Tests

From `monolith`, set `TEST_DATABASE_URL` to a PostgreSQL test database where
the role can create schemas, then run `go test ./...` or `go test -race ./...`.
Each integration test creates and drops its own schema. Without this variable,
the PostgreSQL tests are skipped. Set `TEST_REDIS_URL` to a dedicated Redis
test database to exercise a real cache hit. Redis tests otherwise use an
in-process server, including for clock advancement and outage simulation.

For example, with the local Compose services running, in PowerShell:

```powershell
$env:TEST_DATABASE_URL = 'postgres://payments:payments@127.0.0.1:5432/payments?sslmode=disable'
$env:TEST_REDIS_URL = 'redis://127.0.0.1:6379/1'
go test -count=1 ./...
```
