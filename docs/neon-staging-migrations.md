# Run Goose migrations on Neon staging

[Migrate Neon staging](../.github/workflows/neon-staging-migrations.yml) applies
the checked-in SQL to the synthetic Neon `staging` branch described in the
[Neon setup guide](neon-setup.md#shared-staging-setup-for-backend-work). It runs
only when manually dispatched against `main`, requires the staging GitHub
environment, and serializes workflow runs. It does not run on PRs, changes to
`main`, application startup, or production. Merge the versioned Goose
migrations from [#44](https://github.com/MitraKumar/money-manager/pull/44) before
the first run.

## One-time prerequisites

The workflow targets project `money-manager-517117` and region `asia-south1`.
An administrator must provision the following resources. Keep them separate
from the preview service and its identity.

| Resource | Configuration |
| --- | --- |
| Artifact Registry Docker repository | `money-manager-staging-migrations` in `asia-south1`. |
| Cloud Run job | `money-manager-staging-migrate`. One container, one task, parallelism 1, max retries 0, and a 10-minute task timeout. Leave command and args unset so the image runs `goose up`. Do not reuse the connectivity-check job. |
| Job runtime service account | `staging-migration-runtime@money-manager-517117.iam.gserviceaccount.com`. Grant `roles/secretmanager.secretAccessor` on [only the migration secret](https://docs.cloud.google.com/run/docs/configuring/jobs/secrets). |
| Migration secret | `money-manager-staging-migrate-db`. Store the **direct**, TLS-enabled PostgreSQL URL for a separate, DDL-capable role on the synthetic Neon staging branch. Set one numbered version on the job as `GOOSE_DBSTRING`. The app still uses the pooled `staging_app` URL, which must not be used for migrations. [Neon pooling guidance](https://neon.com/docs/connect/connection-pooling) |
| GitHub deployer service account | `staging-migration-deployer@money-manager-517117.iam.gserviceaccount.com`. Grant `roles/artifactregistry.writer` on the migration image repository, `roles/run.developer` on the migration job, and `roles/iam.serviceAccountUser` on the migration runtime account. No project-wide deploy role, direct secret access, or service account keys. The ability to deploy code as the runtime account is privileged even without direct secret access. [Cloud Run roles](https://docs.cloud.google.com/run/docs/reference/iam/roles) |
| GitHub environment | `neon-staging-migrations`, restricted to branch `main`. Configure required reviewers where available and keep approval separate from dispatch where practical. Store the full WIF provider resource name as environment variable `GCP_STAGING_MIGRATION_WIF_PROVIDER`. No database credential is stored in GitHub. [GitHub environments](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments) |

Use a separate Workload Identity Federation pool and GitHub OIDC provider for
the migration deployer. Set the issuer to
`https://token.actions.githubusercontent.com`. Map `google.subject` from
`assertion.sub`, and map `attribute.repository_id`, `attribute.event_name`,
`attribute.ref`, and `attribute.workflow_ref` from the matching assertions.
Use the following provider attribute condition. Confirm the immutable
repository ID before configuring it. It assumes GitHub's default OIDC subject
template for jobs using an environment.

```text
assertion.repository_id == '1488899746' &&
assertion.event_name == 'workflow_dispatch' &&
assertion.ref == 'refs/heads/main' &&
assertion.workflow_ref == 'MitraKumar/money-manager/.github/workflows/neon-staging-migrations.yml@refs/heads/main' &&
assertion.sub == 'repo:MitraKumar/money-manager:environment:neon-staging-migrations'
```

Grant `roles/iam.workloadIdentityUser` on the migration deployer account to
`principalSet://iam.googleapis.com/projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/MIGRATION_POOL/attribute.repository_id/1488899746`.
Use the migration pool's provider in the GitHub environment variable, not the
preview provider. [Google Cloud WIF setup](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines)
· [GitHub OIDC claims](https://docs.github.com/en/actions/reference/security/oidc)

Build and publish the bootstrap image from reviewed `main` using
`Dockerfile.migrations`, with platform `linux/amd64`. Set `IMAGE_DIGEST` to the
published image in the migration repository (including `@sha256:…`) and set
`SECRET_VERSION` to the numbered migration secret version. Create the job
without executing it:

```sh
gcloud run jobs create money-manager-staging-migrate \
  --project money-manager-517117 --region asia-south1 \
  --image "$IMAGE_DIGEST" \
  --service-account staging-migration-runtime@money-manager-517117.iam.gserviceaccount.com \
  --tasks 1 --parallelism 1 --max-retries 0 --task-timeout 600s \
  --set-secrets "GOOSE_DBSTRING=money-manager-staging-migrate-db:$SECRET_VERSION"
```

The migration role should own the objects it must change and have no access
to production. Grant the application role only the runtime privileges it
needs on migrated objects; do not give it the migration role or credential.
Keep URL values out of Git, shell arguments, logs, and Terraform state.

## Deploy and verify

1. In GitHub, open **Actions → Migrate Neon staging → Run workflow**, choose
   `main`, and review the checked-in SQL and staging environment approval.
2. The workflow builds the pinned Goose image, runs `goose validate` without
   network access, authenticates to GCP, and validates the dedicated job's
   runtime and secret reference. It pushes the image, updates only the job's
   image digest, and executes it once with `--wait`. A migration failure fails
   the workflow. It does not deploy the application.
3. Before deploying the staging app that depends on the change, confirm the
   successful Cloud Run execution and the workflow's commit and digest. If
   the workflow is cancelled or times out, inspect the Cloud Run execution
   before retrying; it may still be running. Do not overlap manual migrations
   with the workflow. For a retry, dispatch a new run on current `main`.
4. Investigate failures using restricted Cloud Run Job logs. Check the
   applied Goose versions before deciding on a fix. Do not automatically run
   `goose down`: rolling back Cloud Run traffic does not undo a migration, and
   down migrations can delete data.

## Manual staging equivalent

Use the workflow by default. If an authorized operator needs to migrate
manually, work from reviewed `main` with Goose v3.30.2. In Neon **Connect**,
choose the synthetic **staging** branch, correct database, and migration
role. Turn connection pooling off and preserve the URL's TLS settings.
Run this in Bash when no other migration is operating against staging:

```bash
(
  set -e
  export GOOSE_DRIVER=postgres
  read -rsp 'Direct Neon staging migration URL: ' GOOSE_DBSTRING
  printf '\n'
  export GOOSE_DBSTRING
  trap 'unset GOOSE_DBSTRING GOOSE_DRIVER' EXIT
  goose -dir migrations up
  goose -dir migrations status
)
```

[Goose CLI](https://github.com/pressly/goose/tree/v3.30.2)
· [Cloud Run job execution](https://docs.cloud.google.com/run/docs/execute/jobs)
