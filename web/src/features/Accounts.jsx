import { useState } from 'react';
import { accountActivity, accountDate, accountKindLabel, accountKinds, formatAccountAmount, minorUnitDigits, parseOpeningBalance } from './accounts-model.js';
import './accounts.css';

function LedgerLink({ href, navigate, children, ...props }) {
  return (
    <a {...props} href={href} onClick={(event) => {
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      event.preventDefault();
      navigate(href);
    }}>
      {children}
    </a>
  );
}

function feedback(error, fallback) {
  return error instanceof Error && error.message ? error.message : fallback;
}

function displayDate(date) {
  return new Intl.DateTimeFormat('en-GB', { dateStyle: 'medium', timeZone: 'UTC' }).format(new Date(`${date}T00:00:00Z`));
}

function AccountForm({ ledger, onClose }) {
  const { currency, timezone } = ledger.profile;
  const [name, setName] = useState('');
  const [kind, setKind] = useState('bank');
  const [openingBalance, setOpeningBalance] = useState('0');
  const [openingDate, setOpeningDate] = useState(() => accountDate(timezone));
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');

  async function submit(event) {
    event.preventDefault();
    if (pending) return;
    setError('');
    const accountName = name.trim();
    if (!accountName) {
      setError('Enter an account name.');
      return;
    }
    let openingBalanceMinor;
    try {
      openingBalanceMinor = parseOpeningBalance(openingBalance, currency);
    } catch (failure) {
      setError(feedback(failure, 'Enter a valid opening balance.'));
      return;
    }
    setPending(true);
    try {
      await ledger.createAccount({ name: accountName, kind, openingBalanceMinor, openingDate });
      onClose(`Added ${accountName}.`);
    } catch (failure) {
      setError(feedback(failure, 'Could not create the account. Try again.'));
    } finally {
      setPending(false);
    }
  }

  return (
    <section className="mm-account-panel" aria-labelledby="mm-new-account-heading">
      <h2 id="mm-new-account-heading">New account</h2>
      <p className="mm-account-muted">Use the balance as of the opening date. It won’t count as income.</p>
      <form className="mm-account-form" onSubmit={submit}>
        <label>
          Name
          <input value={name} onChange={(event) => setName(event.target.value)} placeholder="e.g. Everyday checking" maxLength={100} required />
        </label>
        <label>
          Account type
          <select value={kind} onChange={(event) => setKind(event.target.value)}>
            {accountKinds.map(([id, label]) => <option key={id} value={id}>{label}</option>)}
          </select>
        </label>
        <label>
          Opening balance ({currency})
          <input value={openingBalance} onChange={(event) => setOpeningBalance(event.target.value)} inputMode={minorUnitDigits(currency) ? 'decimal' : 'numeric'} required />
        </label>
        <label>
          Opening date
          <input value={openingDate} onChange={(event) => setOpeningDate(event.target.value)} type="date" required />
        </label>
        {error && <p className="mm-account-error" role="alert">{error}</p>}
        <div className="mm-account-actions">
          <button type="submit" className="mm-account-primary" disabled={pending}>{pending ? 'Creating…' : 'Create account'}</button>
          <button type="button" className="mm-account-secondary" disabled={pending} onClick={() => onClose()}>Cancel</button>
        </div>
      </form>
    </section>
  );
}

