import { useEffect, useState } from 'react';
import { ClerkProvider, SignIn, SignOutButton, SignUp, useAuth } from '@clerk/react';
import { Button } from '@astryxdesign/core/Button';
import AuthFrame from './AuthFrame.jsx';
import Onboarding from './Onboarding.jsx';
import { LedgerProfileUnavailableError, requestProfile } from './onboarding-api.js';

const signInPath = '/sign-in';
const signUpPath = '/sign-up';
const onboardingPath = '/onboarding';

function SignOut() {
  return (
    <SignOutButton redirectUrl={signInPath}>
      <Button label="Sign out" variant="secondary" />
    </SignOutButton>
  );
}

function Redirect({ to }) {
  useEffect(() => {
    window.location.replace(to);
  }, [to]);
  return <AuthFrame><p role="status">Redirecting…</p></AuthFrame>;
}

function SignedIn({ path, getToken, children }) {
  const [profile, setProfile] = useState(null);
  const [error, setError] = useState(null);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    requestProfile(getToken, { signal: controller.signal }).then(
      (result) => { if (!controller.signal.aborted) setProfile(result); },
      (failure) => { if (!controller.signal.aborted) setError(failure); },
    );
    return () => controller.abort();
  }, [getToken, attempt]);

  if (error) {
    return (
      <AuthFrame>
        <p role="alert">{error.message}</p>
        {!(error instanceof LedgerProfileUnavailableError) && (
          <Button label="Retry" onClick={() => { setError(null); setAttempt((value) => value + 1); }} />
        )}
        <SignOut />
      </AuthFrame>
    );
  }
  if (!profile) return <AuthFrame><p role="status">Loading your ledger profile…</p></AuthFrame>;
  if (!profile.onboardingComplete) {
    if (path !== onboardingPath) return <Redirect to={onboardingPath} />;
    return (
      <AuthFrame>
        <Onboarding signOut={<SignOut />} savePreferences={async (preferences) => {
          await requestProfile(getToken, { preferences });
          window.location.replace('/accounts?setup=1');
        }} />
      </AuthFrame>
    );
  }
  if ([signInPath, signUpPath, onboardingPath].includes(path)) return <Redirect to="/overview" />;
  return children(<SignOut />);
}

function SessionGate({ children }) {
  const { isLoaded, isSignedIn, sessionId, getToken } = useAuth();
  const path = window.location.pathname.replace(/\/$/, '') || '/';
  if (!isLoaded) return <AuthFrame><p role="status">Checking sign-in…</p></AuthFrame>;
  if (isSignedIn) return <SignedIn key={sessionId} path={path} getToken={getToken}>{children}</SignedIn>;

  if (path === signInPath) return <AuthFrame><SignIn routing="hash" signUpUrl={signUpPath} forceRedirectUrl="/overview" /></AuthFrame>;
  if (path === signUpPath) return <AuthFrame><SignUp routing="hash" signInUrl={signInPath} forceRedirectUrl="/overview" /></AuthFrame>;
  return <Redirect to={signInPath} />;
}

export default function AuthGate({ publishableKey, children }) {
  if (!publishableKey) {
    const path = window.location.pathname.replace(/\/$/, '');
    if ([signInPath, signUpPath, onboardingPath].includes(path)) {
      return <AuthFrame><p>Sign-in is available when Clerk is configured.</p><a href="/overview">Open sample ledger</a></AuthFrame>;
    }
    return children(null);
  }

  return (
    <ClerkProvider publishableKey={publishableKey} signInUrl={signInPath} signUpUrl={signUpPath}>
      <SessionGate>{children}</SessionGate>
    </ClerkProvider>
  );
}
