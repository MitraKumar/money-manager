const accountKinds = [
  ['cash', 'Cash'],
  ['bank', 'Bank'],
  ['savings', 'Savings'],
  ['investment', 'Investment'],
  ['property', 'Property'],
  ['insurance', 'Insurance'],
  ['loan', 'Loan'],
  ['overdraft', 'Overdraft'],
  ['credit_card', 'Credit card'],
  ['debit_card', 'Debit card'],
];

export { accountKinds };

export function accountKindLabel(kind) {
  return accountKinds.find(([value]) => value === kind)?.[1] ?? 'Account';
}

function currencyFormatter(currency) {
  return new Intl.NumberFormat(currency === 'INR' ? 'en-IN' : 'en', {
    style: 'currency',
    currency,
  });
}

export function minorUnitDigits(currency) {
  return currencyFormatter(currency).resolvedOptions().maximumFractionDigits;
}

export function parseOpeningBalance(value, currency) {
  const digits = minorUnitDigits(currency);
  const match = /^(-?)(\d+)(?:\.(\d+))?$/.exec(value.trim());
  if (!match || (match[3]?.length ?? 0) > digits) {
    throw new Error(digits ? `Enter a number with up to ${digits} decimal places.` : 'Enter a whole number.');
  }
  const [, sign, whole, fraction = ''] = match;
  const absolute = BigInt(whole + fraction.padEnd(digits, '0'));
  if (absolute > BigInt(Number.MAX_SAFE_INTEGER)) {
    throw new Error('Enter a smaller opening balance.');
  }
  return Number(sign === '-' ? -absolute : absolute);
}

export function formatAccountAmount(amountMinor, currency, showSign = false) {
  const formatter = currencyFormatter(currency);
  const digits = formatter.resolvedOptions().maximumFractionDigits;
  const amount = BigInt(amountMinor);
  const sign = amount < 0n ? '-' : '';
  const absolute = (amount < 0n ? -amount : amount).toString().padStart(digits + 1, '0');
  const decimal = digits ? `${absolute.slice(0, -digits)}.${absolute.slice(-digits)}` : absolute;
  const rendered = formatter.format(`${sign}${decimal}`);
  return showSign && amount > 0n ? `+${rendered}` : rendered;
}

export function accountDate(timezone = 'UTC', now = new Date()) {
  const parts = new Intl.DateTimeFormat('en', {
    timeZone: timezone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    calendar: 'iso8601',
    numberingSystem: 'latn',
  }).formatToParts(now);
  const values = Object.fromEntries(parts.map(({ type, value }) => [type, value]));
  return `${values.year}-${values.month}-${values.day}`;
}

export function accountActivity(transactions, accountId) {
  return transactions
    .filter((transaction) => transaction.accountId === accountId || (
      transaction.kind === 'transfer' && transaction.destinationAccountId === accountId
    ))
    .map((transaction) => ({
      ...transaction,
      signedAmountMinor: transaction.kind === 'income' || (
        transaction.kind === 'transfer' && transaction.destinationAccountId === accountId
      ) ? transaction.amountMinor : -transaction.amountMinor,
    }))
    .sort((left, right) =>
      right.occurredOn.localeCompare(left.occurredOn) || right.id.localeCompare(left.id));
}
