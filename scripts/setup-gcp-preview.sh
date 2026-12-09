#!/usr/bin/env bash
set -euo pipefail

project=${GCP_PREVIEW_PROJECT:-money-manager-517117}
region=${GCP_PREVIEW_REGION:-asia-south1}
github_repo=${GITHUB_REPO:-MitraKumar/money-manager}
service=money-manager-preview
repository=money-manager-preview
pool=money-manager-preview
provider=github
deployer="preview-deployer@$project.iam.gserviceaccount.com"
runtime="preview-runtime@$project.iam.gserviceaccount.com"

if [[ ${1:-} == --help ]]; then
  printf '%s\n' 'Usage: scripts/setup-gcp-preview.sh' \
    'Defaults to money-manager-517117 in asia-south1.' \
    'Override with GCP_PREVIEW_PROJECT, GCP_PREVIEW_REGION, or GITHUB_REPO.'
  exit 0
fi
if [[ $# -ne 0 ]]; then
  printf '%s\n' 'Unknown argument. Use --help for usage.' >&2
  exit 2
fi

command -v gcloud > /dev/null
command -v gh > /dev/null

project_number="$(gcloud projects describe "$project" --format='value(projectNumber)')"
repo_id="$(gh api "repos/$github_repo" --jq '.id')"
[[ "$project_number" =~ ^[0-9]+$ && "$repo_id" =~ ^[0-9]+$ ]] || {
  printf '%s\n' 'Could not resolve the Google Cloud project number and GitHub repository ID.' >&2
  exit 1
}

printf 'Configuring preview resources in %s (%s) for %s.\n' "$project" "$region" "$github_repo"
gcloud services enable run.googleapis.com artifactregistry.googleapis.com \
  cloudbuild.googleapis.com iam.googleapis.com iamcredentials.googleapis.com \
  sts.googleapis.com --project "$project"

for account in preview-deployer preview-runtime; do
  if ! gcloud iam service-accounts describe "$account@$project.iam.gserviceaccount.com" \
    --project "$project" > /dev/null 2>&1; then
    gcloud iam service-accounts create "$account" --project "$project" \
      --display-name="Money Manager $account"
  fi
done

if ! gcloud artifacts repositories describe "$repository" --location "$region" \
  --project "$project" > /dev/null 2>&1; then
  gcloud artifacts repositories create "$repository" --repository-format=docker \
    --location "$region" --project "$project" --description="Money Manager PR preview images"
fi

if ! gcloud iam workload-identity-pools describe "$pool" --location=global \
  --project "$project" > /dev/null 2>&1; then
  gcloud iam workload-identity-pools create "$pool" --location=global \
    --project "$project" --display-name="Money Manager PR previews"
fi

workflow_ref="$github_repo/.github/workflows/pr-preview.yml@"
condition="assertion.repository_id == '$repo_id' && (
  (assertion.event_name == 'pull_request' && assertion.base_ref == 'main' && assertion.workflow_ref.startsWith('$workflow_ref')) ||
  (assertion.event_name == 'workflow_dispatch' && assertion.ref == 'refs/heads/main' && assertion.workflow_ref == '${workflow_ref}refs/heads/main')
)"
provider_options=(
  --project "$project" --location=global --workload-identity-pool "$pool"
  --issuer-uri=https://token.actions.githubusercontent.com
  --attribute-mapping='google.subject=assertion.sub,attribute.repository_id=assertion.repository_id'
  --attribute-condition="$condition"
)
if gcloud iam workload-identity-pools providers describe "$provider" --project "$project" \
  --location=global --workload-identity-pool "$pool" > /dev/null 2>&1; then
  gcloud iam workload-identity-pools providers update-oidc "$provider" "${provider_options[@]}"
else
  gcloud iam workload-identity-pools providers create-oidc "$provider" "${provider_options[@]}"
fi

gcloud iam service-accounts add-iam-policy-binding "$deployer" --project "$project" \
  --role=roles/iam.workloadIdentityUser --condition=None \
  --member="principalSet://iam.googleapis.com/projects/$project_number/locations/global/workloadIdentityPools/$pool/attribute.repository_id/$repo_id"
gcloud iam service-accounts add-iam-policy-binding "$runtime" --project "$project" \
  --role=roles/iam.serviceAccountUser --condition=None --member="serviceAccount:$deployer"
gcloud artifacts repositories add-iam-policy-binding "$repository" --location "$region" \
  --project "$project" --role=roles/artifactregistry.writer --member="serviceAccount:$deployer"

# Bootstrap a baseline revision so PR deployments can leave default traffic alone.
if configured_runtime="$(gcloud run services describe "$service" --project "$project" \
  --region "$region" --format='value(spec.template.spec.serviceAccountName)' 2>/dev/null)"; then
  if [[ "$configured_runtime" != "$runtime" ]]; then
    printf 'Existing %s uses a different runtime identity. Review it before granting access.\n' "$service" >&2
    exit 1
  fi
else
  gcloud run deploy "$service" --project "$project" --region "$region" \
    --image us-docker.pkg.dev/cloudrun/container/hello:latest --service-account "$runtime" \
    --min-instances 0 --max-instances 1 --allow-unauthenticated --quiet
fi

gcloud run services add-iam-policy-binding "$service" --project "$project" --region "$region" \
  --role=roles/run.developer --member="serviceAccount:$deployer"

wif_provider="projects/$project_number/locations/global/workloadIdentityPools/$pool/providers/$provider"
gh variable set GCP_PREVIEW_PROJECT --repo "$github_repo" --body "$project"
gh variable set GCP_PREVIEW_REGION --repo "$github_repo" --body "$region"
gh variable set GCP_PREVIEW_SERVICE --repo "$github_repo" --body "$service"
gh variable set GCP_PREVIEW_REPOSITORY --repo "$github_repo" --body "$repository"
gh variable set GCP_WORKLOAD_IDENTITY_PROVIDER --repo "$github_repo" --body "$wif_provider"
gh variable set GCP_PREVIEW_DEPLOYER --repo "$github_repo" --body "$deployer"

printf 'Preview resources configured. Run PR preview from main with an open PR number to verify deployment.\n'
