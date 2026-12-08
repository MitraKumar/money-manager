import '@astryxdesign/core/reset.css';
import '@astryxdesign/core/astryx.css';
import { useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import App from './App.jsx';
import { applyFixtureAction, balancesAsOf, createFixtureLedger } from './ledgerFixtures.js';
import { Accounts, Settings } from './features/Accounts.jsx';
import { AddTransaction } from './features/AddTransaction.jsx';
import { Overview } from './features/Overview.jsx';
import { TransactionDetail, Transactions } from './features/Transactions.jsx';

function MoneyManager() {
  const [snapshot, setSnapshot] = useState(createFixtureLedger);
  const current = useRef(snapshot);

  async function mutate(action) {
    const { state, result } = applyFixtureAction(current.current, action);
    current.current = state;
    setSnapshot(state);
    return result;
  }

  const ledger = {
    profile: snapshot.profile, accounts: balancesAsOf(snapshot), categories: snapshot.categories, transactions: snapshot.transactions,
    createTransaction: (entry) => mutate({ op: 'createTransaction', entry }),
    updateTransaction: (transactionId, expectedRevision, entry) => mutate({ op: 'updateTransaction', transactionId, expectedRevision, entry }),
    deleteTransaction: (transactionId, expectedRevision) => mutate({ op: 'deleteTransaction', transactionId, expectedRevision }),
    createAccount: (entry) => mutate({ op: 'createAccount', entry }),
    updateProfile: (entry) => mutate({ op: 'updateProfile', entry }),
    createCategory: (entry) => mutate({ op: 'createCategory', entry }),
  };

  return <App renderScreen={(route) => {
    const { path } = route;
    const Screen = path === '/overview' ? Overview
      : path === '/transactions' ? Transactions
      : path === '/transactions/new' ? AddTransaction
      : /^\/transactions\/[^/]+$/.test(path) ? TransactionDetail
      : path === '/accounts' || /^\/accounts\/[^/]+$/.test(path) ? Accounts
      : path === '/settings' ? Settings
      : null;
    return <>
      <p role="note" style={{ margin: '0 0 1rem', color: 'var(--mm-muted, #475569)', fontSize: '.875rem' }}>
        Sample ledger. Changes reset when you reload this page.
      </p>
      {Screen ? <Screen key={path} {...route} ledger={ledger} /> : <h1>Page not found</h1>}
    </>;
  }} />;
}

createRoot(document.getElementById('root')).render(<MoneyManager />);
