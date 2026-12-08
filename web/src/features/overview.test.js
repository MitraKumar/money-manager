import assert from 'node:assert/strict';
import test from 'node:test';
import { buildOverview, categoryLink, formatOverviewMoney, monthBounds, monthToday, overviewCsv, shiftMonth } from './overview-data.js';

const accounts = [
  { id: 'checking', name: 'Checking', balanceMinor: 110000, openingBalanceMinor: 100000 },
  { id: 'savings', name: 'Savings', balanceMinor: 30000, openingBalanceMinor: 0 },
];
const categories = [{ id: 'groceries', name: 'Groceries' }];
const transactions = [
  { id: 'income', kind: 'income', accountId: 'checking', amountMinor: 50000, occurredOn: '2026-12-01', description: 'Salary' },
  { id: 'expense', kind: 'expense', accountId: 'checking', categoryId: 'groceries', amountMinor: 10000, occurredOn: '2026-12-31', description: 'Food, "fresh"' },
  { id: 'transfer', kind: 'transfer', accountId: 'checking', destinationAccountId: 'savings', amountMinor: 30000, occurredOn: '2026-12-04', description: 'Move money' },
  { id: 'prior', kind: 'expense', accountId: 'checking', amountMinor: 8000, occurredOn: '2026-11-30', description: 'Last month' },
  { id: 'deleted', deletedAt: '2026-12-20', kind: 'expense', accountId: 'checking', amountMinor: 9000, occurredOn: '2026-12-20', description: 'Deleted entry' },
];

test('monthly overview reconciles with the v1 contract scenario', () => {
  const report = buildOverview(transactions, accounts, categories, '2026-12');
  assert.deepEqual([report.incomeMinor, report.expenseMinor, report.netMinor], [50000n, 10000n, 40000n]);
  assert.deepEqual(report.categorySpending, [{ id: 'groceries', name: 'Groceries', amountMinor: 10000n }]);
  assert.deepEqual(report.rows.map(({ id }) => id), ['expense', 'transfer', 'income']);
});

test('empty months return zero, and uncategorized expenses are shown', () => {
  const empty = buildOverview(transactions, accounts, categories, '2026-10');
  assert.deepEqual([empty.incomeMinor, empty.expenseMinor, empty.netMinor], [0n, 0n, 0n]);
  assert.equal(empty.rows.length, 0);
  const november = buildOverview(transactions, accounts, categories, '2026-11');
  assert.deepEqual(november.categorySpending, [{ id: '', name: 'Uncategorized', amountMinor: 8000n }]);
});

test('uses calendar-month boundaries and link parameters supported by the list', () => {
  assert.deepEqual(monthBounds('2028-02'), { from: '2028-02-01', to: '2028-02-29' });
  assert.deepEqual(monthBounds('2100-02'), { from: '2100-02-01', to: '2100-02-28' });
  assert.equal(shiftMonth('2026-12', 1), '2027-01');
  assert.equal(shiftMonth('2026-01', -1), '2025-12');
  assert.equal(monthToday('Asia/Kolkata', new Date('2026-11-30T20:00:00Z')), '2026-12');
  assert.equal(categoryLink('2026-12', 'grocery & supplies'), '/transactions?from=2026-12-01&to=2026-12-31&categoryId=grocery+%26+supplies');
});

test('money formatting retains exact paise and negative balances', () => {
  assert.equal(formatOverviewMoney(101n, 'INR'), '₹1.01');
  assert.equal(formatOverviewMoney(-5n, 'INR'), '-₹0.05');
  assert.equal(formatOverviewMoney(900719925474099199n, 'INR'), '₹9,00,71,99,25,47,40,991.99');
});

test('preview CSV uses selected month, quotes text, and neutralizes formulas', () => {
  const records = transactions.map((row) => row.id === 'income' ? { ...row, description: '  =2+2' } : row);
  const csv = overviewCsv(buildOverview(records, accounts, categories, '2026-12'), 'INR');
  assert.match(csv, /"Food, ""fresh"""/);
  assert.match(csv, /"'  =2\+2"/);
  assert.match(csv, /"transfer","Move money","Checking","Savings","",30000,"INR"/);
  assert.doesNotMatch(csv, /Last month|Deleted entry/);
  assert.equal(csv.trimEnd().split('\r\n').length, 4);
});
