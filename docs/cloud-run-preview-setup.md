# Cloud Run previews for pull requests

The [PR preview workflow](../.github/workflows/pr-preview.yml) runs `make check` when a PR targeting `main` opens, reopens, or receives commits. After checks pass, same-repository PRs deploy a tagged revision to a dedicated Cloud Run service, unless every changed path is under the repository's root `docs/` directory. Docs-only PRs still run `make check`; a move between `docs/` and any other directory still deploys a preview. Fork PRs run checks with read-only permissions. Closing a same-repository PR, including merging it, still checks for and removes any existing preview tag. The production service is outside this workflow.

## Set up previews in the existing Google Cloud project

From the repository root, authenticate with a Google Cloud administrator for `money-manager-517117` and a GitHub account that can manage repository Actions variables.

```sh
gcloud auth login
gh auth status
./scripts/setup-gcp-preview.sh
```

The script defaults to `money-manager-517117` in `asia-south1` and `MitraKumar/money-manager`. It enables the required APIs, creates the preview deployer and runtime accounts, provisions a preview image repository, configures federation and IAM, bootstraps a public fixture-only service, and writes GitHub Actions variables. To use a different target, set `GCP_PREVIEW_PROJECT`, `GCP_PREVIEW_REGION`, or `GITHUB_REPO` before running it. Use an existing, billing-enabled project.

The preview identity gets Cloud Run Developer on `money-manager-preview`, Artifact Registry Writer on its preview repository, and permission to use only the preview runtime account. The GitHub runner builds the image and deploys its digest. This keeps preview CI out of the project-wide source deploy role. The bootstrap service uses a sample image so there is a baseline revision before the first tagged preview.

The script can be rerun to reconcile the preview setup. If the preview service already exists with a different runtime account, the script stops before granting the preview deployer access to that service. Keep production releases in this same project under a separate Cloud Run service, image repository, and release identity. The script creates no production service or release binding. Use only synthetic data in public previews.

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

1. Open a same-repository PR targeting `main` with a visible change to the React page. Confirm the checks run and the preview job publishes a link tagged `pr-<number>` on the PR.
2. Open the tagged URL and confirm the visible change. Check that `/api/v1/health` returns `{"status":"ok"}` and that the preview service's default URL still serves its baseline.
3. Push a second change. Confirm the same tag points to the latest revision and the PR comment is updated. Runs for the same PR are serialized, and an obsolete head is skipped before deployment.
4. Close or merge the PR. Confirm the cleanup job succeeds and Cloud Run no longer lists the tag.
5. Open a new same-repository PR that changes only a file in `docs/`. Confirm `check` succeeds and `preview` is skipped. Add a change outside `docs/` and confirm the next run deploys a preview.

## Improvements after the pilot

- Add an Artifact Registry retention policy for old preview images. Removing a tag retires the URL and leaves the stored image subject to registry retention and billing.
- Use restricted reviewer access and authenticated smoke checks before previews include non-public data. When Clerk and Neon are needed, give previews separate test credentials and isolated test data. See the [Neon setup guide](neon-setup.md).
- Pin GitHub Actions to reviewed commit SHAs and keep them updated. If preview service updates from several PRs start conflicting, add a retry for Cloud Run operation conflicts or move to isolated per-PR services.
