# Money Manager web app and MCP feature tracker

Updated December 8, 2026.

The goal is to cover Realbyte Money Manager’s personal-finance workflows in a web app and let an authorized agent work with the same ledger through a Model Context Protocol (MCP) server. The web app uses its own interface. [Realbyte feature inventory](realbyte-money-manager-features.md)

This tracker defines product acceptance criteria. Unchecked items require full verification even when the parent project’s pilot already covers part of the workflow. The proposed release order is core web ledger, read-only MCP, confirmed MCP writes, then broader parity. The parent [implementation tracker](../../TODO.md) records existing delivery status.

## Architecture and dependencies

Deploy the React static build and Go service together on Cloud Run, with Neon Postgres as the database. The web API and MCP tools share server-side ledger services, authorization checks, validation, and reporting queries. Use exact monetary amounts, an explicit currency, and the user’s accounting timezone. Reports use confirmed entries. Establish how pilot data maps to account-linked entries before migrating it. [Accepted software stack ADR](adrs/adr-0001-software-stack.md) · [Database structure](architecture/db-structure.dbml)

## Core web ledger

- [ ] **WEB-01 — Identity and onboarding.** Sign in, sign out, choose a default currency and timezone, and persist preferences. Verify user isolation across sessions and browsers.
- [ ] **WEB-02 — Accounts and balances.** Create accounts with opening balances and group them by type. Support cash, bank, savings, investment, property, insurance, loan, overdraft, and card tracking. Edit, hide, reorder, and archive accounts while preserving historical activity. Permit excluding accounts from aggregate totals. Depends on WEB-01.
- [ ] **WEB-03 — Categories and tags.** Manage separate income and expense categories, optional subcategories, and tags. Preserve historical references when categories are retired or reorganized. Depends on WEB-01.
- [ ] **WEB-04 — Ledger transactions.** Create, view, edit, duplicate, and delete income, expenses, and transfers. Capture date, optional time, amount, currency, account, category, tags, and notes as applicable. Update both accounts for transfers in one operation. Support transfer fees and a configurable transfer-as-expense reporting rule. Verify balances after edits, retries, and deletion. Depends on WEB-02 and WEB-03.
- [ ] **WEB-05 — History and search.** Provide daily, calendar, weekly, monthly, and account views. Search by keyword and filter by date, account, category, type, and tag. Paginate results and reconcile filtered totals with the ledger. Support multi-select editing and deletion with a preview of affected records. Depends on WEB-04.
- [ ] **WEB-06 — Reports and export.** Show income, expenses, net cash flow, account balances, category breakdowns, and asset trends. Support weekly, monthly, annual, and account drill-downs. Export the filtered ledger to CSV. Verify that reports and exports agree and that internal transfers follow the configured reporting rule. Depends on WEB-04.
- [ ] **WEB-07 — Chat-assisted entry.** Turn natural language into an editable draft. Ask for missing or ambiguous fields, show the proposed account and amount, and save only after confirmation. Provide manual entry and a receipt with a link to the saved transaction. Depends on WEB-04. [Existing chat flow](../../docs/chat-ai-flow.md)

## Broader Realbyte parity

- [ ] **WEB-08 — Cards and liabilities.** Link debit cards to their funding accounts. Define credit card statement cycles and payment dates, show current usage and amounts due, and record full or partial settlements as transfers. Document how to record rebates and loan repayments. Verify that settling a card does not count the purchases twice. Depends on WEB-04.
- [ ] **WEB-09 — Recurring entries and installments.** Create, inspect, edit, and cancel schedules for income, expenses, and transfers. Generate each due occurrence once, including after a retry. Track paid and remaining installments and assign card installments to the applicable statement cycle. Depends on WEB-04 and WEB-08 for card installments.
- [ ] **WEB-10 — Budgets and periods.** Set category budget defaults, override individual months, and show actual spend, remaining amount, and spending pace. Support configurable week and month starts and transaction-view balance carry-over. Evaluate weekly and annual budget plans after verifying the Realbyte workflow. Depends on WEB-06.
- [ ] **WEB-11 — Multi-currency.** Track base and secondary currencies, original and converted amounts, and the rate used for each entry. Support rate entry and correction, custom currencies and precision, and cross-currency transfers. Define how changing the base currency affects historical reports. Depends on WEB-04 and WEB-06.
- [ ] **WEB-12 — Entry shortcuts and notes.** Add reusable bookmarks, note autocomplete, daily memos, transaction flags, and quick-add entry points. Support copies dated today or on the original entry date. Depends on WEB-04 and WEB-05.
- [ ] **WEB-13 — Receipts.** Attach, view, download, and remove multiple images per transaction. Enforce ownership when serving files and include attachments in the documented backup behavior. Depends on WEB-04.
- [ ] **WEB-14 — Import, backup, and portability.** Preview and validate Realbyte-compatible TSV and spreadsheet imports, including tags, transfers, and foreign-currency rows. Map accounts and categories, report row errors, and prevent accidental duplicate imports. Export a portable ledger and verify restore, including the handling of attachments and settings. Depends on WEB-04, WEB-11, and WEB-13 for full coverage.
- [ ] **WEB-15 — Browser access and preferences.** Cover the PC Manager workflow with responsive authenticated browsing, editing, and reporting. Verify that the same account sees the same ledger across supported browsers. Provide theme, display and language preferences, a quick-entry shortcut, and configurable reminders where the browser supports them. Track installation and connection states through the existing PWA work. [PWA plan](../../docs/pwa-plan.md)

