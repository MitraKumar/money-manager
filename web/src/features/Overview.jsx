import { useMemo } from 'react';
import { shouldNavigate } from '../shell/navigation.js';
import {
  buildOverview, categoryLink, formatOverviewMoney, isMonth, monthToday, overviewCsv, shiftMonth,
} from './overview-data.js';
import './overview.css';

const empty = [];

function downloadCsv(report, month, currency) {
  const blob = new Blob(['\uFEFF', overviewCsv(report, currency)], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = `money-manager-preview-${month}.csv`;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function CategoryRows({ report, month, currency, navigate }) {
  if (!report.categorySpending.length) {
    return <p className="mm-ov__muted mm-ov__empty">No expenses for this month.</p>;
  }
  return (
    <ul className="mm-ov__category-list">
      {report.categorySpending.map(({ id, name, amountMinor }) => {
        const href = categoryLink(month, id || 'uncategorized');
        const width = report.expenseMinor > 0n ? Number((10000n * amountMinor) / report.expenseMinor) / 100 : 0;
        return (
          <li key={id}>
            <a href={href} onClick={(event) => {
              if (!navigate || !shouldNavigate(event)) return;
              event.preventDefault();
              navigate(href);
            }}>
              <span className="mm-ov__row-text"><span>{name}</span><strong>{formatOverviewMoney(amountMinor, currency)}</strong></span>
              <span className="mm-ov__track" aria-hidden="true"><span style={{ width: `${width}%` }} /></span>
            </a>
          </li>
        );
      })}
    </ul>
  );
}

function AccountRows({ accounts, currency }) {
  if (!accounts.length) {
    return <p className="mm-ov__muted mm-ov__empty">No accounts to show.</p>;
  }
  return (
    <ul className="mm-ov__account-list">
      {accounts.map(({ id, name, type, balanceMinor, currency: accountCurrency }) => (
        <li className="mm-ov__row-text" key={id}>
          <span><strong>{name}</strong>{type && <small>{type.replaceAll('_', ' ')}</small>}</span>
          <strong>{balanceMinor == null ? 'Unavailable' : formatOverviewMoney(balanceMinor, accountCurrency || currency)}</strong>
        </li>
      ))}
    </ul>
  );
}

export function Overview({ search = '', navigate, ledger }) {
  const { profile, transactions = empty, accounts = empty, categories = empty } = ledger;
  const currency = profile?.currency || 'INR';
  const timezone = profile?.timezone || 'Asia/Kolkata';
  const requestedMonth = new URLSearchParams(search).get('month');
  const month = isMonth(requestedMonth) ? requestedMonth : monthToday(timezone);
  const report = useMemo(
    () => buildOverview(transactions, accounts, categories, month),
    [transactions, accounts, categories, month],
  );
  const previous = shiftMonth(month, -1);
  const next = shiftMonth(month, 1);
  function selectMonth(value) {
    if (!isMonth(value)) return;
    navigate(`/overview?${new URLSearchParams({ month: value })}`);
  }
  const metrics = [
    { label: 'Income', amount: report.incomeMinor, tone: 'income' },
    { label: 'Spending', amount: report.expenseMinor, tone: 'spending' },
    { label: 'Net cash flow', amount: report.netMinor, tone: report.netMinor < 0n ? 'negative' : 'net' },
  ];

  return (
    <section className="mm-ov" aria-labelledby="mm-ov-title">
      <header className="mm-ov__header">
        <div>
          <p className="mm-ov__kicker">Ledger preview</p>
          <h1 id="mm-ov-title">Overview</h1>
          <p className="mm-ov__muted">Track monthly cash flow and see where you spent.</p>
        </div>
        <div className="mm-ov__period">
          <label htmlFor="mm-ov-month">Month</label>
          <div className="mm-ov__month-controls">
            <button type="button" aria-label="Previous month" onClick={() => selectMonth(previous)} disabled={previous === month}>‹</button>
            <input id="mm-ov-month" type="month" min="0001-01" max="9999-12" value={month} onChange={(event) => selectMonth(event.target.value)} />
            <button type="button" aria-label="Next month" onClick={() => selectMonth(next)} disabled={next === month}>›</button>
          </div>
        </div>
      </header>

      <section aria-labelledby="mm-ov-flow">
        <h2 id="mm-ov-flow">Monthly cash flow</h2>
        <dl className="mm-ov__metrics" aria-live="polite">
          {metrics.map(({ label, amount, tone }) => (
            <div key={label} className="mm-ov__metric" data-tone={tone}>
              <dt>{label}</dt>
              <dd>{formatOverviewMoney(amount, currency)}</dd>
            </div>
          ))}
        </dl>
        <p className="mm-ov__muted mm-ov__footnote">Transfers and opening balances are excluded from cash flow.</p>
      </section>

      <div className="mm-ov__breakdown">
        <section className="mm-ov__card" aria-labelledby="mm-ov-spending">
          <h2 id="mm-ov-spending">Spending by category</h2>
          {report.categorySpending.length > 0 && <p className="mm-ov__muted mm-ov__footnote">Select a category to see its transactions.</p>}
          <CategoryRows report={report} month={month} currency={currency} navigate={navigate} />
        </section>
        <section className="mm-ov__card" aria-labelledby="mm-ov-balances">
          <h2 id="mm-ov-balances">Account balances</h2>
          <p className="mm-ov__muted mm-ov__footnote">Current balances, independent of the selected month.</p>
          <AccountRows accounts={accounts} currency={currency} />
        </section>
      </div>

      <section className="mm-ov__card mm-ov__export" aria-labelledby="mm-ov-export">
        <div>
          <h2 id="mm-ov-export">CSV export preview</h2>
          <p className="mm-ov__muted mm-ov__footnote" id="mm-ov-export-note">
            Downloads sample entries in the selected month, including transfers. Live export is not connected.
          </p>
        </div>
        <button type="button" aria-describedby="mm-ov-export-note" disabled={!report.rows.length} onClick={() => downloadCsv(report, month, currency)}>
          Download sample CSV
        </button>
      </section>
    </section>
  );
}
