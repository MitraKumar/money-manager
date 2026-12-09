# Set up Neon for Money Manager

Start with one Neon project for development and previews. Create a separate production project when preparing the first release. Keep preview data synthetic and keep Clerk as the sign-in provider.

## Create the preview database

1. Sign into the [Neon Console](https://console.neon.tech/) and create a project named `money-manager-preview`. Select the organization you want to own it.
2. Choose **AWS Asia Pacific (Singapore)** as a starting point for our Cloud Run service in Mumbai (`asia-south1`). Neon currently lists Singapore as its nearest offered region to Mumbai. The region is fixed at project creation. [Neon regions](https://neon.com/docs/introduction/regions)
3. Use the project's default branch as the preview baseline. In **Connect**, select that branch, its database, and the development role. Copy the **direct connection string** for the connectivity check or future migrations. Preserve its TLS settings. Use the pooled URL for the Cloud Run application once the Go database integration is implemented. [Neon connection guide](https://neon.com/docs/connect/connect-from-any-app)

## Verify the database

In a Bash terminal, paste the direct connection string at the hidden prompt. It stays out of shell history. Run the query with `psql`:

```sh
read -rsp 'Neon direct connection string: ' DATABASE_URL
printf '\n'
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 \
  -c 'SELECT current_database(), current_user, 1 AS connection_ok;'
unset DATABASE_URL
```

If `psql` is unavailable and Docker is running, use the same prompt and run the client in a disposable container:

```sh
read -rsp 'Neon direct connection string: ' DATABASE_URL
printf '\n'
export DATABASE_URL
docker run --rm -e DATABASE_URL postgres:17 \
  sh -c 'psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -c "SELECT current_database(), current_user, 1 AS connection_ok;"'
unset DATABASE_URL
```

A result of `1` confirms database connectivity. Keep the connection string out of Git, React configuration, PR comments, and chat.

## Shared staging setup for backend work

The linked Neon project is `flat-forest-12978735` in Singapore. Use its schema-only `staging` branch (`br-withered-mouse-bisx8pyy`) for synthetic data. The branch was created without copying rows from the default branch. Keep local and CI tests on disposable Postgres so agents can develop and verify changes without staging credentials.

Use the following staging resource names in Google Cloud project `money-manager-517117`, region `asia-south1`:

| Resource | Name |
| --- | --- |
| Cloud Run staging runtime identity | `money-manager-staging@money-manager-517117.iam.gserviceaccount.com` |
| Restricted Neon database role | `staging_app` |
| Pooled runtime connection secret | `money-manager-staging-db:1` |
| Cloud Run connectivity job | `money-manager-staging-db-check` |

### Repeat the cloud connectivity check

Run the existing Cloud Run job with a Google Cloud identity allowed to execute and inspect it. The job reads its own Secret Manager reference and verifies TLS, login, and the restricted database role. Reviewers and agents can use the execution status without reading the connection string.

```sh
gcloud run jobs execute money-manager-staging-db-check \
  --project money-manager-517117 --region asia-south1 --wait
```

The first runtime-only execution, `money-manager-staging-db-check-4mc6g`, passed. The bootstrap secret version was disabled and its runtime access was removed before this check.

### Connect a staging revision

Mount a numbered version of the runtime secret as `DATABASE_URL` on a **staging** revision running as the staging identity. Go checks the configured database at `GET /api/v1/health`. It returns HTTP 200 with `"database":"ok"` on success or HTTP 503 with `"database":"unavailable"` on a failed check. Fixture previews can omit `DATABASE_URL` and receive HTTP 200 with `"database":"not_configured"`.

For a local check, load the environment file explicitly or supply `DATABASE_URL` to the Go process. The server does not read dotenv files directly. [Run staged schema changes with the manual Goose migration workflow](neon-staging-migrations.md). It uses a separate migration role over a direct connection and applies only checked-in SQL. Favor additive migrations so the previous revision remains compatible during rollback. A Cloud Run traffic rollback does not undo schema changes. [Cloud Run secrets](https://docs.cloud.google.com/run/docs/configuring/services/secrets)

Staging is separate from the PR fixture service. Once per-PR database previews are needed, use synthetic branch data and per-PR secrets. The current preview workflow can continue deploying fixtures while local ledger work proceeds. Verify the deployed owner-scoped read/write flow after the migrations and ledger handlers land. [Staging integration issue](https://github.com/MitraKumar/money-manager/issues/13) · [Ledger acceptance scenario](api/README.md)

[MVP schema](architecture/db-structure.dbml) · [Cloud Run preview setup](cloud-run-preview-setup.md) · [Clerk browser authentication](adrs/adr-0003-clerk-browser-authentication.md)
