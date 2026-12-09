# MVP API contract

The [OpenAPI contract](openapi.yaml) uses the root prefix `/api/v1`. The scaffold serves `GET /api/v1/health`. The other operations are the first planned ledger API slice. Seed a test user with INR and the Asia/Kolkata timezone for the ledger integration test. This avoids coupling the ledger test to the Clerk signup UI.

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

## Ledger verification scenario

Use dates in December 2026 and amounts in paise. Send a verified user identity through the HTTP authentication boundary. Use a second identity for isolation checks.

| Step | HTTP request | Expected result |
| --- | --- | --- |
| Check identity | `GET /api/v1/me` | Returns the signed-in user, INR, and Asia/Kolkata. |
| Create checking and savings | `POST /api/v1/accounts` twice | Opening balances are 100000 and 0. |
| Record income and an expense | `POST /api/v1/transactions` twice | Record 50000 income and a 10000 expense in checking. Its balance is 140000. |
| Transfer to savings | `POST /api/v1/transactions` | A transfer of 30000 leaves 110000 in checking and 30000 in savings. |
| Read balances | `GET /api/v1/accounts/{id}` for each account | Both balances match the ledger. |
| Filter by destination account | `GET /api/v1/transactions?accountId=SAVINGS_ID` | The incoming transfer appears once. |
| Read monthly cash flow | `GET /api/v1/reports/monthly?month=2026-12` | Income is 50000, expenses are 10000, and net cash flow is 40000. |
| Retry the transfer | Repeat the transfer request with the same UUID and fields | Returns 200 and leaves both balances unchanged. |
| Reuse the transfer ID with a different amount | Repeat the UUID with a changed amount | Returns 409 and leaves both balances unchanged. |
| Try another user's account | Read or move funds using the first user's account ID as the second user | Returns 404 and exposes no account details. |
| Omit authentication | Call a protected route without a token | Returns 401. |

Run the implemented health route check with `go test ./internal/httpapi`. The ledger scenario is the acceptance test to implement against Go HTTP handlers and disposable Postgres when those handlers are built.
