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
curl --fail http://localhost:8080/api/health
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
2. Open the service URL and check that React loads and reaches the API. Verify `/api/health` returns a successful response.
3. Exercise the workflows changed by the release using test data. Check revision logs for errors.
4. For environments with zero minimum instances, repeat a browser or API request after scale-to-zero to check first-request latency.

## Diagnose startup failures

Start with the first application error in the revision logs. A failed startup probe on port 8080 can follow an early process exit. If the log reports a missing `dist/index.html`, check that the frontend build runs before Go compilation and that the generated assets are embedded in the binary. If the process starts successfully but fails to listen, check that Go binds to the port supplied in `PORT`. [Cloud Run startup troubleshooting](https://cloud.google.com/run/docs/troubleshooting#container-failed-to-start)

## Roll back application traffic

Route traffic to the last working revision, then repeat the release checks.

```sh
gcloud run services update-traffic YOUR_SERVICE_NAME \
  --project YOUR_PROJECT_ID \
  --region YOUR_SERVICE_REGION \
  --to-revisions LAST_WORKING_REVISION=100
```

Plan database migrations so the previous application revision can still run after a rollback. Traffic changes do not reverse database migrations. [Cloud Run rollback guide](https://docs.cloud.google.com/run/docs/rollouts-rollbacks-traffic-migration)

## Planned CI/CD and pull request deployments

Expand this section after CI/CD research and testing. The intended workflow is to run checks and create a test deployment for each opened pull request, update it when new commits are pushed, and report its URL and smoke-test result on the PR. Use isolated test data and credentials, and clean up the deployment when the PR closes. Define the automated release workflow for changes merged to the release branch during the same research.

CI/CD research will determine the runner, Google Cloud identity and permissions, preview isolation strategy, migration workflow, production approval and rollback process, and cost limits for concurrent previews.
