// Copyright (c) Meta Platforms, Inc. and affiliates.

import { Text } from '@astryxdesign/core';
import { useCallback, useEffect, useRef, useState } from 'react';
import { activeDestination, destinations, normalizePath, shouldNavigate } from './shell/navigation.js';
import './shell/shell.css';

const glyphs = {
  mark: 'M4 7a2 2 0 0 1 2-2h13v14H6a2 2 0 0 1-2-2zm15 3h-5a2 2 0 0 0 0 4h5m-4-2h.01',
  overview: 'M3 3h7v7H3zm11 0h7v7h-7zM3 14h7v7H3zm11 0h7v7h-7z',
  transactions: 'M4 7h15m-4-4 4 4-4 4m5 6H5m4-4-4 4 4 4',
  accounts: 'M3 8a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zm0 2h18m-15 5h4',
  settings: 'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6Zm0-6 2 3 3-.1 1.1 3.1 2.9 2-1 3.3-3 1.1-1.1 3.1-3.3.2L12 21l-2.6-2.3-3.3-.2L5 15.4l-3-1.1L1 11l2.9-2L5 5.9 8 6z',
  plus: 'M12 5v14M5 12h14',
};

function Icon({ name }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
      <path d={glyphs[name]} />
    </svg>
  );
}

function getLocation() {
  return { path: normalizePath(window.location.pathname), search: window.location.search };
}

function useConnection() {
  const [connection, setConnection] = useState('checking');

  useEffect(() => {
    const controller = new AbortController();

    async function checkHealth() {
      try {
        const response = await fetch('/api/v1/health', { signal: controller.signal });
        if (!response.ok || (await response.json()).status !== 'ok') throw new Error('Server unavailable');
        if (!controller.signal.aborted) setConnection('connected');
      } catch {
        if (!controller.signal.aborted) setConnection('unavailable');
      }
    }

    void checkHealth();
    return () => controller.abort();
  }, []);

  return connection;
}

const connectionLabels = {
  checking: 'Checking connection',
  connected: 'Server connected',
  unavailable: 'Server unavailable',
};

const previewDescriptions = {
  overview: 'See how your money moved this month.',
  transactions: 'Review your income, expenses and transfers.',
  accounts: 'See your accounts and track their balances.',
  settings: 'Manage your ledger preferences.',
};

function screenTitle(path) {
  if (path === '/transactions/new') return 'Add transaction';
  if (/^\/transactions\/[^/]+$/.test(path)) return 'Transaction details';
  if (/^\/accounts\/[^/]+$/.test(path)) return 'Account details';
  return destinations.find((destination) => destination.path === path)?.label ?? 'Page not found';
}

function PlaceholderScreen({ path }) {
  const destination = activeDestination(path);
  return (
    <section className="mm-shell__placeholder" aria-labelledby="mm-placeholder-heading">
      <h1 id="mm-placeholder-heading">{screenTitle(path)}</h1>
      <Text>{destination ? previewDescriptions[destination.icon] : 'Choose a destination to return to your ledger.'}</Text>
    </section>
  );
}

export default function App({ renderScreen, onAddTransaction }) {
  const [location, setLocation] = useState(getLocation);
  const main = useRef(null);
  const focusAfterNavigation = useRef(false);
  const connection = useConnection();
  const { path, search } = location;
  const active = activeDestination(path);

  const navigate = useCallback((to, { replace = false } = {}) => {
    const url = new URL(to, window.location.href);
    if (url.origin !== window.location.origin) {
      window.location.assign(url.href);
      return;
    }
    if (url.href === window.location.href) return;
    focusAfterNavigation.current = normalizePath(url.pathname) !== normalizePath(window.location.pathname);
    window.history[replace ? 'replaceState' : 'pushState'](null, '', url);
    setLocation(getLocation());
  }, []);

  useEffect(() => {
    const onPopState = () => setLocation(getLocation());
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, []);

  useEffect(() => {
    document.title = `${screenTitle(path)} | Money Manager`;
    if (focusAfterNavigation.current) {
      focusAfterNavigation.current = false;
      window.scrollTo({ top: 0 });
      main.current?.focus({ preventScroll: true });
    }
  }, [path]);

  function follow(event, href) {
    if (!shouldNavigate(event)) return;
    event.preventDefault();
    navigate(href);
  }

  return (
    <div className="mm-shell">
      <a className="mm-shell__skip" href="#mm-main">Skip to content</a>
      <header className="mm-shell__bar">
        <a className="mm-shell__brand" href="/overview" onClick={(event) => follow(event, '/overview')}>
          <span className="mm-shell__brand-icon"><Icon name="mark" /></span>
          Money Manager
        </a>
        <button type="button" className="mm-shell__add" aria-haspopup="dialog" onClick={onAddTransaction}>
          <Icon name="plus" /> Add transaction
        </button>
      </header>
      <aside className="mm-shell__aside">
        <nav className="mm-shell__nav" aria-label="Main navigation">
          {destinations.map((item) => (
            <a key={item.path} href={item.path} aria-current={item.path === active?.path ? 'page' : undefined} onClick={(event) => follow(event, item.path)}>
              <Icon name={item.icon} />
              <span>{item.label}</span>
            </a>
          ))}
        </nav>
        <output className="mm-shell__connection" data-connection={connection} aria-live="polite">
          {connectionLabels[connection]}
        </output>
      </aside>
      <main id="mm-main" ref={main} tabIndex={-1} className="mm-shell__main">
        {renderScreen ? renderScreen({ path, search, navigate }) : <PlaceholderScreen path={path} />}
      </main>
    </div>
  );
}
