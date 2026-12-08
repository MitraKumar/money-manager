import test from 'node:test';
import assert from 'node:assert/strict';
import {
  filterError, formatMinorMoney, listTransactionPage, parseMinorAmount, readTransactionSearch,
  transactionSearch, validDate, validateTransactionEdit,
} from './transactions-model.js';

const entries = [
  { id: 'b', kind: 'expense', accountId: 'cash', categoryId: 'food', occurredOn: '2026-12-05' },
  { id: 'a', kind: 'expense', accountId: 'bank', categoryId: 'food', occurredOn: '2026-12-05' },
  { id: 'd', kind: 'transfer', accountId: 'bank', destinationAccountId: 'cash', occurredOn: '2026-12-03' },
  { id: 'c', kind: 'expense', accountId: 'cash', occurredOn: '2026-12-01' },
  { id: 'e', kind: 'income', accountId: 'cash', occurredOn: '2026-11-30' },
];

test('transaction search preserves the API filters, and empty values are omitted', () => {
  assert.deepEqual(readTransactionSearch('?from=2026-12-01&to=2026-12-05&accountId=cash&categoryId=food&cursor=fixture'),
    { from: '2026-12-01', to: '2026-12-05', accountId: 'cash', categoryId: 'food', cursor: 'fixture' });
  assert.equal(transactionSearch({ accountId: 'a&b', categoryId: 'food', from: '' }), '?accountId=a%26b&categoryId=food');
});

test('date bounds are inclusive, transfers include either side, and sorting is stable', () => {
  const page = listTransactionPage(entries, readTransactionSearch('?from=2026-12-03&to=2026-12-05&accountId=cash'));
  assert.deepEqual(page.items.map(({ id }) => id), ['b', 'd']);
  assert.deepEqual(listTransactionPage(entries, {}).items.map(({ id }) => id), ['b', 'a', 'd', 'c', 'e']);
});

test('cursor pages preserve filters, survive removal of the anchor, and go back', () => {
  const filters = readTransactionSearch('?accountId=cash');
  const first = listTransactionPage(entries, filters, 2);
  assert.deepEqual(first.items.map(({ id }) => id), ['b', 'd']);
  assert.ok(first.nextCursor);
  const next = listTransactionPage(entries.filter(({ id }) => id !== 'd'), { ...filters, cursor: first.nextCursor }, 2);
  assert.deepEqual(next.items.map(({ id }) => id), ['c', 'e']);
  assert.equal(next.previousCursor, '');
  assert.equal(next.hasPrevious, true);
  const crossFilter = listTransactionPage(entries, { ...filters, accountId: 'bank', cursor: first.nextCursor }, 1);
  assert.equal(crossFilter.items[0].id, 'a');
});

test('the overview category filter has an uncategorized expenses option', () => {
  assert.deepEqual(listTransactionPage(entries, { categoryId: 'uncategorized' }).items.map(({ id }) => id), ['c']);
});

test('dates reject invalid days and inverted ranges', () => {
  assert.equal(validDate('2024-02-29'), true);
  assert.equal(validDate('2025-02-29'), false);
  assert.ok(filterError({ from: '2026-12-31', to: '2026-12-01' }));
});

test('minor units respect currency digits and safe integers without rounding', () => {
  assert.equal(parseMinorAmount('12.03', 'INR'), 1203);
  assert.equal(parseMinorAmount('12.03', 'JPY'), null);
  assert.equal(parseMinorAmount('12', 'JPY'), 12);
  assert.equal(parseMinorAmount('1.025', 'KWD'), 1025);
  assert.equal(parseMinorAmount('90071992547409.91', 'INR'), Number.MAX_SAFE_INTEGER);
  assert.equal(parseMinorAmount('90071992547409.92', 'INR'), null);
  assert.ok(formatMinorMoney(Number.MAX_SAFE_INTEGER, 'INR').endsWith('.91'));
  assert.ok(formatMinorMoney(-1, 'INR').includes('-'));
});

test('edit validation enforces transfer accounts, dates, category type and exact amounts', () => {
  const accounts = [{ id: 'cash', openingDate: '2026-12-01' }, { id: 'bank', openingDate: '2026-12-05' }];
  const categories = [{ id: 'food', name: 'Food', kind: 'expense' }];
  const draft = { description: ' Rent ', amount: '900.01', occurredOn: '2026-12-06', kind: 'transfer', accountId: 'cash', destinationAccountId: 'bank', categoryId: 'food' };
  assert.deepEqual(validateTransactionEdit(draft, accounts, categories, 'INR'), {
    entry: { description: 'Rent', kind: 'transfer', amountMinor: 90001, occurredOn: '2026-12-06', accountId: 'cash', destinationAccountId: 'bank' },
  });
  assert.ok(validateTransactionEdit({ ...draft, destinationAccountId: 'cash' }, accounts, categories, 'INR').error);
  assert.ok(validateTransactionEdit({ ...draft, occurredOn: '2026-12-04' }, accounts, categories, 'INR').error);
  assert.ok(validateTransactionEdit({ ...draft, kind: 'income' }, accounts, categories, 'INR').error);
});
