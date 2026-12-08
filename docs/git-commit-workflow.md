# Git commit workflow

- Commit or push when requested directly or as part of a requested PR. Follow the [GitHub workflow](github-workflow.md) for PR preparation and handoff.
- Review the working tree and staged changes before committing. Split the work into atomic commits, with one logical change per commit. Stage only the files or hunks that belong to that change.
- Use a short subject with one of these prefixes: `chore:`, `fix:`, or `feat:`.
- Leave a blank line after the subject, then write a bulleted description of what changed and why.
- Omit `Co-authored-by:` trailers. Verify the staged diff before committing and check the resulting commit messages and working tree afterward.

Example:

```text
fix: embed React assets in the Go binary

- Bundle the built frontend into the executable so the Cloud Run service can start from any working directory.
```
