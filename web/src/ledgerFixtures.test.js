import assert from 'node:assert/strict';
import test from 'node:test';
import { accountingDate, applyFixtureAction, balancesAsOf, createFixtureLedger } from './ledgerFixtures.js';

const fixtureNow = new Date('2026-12-08T19:00:00Z');
const testId = 'dec00000-0000-4000-8000-000000000001';

test('accounting date respects ledger timezone and sample IDs use the API shape', () => {
  assert.equal(accountingDate('Asia/Kolkata', fixtureNow), '2026-12-09');
  assert.equal(accountingDate('UTC', fixtureNow), '2026-12-08');
  assert.match(createFixtureLedger(fixtureNow).transactions[0].id, /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/);
});

test('transfer moves balances, retries once, and conflicting payloads fail', () => {
  const state = createFixtureLedger(fixtureNow);
  const [bank, , savings] = state.accounts;
  const action = { op: 'createTransaction', entry: {
    id: testId, kind: 'transfer', accountId: bank.id, destinationAccountId: savings.id,
    amountMinor: 50_000, occurredOn: '2026-12-09', description: 'Transfer test',
  } };
  const { state: saved, result } = applyFixtureAction(state, action);
  assert.equal(saved.transactions.length, state.transactions.length + 1);
  const before = balancesAsOf(state, '2026-12-09');
  const after = balancesAsOf(saved, '2026-12-09');
  assert.equal(after[0].balanceMinor, before[0].balanceMinor - 50_000);
  assert.equal(after[2].balanceMinor, before[2].balanceMinor + 50_000);
  assert.deepEqual(applyFixtureAction(saved, action), { state: saved, result });
  assert.throws(() => applyFixtureAction(saved, { ...action, entry: { ...action.entry, amountMinor: 50_001 } }), { code: 'id_conflict' });
  assert.throws(() => applyFixtureAction(state, { ...action, entry: { ...action.entry, destinationAccountId: bank.id } }), { code: 'invalid_transfer' });
});

test('edits increment revisions and deletes cannot resurrect via stale actions', () => {
  const state = createFixtureLedger(fixtureNow);
  const [txn] = state.transactions;
  const edit = { op: 'updateTransaction', transactionId: txn.id, expectedRevision: txn.revision, entry: { ...txn, amountMinor: 45_000 } };
  const { state: edited, result } = applyFixtureAction(state, edit);
  assert.equal(result.revision, txn.revision + 1);
  assert.equal(result.amountMinor, 45_000);
  assert.throws(() => applyFixtureAction(edited, edit), { code: 'revision_conflict' });
  const { state: deleted } = applyFixtureAction(edited, { op: 'deleteTransaction', transactionId: txn.id, expectedRevision: result.revision });
  assert.equal(deleted.transactions.some((item) => item.id === txn.id), false);
});

test('created accounts keep exact minor units and can be queried', () => {
  const state = createFixtureLedger(fixtureNow);
  const { state: updated } = applyFixtureAction(state, {
    op: 'createAccount', entry: { name: 'Expense card', kind: 'credit_card', openingBalanceMinor: -105, openingDate: '2026-12-08' },
  }, () => testId);
  assert.equal(balancesAsOf(updated, '2026-12-09').at(-1).balanceMinor, -105);
  assert.equal(balancesAsOf(updated, '2026-12-07').at(-1).balanceMinor, 0);
});
