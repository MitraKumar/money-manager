export function minorUnitDigits(currency) {
  return new Intl.NumberFormat('en', { style: 'currency', currency })
    .resolvedOptions().maximumFractionDigits;
}

export function parseMinorAmount(input, digits) {
  const value = input.trim();
  const match = value.match(/^(?:([0-9]+)(?:\.([0-9]*))?|\.([0-9]+))$/);
  const fraction = match?.[2] ?? match?.[3] ?? '';
  if (!match || value.length > 32 || fraction.length > digits || (digits === 0 && value.includes('.'))) {
    throw new Error(digits ? `Enter an amount with up to ${digits} decimal places.` : 'Enter a whole amount.');
  }

  const whole = match[1] ?? '0';
  const minor = BigInt(whole + fraction.padEnd(digits, '0'));
  if (minor < 1n || minor > BigInt(Number.MAX_SAFE_INTEGER)) {
    throw new Error('Enter a positive amount within the supported range.');
  }
  return Number(minor);
}

export function localTransactionDate(timezone, date = new Date()) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: timezone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(date);
  const get = (key) => parts.find(({ type }) => type === key).value;
  return `${get('year').padStart(4, '0')}-${get('month')}-${get('day')}`;
}

export function validateTransactionDraft(fields, { accounts, categories, currency }) {
  const errors = {};
  const source = accounts.find(({ id }) => id === fields.accountId);
  const destination = accounts.find(({ id }) => id === fields.destinationAccountId);
  let amountMinor;

  if (!['expense', 'income', 'transfer'].includes(fields.kind)) errors.kind = 'Choose a transaction type.';
  if (!source) errors.accountId = 'Choose an account.';
  if (fields.kind === 'transfer') {
    if (!destination) errors.destinationAccountId = 'Choose a destination account.';
    else if (destination.id === source?.id) errors.destinationAccountId = 'Choose a different account for the destination.';
  } else if (
    fields.categoryId && !categories.some(({ id, kind }) => id === fields.categoryId && kind === fields.kind)
  ) {
    errors.categoryId = 'Choose a category for this type of entry.';
  }

  try {
    amountMinor = parseMinorAmount(fields.amount, minorUnitDigits(currency));
  } catch (error) {
    errors.amount = error.message;
  }

  const occurredOn = fields.occurredOn;
  const date = /^\d{4}-\d{2}-\d{2}$/.test(occurredOn) && new Date(`${occurredOn}T00:00:00Z`);
  if (!date || Number.isNaN(date.valueOf()) || date.toISOString().slice(0, 10) !== occurredOn || occurredOn.startsWith('0000-')) {
    errors.occurredOn = 'Choose a valid date.';
  } else if ([source, fields.kind === 'transfer' ? destination : null]
    .some((account) => account?.openingDate && occurredOn < account.openingDate)) {
    errors.occurredOn = 'Choose a date on or after the opening date of each account.';
  }

  const description = fields.description.trim();
  if (!description) errors.description = 'Enter a description.';

  if (Object.keys(errors).length) return { errors, entry: null };

  const entry = { kind: fields.kind, accountId: source.id, amountMinor, occurredOn, description };
  if (fields.kind === 'transfer') entry.destinationAccountId = destination.id;
  else if (fields.categoryId) entry.categoryId = fields.categoryId;
  return { errors, entry };
}

export function identifyTransaction(entry, requestIds, newId = () => globalThis.crypto.randomUUID()) {
  const key = JSON.stringify([
    entry.kind, entry.accountId, entry.destinationAccountId ?? null,
    entry.categoryId ?? null, entry.amountMinor, entry.occurredOn, entry.description,
  ]);
  if (!requestIds.has(key)) requestIds.set(key, newId());
  return { id: requestIds.get(key), ...entry };
}
