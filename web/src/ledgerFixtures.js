// Ephemeral sample ledger for previewing the approved web screens.
// No storage, credentials, or backend writes: live integration belongs to issue #8.
const id = (prefix, number) => `${prefix}0000000-0000-4000-8000-${String(number).padStart(12, '0')}`;
const profile = { name: 'Sample ledger', email: 'demo@example.com', currency: 'INR', timezone: 'Asia/Kolkata' };
const accountKinds = new Set(['cash', 'bank', 'savings', 'investment', 'property', 'insurance', 'loan', 'overdraft', 'credit_card', 'debit_card']);
const a = (number) => id('a', number);
const c = (number) => id('c', number);

export function accountingDate(timezone, now = new Date()) {
  const fields = Object.fromEntries(new Intl.DateTimeFormat('en-CA', {
    timeZone: timezone, year: 'numeric', month: '2-digit', day: '2-digit',
  }).formatToParts(now).map(({ type, value }) => [type, value]));
  return `${fields.year}-${fields.month}-${fields.day}`;
}

export function createFixtureLedger(now = new Date()) {
  const date = accountingDate(profile.timezone, now);
  const month = date.slice(0, 7);
  const day = Number(date.slice(-2));
  const account = (n, name, kind, openingBalanceMinor) => ({
    id: a(n), name, kind, type: kind, openingBalanceMinor, openingDate: `${month}-01`, currency: profile.currency,
  });
  const category = (n, name, kind = 'expense') => ({ id: c(n), name, kind });
  const transaction = (n, dayOffset, entry) => ({
    id: id('e', n), occurredOn: `${month}-${String(Math.max(1, day - dayOffset)).padStart(2, '0')}`,
    currency: profile.currency, revision: 1, ...entry,
  });
  return {
    profile: { ...profile },
    accounts: [account(1, 'Everyday bank', 'bank', 3_480_000), account(2, 'Cash wallet', 'cash', 240_000), account(3, 'Rainy day savings', 'savings', 1_125_000)],
    categories: [category(1, 'Groceries'), category(2, 'Transport'), category(3, 'Eating out'), category(4, 'Bills'), category(5, 'Salary', 'income'), category(6, 'Other income', 'income')],
    transactions: [
      transaction(1, 0, { kind: 'expense', accountId: a(1), categoryId: c(1), amountMinor: 24_000, description: 'Neighbourhood groceries' }),
      transaction(2, 1, { kind: 'expense', accountId: a(2), categoryId: c(2), amountMinor: 5_500, description: 'Metro fare' }),
      transaction(3, 2, { kind: 'transfer', accountId: a(1), destinationAccountId: a(3), amountMinor: 175_000, description: 'Move money to savings' }),
      transaction(4, 3, { kind: 'expense', accountId: a(1), categoryId: c(4), amountMinor: 98_900, description: 'Internet bill' }),
      transaction(5, 4, { kind: 'income', accountId: a(1), categoryId: c(5), amountMinor: 6_750_000, description: 'Monthly salary' }),
      ...Array.from({ length: 12 }, (_, n) => transaction(n + 6, n + 1, {
        kind: 'expense', accountId: n % 2 ? a(1) : a(2), categoryId: n % 2 ? c(2) : c(3),
        amountMinor: (n + 1) * 750, description: n % 2 ? 'Local transport' : 'Lunch',
      })),
    ],
    // Keep receipts for confirmed creates even when the transaction is edited or deleted.
    createReceipts: new Map(),
  };
}

function fail(code, message) {
  throw Object.assign(new Error(message), { code });
}

function isDate(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value ?? '')) return false;
  const parsed = new Date(`${value}T00:00:00Z`);
  return Number.isFinite(parsed.valueOf()) && parsed.toISOString().slice(0, 10) === value;
}

const createKey = (entry) => JSON.stringify([
  entry.kind, entry.accountId, entry.destinationAccountId ?? null, entry.categoryId ?? null,
  entry.amountMinor, entry.occurredOn, entry.description,
]);

