export class LedgerProfileUnavailableError extends Error {
  constructor() {
    super('You’re signed in, but ledger profiles are not available in this build yet.');
    this.name = 'LedgerProfileUnavailableError';
  }
}

export async function requestProfile(getToken, { preferences, signal } = {}) {
  const token = await getToken();
  if (!token) throw new Error('Your session expired. Sign out and sign in again.');

  const response = await fetch(preferences ? '/api/v1/onboarding' : '/api/v1/me', {
    method: preferences ? 'PUT' : 'GET',
    headers: {
      Authorization: `Bearer ${token}`,
      ...(preferences && { 'Content-Type': 'application/json' }),
    },
    body: preferences ? JSON.stringify(preferences) : undefined,
    signal,
    cache: 'no-store',
  });
  if (response.status === 401) throw new Error('Your session expired. Sign out and sign in again.');
  if (response.status === 404) throw new LedgerProfileUnavailableError();
  if (!response.ok) {
    throw new Error(preferences ? 'Could not save your ledger preferences. Try again.' : 'Could not load your ledger profile. Try again.');
  }

  const profile = await response.json();
  if (typeof profile?.onboardingComplete !== 'boolean' || (preferences && !profile.onboardingComplete)) {
    throw new Error('The server returned an incomplete ledger profile. Try again.');
  }
  return profile;
}
