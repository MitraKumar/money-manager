# Local Postgres and migrations

Use Docker with Compose v2. This database is for disposable local and test data only. It does not connect to Neon or use production credentials.

## Start and migrate

From the repository root:

```sh
docker compose up -d --wait postgres
docker compose run --rm -T migrate up
docker compose run --rm -T migrate version
```

The Compose service binds to loopback on port `5433`. The local connection string is:

```text
postgres://money_manager:money_manager_local@127.0.0.1:5433/money_manager?sslmode=disable
```

Use this value as `DATABASE_URL` when starting the Go app if you want its health check to ping the local database. The server does not load dotenv files automatically. If the port is occupied, set `MONEY_MANAGER_POSTGRES_PORT` when running Compose and use the same port in the host connection string. The migration container connects over the private Compose network and is unaffected by the host port.

The versioned SQL in [migrations](../migrations) is applied by [golang-migrate](https://github.com/golang-migrate/migrate). It records the database schema version, so running `up` again with no new files is a no-op. The first version defines the [ledger model](architecture/db-structure.dbml). Monetary columns use integer minor units and enforce the per-entry limits in the API contract. The foreign keys reject transaction references to accounts or categories owned by other users. Ledger business logic, including account opening-date checks, archive checks, and owner-scoped reads, belongs to the subsequent Go use cases.

## Verify schema constraints

The SQL test creates two synthetic users and proves both valid and rejected transactions, then rolls everything back. Stop on any SQL error:

```sh
docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U money_manager -d money_manager < tests/postgres/verify_mvp.sql
```

In PowerShell, use `Get-Content -Raw tests/postgres/verify_mvp.sql | docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U money_manager -d money_manager` instead.

## Roll back or discard the local database

Rolling back version 1 drops all four ledger tables and their records. Run the following only on disposable local data:

```sh
docker compose run --rm -T migrate down 1
docker compose run --rm -T migrate up
```

To stop and keep your local data, run `docker compose stop postgres`. To fully reset the local database, run `docker compose rm -sf postgres` and remove the Compose project's `postgres-data` volume; get its full name using `docker volume ls`. This destroys local PostgreSQL data and is not needed for ordinary development.
