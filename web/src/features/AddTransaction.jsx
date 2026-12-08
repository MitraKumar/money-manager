import { useId, useRef, useState } from 'react';
import {
  identifyTransaction, localTransactionDate, minorUnitDigits, validateTransactionDraft,
} from './add-transaction-model.js';
import './add-transaction.css';

const kinds = [['expense', 'Expense'], ['income', 'Income'], ['transfer', 'Transfer']];

function emptyDraft(timezone) {
  return {
    kind: 'expense',
    accountId: '',
    destinationAccountId: '',
    categoryId: '',
    amount: '',
    occurredOn: localTransactionDate(timezone),
    description: '',
  };
}

export function AddTransaction({ navigate, ledger }) {
  const { profile: { currency, timezone }, accounts, categories, createTransaction } = ledger;
  const uid = useId();
  const requestIds = useRef(new Map());
  const requestActive = useRef(false);
  const [fields, setFields] = useState(() => emptyDraft(timezone));
  const [errors, setErrors] = useState({});
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState('');
  const [saved, setSaved] = useState(false);
  const isTransfer = fields.kind === 'transfer';
  const availableCategories = categories.filter(({ kind }) => kind === fields.kind);
  const destinationAccounts = accounts.filter(({ id }) => id !== fields.accountId);
  const amountDigits = minorUnitDigits(currency);

  function change(name, value) {
    setFields((current) => {
      const next = { ...current, [name]: value };
      if (name === 'kind') {
        next.categoryId = '';
        next.destinationAccountId = '';
      }
      if (name === 'accountId' && value === current.destinationAccountId) next.destinationAccountId = '';
      return next;
    });
    setErrors((current) => {
      const next = { ...current };
      delete next[name];
      if (name === 'kind' || name === 'accountId') delete next.destinationAccountId;
      if (name === 'kind') delete next.categoryId;
      return next;
    });
  }

  function control(name) {
    return {
      id: `${uid}-${name}`,
      name,
      value: fields[name],
      onChange: (event) => change(name, event.target.value),
      'aria-invalid': errors[name] ? true : undefined,
      'aria-describedby': errors[name] ? `${uid}-${name}-error` : undefined,
    };
  }

  function fieldError(name) {
    return errors[name] ? <small className="add-txn__error" id={`${uid}-${name}-error`}>{errors[name]}</small> : null;
  }

  async function submit(event) {
    event.preventDefault();
    if (requestActive.current || saved) return;
    setSaveError('');
    const result = validateTransactionDraft(fields, { accounts, categories, currency });
    setErrors(result.errors);
    if (!result.entry) {
      const firstError = Object.keys(result.errors)[0];
      event.currentTarget.elements.namedItem(firstError)?.focus?.();
      return;
    }

    requestActive.current = true;
    setSaving(true);
    try {
      const payload = identifyTransaction(result.entry, requestIds.current);
      await createTransaction(payload);
      setSaved(true);
    } catch (error) {
      setSaveError(
        ['conflict', 'id_conflict', 'transaction_id_conflict'].includes(error?.code)
          ? 'This save conflicts with an earlier request. Check Transactions before trying again.'
          : 'Could not confirm the save. Your entries are still here. Retry without changing them to avoid a duplicate.',
      );
    } finally {
      requestActive.current = false;
      setSaving(false);
    }
  }

  function addAnother() {
    requestIds.current.clear();
    setFields(emptyDraft(timezone));
    setSaved(false);
  }

  return (
    <section className="add-txn" aria-labelledby={`${uid}-title`}>
      <header className="add-txn__header">
        <h1 id={`${uid}-title`}>Add transaction</h1>
        <p>Record an expense, income, or transfer.</p>
      </header>
      {saved ? (
        <div className="add-txn__card">
          <p className="add-txn__success" role="status">Transaction saved.</p>
          <div className="add-txn__actions">
            <button type="button" className="add-txn__primary" onClick={() => navigate('/transactions')}>View transactions</button>
            <button type="button" className="add-txn__secondary" onClick={addAnother}>Add another</button>
          </div>
        </div>
      ) : (
        <form className="add-txn__card" onSubmit={submit} noValidate aria-busy={saving}>
          {accounts.length === 0 && (
            <p className="add-txn__notice">
              Create an account before adding a transaction.{' '}
              <button className="add-txn__link" type="button" onClick={() => navigate('/accounts')}>Go to Accounts</button>
            </p>
          )}
          <fieldset className="add-txn__fields" disabled={saving}>
            <fieldset className="add-txn__kind">
              <legend>Type</legend>
              <div className="add-txn__choices">
                {kinds.map(([value, label]) => (
                  <label key={value}>
                    <input name="kind" type="radio" value={value} checked={fields.kind === value} onChange={() => change('kind', value)} />
                    <span>{label}</span>
                  </label>
                ))}
              </div>
            </fieldset>
            <div className="add-txn__grid">
              <div className="add-txn__field">
                <label htmlFor={`${uid}-amount`}>Amount ({currency})</label>
                <input
                  {...control('amount')}
                  inputMode={amountDigits ? 'decimal' : 'numeric'}
                  maxLength={32}
                  placeholder={amountDigits ? `0.${'0'.repeat(amountDigits)}` : '0'}
                  required
                />
                {fieldError('amount')}
              </div>
              <div className="add-txn__field">
                <label htmlFor={`${uid}-occurredOn`}>Date</label>
                <input {...control('occurredOn')} type="date" required />
                {fieldError('occurredOn')}
              </div>
              <div className="add-txn__field">
                <label htmlFor={`${uid}-accountId`}>{isTransfer ? 'From account' : 'Account'}</label>
                <select {...control('accountId')} required>
                  <option value="">Select an account</option>
                  {accounts.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
                </select>
                {fieldError('accountId')}
              </div>
              {isTransfer ? (
                <div className="add-txn__field">
                  <label htmlFor={`${uid}-destinationAccountId`}>To account</label>
                  <select {...control('destinationAccountId')} required>
                    <option value="">Select an account</option>
                    {destinationAccounts.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
                  </select>
                  {fieldError('destinationAccountId')}
                </div>
              ) : (
                <div className="add-txn__field">
                  <label htmlFor={`${uid}-categoryId`}>Category <span>(optional)</span></label>
                  <select {...control('categoryId')}>
                    <option value="">No category</option>
                    {availableCategories.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
                  </select>
                  {fieldError('categoryId')}
                </div>
              )}
              <div className="add-txn__field add-txn__field--wide">
                <label htmlFor={`${uid}-description`}>Description</label>
                <input {...control('description')} placeholder="e.g. Groceries" required />
                {fieldError('description')}
              </div>
            </div>
          </fieldset>
          {saveError && <p className="add-txn__notice add-txn__error" role="alert">{saveError}</p>}
          <div className="add-txn__actions">
            <button className="add-txn__primary" type="submit" disabled={saving || accounts.length === 0}>
              {saving ? 'Saving…' : saveError ? 'Retry save' : 'Save transaction'}
            </button>
            <button className="add-txn__secondary" type="button" disabled={saving} onClick={() => navigate('/transactions')}>Cancel</button>
          </div>
        </form>
      )}
    </section>
  );
}
