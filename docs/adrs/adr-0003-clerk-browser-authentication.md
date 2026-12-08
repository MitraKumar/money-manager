# ADR 0003 - Clerk for browser authentication

**Status** - Accepted

**Date** - December 8, 2026

## Context

The MVP needs signup, sign-in, and sign-out across Cloud Run instances and deployments. Neon stores user-owned financial data. The original schema proposed storing opaque browser sessions in Postgres.

## Decision

- Use Clerk's React SDK for browser signup, sign-in, and sign-out. Clerk manages credentials and the browser session lifecycle.
- Verify the Clerk session token on protected HTTP requests using the Clerk Go SDK. Configure the expected Clerk instance and authorized origins for the environment. Apply CSRF protection if state-changing endpoints accept cookie authentication.
- Keep `users` in Neon. Resolve the internal ledger owner using the unique pair of verified Clerk issuer and subject. Create the row after the signed-in user supplies the required currency and timezone during onboarding. Optional display name and email are profile data. Ledger queries use the internal user ID.
- Remove the proposed `sessions` table. The MVP relies on Clerk for browser session storage, expiry, and sign-out.
- Keep MCP authorization separate. Verify its client authorization and scopes independently and map its verified identity to the same internal ledger owner.

## Tradeoffs and verification

Clerk reduces the signup UI and session lifecycle code we maintain. Browser sign-in depends on Clerk availability and environment configuration. Use a separate development instance for testing. Clerk's production setup requires a domain whose DNS we control.

Verify signup, sign-out, token expiry, onboarding, and cross-user ledger isolation on Cloud Run. Keep the publishable key in the React configuration and any Clerk secret key in server runtime configuration.

[Clerk React setup](https://clerk.com/docs/react/getting-started/quickstart) · [Clerk Go session verification](https://clerk.com/docs/guides/sessions/verifying) · [Clerk production deployment](https://clerk.com/docs/guides/development/deployment/production) · [MVP schema](../architecture/db-structure.dbml)
