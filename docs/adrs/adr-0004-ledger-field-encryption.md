# ADR 0004 - Protect sensitive ledger text from database-only exposure

**Status** - Proposed

**Date** - December 9, 2026

## Context

The [MVP schema](../architecture/db-structure.dbml) stores account labels,
opening balances, transaction amounts and descriptions in Neon Postgres.
Go serves the browser API and will serve MCP from the same ledger
([ADR 0002](adr-0002-application-structure.md)). Neon provides storage-level
encryption, but a readable SQL export or a restored branch presents values
to authorized database clients. [Neon security terms](https://neon.com/platform-terms)

The threat in [FUTURE-01](../web-feature-tracker.md#future-scope) is a copy of the database,
or access using only database credentials, without access to Go or its keys.
Account labels and transaction descriptions can contain bank names, account
suffixes, counterparties or personal notes. Encryption would not protect
against a compromised Go runtime with decrypt permissions, an over-scoped MCP
client, or a disclosed CSV. Dates, categories, amounts and relationships can
still reveal sensitive patterns. Owner checks, scope checks and data
minimization remain mandatory.

## Proposed decision

Keep the MVP schema and ledger calculations as designed in
[#10](https://github.com/MitraKumar/money-manager/issues/10) and
[#11](https://github.com/MitraKumar/money-manager/issues/11). If we implement
field encryption, start with the following text fields. No schema, deployment
or key changes are approved by this ADR.

| Value | Recommendation | Consequence |
| --- | --- | --- |
| Account name | Encrypt `accounts.name` in Go. Keep account IDs and kinds queryable. | Decrypt the authorized owner's account labels for display; sort by label in Go only for a bounded account list, or use explicit account ordering. |
| Transaction description | Encrypt `transactions.description` in Go. Do not keep a searchable plaintext copy. | Date, type, account and category filters remain available. Full-history keyword search over descriptions needs a separate design. |
| Opening balance and transaction amount | Keep `opening_balance_minor` and `amount_minor` as checked integer minor units. Current balance is derived, not a separate protected field. | The database can enforce amount bounds and aggregate balances, transfers and reports. These amounts, and therefore derived balances, remain visible to a dump reader. |

Category labels, tags, profile details, receipts, drafts, and future memo
fields are not covered by this initial design. Review each for duplication of
protected text before introducing it. Never ask users to store full account
numbers or credentials in ledger labels or descriptions.

## Alternatives

- **Storage-level encryption only.** Keep it as the baseline. It adds no
  application query overhead, but does not hide values in a readable dump.
- **Encrypt all four fields.** Gives stronger protection against a database
  copy, but SQL loses amount checks and aggregation over encrypted values.
  Decrypting transaction histories in Go for every balance and report would
  change performance and failure modes; leaving plaintext aggregates alongside
  ciphertext could reveal the same information. Revisit only if hiding amounts
  from database operators becomes a requirement.
- **Deterministic text encryption or a keyed search index.** Equality indexes
  reveal repeated values and do not provide general substring search. Defer
  until we have a concrete search requirement and an agreed leakage budget.
  Do not replace history search with filtering just the displayed page:
  [WEB-05](../web-feature-tracker.md#core-web-ledger) also requires correct totals and pagination.

## Key handling if we proceed

Use application-layer envelope encryption with a vetted authenticated
encryption library (for example AES-256-GCM). For this low-volume design, start
with a fresh data encryption key per protected field value, a library-generated
nonce, and a Cloud KMS key to wrap the data key. Store only the versioned
ciphertext envelope, including its nonce and wrapped data key, in Postgres.
Bind both wrapping and field encryption to stable owner ID, row ID, and a
table/field identifier via authenticated associated data. This prevents a
valid ciphertext from being reused in another record or field. Do not put
user-entered values in associated data.
[Cloud KMS envelope encryption](https://docs.cloud.google.com/kms/docs/envelope-encryption)
· [OWASP cryptographic storage](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html)

Give the production Cloud Run runtime identity access only to its application
key. Keep the key and its permissions separate from Neon, database admin,
public PR previews and CI. Use separate keys and synthetic data outside
production. Confirm Cloud KMS placement, permissions, cold-read latency and
per-row unwrap costs on a representative transaction page before adopting this
design. A KMS error or failed authentication must never cause a plaintext write
or a silently incomplete response.

Rotation changes which key version wraps new data keys. Rewrap existing data
keys in a resumable job; no need to rewrite the field ciphertext for a
routine KMS rotation. Keep old key versions usable until every retained backup
that needs them has expired or been replaced and a restore drill has passed.
Do not disable or destroy versions on a timer without verifying those
criteria. For a suspected compromise, assess exposure and require a separate
incident plan, including new data keys and field re-encryption if data keys
may have leaked. Restore a representative old and new backup with a restricted,
time-limited recovery identity; never copy key material into a SQL dump.
[Cloud KMS key rotation](https://docs.cloud.google.com/kms/docs/key-rotation)
· [Key version states](https://docs.cloud.google.com/kms/docs/key-states)

## Rollout gates

- Retain owner-scoped authorization before decrypting. Allow plaintext only
  in authorized views or explicit exports and in approved MCP response fields.
  Keep protected text out of logs, traces, audit payloads and telemetry.
- Establish that transaction retries compare the same authorized canonical
  payload, not randomized ciphertext. Keep create idempotency and edit
  revision checks unchanged when moving fields into encrypted storage.
- With synthetic rows, verify a readable database export has no protected
  text and a database-only restore cannot decrypt it. Check field/row swaps,
  KMS failure, cross-owner access, old and new key versions, retry behavior,
  exact balances, and report and export parity. Define search behavior before
  enabling protected descriptions for real data.
- Review migration, rollback and retention before storing real data. If existing
  rows are backfilled, dropping plaintext columns will not remove it from old
  dumps, branches or retained history. Define when those copies expire or are
  securely removed before claiming dump protection.
