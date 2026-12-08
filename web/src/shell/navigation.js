export const destinations = [
  { path: '/overview', label: 'Overview', icon: 'overview' },
  { path: '/transactions', label: 'Transactions', icon: 'transactions' },
  { path: '/accounts', label: 'Accounts', icon: 'accounts' },
  { path: '/settings', label: 'Settings', icon: 'settings' },
];

export function normalizePath(pathname) {
  return pathname.replace(/\/+$/, '') || '/overview';
}

export function activeDestination(path) {
  return destinations.find(({ path: destination }) => (
    path === destination || path.startsWith(`${destination}/`)
  ));
}

export function shouldNavigate(event) {
  return !event.defaultPrevented && event.button === 0
    && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey;
}
