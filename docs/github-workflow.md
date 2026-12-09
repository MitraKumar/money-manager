# GitHub workflow

The issue defines the work, the branch isolates it, and the pull request gives the reviewer enough evidence to decide asynchronously. Use one issue and one pull request per independently reviewable change where practical. [Git commit workflow](git-commit-workflow.md)

## Start from an issue

1. Read the issue, acceptance criteria, and linked design decisions. Check for an existing branch or PR before starting. If working from the project board, move the issue to In Progress when that status and access are available.
2. Start a short-lived branch from the current default branch `main`. Use a name such as `feat/3-add-transaction-form`, `fix/12-expired-session`, or `chore/update-api-docs`. Use an isolated worktree when the shared checkout has unrelated edits or concurrent work.
3. Make routine, reversible implementation decisions independently. Record material assumptions in the PR. If external access or a product decision blocks part of the work, finish independent work and describe the specific blocker.

## Verify and prepare the change

- Check the diff against the issue. Keep unrelated edits out of the branch and preserve other contributors' work.
- Run checks relevant to the change. Use `make check` for application changes. For UI changes, exercise the changed flow at desktop and mobile widths and capture relevant screenshots. For API changes, update the OpenAPI contract and verify the affected responses. For docs-only changes, check links, commands, and formatting.
- Record exact commands and outcomes. Distinguish fixture verification from real backend integration and distinguish local checks from deployed checks.
- Keep commits atomic. Follow the linked commit guide for the subject, description, and trailers.

## Open a PR for asynchronous review

1. When asked to take a task through PR creation, the agent may commit and push that task branch as part of the requested PR workflow. For local-only work, leave changes in the checkout. Reuse the existing PR when updating a branch.
2. Open against the default branch unless the issue specifies another target. Use a short title describing the change and complete the repository PR template. When opening through an API or CLI, supply the completed Markdown body explicitly.
3. Open as **Ready for review** once acceptance criteria and relevant checks pass. Use a **draft** for an explicitly requested early review or work with a remaining blocker. Link the issue with `Closes #123` only when the PR completes it. Use `Refs #123` for partial delivery.
4. Return the PR link, its readiness, and anything the reviewer still needs to verify. A ready PR is the handoff point. The maintainer reviews and merges on their schedule. Merge or enable auto-merge only with an explicit request.

## Follow up on review

Apply requested changes on the same branch. Rerun affected checks and update the PR body if the scope, user experience, or verification changed. Flag review comments that require a product decision. Keep the issue open until its completion criteria are met.

## CI and preview deployments

The [PR preview workflow](../.github/workflows/pr-preview.yml) runs checks on PRs targeting `main`. To deploy a tagged Cloud Run preview for a same-repository PR, go to **Actions → PR preview → Run workflow**, select `main`, and enter the PR number. The workflow checks the PR merge commit before deploying and posts the URL on the PR. Closing or merging the PR removes the tag. See the [preview setup guide](cloud-run-preview-setup.md) for GitHub variables, Google Cloud permissions, and lifecycle testing.
