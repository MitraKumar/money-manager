import '@astryxdesign/core/reset.css';
import '@astryxdesign/core/astryx.css';
import { useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import App from './App.jsx';
import AuthGate from './features/auth/AuthGate.jsx';
import { applyFixtureAction, balancesAsOf, createFixtureLedger } from './ledgerFixtures.js';
import { Accounts, Settings } from './features/Accounts.jsx';
import { AddTransactionDialog } from './features/AddTransactionDialog.jsx';
import { Overview } from './features/Overview.jsx';
import { TransactionDetail, Transactions } from './features/Transactions.jsx';

function MoneyManager({ signOut }) {
  const [snapshot, setSnapshot] = useState(createFixtureLedger);
  const current = useRef(snapshot);
  const [adding, setAdding] = useState(false);
  const [feedback, setFeedback] = useState('');

  useEffect(() => {
    const dismissOnHistoryChange = () => setAdding(false);
    window.addEventListener('popstate', dismissOnHistoryChange);
    return () => window.removeEventListener('popstate', dismissOnHistoryChange);
  }, []);

  function openAddTransaction() {
    setFeedback('');
    setAdding(true);
  }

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

  return <App onAddTransaction={openAddTransaction} renderScreen={(route) => {
    // Keep existing links to /transactions/new working by opening the same
    // dialog over the transaction list when that URL is visited directly.
    const directAdd = route.path === '/transactions/new';
    const path = directAdd ? '/transactions' : route.path;
    function closeAddTransaction() {
      setAdding(false);
      if (directAdd) route.navigate(`/transactions${route.search}`, { replace: true });
    }
    const navigate = (to, options) => {
      if (to === '/transactions/new') openAddTransaction();
      else route.navigate(to, options);
    };
    const Screen = path === '/overview' ? Overview
      : path === '/transactions' ? Transactions
      : /^\/transactions\/[^/]+$/.test(path) ? TransactionDetail
      : path === '/accounts' || /^\/accounts\/[^/]+$/.test(path) ? Accounts
      : path === '/settings' ? Settings
      : null;
    return <>
      <p role="note" style={{ margin: '0 0 1rem', color: 'var(--mm-muted, #475569)', fontSize: '.875rem' }}>
        Sample ledger. Changes reset when you reload this page.
      </p>
      <div className="mm-transaction-feedback" role="status">{feedback}</div>
      {Screen ? <Screen key={path} {...route} path={path} navigate={navigate} ledger={ledger} signOut={signOut} /> : <h1>Page not found</h1>}
      {(adding || directAdd) && (
        <AddTransactionDialog
          ledger={ledger}
          onClose={closeAddTransaction}
          onSaved={() => {
            closeAddTransaction();
            setFeedback('Transaction saved.');
          }}
          onGoToAccounts={() => {
            setAdding(false);
            route.navigate('/accounts', directAdd ? { replace: true } : undefined);
          }}
        />
      )}
    </>;
  }} />;
}

createRoot(document.getElementById('root')).render(
  <AuthGate publishableKey={import.meta.env.VITE_CLERK_PUBLISHABLE_KEY}>
    {(signOut) => <MoneyManager signOut={signOut} />}
  </AuthGate>,
);