function normalizedEntry(state, value) {
  const description = String(value.description ?? '').trim();
  const { kind, accountId, destinationAccountId, categoryId, amountMinor, occurredOn } = value;
  const source = state.accounts.find(({ id }) => id === accountId);
  const destination = state.accounts.find(({ id }) => id === destinationAccountId);
  if (!['expense', 'income', 'transfer'].includes(kind) || !description || !Number.isSafeInteger(amountMinor) || amountMinor <= 0 || !isDate(occurredOn)) {
    fail('invalid_entry', 'Review the transaction date, amount, type, and description.');
  }
  if (!source || occurredOn < source.openingDate) fail('invalid_account', 'Choose a source account that was open on the transaction date.');
  if (kind === 'transfer') {
    if (!destination || destination.id === source.id || occurredOn < destination.openingDate) {
      fail('invalid_transfer', 'Choose a different destination account that was open on the transfer date.');
    }
  } else if (categoryId && !state.categories.some(({ id, kind: type }) => id === categoryId && type === kind)) {
    fail('invalid_category', 'Choose a category that matches the transaction type.');
  }
  return {
    kind, accountId, amountMinor, occurredOn, description,
    ...(kind === 'transfer' ? { destinationAccountId } : categoryId ? { categoryId } : {}),
  };
}

export function balancesAsOf(state, date = accountingDate(state.profile.timezone)) {
  return state.accounts.map((account) => {
    let balanceMinor = account.openingDate <= date ? account.openingBalanceMinor : 0;
    for (const item of state.transactions) {
      if (item.occurredOn > date) continue;
      if (item.accountId === account.id) balanceMinor += item.kind === 'income' ? item.amountMinor : -item.amountMinor;
      if (item.kind === 'transfer' && item.destinationAccountId === account.id) balanceMinor += item.amountMinor;
    }
    return { ...account, balanceMinor, balanceAsOf: date };
  });
}

export function applyFixtureAction(state, action, makeID = () => globalThis.crypto.randomUUID()) {
  const { op, entry, transactionId, expectedRevision } = action;
  switch (op) {
    case 'createTransaction': {
      if (typeof entry.id !== 'string' || !/^[\da-f]{8}-[\da-f]{4}-[\da-f]{4}-[\da-f]{4}-[\da-f]{12}$/i.test(entry.id)) {
        fail('invalid_entry', 'A transaction UUID is required.');
      }
      const fields = normalizedEntry(state, entry);
      const prior = state.createReceipts.get(entry.id);
      if (prior) {
        if (createKey(prior) !== createKey(fields)) fail('id_conflict', 'This entry ID was already used. Review the transaction and try again.');
        return { state, result: prior };
      }
      if (state.transactions.some(({ id }) => id === entry.id)) fail('id_conflict', 'This entry ID already exists.');
      const transaction = { ...fields, id: entry.id, currency: state.profile.currency, revision: 1 };
      const createReceipts = new Map(state.createReceipts);
      createReceipts.set(transaction.id, transaction);
      return { state: { ...state, createReceipts, transactions: [transaction, ...state.transactions] }, result: transaction };
    }
    case 'updateTransaction':
    case 'deleteTransaction': {
      const current = state.transactions.find(({ id }) => id === transactionId);
      if (!current || current.revision !== expectedRevision) fail('revision_conflict', 'The entry changed. Reload its current version before retrying.');
      if (op === 'deleteTransaction') {
        return { state: { ...state, transactions: state.transactions.filter(({ id }) => id !== transactionId) }, result: { id: transactionId } };
      }
      const transaction = { ...normalizedEntry(state, entry), id: current.id, currency: current.currency, revision: current.revision + 1 };
      return { state: { ...state, transactions: state.transactions.map((item) => item.id === current.id ? transaction : item) }, result: transaction };
    }
    case 'createAccount': {
      const name = String(entry.name ?? '').trim();
      const kind = entry.kind ?? entry.type;
      if (!name || !accountKinds.has(kind) || !Number.isSafeInteger(entry.openingBalanceMinor) || !isDate(entry.openingDate)) fail('invalid_account', 'Review the account details.');
      const result = { id: makeID(), name, kind, type: kind, openingBalanceMinor: entry.openingBalanceMinor, openingDate: entry.openingDate, currency: state.profile.currency };
      return { state: { ...state, accounts: [...state.accounts, result] }, result };
    }
    case 'updateProfile': {
      try { accountingDate(entry.timezone); } catch { fail('invalid_timezone', 'Choose a valid time zone.'); }
      const result = { ...state.profile, timezone: entry.timezone };
      return { state: { ...state, profile: result }, result };
    }
    case 'createCategory': {
      const name = String(entry.name ?? '').trim();
      if (!name || !['income', 'expense'].includes(entry.kind)) fail('invalid_category', 'Enter a category name and type.');
      if (state.categories.some((item) => item.kind === entry.kind && item.name.toLowerCase() === name.toLowerCase())) fail('duplicate_category', 'A category with that name already exists.');
      const result = { id: makeID(), name, kind: entry.kind };
      return { state: { ...state, categories: [...state.categories, result] }, result };
    }
    default:
      fail('unsupported_fixture_action', 'This action is not available in the sample ledger.');
  }
}
