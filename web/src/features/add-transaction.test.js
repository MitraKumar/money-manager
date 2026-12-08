import assert from 'node:assert/strict';
import test from 'node:test';
import {
  identifyTransaction, localTransactionDate, minorUnitDigits, parseMinorAmount, validateTransactionDraft,
} from './add-transaction-model.js';

const ledger = {
  currency: 'INR',
  accounts: [
    { id: 'checking', openingDate: '2026-11-01' },
    { id: 'savings', openingDate: '2026-12-01' },
  ],
  categories: [{ id: 'groceries', kind: 'expense' }, { id: 'salary', kind: 'income' }],
};

const fields = {
  kind: 'expense',
  accountId: 'checking',
  destinationAccountId: 'savings',
  categoryId: 'groceries',
  amount: '123.45',
  occurredOn: '2026-12-08',
  description: '  Groceries  ',
};

test('converts decimal inputs to exact integer minor units using currency precision', () => {
  assert.equal(parseMinorAmount('123.45', minorUnitDigits('INR')), 12345);
  assert.equal(parseMinorAmount(' .1 ', 2), 10);
  assert.equal(parseMinorAmount('90071992547409.91', 2), Number.MAX_SAFE_INTEGER);
  assert.equal(parseMinorAmount('32', minorUnitDigits('JPY')), 32);
  assert.equal(parseMinorAmount('1.001', minorUnitDigits('KWD')), 1001);
  for (const value of ['90071992547409.92', '0', '-5', '1.001', '1e2', '12,34', '', 'NaN']) {
    assert.throws(() => parseMinorAmount(value, 2), value);
  }
  assert.throws(() => parseMinorAmount('3.0', 0));
});

test('uses the ledger timezone for the default calendar day', () => {
  const instant = new Date('2026-12-08T19:00:00Z');
  assert.equal(localTransactionDate('Asia/Kolkata', instant), '2026-12-09');
  assert.equal(localTransactionDate('America/New_York', instant), '2026-12-08');
});

test('omits fields outside the transaction kind', () => {
  assert.deepEqual(validateTransactionDraft(fields, ledger), {
    errors: {},
    entry: {
      kind: 'expense',
      accountId: 'checking',
      amountMinor: 12345,
      occurredOn: '2026-12-08',
      description: 'Groceries',
      categoryId: 'groceries',
    },
  });
  const { entry } = validateTransactionDraft({ ...fields, kind: 'transfer' }, ledger);
  assert.equal(entry.destinationAccountId, 'savings');
  assert.equal('categoryId' in entry, false);
});

test('validates tied or missing transfer accounts, category kind, and calendar dates', () => {
  assert.match(validateTransactionDraft({
    ...fields, kind: 'transfer', destinationAccountId: fields.accountId,
  }, ledger).errors.destinationAccountId, /different account/);
  assert.match(validateTransactionDraft({
    ...fields, kind: 'transfer', destinationAccountId: 'missing',
  }, ledger).errors.destinationAccountId, /destination account/);
  assert.match(validateTransactionDraft({
    ...fields, kind: 'transfer', occurredOn: '2026-11-28',
  }, ledger).errors.occurredOn, /opening date/);
  assert.match(validateTransactionDraft({
    ...fields, occurredOn: '2026-02-30',
  }, ledger).errors.occurredOn, /valid date/);
  assert.match(validateTransactionDraft({
    ...fields, kind: 'income',
  }, ledger).errors.categoryId, /type of entry/);
});

test('reuses the create UUID only for the same normalized payload in a form session', () => {
  const requests = new Map();
  let serial = 0;
  const newId = () => `test-${++serial}`;
  const { entry } = validateTransactionDraft(fields, ledger);
  assert.equal(identifyTransaction(entry, requests, newId).id, 'test-1');
  assert.equal(identifyTransaction({ ...entry }, requests, newId).id, 'test-1');
  assert.equal(identifyTransaction({ ...entry, amountMinor: 200 }, requests, newId).id, 'test-2');
  assert.equal(identifyTransaction(entry, requests, newId).id, 'test-1');
});