function AccountDetail({ account, ledger, navigate }) {
  const currency = account.currency ?? ledger.profile.currency;
  const accountFilter = new URLSearchParams({ accountId: account.id });
  const activity = accountActivity(ledger.transactions, account.id);
  return (
    <div className="mm-account-page">
      <LedgerLink href="/accounts" navigate={navigate} className="mm-account-link">Back to accounts</LedgerLink>
      <header className="mm-account-heading">
        <div>
          <h1>{account.name}</h1>
          <p className="mm-account-muted">{accountKindLabel(account.kind ?? account.type)} · {currency}</p>
        </div>
      </header>
      <section className="mm-account-panel" aria-label="Account balance and opening details">
        <dl className="mm-account-metrics">
          <div><dt>Current balance</dt><dd>{formatAccountAmount(account.balanceMinor, currency)}</dd></div>
          <div><dt>Opening balance</dt><dd>{formatAccountAmount(account.openingBalanceMinor, currency)}</dd></div>
          <div><dt>Opened on</dt><dd><time dateTime={account.openingDate}>{displayDate(account.openingDate)}</time></dd></div>
        </dl>
      </section>
      <section className="mm-account-panel" aria-labelledby="mm-account-activity-heading">
        <div className="mm-account-section-heading">
          <h2 id="mm-account-activity-heading">Activity</h2>
          {activity.length > 0 && <LedgerLink href={`/transactions?${accountFilter}`} navigate={navigate} className="mm-account-link">View all transactions</LedgerLink>}
        </div>
        {activity.length > 0 ? (
          <ul className="mm-account-list" aria-label="Recent account activity">
            {activity.slice(0, 8).map((entry) => (
              <li key={entry.id}>
                <LedgerLink href={`/transactions/${encodeURIComponent(entry.id)}?${accountFilter}`} navigate={navigate} className="mm-account-row">
                  <span className="mm-account-row-label"><strong>{entry.description}</strong><small><time dateTime={entry.occurredOn}>{displayDate(entry.occurredOn)}</time></small></span>
                  <span className={entry.signedAmountMinor > 0 ? 'mm-account-inflow' : ''}>{formatAccountAmount(entry.signedAmountMinor, currency, true)}</span>
                </LedgerLink>
              </li>
            ))}
          </ul>
        ) : <p className="mm-account-muted">No transactions for this account yet.</p>}
      </section>
    </div>
  );
}

export function Accounts({ path, search, navigate, ledger }) {
  const [showForm, setShowForm] = useState(() => new URLSearchParams(search).get('setup') === '1');
  const [status, setStatus] = useState('');
  if (path.startsWith('/accounts/')) {
    const id = path.slice('/accounts/'.length);
    const selected = ledger.accounts.find((account) => encodeURIComponent(account.id) === id || account.id === id);
    if (selected) return <AccountDetail key={selected.id} account={selected} navigate={navigate} ledger={ledger} />;
    return (
      <div className="mm-account-page">
        <h1>Account not found</h1>
        <p className="mm-account-muted">This account is not available in the current ledger.</p>
        <LedgerLink href="/accounts" navigate={navigate} className="mm-account-link">Back to accounts</LedgerLink>
      </div>
    );
  }
  return (
    <div className="mm-account-page">
      <header className="mm-account-heading">
        <div>
          <h1>Accounts</h1>
          <p className="mm-account-muted">Check your balances and account activity.</p>
        </div>
        {!showForm && <button className="mm-account-primary" type="button" onClick={() => { setStatus(''); setShowForm(true); }}>Add account</button>}
      </header>
      {showForm && <AccountForm ledger={ledger} onClose={(message) => { setShowForm(false); if (message) setStatus(message); }} />}
      <div className="mm-account-status" role="status">{status}</div>
      <section className="mm-account-panel" aria-labelledby="mm-all-accounts-heading">
        <h2 id="mm-all-accounts-heading">All accounts</h2>
        {ledger.accounts.length > 0 ? (
          <ul className="mm-account-list">
            {ledger.accounts.map((account) => (
              <li key={account.id}>
                <LedgerLink href={`/accounts/${encodeURIComponent(account.id)}`} navigate={navigate} className="mm-account-row">
                  <span className="mm-account-row-label"><strong>{account.name}</strong><small>{accountKindLabel(account.kind ?? account.type)}</small></span>
                  <strong>{formatAccountAmount(account.balanceMinor, account.currency ?? ledger.profile.currency)}</strong>
                </LedgerLink>
              </li>
            ))}
          </ul>
        ) : <p className="mm-account-muted">No accounts yet. Add a cash, bank, or other account to get started.</p>}
      </section>
    </div>
  );
}

function TimezoneForm({ ledger }) {
  const current = ledger.profile.timezone;
  const [timezone, setTimezone] = useState(current);
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const zones = [...new Set([current, 'UTC', ...Intl.supportedValuesOf('timeZone')])];

  async function submit(event) {
    event.preventDefault();
    setMessage('');
    setError('');
    setPending(true);
    try {
      await ledger.updateProfile({ timezone });
      setMessage('Time zone updated.');
    } catch (failure) {
      setError(feedback(failure, 'Could not update the time zone. Try again.'));
    } finally {
      setPending(false);
    }
  }

  return (
    <form className="mm-account-form mm-account-single-form" onSubmit={submit}>
      <label>
        Accounting time zone
        <select value={timezone} onChange={(event) => { setTimezone(event.target.value); setMessage(''); setError(''); }}>
          {zones.map((zone) => <option key={zone} value={zone}>{zone.replaceAll('_', ' ')}</option>)}
        </select>
      </label>
      {error && <p className="mm-account-error" role="alert">{error}</p>}
      <p className="mm-account-status" role="status">{message}</p>
      <div className="mm-account-actions">
        <button className="mm-account-primary" type="submit" disabled={pending || timezone === current}>{pending ? 'Saving…' : 'Save time zone'}</button>
      </div>
    </form>
  );
}

