import assert from 'node:assert/strict';
import test from 'node:test';
import { accountActivity, accountDate, accountKinds, formatAccountAmount, parseOpeningBalance } from './accounts-model.js';

test('opening balances use exact signed minor units and respect currency precision', () => {
  assert.equal(parseOpeningBalance('0', 'INR'), 0);
  assert.equal(parseOpeningBalance('0.29', 'INR'), 29);
  assert.equal(parseOpeningBalance('-400.10', 'INR'), -40010);
  assert.equal(parseOpeningBalance('90071992547409.91', 'INR'), Number.MAX_SAFE_INTEGER);
  assert.throws(() => parseOpeningBalance('90071992547409.92', 'INR'), /smaller/);
  assert.throws(() => parseOpeningBalance('1.001', 'INR'), /decimal/);
  assert.throws(() => parseOpeningBalance('4e5', 'INR'), /decimal/);
  assert.throws(() => parseOpeningBalance('5.1', 'JPY'), /whole/);
  assert.equal(parseOpeningBalance('2.045', 'KWD'), 2045);
  assert.equal(formatAccountAmount(Number.MAX_SAFE_INTEGER, 'INR'), '₹9,00,71,99,25,47,409.91');
});

test('fixture account kinds match the documented API enum', () => {
  assert.deepEqual(accountKinds.map(([id]) => id), [
    'cash', 'bank', 'savings', 'investment', 'property', 'insurance', 'loan', 'overdraft', 'credit_card', 'debit_card',
  ]);
});

test('default opening date follows the ledger timezone at a day boundary', () => {
  const now = new Date('2026-12-08T19:00:00Z');
  assert.equal(accountDate('UTC', now), '2026-12-08');
  assert.equal(accountDate('Asia/Kolkata', now), '2026-12-09');
});

test('account activity includes both directions of transfers with the correct signs', () => {
  const transactions = [
    { id: '8', kind: 'income', accountId: 'bank', amountMinor: 300000, occurredOn: '2026-12-01' },
    { id: '3', kind: 'expense', accountId: 'bank', amountMinor: 7000, occurredOn: '2026-12-02' },
    { id: '9', kind: 'transfer', accountId: 'bank', destinationAccountId: 'cash', amountMinor: 10000, occurredOn: '2026-12-02' },
    { id: '4', kind: 'transfer', accountId: 'cash', destinationAccountId: 'bank', amountMinor: 5000, occurredOn: '2026-12-03' },
    { id: '7', kind: 'expense', accountId: 'other', amountMinor: 3000, occurredOn: '2026-12-04' },
  ];
  assert.deepEqual(accountActivity(transactions, 'bank').map(({ id, signedAmountMinor }) => [id, signedAmountMinor]), [
    ['4', 5000], ['9', -10000], ['3', -7000], ['8', 300000],
  ]);
  assert.deepEqual(accountActivity(transactions, 'cash').map(({ id, signedAmountMinor }) => [id, signedAmountMinor]), [
    ['4', -5000], ['9', 10000],
  ]);
  assert.deepEqual(transactions.map(({ id }) => id), ['8', '3', '9', '4', '7']);
});
