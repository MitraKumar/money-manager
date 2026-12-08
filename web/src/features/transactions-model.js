const filterKeys = ['from', 'to', 'accountId', 'categoryId'];
export const TRANSACTION_PAGE_SIZE = 10;
export const transactionKinds = ['expense', 'income', 'transfer'];

export function readTransactionSearch(search) {
  const params = new URLSearchParams(search);
  return {
    ...Object.fromEntries(filterKeys.map((key) => [key, params.get(key) || ''])),
    cursor: params.get('cursor') || '',
  };
}

export function transactionSearch(filters, cursor = '') {
  const params = new URLSearchParams();
  for (const key of filterKeys) {
    if (filters[key]) params.set(key, filters[key]);
  }
  if (cursor) params.set('cursor', cursor);
  return params.size ? `?${params}` : '';
}

export function validDate(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const date = new Date(`${value}T00:00:00.000Z`);
  return !Number.isNaN(date.getTime()) && date.toISOString().slice(0, 10) === value;
}

export function filterError(filters) {
  if ((filters.from && !validDate(filters.from)) || (filters.to && !validDate(filters.to))) {
    return 'Enter valid start and end dates.';
  }
  if (filters.from && filters.to && filters.from > filters.to) {
    return 'The start date must be on or before the end date.';
  }
  return '';
}

function compareDescending(a, b) {
  if (a.occurredOn !== b.occurredOn) return a.occurredOn > b.occurredOn ? -1 : 1;
  if (a.id !== b.id) return a.id > b.id ? -1 : 1;
  return 0;
}

function cursorFor(transaction, filterKey) {
  return JSON.stringify([filterKey, transaction.occurredOn, transaction.id]);
}

export function listTransactionPage(transactions, filters, limit = TRANSACTION_PAGE_SIZE) {
  const matching = transactions.filter((entry) =>
    (!filters.from || entry.occurredOn >= filters.from) &&
    (!filters.to || entry.occurredOn <= filters.to) &&
    (!filters.accountId || entry.accountId === filters.accountId || entry.destinationAccountId === filters.accountId) &&
    (!filters.categoryId || (filters.categoryId === 'uncategorized'
      ? entry.kind === 'expense' && !entry.categoryId
      : entry.categoryId === filters.categoryId)),
  ).sort(compareDescending);
  const filterKey = transactionSearch(filters);
  let start = 0;
  if (filters.cursor) {
    try {
      const [cursorFilter, occurredOn, id] = JSON.parse(filters.cursor);
      if (cursorFilter === filterKey && validDate(occurredOn) && typeof id === 'string') {
        const index = matching.findIndex((entry) => compareDescending(entry, { occurredOn, id }) > 0);
        start = index === -1 ? Math.max(matching.length - limit, 0) : index;
      }
    } catch {
      // Invalid or obsolete fixture cursors fall back to the first page.
    }
  }
  const end = Math.min(start + limit, matching.length);
  const previousStart = Math.max(start - limit, 0);
  return {
    items: matching.slice(start, end),
    total: matching.length,
    start,
    end,
    hasPrevious: start > 0,
    previousCursor: previousStart ? cursorFor(matching[previousStart - 1], filterKey) : '',
    nextCursor: end < matching.length ? cursorFor(matching[end - 1], filterKey) : '',
  };
}

export function currencyDigits(currency) {
  return new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits;
}

export function amountInputValue(minor, currency) {
  const digits = currencyDigits(currency);
  const value = BigInt(minor);
  const absolute = (value < 0n ? -value : value).toString().padStart(digits + 1, '0');
  const prefix = value < 0n ? '-' : '';
  return digits ? `${prefix}${absolute.slice(0, -digits)}.${absolute.slice(-digits)}` : `${prefix}${absolute}`;
}

export function parseMinorAmount(text, currency) {
  const digits = currencyDigits(currency);
  const match = /^(\d+)(?:\.(\d+))?$/.exec(String(text).trim());
  if (!match || (match[2]?.length ?? 0) > digits) return null;
  const value = BigInt(match[1] + (match[2] || '').padEnd(digits, '0'));
  return value > 0n && value <= BigInt(Number.MAX_SAFE_INTEGER) ? Number(value) : null;
}

export function formatMinorMoney(minor, currency) {
  const [whole, fraction] = amountInputValue(Math.abs(minor), currency).split('.');
  const integer = BigInt(whole);
  const signed = minor < 0 ? (integer === 0n ? -0 : -integer) : integer;
  return new Intl.NumberFormat(currency === 'INR' ? 'en-IN' : 'en', { style: 'currency', currency })
    .formatToParts(signed)
    .map((part) => part.type === 'fraction' ? fraction : part.value)
    .join('');
}

export function validateTransactionEdit(draft, accounts, categories, currency) {
  const description = draft.description.trim();
  const amountMinor = parseMinorAmount(draft.amount, currency);
  const account = accounts.find((item) => item.id === draft.accountId);
  const destination = accounts.find((item) => item.id === draft.destinationAccountId);
  const category = categories.find((item) => item.id === draft.categoryId && item.kind === draft.kind);
  if (!description) return { error: 'Enter a description.' };
  if (amountMinor === null) return { error: 'Enter a positive amount in the ledger currency.' };
  if (!validDate(draft.occurredOn)) return { error: 'Enter a valid transaction date.' };
  if (!transactionKinds.includes(draft.kind)) return { error: 'Choose a transaction type.' };
  if (!account) return { error: 'Choose an account.' };
  if (account.openingDate && draft.occurredOn < account.openingDate) {
    return { error: 'The transaction cannot be dated before the account opened.' };
  }
  if (draft.kind === 'transfer') {
    if (!destination || destination.id === account.id) return { error: 'Choose a different destination account.' };
    if (destination.openingDate && draft.occurredOn < destination.openingDate) {
      return { error: 'The transfer cannot be dated before the destination account opened.' };
    }
  } else if (draft.categoryId && !category) {
    return { error: 'Choose a category that matches the transaction type.' };
  }
  return {
    entry: {
      description,
      kind: draft.kind,
      amountMinor,
      occurredOn: draft.occurredOn,
      accountId: account.id,
      ...(draft.kind === 'transfer' ? { destinationAccountId: destination.id } : {}),
      ...(draft.kind !== 'transfer' && category ? { categoryId: category.id } : {}),
    },
  };
}
