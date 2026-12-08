import { useId, useLayoutEffect, useRef } from 'react';
import { AddTransaction } from './AddTransaction.jsx';
import './add-transaction-dialog.css';

export function AddTransactionDialog({ ledger, onClose, onSaved, onGoToAccounts }) {
  const dialog = useRef(null);
  const headingId = useId();

  useLayoutEffect(() => {
    const panel = dialog.current;
    const opener = document.activeElement;
    const previousOverflow = document.body.style.overflow;
    panel.showModal();
    document.body.style.overflow = 'hidden';
    return () => {
      panel.close();
      document.body.style.overflow = previousOverflow;
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus({ preventScroll: true });
    };
  }, []);

  return (
    <dialog
      ref={dialog}
      className="mm-add-dialog"
      aria-labelledby={headingId}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
    >
      <button type="button" className="mm-add-dialog__close" aria-label="Close add transaction" onClick={onClose}>
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" aria-hidden="true">
          <path d="m6 6 12 12M18 6 6 18" />
        </svg>
      </button>
      <AddTransaction headingId={headingId} ledger={ledger} onCancel={onClose} onSaved={onSaved} onGoToAccounts={onGoToAccounts} />
    </dialog>
  );
}
