# MVP API contract

The [OpenAPI contract](openapi.yaml) uses the root prefix `/api/v1`. Configure Clerk and Postgres to enable onboarding and the ledger routes.

## Clerk onboarding

Apply the Postgres migrations and set `DATABASE_URL` for the Go server. Set `CLERK_ISSUER` to the exact HTTPS Clerk issuer, `CLERK_ALLOWED_ORIGINS` to a space-separated list of exact browser origins, and `CLERK_PUBLIC_KEY_PEM` to the instance’s PEM verification public key. Update the server configuration when Clerk rotates that key. Set the matching `VITE_CLERK_PUBLISHABLE_KEY` for the browser build.

With a Clerk browser bearer token, `GET /api/v1/me` returns `{"onboardingComplete":false}` before first-run setup. Send `PUT /api/v1/onboarding` with `{"currency":"INR","timezone":"Asia/Kolkata"}` to create the ledger profile. Retrying the same preferences returns the same profile ID. Trying different preferences after onboarding returns `409`. The other ledger routes return `403` until onboarding is complete.

## Review in Swagger UI

From the repository root, start the local documentation server with Docker Compose:

```sh
docker compose up -d swagger-ui
```

Open [Swagger UI](http://127.0.0.1:8081/) to browse the endpoints and examples. The [raw specification](http://127.0.0.1:8081/openapi.yaml) is served from the checked-in file. Save changes to the YAML and refresh the page. This service is for contract review and has "Try it out" disabled.

Stop it with `docker compose down`.

## Validate the contract

From the repository root, run:

```sh
npm --prefix web ci
npm --prefix web run check:openapi
```

The check validates the OpenAPI 3.1 structure, the `/api/v1` server prefix, and the documented inline request and response examples against their schemas. The contract must be self-contained: use references within `openapi.yaml` rather than separate files or remote URLs. After installing the locked Node dependencies, the check runs offline and does not call the API.

Pull requests run the same validation through `make check` as part of the web test suite.

## Amounts and retries

Single-entry amounts and opening balances remain JSON integers. Derived account
balances and monthly income, expense, and net totals are decimal strings, such
as `"9007199254740993"`. Use exact integer math (for example, JavaScript
`BigInt`), not `Number`, to preserve every minor unit.

Use a UUID in `Idempotency-Key` for account creation. Keep the same key and
body when retrying a timeout or a lost response. The endpoint returns 201 for
the new account, 200 with a current snapshot of that same account on retry, or
409 if the key is reused with different fields. Different owners can use the
same key independently. For transaction creation, reuse the transaction UUID.

The ledger API bounds operations to five seconds, returns 503 on a deadline,
and includes an `X-Request-ID` for diagnosing failures. It does not log request
bodies, credentials, ledger values, or raw database error details.

## Ledger verification scenario

Use dates in December 2026 and amounts in paise. Send a browser bearer token through the same verification and owner resolution used by the Go server. Use a second signed-in identity for isolation checks.

| Step | HTTP request | Expected result |
| --- | --- | --- |
| Check new identity | `GET /api/v1/me` | Returns `onboardingComplete: false` and no ledger ID. |
| Complete onboarding | `PUT /api/v1/onboarding` with INR and Asia/Kolkata, then `GET /api/v1/me` | Returns the persisted profile ID and preferences for this identity. |
| Create checking and savings | `POST /api/v1/accounts` twice with distinct `Idempotency-Key` UUIDs | Opening balances are 100000 and 0. |
| Retry account creation | Repeat the same key and fields | Returns 200 with the same account ID, without creating a duplicate. |
| Record income and an expense | `POST /api/v1/transactions` twice | Record 50000 income and a 10000 expense in checking. Its balance is 140000. |
| Transfer to savings | `POST /api/v1/transactions` | A transfer of 30000 leaves 110000 in checking and 30000 in savings. |
| Read balances | `GET /api/v1/accounts/{id}` for each account | Both balances match the ledger. |
| Filter by destination account | `GET /api/v1/transactions?accountId=SAVINGS_ID` | The incoming transfer appears once. |
| Read monthly cash flow | `GET /api/v1/reports/monthly?month=2026-12` | Income is `"50000"`, expenses are `"10000"`, and net cash flow is `"40000"`. |
| Retry the transfer | Repeat the transfer request with the same UUID and fields | Returns 200 and leaves both balances unchanged. |
| Reuse the transfer ID with a different amount | Repeat the UUID with a changed amount | Returns 409 and leaves both balances unchanged. |
| Try another user's account | Read or move funds using the first user's account ID as the second user | Returns 404 and exposes no account details. |
| Omit authentication | Call a protected route without a token | Returns 401. |

Run the health and HTTP unit checks with `go test ./internal/httpapi`. To
exercise the ledger scenario, start and migrate the [separate disposable
database](../local-postgres.md#verify-ledger-persistence), then run:

```sh
MONEY_MANAGER_TEST_DATABASE_URL='postgres://money_manager:money_manager_local@127.0.0.1:5434/money_manager?sslmode=disable' \
  go test -count=1 ./internal/httpapi -run '^Test(Ledger|Profile)HTTPAgainstPostgres$'
```

The ledger test signs two synthetic Clerk browser sessions locally, completes
onboarding over HTTP, and then uses the resulting identities to exercise the
ledger. The profile test also verifies onboarding errors, expiration, and
preference retries. Both tests run without Clerk or Neon credentials.

The [Ledger integration check](../../.github/workflows/ledger-integration.yml)
applies all Goose migrations to a fresh local Postgres database in each PR run,
tests the HTTP and Postgres packages, and deletes the test database. It does not
deploy a preview or connect to staging.
