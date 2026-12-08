const monthPattern = /^(?!0000)\d{4}-(?:0[1-9]|1[0-2])$/;
const locale = 'en-IN';

export function isMonth(value) {
  return typeof value === 'string' && monthPattern.test(value);
}

export function monthToday(timezone, date = new Date()) {
  let formatter;
  try {
    formatter = new Intl.DateTimeFormat('en-US', { timeZone: timezone, year: 'numeric', month: '2-digit' });
  } catch {
    formatter = new Intl.DateTimeFormat('en-US', { timeZone: 'UTC', year: 'numeric', month: '2-digit' });
  }
  const parts = formatter.formatToParts(date);
  const year = parts.find((part) => part.type === 'year').value;
  const month = parts.find((part) => part.type === 'month').value;
  return `${year.padStart(4, '0')}-${month}`;
}

export function shiftMonth(month, offset) {
  const [year, number] = month.split('-').map(Number);
  const index = year * 12 + number - 1 + offset;
  const nextYear = Math.floor(index / 12);
  if (nextYear < 1 || nextYear > 9999) return month;
  return `${String(nextYear).padStart(4, '0')}-${String(index % 12 + 1).padStart(2, '0')}`;
}

export function monthBounds(month) {
  const [year, number] = month.split('-').map(Number);
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][number - 1];
  return { from: `${month}-01`, to: `${month}-${days}` };
}

export function categoryLink(month, categoryId) {
  return `/transactions?${new URLSearchParams({ ...monthBounds(month), categoryId })}`;
}

export function buildOverview(transactions, accounts, categories, month) {
  const { from, to } = monthBounds(month);
  const accountNames = new Map(accounts.map(({ id, name }) => [id, name]));
  const categoryNames = new Map(categories.map(({ id, name }) => [id, name]));
  const rows = transactions
    .filter((row) => !row.deletedAt && !row.deleted && row.occurredOn >= from && row.occurredOn <= to)
    .sort((a, b) => b.occurredOn.localeCompare(a.occurredOn) || b.id.localeCompare(a.id));
  const expensesByCategory = new Map();
  let incomeMinor = 0n;
  let expenseMinor = 0n;
  for (const row of rows) {
    if (row.kind !== 'income' && row.kind !== 'expense') continue;
    const amount = BigInt(row.amountMinor);
    if (row.kind === 'income') incomeMinor += amount;
    if (row.kind === 'expense') {
      expenseMinor += amount;
      const id = row.categoryId || '';
      expensesByCategory.set(id, (expensesByCategory.get(id) ?? 0n) + amount);
    }
  }
  const categorySpending = Array.from(expensesByCategory, ([id, amountMinor]) => ({
    id,
    amountMinor,
    name: categoryNames.get(id) ?? (id ? 'Archived category' : 'Uncategorized'),
  })).sort((a, b) => {
    if (a.amountMinor === b.amountMinor) return a.name.localeCompare(b.name);
    return a.amountMinor > b.amountMinor ? -1 : 1;
  });
  return { rows, accountNames, categoryNames, categorySpending, incomeMinor, expenseMinor, netMinor: incomeMinor - expenseMinor };
}

export function formatOverviewMoney(amountMinor, currency = 'INR') {
  const formatter = new Intl.NumberFormat(locale, { style: 'currency', currency });
  const fractionDigits = formatter.resolvedOptions().maximumFractionDigits;
  const minor = BigInt(amountMinor);
  const magnitude = minor < 0n ? -minor : minor;
  const divisor = 10n ** BigInt(fractionDigits);
  const whole = magnitude / divisor;
  const signedWhole = minor < 0n ? (whole === 0n ? -0 : -whole) : whole;
  const fraction = String(magnitude % divisor).padStart(fractionDigits, '0');
  return formatter.formatToParts(signedWhole)
    .map(({ type, value }) => type === 'fraction' ? fraction : value)
    .join('');
}

function csvCell(value) {
  if (typeof value !== 'string') return value == null ? '' : String(value);
  let text = value;
  // Neutralize spreadsheet formulas in user-entered descriptions and names.
  if (/^[=+\-@\t\r\n]/.test(text) || /^[=+\-@]/.test(text.trimStart())) text = `'${text}`;
  return `"${text.replaceAll('"', '""')}"`;
}

export function overviewCsv(report, currency) {
  const columns = ['date', 'kind', 'description', 'account', 'destination_account', 'category', 'amount_minor', 'currency'];
  const rows = report.rows.map((row) => [
    row.occurredOn,
    row.kind,
    row.description,
    report.accountNames.get(row.accountId) ?? '',
    report.accountNames.get(row.destinationAccountId) ?? '',
    report.categoryNames.get(row.categoryId) ?? '',
    row.amountMinor,
    currency,
  ]);
  return [columns, ...rows].map((row) => row.map(csvCell).join(',')).join('\r\n') + '\r\n';
}
