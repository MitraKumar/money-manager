# Cloud Run previews for pull requests

The [PR preview workflow](../.github/workflows/pr-preview.yml) runs `make check` automatically when a PR targeting `main` opens, reopens, or receives commits. Deploy a Cloud Run preview manually for an open, same-repository PR targeting `main`. Closing or merging the PR removes its preview tag.

## Deploy a preview

1. In GitHub, open **Actions → PR preview → Run workflow**. You need write access to the repository.
2. Choose `main`, enter the PR number, and click **Run workflow**.
3. After checks and deployment succeed, open the preview link in the PR comment or the run summary.

The preview serves the PR merge commit tested by that run. To refresh it after a push, run the workflow again. If the new revision fails its smoke checks, the workflow restores the previous preview tag or removes it if this was the first deployment.

## Set up previews in the existing Google Cloud project

From the repository root, authenticate with a Google Cloud administrator for `money-manager-517117` and a GitHub account that can manage repository Actions variables.

```sh
gcloud auth login
gh auth status
./scripts/setup-gcp-preview.sh
```

The script defaults to `money-manager-517117` in `asia-south1` and `MitraKumar/money-manager`. It enables the required APIs, creates the preview deployer and runtime accounts, provisions a preview image repository, configures federation and IAM, bootstraps a public fixture-only service, and writes GitHub Actions variables. To use a different target, set `GCP_PREVIEW_PROJECT`, `GCP_PREVIEW_REGION`, or `GITHUB_REPO` before running it. Use an existing, billing-enabled project.

The preview identity gets Cloud Run Developer on `money-manager-preview`, Artifact Registry Writer on its preview repository, and permission to use only the preview runtime account. The GitHub runner builds the image and deploys its digest. This keeps preview CI out of the project-wide source deploy role. The bootstrap service uses a sample image so there is a baseline revision before the first tagged preview.

For projects already using automatic previews, rerun the setup script after the manual workflow lands on `main`. This updates the existing Workload Identity provider to accept manual runs of this workflow from `main`, while preserving PR-close authentication. If the preview service already exists with a different runtime account, the script stops before granting the preview deployer access to that service. Keep production releases in this same project under a separate Cloud Run service, image repository, and release identity. The script creates no production service or release binding. Use only synthetic data in public previews.

[Google Cloud WIF setup](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines) · [Cloud Run image deployment roles](https://docs.cloud.google.com/run/docs/deploying)

## GitHub configuration

The script sets the following Actions variables. WIF exchanges a short-lived GitHub OIDC token for Google Cloud credentials. No service account JSON key or personal access token is stored in Actions.

| Variable | Purpose |
| --- | --- |
| `GCP_PREVIEW_PROJECT` | Existing Google Cloud project ID |
| `GCP_PREVIEW_REGION` | Region for the preview service and image repository |
| `GCP_PREVIEW_SERVICE` | Preview Cloud Run service |
| `GCP_PREVIEW_REPOSITORY` | Preview Artifact Registry repository |
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | Full provider resource name |
| `GCP_PREVIEW_DEPLOYER` | Preview deployer service account email |

Set the optional repository Actions variable `VITE_CLERK_PUBLISHABLE_KEY` to the Clerk development publishable key (`pk_test_…`) to enable sign-in in preview builds. The Docker build passes it to Vite. Without it, the sample ledger remains available for fixture reviews. The server-side Clerk key is runtime-only, and live onboarding depends on the endpoints tracked in [issue #17](https://github.com/MitraKumar/money-manager/issues/17).

[GitHub Actions authentication](https://github.com/google-github-actions/auth)

## Test the lifecycle

1. Open a same-repository PR targeting `main` with a visible React change. Confirm the checks run and the preview job is skipped.
2. Run **PR preview** manually from `main` with the PR number. Confirm it publishes a URL tagged `pr-<number>`, shows the expected UI change, and passes the HTTP and sample MCP smoke checks. Confirm the default service URL still serves its baseline.
3. Push a second change and confirm the preview still serves the deployed version. Run the workflow again and confirm the same URL serves the new version and the PR comment updates.
4. Close or merge the PR. Confirm the cleanup job succeeds and Cloud Run no longer lists the tag.

## Improvements after the pilot

- Add an Artifact Registry retention policy for old preview images. Removing a tag retires the URL and leaves the stored image subject to registry retention and billing.
- Use restricted reviewer access and authenticated smoke checks before previews include non-public data. When Clerk and Neon are needed, give previews separate test credentials and isolated test data. See the [Neon setup guide](neon-setup.md).
- Pin GitHub Actions to reviewed commit SHAs and keep them updated. If preview service updates from several PRs start conflicting, add a retry for Cloud Run operation conflicts or move to isolated per-PR services.
