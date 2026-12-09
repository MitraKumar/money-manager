# Money Manager deployment guide

Deploy Money Manager to Google Cloud Run using the Google Cloud CLI. The Dockerfile builds React, embeds its static assets in the Go binary, and packages the application as a single container. Go serves the frontend and API from the same origin. Cloud Build uses the Dockerfile in the application directory passed to `--source`. [Software stack ADR](adrs/adr-0001-software-stack.md) · [Cloud Run source deployments](https://docs.cloud.google.com/run/docs/deploying-source-code)

## Prerequisites

- Install the Google Cloud CLI and authenticate with `gcloud auth login`.
- Use a project with billing enabled and the required access to Cloud Run, Cloud Build, and Artifact Registry.
- Identify the project ID, Cloud Run region, and service name for the target environment. Use the same values for subsequent releases to that service.
- Configure any environment settings and secrets required by the release in Cloud Run. Keep credentials out of the source directory and container image.

## Verify locally

From the application directory, install frontend dependencies, build React, and start Go:

```sh
npm ci
npm run build
go run .
```

Build React before compiling Go so the binary includes the latest frontend. Open the local app, verify that it can reach the API, and check the health endpoint:

```sh
curl --fail http://localhost:8080/api/v1/health
```

## Deploy with gcloud

Run this from the directory containing the application Dockerfile. Substitute the target environment’s values.

```sh
gcloud run deploy YOUR_SERVICE_NAME \
  --project YOUR_PROJECT_ID \
  --region YOUR_SERVICE_REGION \
  --source .
```

For a first deployment, use request-based billing and zero minimum instances for the initial usage target. Set the service’s invocation policy according to the environment’s access requirements. Browser access to the application and authorization for ledger data are separate controls.

For an update, use the same service name, project, and region. The CLI uploads the local files allowed by `.gcloudignore`, including uncommitted changes, and Cloud Run creates a revision behind the existing service URL. Check the source directory and local changes before deploying.

## Verify the release

1. In Cloud Run, confirm the new revision is ready and has the intended traffic allocation.
2. Open the service URL and check that React loads and reaches the API. Verify `/api/v1/health` returns a successful response.
3. Exercise the workflows changed by the release using test data. Check revision logs for errors.
4. For environments with zero minimum instances, repeat a browser or API request after scale-to-zero to check first-request latency.

## Diagnose startup failures

Start with the first application error in the revision logs. A failed startup probe on port 8080 can follow an early process exit. If the log reports a missing `dist/index.html`, check that the frontend build runs before Go compilation and that the generated assets are embedded in the binary. If the process starts successfully but fails to listen, check that Go binds to the port supplied in `PORT`. [Cloud Run startup troubleshooting](https://cloud.google.com/run/docs/troubleshooting#container-failed-to-start)

## Roll back application traffic

Cancel any queued or in-progress production release runs in GitHub Actions and wait for them to stop. Route traffic to the last working revision, then repeat the release checks.

```sh
gcloud run services update-traffic YOUR_SERVICE_NAME \
  --project YOUR_PROJECT_ID \
  --region YOUR_SERVICE_REGION \
  --to-revisions LAST_WORKING_REVISION=100
```

Plan database migrations so the previous application revision can still run after a rollback. Traffic changes do not reverse database migrations. [Cloud Run rollback guide](https://docs.cloud.google.com/run/docs/rollouts-rollbacks-traffic-migration)

## CI/CD and pull request deployments

The repository has a [Cloud Run PR preview workflow](cloud-run-preview-setup.md) that builds tagged previews on request for same-repository PRs targeting `main` and removes the tag when the PR closes. Configure the preview project and GitHub identity before enabling preview deploys.

## Deploy a GitHub release

The [Cloud Run release workflow](../.github/workflows/cloud-run-release.yml) runs when a stable GitHub release is published. Create the release from a tag on a commit in `main` that includes this workflow. The workflow tests and builds the tagged commit, pushes the image to Artifact Registry, and deploys its immutable digest. The workflow uses the new revision’s temporary tagged URL to check that React loads, the database is healthy, and the Clerk profile route requires authentication. It promotes the revision only if those checks pass and the existing traffic allocation still matches the one captured before deployment. The run summary records the revision and service URL. Drafts, prereleases, and tag pushes alone do not deploy. [GitHub release events](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#release)

### Configure production once

Create the production Cloud Run service and Docker repository in Artifact Registry. Enable the Cloud Run, Artifact Registry, IAM Service Account Credentials, and Security Token Service APIs. Configure the service's runtime identity, invocation policy, database connection, and Clerk verification settings before the first automated deployment. The tagged URL must be reachable from the GitHub-hosted runner and allow browser traffic through to the app’s Clerk authentication boundary. Apply any required database migrations separately before publishing a release.

Create a dedicated production deployment service account and a GitHub Workload Identity Federation provider. Use `https://token.actions.githubusercontent.com` as the issuer and map `google.subject=assertion.sub` and `attribute.repository_id=assertion.repository_id`. Set the provider condition below, replacing `REPOSITORY_ID` with the repository's numeric ID. Get the ID with `gh api repos/MitraKumar/money-manager --jq .id`.

```text
assertion.repository_id == 'REPOSITORY_ID' &&
assertion.event_name == 'release' &&
assertion.environment == 'production' &&
assertion.workflow_ref.startsWith('MitraKumar/money-manager/.github/workflows/cloud-run-release.yml@refs/tags/')
```

Grant `roles/iam.workloadIdentityUser` on the deployer to `principalSet://iam.googleapis.com/projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/POOL_ID/attribute.repository_id/REPOSITORY_ID`. The deployer needs `roles/artifactregistry.writer` on the release repository, `roles/run.developer` on the production service, and `roles/iam.serviceAccountUser` on the service's runtime account. [Google Cloud GitHub federation setup](https://cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines#github-actions) · [Cloud Run deployment permissions](https://cloud.google.com/run/docs/deploying#required-roles)

Create a GitHub environment named `production` and add these environment variables.

| Variable | Value |
| --- | --- |
| `GCP_RELEASE_PROJECT` | Production Google Cloud project ID |
| `GCP_RELEASE_REGION` | Region of the Cloud Run service and release repository |
| `GCP_RELEASE_SERVICE` | Existing production Cloud Run service name |
| `GCP_RELEASE_REPOSITORY` | Docker repository name in Artifact Registry |
| `GCP_RELEASE_WORKLOAD_IDENTITY_PROVIDER` | Full resource name of the production federation provider |
| `GCP_RELEASE_DEPLOYER` | Production deployment service account email |
| `VITE_CLERK_PUBLISHABLE_KEY` | Required Clerk publishable key for the instance configured on the Cloud Run service |

Use a `pk_live_` key for production workloads. A `pk_test_` key allows validation with a Clerk development instance and synthetic data. Set the Cloud Run Clerk issuer and verification key to match the frontend instance. [Clerk environments](https://clerk.com/docs/guides/development/managing-environments)

Keep application secrets in Cloud Run and Secret Manager. After publishing the first release, check **Actions → Deploy release to Cloud Run**, then follow [Verify the release](#verify-the-release). To roll back, move traffic to the previous revision using the command above. The workflow records the latest deployment attempt on the service as `github-release-run`. Reruns of older releases stop once a newer run has deployed a revision. Use the manual traffic rollback procedure to restore an earlier revision.
