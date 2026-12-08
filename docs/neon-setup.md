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

## Connect the app after the migrations land

The current scaffold exposes a health endpoint and has a DBML design. Apply versioned SQL migrations after they are implemented. Then configure Go with a restricted runtime database role and a pooled `DATABASE_URL` supplied through Secret Manager. Keep migration credentials separate.

When enabling database-backed PR previews, create each PR branch from the synthetic preview baseline, run that PR's migrations, and inject its database secret into that tagged Cloud Run revision. Clean up the branch and secret when the PR closes. Existing fixture previews can continue using the current workflow. Production gets its own Neon project and separately scoped release credentials.

[MVP schema](architecture/db-structure.dbml) · [Cloud Run preview setup](cloud-run-preview-setup.md) · [Clerk browser authentication](adrs/adr-0003-clerk-browser-authentication.md)