Native widgets, app icons, referral rewards, paid editions, local PC pairing, and optional app-level biometric locking need explicit product decisions before becoming web tasks. Bank feeds, payment execution, and receipt OCR are outside this parity scope.

## Future scope

- [ ] **FUTURE-01 - Application-level encryption for account data.** Evaluate encrypting sensitive account fields in Go before writing them to Neon so a readable database dump exposes only ciphertext for those fields. Decide whether the scope includes account names, opening balances, transaction amounts, or descriptions. Define key storage and rotation, then assess the impact on balance calculations, reporting, and search.

## MCP server extension

Serve a remote Streamable HTTP MCP endpoint from the Go service on Cloud Run. Keep browser sign-in and MCP client authorization linked through the same ledger identity. Choose and verify the client and authorization-server compatibility before rollout. [MCP transport reference](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) · [MCP authorization reference](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization)

- [ ] **MCP-01 — Endpoint and tool contracts.** Implement protocol initialization, tool discovery and calls, and schema-validated structured results. Verify the deployed endpoint from an MCP client with version negotiation and actionable errors.
- [ ] **MCP-02 — Account linking and consent.** Implement OAuth discovery and consent for supported clients. Bind tokens to the MCP resource, validate expiry and audience, map the verified principal to a ledger owner, and enforce separate read and write scopes. Give users a web settings page for reviewing and revoking connections. Depends on WEB-01 and MCP-01.
- [ ] **MCP-03 — Read-only tools.** Expose account and category lookup, transaction list and detail, and spending summaries. Support bounded date ranges, filtering, and pagination. Return currencies, period boundaries, and balance timestamps where relevant. Verify that results match the web app for the same user and filters. Depends on WEB-02 through WEB-06 and MCP-02.
- [ ] **MCP-04 — Draft and confirm writes.** Allow an agent to propose an income, expense, or transfer using typed fields. Return an editable draft and a web review link. Require the user to approve the exact draft before it posts. Expire abandoned drafts and return the original receipt after a retry. Depends on WEB-04 and MCP-02.
- [ ] **MCP-05 — Corrections and deletion.** Let agents propose edits and deletions for user approval. Show before and after values and effects on balances. Reject approval of a stale revision if the entry changed in the web app. Depends on MCP-04.
- [ ] **MCP-06 — Advanced tools.** Add budget status, upcoming schedules, card balances, and installment summaries after their web workflows are stable. Evaluate write access for budgets or schedules as separately scoped capabilities. Depends on WEB-08 through WEB-11 as applicable and MCP-03.
- [ ] **MCP-07 — Reliability and verification.** Test two-account isolation, expired and revoked access, scope violations, repeated requests, stale approvals, amount precision, timezones, and web/MCP report agreement. Add bounded request sizes, usage limits, and privacy-conscious activity logs with client identity and outcome. Document how to connect and revoke access. Required before releasing each MCP capability.

## Delivery milestones

| Milestone | Acceptance |
| --- | --- |
| Core web ledger | An authenticated user can manage accounts, enter and correct transactions, and reconcile balances with reports and exports. |
| Read-only MCP | An authorized agent can answer questions about the same ledger. The user can revoke the connection from the web app. |
| Confirmed MCP writes | An agent can propose a change, the user can approve it in the browser, and retries produce one ledger result. |
| Broader web parity | Cards, schedules, budgets, currencies, receipts, and portability pass their end-to-end checks with user-owned data. |
