import assert from 'node:assert/strict';
import test from 'node:test';
import { LedgerProfileUnavailableError, requestProfile } from './onboarding-api.js';

test('reads the authenticated user and recognizes incomplete onboarding', async (t) => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => Response.json({ onboardingComplete: false }));
  assert.deepEqual(await requestProfile(async () => 'test-session'), { onboardingComplete: false });
  const [path, options] = fetch.mock.calls[0].arguments;
  assert.equal(path, '/api/v1/me');
  assert.equal(options.method, 'GET');
  assert.equal(options.headers.Authorization, 'Bearer test-session');
});

test('saves preferences and requires a completed server profile', async (t) => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => Response.json({ onboardingComplete: true }));
  const preferences = { currency: 'INR', timezone: 'Asia/Kolkata' };
  assert.deepEqual(await requestProfile(async () => 'test-session', { preferences }), { onboardingComplete: true });
  const [path, options] = fetch.mock.calls[0].arguments;
  assert.equal(path, '/api/v1/onboarding');
  assert.equal(options.method, 'PUT');
  assert.deepEqual(JSON.parse(options.body), preferences);
  fetch.mock.mockImplementation(async () => Response.json({ onboardingComplete: false }));
  await assert.rejects(requestProfile(async () => 'test-session', { preferences }), /incomplete/);
});

test('handles expired sessions and rejects failed saves', async (t) => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 401 }));
  await assert.rejects(requestProfile(async () => null), /expired/);
  assert.equal(fetch.mock.callCount(), 0);
  await assert.rejects(requestProfile(async () => 'test-session'), /expired/);
  fetch.mock.mockImplementation(async () => new Response(null, { status: 503 }));
  await assert.rejects(requestProfile(async () => 'test-session', {
    preferences: { currency: 'INR', timezone: 'UTC' },
  }), /Could not save/);
});

test('distinguishes a missing ledger API from sign-in and transient failures', async (t) => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => new Response('404 page not found', { status: 404 }));
  await assert.rejects(
    requestProfile(async () => 'test-session'),
    { name: 'LedgerProfileUnavailableError', message: /signed in.*not available in this build/ },
  );
  await assert.rejects(
    requestProfile(async () => 'test-session', { preferences: { currency: 'INR', timezone: 'UTC' } }),
    LedgerProfileUnavailableError,
  );
  fetch.mock.mockImplementation(async () => new Response(null, { status: 503 }));
  await assert.rejects(requestProfile(async () => 'test-session'), /Could not load your ledger profile/);
});
