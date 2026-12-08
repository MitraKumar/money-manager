import { useRef, useState } from 'react';
import {
  amountInputValue, filterError, formatMinorMoney, listTransactionPage, readTransactionSearch,
  transactionKinds, transactionSearch, validateTransactionEdit,
} from './transactions-model.js';
import './transactions.css';

const kindLabels = { expense: 'Expense', income: 'Income', transfer: 'Transfer' };
const emptyItems = [];

function LedgerLink({ href, navigate, children, ...props }) {
  return (
    <a
      {...props}
      href={href}
      onClick={(event) => {
        if (!navigate || event.defaultPrevented || event.button !== 0 || event.metaKey ||
          event.ctrlKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        navigate(href);
      }}
    >
      {children}
    </a>
  );
}

function accountName(accounts, id) {
  return accounts.find((account) => account.id === id)?.name ?? 'Account unavailable';
}

function transactionAccount(accounts, entry) {
  const source = accountName(accounts, entry.accountId);
  return entry.kind === 'transfer' ? `${source} → ${accountName(accounts, entry.destinationAccountId)}` : source;
}

function transactionDate(value) {
  const date = new Date(`${value}T00:00:00.000Z`);
  return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat('en', {
    day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC',
  }).format(date);
}

function TransactionAmount({ entry, currency }) {
  const amount = entry.kind === 'expense' ? -entry.amountMinor : entry.amountMinor;
  return (
    <span className="tx-money" data-kind={entry.kind}>
      {entry.kind === 'income' ? '+' : ''}{formatMinorMoney(amount, entry.currency || currency)}
    </span>
  );
}

function TransactionFilters({ filters, accounts, categories, navigate }) {
  const [draft, setDraft] = useState(filters);
  const [error, setError] = useState('');
  const changed = (key) => (event) => setDraft((current) => ({ ...current, [key]: event.target.value }));
  const hasCategory = Boolean(filters.categoryId);
  const filtered = Boolean(filters.from || filters.to || filters.accountId || hasCategory);
  const categoryLabel = filters.categoryId === 'uncategorized'
    ? 'Uncategorized expenses'
    : categories.find((category) => category.id === filters.categoryId)?.name ?? 'Unknown category';
  return (
    <form
      className="tx-panel tx-filters"
      aria-label="Transaction filters"
      onSubmit={(event) => {
        event.preventDefault();
        const message = filterError(draft);
        setError(message);
        if (!message) navigate(`/transactions${transactionSearch(draft)}`);
      }}
    >
      <div className="tx-filter-fields">
        <label>From date <input type="date" value={draft.from} onChange={changed('from')} /></label>
        <label>To date <input type="date" value={draft.to} onChange={changed('to')} /></label>
        <label>
          Account
          <select aria-label="Account" value={draft.accountId} onChange={changed('accountId')}>
            <option value="">All accounts</option>
            {draft.accountId && !accounts.some((account) => account.id === draft.accountId) &&
              <option value={draft.accountId}>Unavailable account</option>}
            {accounts.map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}
          </select>
        </label>
        <button type="submit" className="tx-button tx-primary">Apply filters</button>
        {filtered && <LedgerLink href="/transactions" navigate={navigate}>Clear filters</LedgerLink>}
      </div>
      {hasCategory && (
        <div className="tx-filter-category">
          <span>Category: <strong>{categoryLabel}</strong></span>
          <LedgerLink href={`/transactions${transactionSearch({ ...filters, categoryId: '' })}`} navigate={navigate}>
            Remove category filter
          </LedgerLink>
        </div>
      )}
      {error && <p className="tx-error" role="alert">{error}</p>}
    </form>
  );
}

export function Transactions({ search = '', navigate, ledger }) {
  const filters = readTransactionSearch(search);
  const transactions = ledger.transactions;
  const accounts = ledger.accounts ?? emptyItems;
  const categories = ledger.categories ?? emptyItems;
  const currency = ledger.profile.currency;
  const invalid = filterError(filters);
  const page = Array.isArray(transactions) && !invalid ? listTransactionPage(transactions, filters) : null;

  return (
    <section className="tx-screen" aria-labelledby="transactions-heading">
      <header className="tx-heading">
        <div>
          <h1 id="transactions-heading">Transactions</h1>
          <p className="tx-muted">Browse income, expenses, and transfers in your ledger.</p>
        </div>
      </header>
      <TransactionFilters key={transactionSearch(filters)} {...{ filters, accounts, categories, navigate }} />
      {invalid ? <p className="tx-panel tx-error" role="alert">{invalid} Update the filters and try again.</p> :
        ledger.transactionsError ? (
          <div className="tx-panel">
            <p role="alert">Couldn’t load transactions.</p>
            <button type="button" className="tx-button" onClick={() => {
              if (ledger.retryTransactions) void ledger.retryTransactions();
              else window.location.reload();
            }}>Try again</button>
          </div>
        ) : !page ? <p className="tx-panel" role="status">Loading transactions…</p> :
          page.items.length === 0 ? (
            <div className="tx-panel">
              <h2>No transactions found</h2>
              <p className="tx-muted">
                {transactionSearch(filters) ? 'Try a different date range or account.' : 'Add an entry to start your ledger.'}
              </p>
              <LedgerLink navigate={navigate} href={transactionSearch(filters) ? '/transactions' : '/transactions/new'}>
                {transactionSearch(filters) ? 'Clear filters' : 'Add transaction'}
              </LedgerLink>
            </div>
          ) : (
            <div className="tx-panel tx-list-panel">
              <div className="tx-table-container">
                <table className="tx-table" role="table" aria-label="Transactions">
                  <thead role="rowgroup">
                    <tr role="row">
                      <th role="columnheader" scope="col">Date</th>
                      <th role="columnheader" scope="col">Description</th>
                      <th role="columnheader" scope="col">Type</th>
                      <th role="columnheader" scope="col">Account</th>
                      <th role="columnheader" scope="col">Amount</th>
                    </tr>
                  </thead>
                  <tbody role="rowgroup">
                    {page.items.map((entry) => (
                      <tr key={entry.id} role="row">
                        <td role="cell" data-cell="date"><time dateTime={entry.occurredOn}>{transactionDate(entry.occurredOn)}</time></td>
                        <td role="cell" data-cell="description">
                          <LedgerLink navigate={navigate} href={`/transactions/${encodeURIComponent(entry.id)}${transactionSearch(filters, filters.cursor)}`}>
                            {entry.description}
                          </LedgerLink>
                        </td>
                        <td role="cell" data-cell="type"><span className="tx-badge">{kindLabels[entry.kind]}</span></td>
                        <td role="cell" data-cell="account">{transactionAccount(accounts, entry)}</td>
                        <td role="cell" data-cell="amount"><TransactionAmount {...{ entry, currency }} /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <nav className="tx-pagination" aria-label="Transaction pagination">
                <p className="tx-muted" aria-live="polite">Showing {page.start + 1}–{page.end} of {page.total}</p>
                <div className="tx-actions">
                  {page.hasPrevious && (
                    <LedgerLink className="tx-button" navigate={navigate} href={`/transactions${transactionSearch(filters, page.previousCursor)}`}>
                      Previous
                    </LedgerLink>
                  )}
                  {page.nextCursor && (
                    <LedgerLink className="tx-button" navigate={navigate} href={`/transactions${transactionSearch(filters, page.nextCursor)}`}>
                      Next
                    </LedgerLink>
                  )}
                </div>
              </nav>
            </div>
          )}
    </section>
  );
}

function editDraft(entry, currency) {
  return {
    description: entry.description,
    kind: entry.kind,
    amount: amountInputValue(entry.amountMinor, entry.currency || currency),
    occurredOn: entry.occurredOn,
    accountId: entry.accountId,
    destinationAccountId: entry.destinationAccountId || '',
    categoryId: entry.categoryId || '',
  };
}

function EditFields({ draft, setDraft, accounts, categories, busy, currency }) {
  const change = (key) => (event) => {
    const value = event.target.value;
    setDraft((current) => ({
      ...current,
      [key]: value,
      ...(key === 'kind' ? { categoryId: '', destinationAccountId: '' } : {}),
    }));
  };
  return (
    <fieldset className="tx-edit-fields" disabled={busy}>
      <legend className="tx-visually-hidden">Transaction fields</legend>
      <label className="tx-span">Description <input value={draft.description} onChange={change('description')} required /></label>
      <label>
        Type
        <select value={draft.kind} onChange={change('kind')}>
          {transactionKinds.map((kind) => <option key={kind} value={kind}>{kindLabels[kind]}</option>)}
        </select>
      </label>
      <label>Amount ({currency}) <input inputMode="decimal" value={draft.amount} onChange={change('amount')} required /></label>
      <label>Date <input type="date" value={draft.occurredOn} onChange={change('occurredOn')} required /></label>
      <label>
        {draft.kind === 'transfer' ? 'From account' : 'Account'}
        <select value={draft.accountId} onChange={change('accountId')} required>
          <option value="">Choose an account</option>
          {accounts.map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}
        </select>
      </label>
      {draft.kind === 'transfer' ? (
        <label>
          Destination account
          <select value={draft.destinationAccountId} onChange={change('destinationAccountId')} required>
            <option value="">Choose a destination</option>
            {accounts.filter((account) => account.id !== draft.accountId)
              .map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}
          </select>
        </label>
      ) : (
        <label>
          Category
          <select value={draft.categoryId} onChange={change('categoryId')}>
            <option value="">Uncategorized</option>
            {categories.filter((category) => category.kind === draft.kind)
              .map((category) => <option key={category.id} value={category.id}>{category.name}</option>)}
          </select>
        </label>
      )}
    </fieldset>
  );
}

function TransactionDetailPanel({ entry, ledger, navigate, backHref }) {
  const accounts = ledger.accounts ?? emptyItems;
  const categories = ledger.categories ?? emptyItems;
  const currency = entry.currency || ledger.profile.currency;
  const [mode, setMode] = useState('view');
  const [draft, setDraft] = useState(() => editDraft(entry, currency));
  const [revision, setRevision] = useState(entry.revision);
  const [fault, setFault] = useState(null);
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const running = useRef(false);
  const obsolete = mode !== 'view' && revision !== entry.revision;
  const conflict = obsolete || fault?.kind === 'revision_conflict';
  const category = categories.find((item) => item.id === entry.categoryId);

  function enterMode(next) {
    setMode(next);
    setDraft(editDraft(entry, currency));
    setRevision(entry.revision);
    setFault(null);
    setNotice('');
  }

  async function submit(modeToSubmit) {
    if (running.current || conflict) return;
    setFault(null);
    let changes;
    if (modeToSubmit === 'edit') {
      const validated = validateTransactionEdit(draft, accounts, categories, currency);
      if (validated.error) {
        setFault({ kind: 'validation', message: validated.error });
        return;
      }
      changes = validated.entry;
    }
    running.current = true;
    setBusy(true);
    try {
      if (modeToSubmit === 'edit') {
        await ledger.updateTransaction(entry.id, revision, changes);
        setMode('view');
        setNotice('Transaction updated.');
      } else {
        await ledger.deleteTransaction(entry.id, revision);
        navigate(backHref);
      }
    } catch (error) {
      const code = error?.code;
      const failedEdit = 'Couldn’t save changes. Your edits are still here. Try again.';
      const failedDelete = 'Couldn’t confirm the deletion. Try again.';
      setFault({
        kind: code || 'transient',
        message: modeToSubmit === 'edit' ? failedEdit : failedDelete,
      });
    } finally {
      running.current = false;
      setBusy(false);
    }
  }

  return (
    <>
      <header className="tx-heading">
        <div>
          <h1 id="transaction-detail-heading">{mode === 'edit' ? 'Edit transaction' : 'Transaction details'}</h1>
          <p className="tx-muted">{entry.description}</p>
        </div>
      </header>
      {notice && <p className="tx-notice" role="status">{notice}</p>}
      {conflict ? (
        <div className="tx-panel tx-conflict" role="alert">
          <h2>This transaction changed</h2>
          <p>The saved version no longer matches the one you opened. Review it before trying again.</p>
          <button type="button" className="tx-button" disabled={busy} onClick={() => enterMode('view')}>Review saved version</button>
        </div>
      ) : fault && <p role="alert" className="tx-error">{fault.message}</p>}
      {mode === 'edit' ? (
        <form className="tx-panel tx-detail" onSubmit={(event) => { event.preventDefault(); void submit('edit'); }}>
          <EditFields {...{ draft, setDraft, accounts, categories, busy, currency }} />
          <div className="tx-actions">
            <button type="submit" className="tx-button tx-primary" disabled={busy || conflict}>
              {busy ? 'Saving…' : fault && fault.kind !== 'validation' && !conflict ? 'Retry save' : 'Save changes'}
            </button>
            <button type="button" className="tx-button" disabled={busy} onClick={() => enterMode('view')}>Cancel</button>
          </div>
        </form>
      ) : (
        <div className="tx-panel tx-detail">
          <dl className="tx-definition">
            <div><dt>Amount</dt><dd><TransactionAmount {...{ entry, currency }} /></dd></div>
            <div><dt>Type</dt><dd>{kindLabels[entry.kind]}</dd></div>
            <div><dt>Date</dt><dd><time dateTime={entry.occurredOn}>{transactionDate(entry.occurredOn)}</time></dd></div>
            <div><dt>{entry.kind === 'transfer' ? 'From account' : 'Account'}</dt><dd>{accountName(accounts, entry.accountId)}</dd></div>
            {entry.kind === 'transfer' ? <div><dt>Destination account</dt><dd>{accountName(accounts, entry.destinationAccountId)}</dd></div>
              : <div><dt>Category</dt><dd>{category?.name ?? 'Uncategorized'}</dd></div>}
          </dl>
          {mode === 'delete' ? (
            <div className="tx-delete-preview" role="group" aria-labelledby="tx-delete-heading">
              <h2 id="tx-delete-heading">Delete this transaction?</h2>
              <p>
                {entry.description} will be removed from this ledger. Balances and reports will reflect the change.
                {entry.kind === 'transfer' ? ' Both accounts will be updated.' : ''}
              </p>
              <div className="tx-actions">
                <button type="button" className="tx-button" disabled={busy} onClick={() => enterMode('view')}>Keep transaction</button>
                <button type="button" className="tx-button tx-danger" disabled={busy || conflict} onClick={() => void submit('delete')}>
                  {busy ? 'Deleting…' : fault && !conflict ? 'Retry deletion' : 'Confirm delete'}
                </button>
              </div>
            </div>
          ) : (
            <div className="tx-actions">
              <button type="button" className="tx-button tx-primary" onClick={() => enterMode('edit')}>Edit transaction</button>
              <button type="button" className="tx-button tx-danger-outline" onClick={() => enterMode('delete')}>Delete transaction</button>
            </div>
          )}
        </div>
      )}
    </>
  );
}

export function TransactionDetail({ path, search = '', navigate, ledger }) {
  const filters = readTransactionSearch(search);
  const backHref = `/transactions${transactionSearch(filters, filters.cursor)}`;
  let id;
  try { id = decodeURIComponent(path.replace(/\/$/, '').split('/').at(-1)); } catch { id = null; }
  const entry = ledger.transactions?.find((transaction) => transaction.id === id);

  return (
    <section className="tx-screen" aria-labelledby="transaction-detail-heading">
      <LedgerLink className="tx-back" href={backHref} navigate={navigate}>← Back to transactions</LedgerLink>
      {entry ? <TransactionDetailPanel key={entry.id} {...{ entry, ledger, navigate, backHref }} /> : (
        <div className="tx-panel">
          <h1 id="transaction-detail-heading">Transaction details</h1>
          {ledger.transactionsError ? <p role="alert">Couldn’t load transactions. Return to the list to retry.</p>
            : Array.isArray(ledger.transactions) ? <p role="status">This transaction could not be found.</p>
              : <p role="status">Loading transaction…</p>}
        </div>
      )}
    </section>
  );
}