function CategoryManager({ ledger }) {
  const [name, setName] = useState('');
  const [kind, setKind] = useState('expense');
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  async function submit(event) {
    event.preventDefault();
    setMessage('');
    setError('');
    const categoryName = name.trim();
    if (!categoryName) {
      setError('Enter a category name.');
      return;
    }
    if (ledger.categories.some((category) => category.kind === kind && category.name.trim().toLowerCase() === categoryName.toLowerCase())) {
      setError('A category with this name already exists for this type.');
      return;
    }
    setPending(true);
    try {
      await ledger.createCategory({ name: categoryName, kind });
      setName('');
      setMessage(`Added ${categoryName}.`);
    } catch (failure) {
      setError(feedback(failure, 'Could not add the category. Try again.'));
    } finally {
      setPending(false);
    }
  }

  return (
    <section className="mm-account-panel" aria-labelledby="mm-categories-heading">
      <h2 id="mm-categories-heading">Categories</h2>
      <div className="mm-category-groups">
        {['expense', 'income'].map((group) => {
          const categories = ledger.categories.filter((category) => category.kind === group);
          return (
            <div key={group}>
              <h3>{group === 'expense' ? 'Expense categories' : 'Income categories'}</h3>
              {categories.length > 0 ? (
                <ul className="mm-category-list">{categories.map((category) => <li key={category.id}>{category.name}</li>)}</ul>
              ) : <p className="mm-account-muted">No categories yet.</p>}
            </div>
          );
        })}
      </div>
      <form className="mm-account-form" onSubmit={submit} aria-label="Add a category">
        <label>
          Category name
          <input value={name} onChange={(event) => { setName(event.target.value); setError(''); setMessage(''); }} maxLength={100} required />
        </label>
        <label>
          Category type
          <select value={kind} onChange={(event) => { setKind(event.target.value); setError(''); }}>
            <option value="expense">Expense</option>
            <option value="income">Income</option>
          </select>
        </label>
        {error && <p role="alert" className="mm-account-error">{error}</p>}
        <p role="status" className="mm-account-status">{message}</p>
        <div className="mm-account-actions">
          <button className="mm-account-primary" type="submit" disabled={pending}>{pending ? 'Adding…' : 'Add category'}</button>
        </div>
      </form>
    </section>
  );
}

export function Settings({ ledger, signOut }) {
  const { profile } = ledger;
  return (
    <div className="mm-account-page">
      <header className="mm-account-heading">
        <div>
          <h1>Settings</h1>
          <p className="mm-account-muted">Review your profile, ledger preferences, and categories.</p>
        </div>
      </header>
      <section className="mm-account-panel" aria-labelledby="mm-profile-heading">
        <h2 id="mm-profile-heading">Profile</h2>
        <dl className="mm-account-metrics">
          <div><dt>Name</dt><dd>{profile.displayName || profile.name || 'Not set'}</dd></div>
          <div><dt>Email</dt><dd>{profile.email || 'Not set'}</dd></div>
          <div><dt>Ledger currency</dt><dd>{profile.currency}</dd></div>
        </dl>
      </section>
      <section className="mm-account-panel" aria-labelledby="mm-ledger-preferences-heading">
        <h2 id="mm-ledger-preferences-heading">Ledger preferences</h2>
        <TimezoneForm ledger={ledger} />
      </section>
      <CategoryManager ledger={ledger} />
      <section className="mm-account-panel" aria-labelledby="mm-session-heading">
        <h2 id="mm-session-heading">Session</h2>
        {signOut ?? (
          <>
            <p className="mm-account-muted" id="mm-session-description">Sign-in is disabled in the sample ledger.</p>
            <button className="mm-account-secondary" disabled aria-describedby="mm-session-description">Sign out</button>
          </>
        )}
      </section>
    </div>
  );
}
